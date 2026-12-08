package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

func referenceTargetID(id int64) int64 {
	// R0's object-display lookup is now backed by A's published configuration.
	if id == 14275 {
		return 150003
	}
	return id
}

func (a *App) referenceContext(r *http.Request, target string) (*Field, map[string]any, error) {
	return a.referenceContextFor(r, target, 0)
}

func (a *App) referenceContextFor(r *http.Request, target string, requestID int64) (*Field, map[string]any, error) {
	q := r.URL.Query()
	if q.Get("source_table") == "" && q.Get("source_field") == "" && q.Get("source_id") == "" {
		return nil, nil, nil
	}
	if q.Get("source_table") == "" || q.Get("source_field") == "" {
		return nil, nil, fail(403, "引用字段不可访问")
	}
	m, err := a.model(r.Context(), q.Get("source_table"))
	if err != nil {
		return nil, nil, err
	}
	var sourceID *int64
	if raw := q.Get("source_id"); raw != "" {
		id, err := rowID(raw)
		if err != nil {
			return nil, nil, err
		}
		sourceID = &id
	}
	d, err := a.decision(r, m.Name, "Q", sourceID)
	if err != nil {
		return nil, nil, err
	}
	f := m.field(q.Get("source_field"))
	if f != nil && strings.Contains(f.Original, ";") {
		if err = a.secureModel(r, m); err != nil {
			return nil, nil, err
		}
		f = m.field(q.Get("source_field"))
	}
	if !d.Allowed || f == nil || f.Reference == 0 || (!f.Link && !d.Fields[strings.ToLower(f.Original)].Allowed) {
		return nil, nil, fail(403, "引用字段不可访问")
	}
	if f.referenceSource != "" && !readableScene(*f) {
		return nil, nil, fail(403, "引用字段不可访问")
	}
	if (requestID == 0 || requestID != f.Reference) && (target == "" || meta.TableName(f.targetID()) != target) {
		return nil, nil, fail(403, "引用字段不可访问")
	}
	record := map[string]any{}
	if raw := q.Get("record"); raw != "" {
		decoder := json.NewDecoder(strings.NewReader(raw))
		decoder.UseNumber()
		if len(raw) > 12000 || !json.Valid([]byte(raw)) || decoder.Decode(&record) != nil || record == nil {
			return nil, nil, fail(422, "引用上下文无效")
		}
	}
	if f.referenceSource == meta.GradeColumnSource && record[f.ReferenceParent] == nil && q.Get("parent_id") != "" {
		parentID, err := rowID(q.Get("parent_id"))
		if err != nil {
			return nil, nil, err
		}
		record[f.ReferenceParent] = parentID
	}
	if sourceID != nil && f.referenceSource == meta.GradeColumnSource {
		parent := m.field(f.ReferenceParent)
		if parent == nil || !parent.Physical || !d.Fields[parent.Key].Visible {
			return nil, nil, fail(403, "引用父字段不可访问")
		}
		var saved int64
		err = a.db(r.Context()).QueryRow(r.Context(), "select coalesce("+meta.Quote(parent.Key)+",0)::bigint from "+
			meta.DataRelation(r.Context(), m.Name)+" where id=$1", *sourceID).Scan(&saved)
		if err != nil {
			return nil, nil, err
		}
		if _, supplied := record[parent.Key]; !supplied {
			record[parent.Key] = saved
		} else if number(record[parent.Key]) != saved {
			if err = a.authorizeRecord(r, m.Name, "M", *sourceID); err != nil {
				return nil, nil, err
			}
		}
	}
	for _, key := range f.ReferenceParents {
		if !d.Fields[key].Allowed || f.referenceSource != "" && !d.Fields[key].Visible {
			return nil, nil, fail(403, "引用动态字段不可访问")
		}
		if parent := m.field(key); parent != nil && number(record[key]) > 0 {
			if name := meta.TableName(parent.targetID()); name != "" {
				if err = a.authorizeRecord(r, name, "Q", number(record[key])); err != nil {
					return nil, nil, err
				}
			}
		}
	}
	return f, record, nil
}

