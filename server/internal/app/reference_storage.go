package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
)

type referenceSet struct {
	field    Field
	ids      []int64
	revision int64
}

func (a *App) prepareReferenceSets(r *http.Request, tx pgx.Tx, m *Model, id int64, body map[string]any) (map[string]any, []referenceSet, error) {
	values := map[string]any{}
	for k, v := range body {
		values[k] = v
	}
	sets := []referenceSet{}
	hasMultiple := false
	dependenciesChanged := func(f Field) bool {
		for _, key := range f.ReferenceParents {
			if _, changed := body[key]; changed {
				return true
			}
		}
		return false
	}
	for _, f := range m.Fields {
		if _, provided := body[f.Key]; (provided || (id != 0 && dependenciesChanged(f))) && f.Multiple && f.Reference > 0 {
			hasMultiple = true
		}
	}
	if !hasMultiple {
		return values, sets, nil
	}
	if id != 0 {
		if err := a.authorizeRecord(r, m.Name, "M", id); err != nil {
			return nil, nil, err
		}
	}
	record := map[string]any{}
	if id != 0 {
		var raw []byte
		if err := tx.QueryRow(r.Context(), "select row_to_json(t) from "+meta.Quote(m.Name)+" t where id=$1", id).Scan(&raw); err != nil {
			return nil, nil, err
		}
		if err := json.Unmarshal(raw, &record); err != nil {
			return nil, nil, err
		}
	}
	original := map[string]any{}
	for k, v := range record {
		original[k] = v
	}
	for k, v := range body {
		record[k] = v
	}
	for _, f := range m.Fields {
		value, provided := body[f.Key]
		if !f.Multiple || f.Reference == 0 {
			continue
		}
		if id != 0 && (provided || dependenciesChanged(f)) {
			retained, err := a.retainedReferenceIDs(r, tx, f, id, original[f.Key])
			if err != nil {
				return nil, nil, err
			}
			if !provided && len(retained) > 0 {
				refs, err := a.publishedReferences(r, meta.TableName(f.targetID()), "", "", len(retained), &f, record, retained)
				if err != nil {
					return nil, nil, err
				}
				if len(refs) != len(retained) {
					return nil, nil, fail(422, f.Label+"不满足变更后的依赖条件")
				}
			}
		}
		if !provided {
			continue
		}
		obj := map[string]any{"ids": []any{}}
		if value != nil {
			var ok bool
			obj, ok = value.(map[string]any)
			if !ok {
				return nil, nil, fail(422, f.Label+"须提交多选结果")
			}
		}
		for key := range obj {
			if key != "ids" && key != "excluded_ids" && key != "labels" && key != "excluded_labels" && key != "exclude" && key != "rules" && key != "_revision" {
				return nil, nil, fail(422, "多选参数无效")
			}
		}
		rules, hasRules := obj["rules"].([]any)
		if _, has := obj["rules"]; has && (!hasRules || len(rules) == 0 || len(rules) > 64) {
			return nil, nil, fail(422, "多选条件无效")
		}
		if !hasRules {
			ids, ok := obj["ids"].([]any)
			if !ok {
				return nil, nil, fail(422, "多选ID无效")
			}
			rules = []any{map[string]any{"ids": ids, "exclude": obj["exclude"] == true}}
			if raw, has := obj["excluded_ids"]; has {
				excluded, ok := raw.([]any)
				if !ok {
					return nil, nil, fail(422, "排除ID无效")
				}
				rules = append(rules, map[string]any{"ids": excluded, "exclude": true})
			}
		}
		target := meta.TableName(f.targetID())
		if target == "" {
			return nil, nil, fail(422, "多值引用目标尚未发布")
		}
		tm, err := a.model(r.Context(), target)
		if err != nil {
			return nil, nil, err
		}
		if err = a.secureModel(r, tm); err != nil {
			return nil, nil, err
		}
		targetField := f
		targetField.Expr = "id"
		clause, args, err := a.referenceRules(r, targetField, rules, len(tm.Args), record)
		if err != nil {
			return nil, nil, err
		}
		args = append(append([]any{}, tm.Args...), args...)
		scope, more, err := a.scope(r, target, "Q", len(args))
		if err != nil {
			return nil, nil, err
		}
		args = append(args, more...)
		fixed, more, err := a.referenceCondition(r, &f, target, record, len(args))
		if err != nil {
			return nil, nil, err
		}
		args = append(args, more...)
		where := "(" + clause + ") AND (" + scope + ") AND (" + fixed + ")"
		if meta.HasColumn(target, "isactive") {
			where += " AND isactive='Y'"
		}
		// Keep all policy projection parameters typed; take target row locks before storing links.
		sql := "select id from (select " + project(tm) + " from " + meta.Quote(target) + " where " + where + " for key share) w_multi order by id"
		rows, err := tx.Query(r.Context(), sql, args...)
		if err != nil {
			return nil, nil, err
		}
		ids := []int64{}
		for rows.Next() {
			var n int64
			if err = rows.Scan(&n); err != nil {
				rows.Close()
				return nil, nil, err
			}
			ids = append(ids, n)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, nil, err
		}
		// Explicit includes must be valid, never silently drop a stale or forbidden reference.
		if !hasRules && obj["exclude"] != true {
			chosen := map[int64]bool{}
			for _, n := range ids {
				chosen[n] = true
			}
			excluded := map[int64]bool{}
			if raw, ok := obj["excluded_ids"].([]any); ok {
				for _, n := range raw {
					excluded[number(n)] = true
				}
			}
			for _, n := range obj["ids"].([]any) {
				parsed, e := rowID(str(n))
				if e != nil {
					return nil, nil, e
				}
				if !chosen[parsed] && !excluded[parsed] {
					return nil, nil, fail(422, f.Label+"引用不存在或不在允许范围内")
				}
			}
		}
		if f.Required && len(ids) == 0 {
			return nil, nil, fail(422, f.Label+"为必填项")
		}
		// The existing scalar column keeps the first ID for legacy readers; every value
		// is stored in the association child and object reads use that complete set.
		values[f.Key] = nil
		if len(ids) > 0 {
			values[f.Key] = ids[0]
		}
		revision := number(obj["_revision"])
		if id == 0 {
			revision = 0
		}
		sets = append(sets, referenceSet{field: f, ids: ids, revision: revision})
	}
	return values, sets, nil
}

