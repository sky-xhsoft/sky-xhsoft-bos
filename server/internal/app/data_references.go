package app

import (
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"xh-sky/server/internal/meta"
)

type Ref struct {
	AK    string `json:"ak,omitempty"`
	ID    int64  `json:"id"`
	Label string `json:"label"`
}

func (a *App) refData(r *http.Request, tid int64, search string, limit int, ids []int64) ([]Ref, error) {
	f, record, err := a.referenceContextFor(r, meta.TableName(referenceTargetID(tid)), tid)
	if err != nil {
		return nil, err
	}
	if f == nil {
		f, record, err = a.legacyReferenceContext(r, tid)
		if err != nil {
			return nil, err
		}
	}
	if f != nil && f.referenceSource != "" {
		return a.sourceReferences(r, f, record, search, r.URL.Query().Get("ak"), limit, ids, false)
	}
	tid = referenceTargetID(tid)
	refs := []Ref{}
	ctx := r.Context()
	var rows pgx.Rows
	var e error
	if table := meta.TableName(tid); table != "" {
		return a.publishedReferences(r, table, search, r.URL.Query().Get("ak"), limit, f, record, ids)
	} else {
		if e := a.allow(r, "sys_table", "Q"); e != nil {
			return nil, e
		}
		rows, e = a.db(ctx).Query(ctx, `select id,label from xhsky_meta_runtime.xhsky_lookup where table_id=$1 and label ILIKE $2
 and ($4::bigint[] IS NULL OR id=ANY($4)) order by id limit $3`, tid, "%"+search+"%", limit, ids)
	}
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	for rows.Next() {
		var v Ref
		if e = rows.Scan(&v.ID, &v.Label); e != nil {
			return nil, e
		}
		refs = append(refs, v)
	}
	return refs, rows.Err()
}

func (a *App) references(w http.ResponseWriter, r *http.Request) error {
	tid, e := rowID(r.PathValue("table"))
	if e != nil {
		return e
	}
	limit, e := bound(r.URL.Query().Get("limit"), 100, 10000)
	if e != nil {
		return e
	}
	var ids []int64
	if raw := r.URL.Query().Get("ids"); raw != "" {
		parts := strings.Split(raw, ",")
		if len(parts) > 10000 || r.URL.Query().Get("id") != "" {
			return fail(400, "引用ID列表无效")
		}
		for _, part := range parts {
			id, err := rowID(part)
			if err != nil {
				return err
			}
			ids = append(ids, id)
		}
	} else if raw := r.URL.Query().Get("id"); raw != "" {
		id, err := rowID(raw)
		if err != nil {
			return err
		}
		ids = []int64{id}
	}
	rows, e := a.refData(r, tid, r.URL.Query().Get("q"), limit, ids)
	if e != nil {
		return e
	}
	write(w, 200, rows)
	return nil
}

func (a *App) decorate(r *http.Request, m *Model, rows []map[string]any) error {
	for _, f := range m.Fields {
		if f.Multiple && f.Reference > 0 {
			continue
		}
		if f.Reference == 0 && f.OptionGroup == 0 {
			continue
		}
		values, err := a.referenceLabelsForRows(r, f, rows)
		if err != nil {
			return err
		}
		opts := map[string]string{}
		if f.OptionGroup > 0 {
			rs, e := a.db(r.Context()).Query(r.Context(), "select value,description from xhsky_meta_runtime.sys_limitvalue where sys_limitvalue_group_id=$1",
				f.OptionGroup)
			if e != nil {
				return e
			}
			for rs.Next() {
				var k, v string
				if e = rs.Scan(&k, &v); e != nil {
					rs.Close()
					return e
				}
				opts[k] = v
			}
			e = rs.Err()
			rs.Close()
			if e != nil {
				return e
			}
		}
		for _, row := range rows {
			v := row[f.Key]
			if v == nil {
				continue
			}
			if label, ok := opts[str(v)]; ok {
				row[f.Key+"_label"] = label
			}
			if multipleOptions(f) {
				labels := []string{}
				for _, key := range strings.Split(str(v), ",") {
					label, ok := opts[key]
					if !ok {
						label = key
					}
					labels = append(labels, label)
				}
				row[f.Key+"_label"] = strings.Join(labels, "、")
			}
			if ref, found := values[referenceLabelIndex(f, row)]; found {
				row[f.Key+"_label"] = ref.Label
				row[f.Key+"_ak"] = ref.AK
			} else if f.Reference > 0 {
				delete(row, f.Key)
			}
		}
	}
	return a.decorateReferenceSets(r, m, rows)
}

func referenceLabelKeys(m *Model) []string {
	var keys []string
	if m.DK != "" {
		if expr := referenceKey(m, m.DK); expr != "" {
			keys = append(keys, m.DK)
		} else if m.field(m.DK) == nil {
			return nil
		}
	}
	for _, key := range m.referenceLabels {
		if key == m.DK {
			continue
		}
		if f := m.field(key); f != nil && f.Physical && (bit(f.Mask, 4) || bit(f.Mask, 6)) {
			keys = append(keys, key)
		}
	}
	return keys
}

func safeReferenceLabel(m *Model) string {
	var parts []string
	for _, key := range referenceLabelKeys(m) {
		parts = append(parts, "nullif("+meta.Quote(key)+"::text,'')")
	}
	if len(parts) == 0 {
		return "id::text"
	}
	parts = append(parts, "id::text")
	return "coalesce(" + strings.Join(parts, ",") + ")"
}