func (a *App) referenceCondition(r *http.Request, f *Field, target string, record map[string]any, offset int) (string, []any, error) {
	if f == nil {
		return "TRUE", nil, nil
	}
	rule, err := catalog.ReferenceFilter(f.ReferenceFilter, f.SourceTable, target, record)
	if err != nil {
		return "", nil, err
	}
	subject, err := security.LoadSubject(r.Context(), a.db(r.Context()), current(r).ID)
	if err != nil {
		return "", nil, err
	}
	if f.SourceTable == "sys_users" && f.Key == "sys_org_id" && target == "sys_org" {
		rule = security.Scope{Kind: "and", Terms: []security.Scope{rule, userOrganizationScope(subject)}}
	}
	if configurationOrgField(f, target) {
		rule = security.Scope{Kind: "and", Terms: []security.Scope{rule, subject.ConfigurationAssignmentScope()}}
	}
	clause, args, err := security.CompileScope(rule, target, target, subject, offset)
	if err != nil {
		return "", nil, err
	}
	if f.SourceTable == "sys_column" && f.Key == "action_id" && target == "sys_action" {
		ids, err := catalog.ButtonActionIDs(r.Context(), a.db(r.Context()), number(record["sys_table_id"]))
		if err != nil {
			return "", nil, err
		}
		args = append(args, ids)
		clause = fmt.Sprintf("(%s) AND sys_action.id=ANY($%d::bigint[])", clause, offset+len(args))
	}
	if f.referenceSource == meta.GradeTableSource || f.referenceSource == meta.GradeColumnSource {
		grade, more, err := a.gradeReferenceCondition(r, f, record, offset+len(args))
		if err != nil {
			return "", nil, err
		}
		clause = "(" + clause + ") AND (" + grade + ")"
		args = append(args, more...)
	}
	return clause, args, nil
}

func configurationOrgField(f *Field, target string) bool {
	return f != nil && target == "sys_org" && f.configurationOrg
}

func (a *App) referenceReadScope(r *http.Request, target string, f *Field, offset int) (string, []any, error) {
	if !configurationOrgField(f, target) {
		return a.scope(r, target, "Q", offset)
	}
	d, err := a.decision(r, target, "Q", nil)
	if err != nil {
		return "", nil, err
	}
	db := a.db(r.Context())
	s, err := security.LoadSubject(r.Context(), db, current(r).ID)
	if err != nil {
		return "", nil, err
	}
	return (security.Service{DB: db}).WhereForConfigurationPicker(r.Context(), s, d, offset)
}

func userOrganizationScope(subject security.Subject) security.Scope {
	terms := []security.Scope{
		{Kind: "predicate", Field: "sys_client_id", Op: "eq", Context: "clientId"},
		{Kind: "predicate", Field: "issummary", Op: "eq", Values: []any{"N"}},
	}
	if subject.OrgID != 0 {
		terms = append(terms, security.OrganizationScope("id"))
	}
	return security.Scope{Kind: "and", Terms: terms}
}

func referenceKey(m *Model, key string) string {
	f := m.field(key)
	if f != nil && f.Expr != "" && (bit(f.Mask, 4) || bit(f.Mask, 6)) {
		return meta.Quote(f.Key) + "::text"
	}
	return ""
}

func referenceAK(m *Model) string {
	if m.AK != "" {
		if expr := referenceKey(m, m.AK); expr != "" {
			return expr
		}
		return "NULL::text"
	}
	if expr := referenceKey(m, "name"); expr != "" {
		return expr
	}
	return "id::text"
}

// publishedReferences uses the same policy, target FILTER and field FILTER as
// the picker and mutation resolver. Exact IDs avoid a capped full-table scan.
func (a *App) publishedReferences(r *http.Request, target, search, ak string, limit int,
	f *Field, record map[string]any, ids []int64) ([]Ref, error) {
	return a.queryReferenceRows(r, target, search, ak, limit, f, record, ids, false)
}