func (a *App) saveReferenceSets(r *http.Request, tx pgx.Tx, m *Model, id int64, sets []referenceSet) error {
	sort.Slice(sets, func(i, j int) bool { return sets[i].field.ID < sets[j].field.ID })
	for _, set := range sets {
		var revision int64
		err := tx.QueryRow(r.Context(), "select revision from w_reference_set where column_id=$1 and owner_id=$2 for update", set.field.ID, id).Scan(&revision)
		if err != nil && err != pgx.ErrNoRows {
			return err
		}
		if revision != set.revision {
			return fail(409, set.field.Label+"已被其他操作修改，请刷新后重试")
		}
		if _, err = tx.Exec(r.Context(), `insert into w_reference_set(column_id,owner_id) values($1,$2)
   on conflict(column_id,owner_id) do update set revision=w_reference_set.revision+1`, set.field.ID, id); err != nil {
			return err
		}
		if _, err = tx.Exec(r.Context(), "delete from w_reference_link where column_id=$1 and owner_id=$2 and not(target_id=ANY($3::bigint[]))",
			set.field.ID, id, set.ids); err != nil {
			return err
		}
		if _, err = tx.Exec(r.Context(), `insert into w_reference_link(column_id,owner_id,target_table_id,target_id)
   select $1,$2,$3,unnest($4::bigint[]) on conflict do nothing`, set.field.ID, id, referenceTargetID(set.field.Reference), set.ids); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) decorateReferenceSets(r *http.Request, m *Model, rows []map[string]any) error {
	for _, f := range m.Fields {
		if !f.Multiple || f.Reference == 0 {
			continue
		}
		for _, row := range rows {
			if _, visible := row[f.Key]; !visible {
				continue
			}
			var revision int64
			err := a.db(r.Context()).QueryRow(r.Context(), "select revision from w_reference_set where column_id=$1 and owner_id=$2",
				f.ID, number(row["id"])).Scan(&revision)
			if err != nil && err != pgx.ErrNoRows {
				return err
			}
			ids := []int64{}
			if err == pgx.ErrNoRows {
				if n := number(row[f.Key]); n > 0 {
					ids = append(ids, n)
				}
			} else {
				rr, e := a.db(r.Context()).Query(r.Context(), "select target_id from w_reference_link where column_id=$1 and owner_id=$2 order by target_id",
					f.ID, number(row["id"]))
				if e != nil {
					return e
				}
				for rr.Next() {
					var n int64
					if e = rr.Scan(&n); e != nil {
						rr.Close()
						return e
					}
					ids = append(ids, n)
				}
				e = rr.Err()
				rr.Close()
				if e != nil {
					return e
				}
			}
			labels := []string{}
			names := map[int64]string{}
			if len(ids) > 0 {
				refs, e := a.publishedReferences(r, meta.TableName(f.targetID()), "", "", len(ids), nil, nil, ids)
				if e != nil {
					return e
				}
				for _, ref := range refs {
					names[ref.ID] = ref.Label
				}
			}
			// Do not disclose IDs or names that are outside the current target read scope.
			visibleIDs := []int64{}
			for _, n := range ids {
				if label, ok := names[n]; ok {
					visibleIDs = append(visibleIDs, n)
					labels = append(labels, label)
				}
			}
			row[f.Key] = map[string]any{"ids": visibleIDs, "labels": labels, "_revision": revision}
			row[f.Key+"_label"] = fmt.Sprint(len(visibleIDs)) + " 项"
		}
	}
	return nil
}

// Hidden target references must not be silently erased by a projected form.
func (a *App) retainedReferenceIDs(r *http.Request, tx pgx.Tx, f Field, id int64, fallback any) ([]int64, error) {
	rows, err := tx.Query(r.Context(), "select target_id from w_reference_link where column_id=$1 and owner_id=$2 order by target_id", f.ID, id)
	if err != nil {
		return nil, err
	}
	ids := []int64{}
	for rows.Next() {
		var n int64
		if err = rows.Scan(&n); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, n)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 && number(fallback) > 0 {
		ids = append(ids, number(fallback))
	}
	if len(ids) > 0 {
		refs, err := a.publishedReferences(r, meta.TableName(f.targetID()), "", "", len(ids), nil, nil, ids)
		if err != nil {
			return nil, err
		}
		if len(refs) != len(ids) {
			return nil, fail(403, f.Label+"包含当前不可访问的引用，不能覆盖")
		}
	}
	return ids, nil
}
