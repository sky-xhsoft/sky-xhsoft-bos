package app

import (
	"fmt"
	"net/http"
	"net/url"

	"github.com/jackc/pgx/v5"

	"xh-sky/server/internal/meta"
)

func (f Field) targetID() int64 {
	if f.referenceSource == meta.PhaseInstanceSource {
		return 0
	}
	if f.referenceTargetID != 0 {
		return f.referenceTargetID
	}
	return referenceTargetID(f.Reference)
}

// The old grade URLs still work for callers that pass a parent_id. Phase
// instance lookups require an authorized source field on every request.
func (a *App) legacyReferenceContext(r *http.Request, id int64) (*Field, map[string]any, error) {
	if meta.TableName(referenceTargetID(id)) != "" {
		return nil, nil, nil
	}
	var table, field, key string
	err := a.db(r.Context()).QueryRow(r.Context(), `select form_name,field_name,source_key
 from public.xhsky_reference_source_legacy where reference_id=$1 order by form_name limit 1`, id).Scan(&table, &field, &key)
	if err == pgx.ErrNoRows {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	if key == meta.PhaseInstanceSource {
		return &Field{referenceSource: key}, nil, nil
	}
	copy := *r.URL
	q := url.Values{"source_table": {table}, "source_field": {field}, "parent_id": {r.URL.Query().Get("parent_id")}}
	copy.RawQuery = q.Encode()
	r = r.Clone(r.Context())
	r.URL = &copy
	f, record, err := a.referenceContextFor(r, "", id)
	if err == nil && (f == nil || f.referenceSource != key) {
		return nil, nil, fail(403, "候选来源不可访问")
	}
	return f, record, err
}

func (a *App) sourceReferences(r *http.Request, f *Field, record map[string]any, q, ak string, limit int, ids []int64, history bool) ([]Ref, error) {
	target := meta.ReferenceSourceTarget(f.referenceSource)
	if target == "" || meta.TableName(f.referenceTargetID) != target {
		return []Ref{}, nil
	}
	if f.referenceSource == meta.PhaseInstanceSource {
		if ak != "" {
			return []Ref{}, nil
		}
		return a.phaseReferences(r, f, record, q, limit, ids)
	}
	return a.queryReferenceRows(r, target, q, ak, limit, f, record, ids, history)
}

func (a *App) gradeReferenceCondition(r *http.Request, f *Field, record map[string]any, offset int) (string, []any, error) {
	if err := a.allow(r, "sys_columnsgrade", "Q"); err != nil {
		return "", nil, err
	}
	switch f.referenceSource {
	case meta.GradeTableSource:
		registry, err := meta.TransactionRegistry(r.Context(), a.db(r.Context()))
		if err != nil {
			return "", nil, err
		}
		return fmt.Sprintf("lower(name)=ANY($%d::text[])", offset+1), []any{registry.Tables()}, nil
	case meta.GradeColumnSource:
		parent := number(record[f.ReferenceParent])
		if f.ReferenceParent == "" || parent <= 0 {
			return "FALSE", nil, nil
		}
		if err := a.authorizeRecord(r, "sys_table", "Q", parent); err != nil {
			return "", nil, err
		}
		return fmt.Sprintf("sys_table_id=$%d", offset+1), []any{parent}, nil
	}
	return "FALSE", nil, nil
}

func referenceLabelIndex(f Field, row map[string]any) [2]int64 {
	var parent int64
	if f.referenceSource == meta.GradeColumnSource {
		parent = number(row[f.ReferenceParent])
	}
	return [2]int64{parent, number(row[f.Key])}
}

func (a *App) referenceLabelsForRows(r *http.Request, f Field, rows []map[string]any) (map[[2]int64]Ref, error) {
	if f.Reference == 0 {
		return nil, nil
	}
	groups := map[int64][]int64{}
	for _, row := range rows {
		key := referenceLabelIndex(f, row)
		if key[1] > 0 {
			groups[key[0]] = append(groups[key[0]], key[1])
		}
	}
	result := map[[2]int64]Ref{}
	for parent, ids := range groups {
		var refs []Ref
		var err error
		switch {
		case f.referenceSource != "":
			record := map[string]any{f.ReferenceParent: parent}
			if f.referenceSource == meta.GradeColumnSource {
				if parent == 0 || a.authorizeRecord(r, "sys_table", "Q", parent) != nil {
					continue
				}
			}
			if f.referenceSource != meta.PhaseInstanceSource && a.allow(r, "sys_columnsgrade", "Q") != nil {
				continue
			}
			// Dynamic filters can change after a historical row was saved. The
			// protected source and parent restriction still apply to its label.
			historical := f
			historical.ReferenceFilter = ""
			refs, err = a.sourceReferences(r, &historical, record, "", "", len(ids), ids, true)
		case meta.TableName(f.targetID()) != "":
			refs, err = a.publishedReferences(r, meta.TableName(f.targetID()), "", "", len(ids), nil, nil, ids)
		default:
			refs, err = a.refData(r, f.Reference, "", len(ids), ids)
		}
		if err != nil {
			return nil, err
		}
		for _, ref := range refs {
			result[[2]int64{parent, ref.ID}] = ref
		}
	}
	return result, nil
}

// Phase instances are exposed through the caller’s readable opinions and phases.
func (a *App) phaseReferences(r *http.Request, f *Field, record map[string]any, search string, limit int, ids []int64) ([]Ref, error) {
	refs := []Ref{}
	for _, table := range []string{"au_pi_user", "au_phase"} {
		if e := a.allow(r, table, "Q"); e != nil {
			return refs, nil
		}
	}
	m, e := a.model(r.Context(), "au_phase")
	if e != nil {
		return nil, e
	}
	if e = a.secureModel(r, m); e != nil {
		return nil, e
	}
	label := safeReferenceLabel(m)
	args := []any{"%" + search + "%", limit, ids}
	projection := shiftParameters(project(m), len(args))
	args = append(args, m.Args...)
	opinions, more, e := a.scope(r, "au_pi_user", "Q", len(args))
	if e != nil {
		return nil, e
	}
	args = append(args, more...)
	phases, more, e := a.scope(r, "au_phase", "Q", len(args))
	if e != nil {
		return nil, e
	}
	args = append(args, more...)
	filter, more, e := a.referenceCondition(r, f, "au_phase", record, len(args))
	if e != nil {
		return nil, e
	}
	args = append(args, more...)
	query := "select i.id,(select " + label + " from (select " + projection + " from xhsky_meta_runtime.au_phase where " + phases + " AND " + filter + ") b_phase" +
		" where b_phase.id=i.au_phase_id) from au_phaseinstance i where ($3::bigint[] IS NULL OR i.id=ANY($3))" +
		" AND exists(select 1 from au_pi_user where au_pi_user.au_pi_id=i.id AND " + opinions + ")"
	rows, e := a.db(r.Context()).Query(r.Context(), "select id,label||' · '||id::text from ("+query+
		") q(id,label) where label ILIKE $1 order by id limit $2", args...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	for rows.Next() {
		var ref Ref
		if e = rows.Scan(&ref.ID, &ref.Label); e != nil {
			return nil, e
		}
		refs = append(refs, ref)
	}
	return refs, rows.Err()
}