func (a *App) queryReferenceRows(r *http.Request, target, search, ak string, limit int,
	f *Field, record map[string]any, ids []int64, history bool) ([]Ref, error) {
	refs := []Ref{}
	if a.allow(r, target, "Q") != nil {
		return refs, nil
	}
	m, err := a.model(r.Context(), target)
	if err != nil {
		return nil, err
	}
	if err = a.secureModel(r, m); err != nil {
		return nil, err
	}
	where, more, err := a.referenceReadScope(r, target, f, len(m.Args))
	if err != nil {
		return nil, err
	}
	args := append(append([]any{}, m.Args...), more...)
	condition, more, err := a.referenceCondition(r, f, target, record, len(args))
	if err != nil {
		return nil, err
	}
	args = append(args, more...)
	where += " AND " + condition
	registry, err := meta.TransactionRegistry(r.Context(), a.db(r.Context()))
	if err != nil {
		return nil, err
	}
	if !history && (f != nil || len(ids) == 0) && registry.HasColumn(target, "isactive") {
		where += " AND isactive='Y'"
	}
	if len(ids) > 0 {
		args = append(args, ids)
		where += fmt.Sprintf(" AND id=ANY($%d::bigint[])", len(args))
	}
	// All projection arguments remain typed even if AK/DK use only one field.
	sql := "select id," + safeReferenceLabel(m) + " label," + referenceAK(m) + " ak from (select " + project(m) +
		" from " + meta.DataRelation(r.Context(), target) + " where " + where + ") b_reference"
	args = append(args, "%"+search+"%")
	sql = "select id,label,coalesce(ak,'') from (" + sql + ") choices where (label ILIKE " +
		fmt.Sprintf("$%d OR ak ILIKE $%d)", len(args), len(args))
	if ak != "" {
		args = append(args, ak)
		sql += fmt.Sprintf(" AND ak=$%d", len(args))
	}
	args = append(args, limit)
	sql += fmt.Sprintf(" order by label,id limit $%d", len(args))
	rows, err := a.db(r.Context()).Query(r.Context(), sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var ref Ref
		if err = rows.Scan(&ref.ID, &ref.Label, &ref.AK); err != nil {
			return nil, err
		}
		refs = append(refs, ref)
	}
	return refs, rows.Err()
}

func (a *App) resolveReferenceValue(r *http.Request, f Field, record map[string]any, value any) (any, error) {
	registry, err := meta.TransactionRegistry(r.Context(), a.db(r.Context()))
	if err != nil {
		return nil, err
	}
	target := registry.TableName(f.targetID())
	if target == "" && f.referenceSource == "" {
		return value, nil
	}
	ak := ""
	ids := []int64{}
	if input, ok := value.(map[string]any); ok {
		if len(input) != 1 || str(input["ak"]) == "" {
			return nil, fail(422, "引用编码无效")
		}
		ak = str(input["ak"])
	} else {
		id, err := rowID(str(value))
		if err != nil {
			return nil, fail(422, f.Label+"引用ID无效；按编码输入请使用AK")
		}
		ids = append(ids, id)
	}
	var refs []Ref
	if f.referenceSource != "" {
		refs, err = a.sourceReferences(r, &f, record, "", ak, 2, ids, false)
	} else {
		refs, err = a.publishedReferences(r, target, "", ak, 2, &f, record, ids)
	}
	if err != nil {
		return nil, err
	}
	if len(refs) == 0 && ak != "" && f.referenceSource == "" {
		// PROPS fast_save on the referenced table: create the record for the typed AK.
		if id, created, err := a.fastSaveReference(r, f, target, ak, record); err != nil {
			return nil, err
		} else if created {
			return str(id), nil
		}
	}
	if len(refs) != 1 {
		return nil, fail(422, f.Label+"引用不存在、不唯一或不在允许范围内")
	}
	return str(refs[0].ID), nil
}
