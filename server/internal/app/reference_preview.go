package app

import (
	"fmt"
	"net/http"

	"xh-sky/server/internal/meta"
)

// Preview executes the same ordered set rules as save/filter. It returns only
// totals and membership of the visible candidate page, never an uncapped ID list.
func (a *App) referencePreview(w http.ResponseWriter, r *http.Request) error {
	tid, err := rowID(r.PathValue("table"))
	if err != nil {
		return err
	}
	f, record, err := a.referenceContextFor(r, meta.TableName(referenceTargetID(tid)), tid)
	if err != nil {
		return err
	}
	if f == nil {
		f, record, err = a.legacyReferenceContext(r, tid)
		if err != nil {
			return err
		}
	}
	if f == nil {
		f = &Field{Reference: tid}
	}
	target := meta.TableName(f.targetID())
	if target == "" {
		return fail(422, "该引用不支持条件预览")
	}
	if err = a.allow(r, target, "Q"); err != nil {
		return err
	}
	field := *f
	field.Expr = "id"
	var body struct {
		Rules      []any   `json:"rules"`
		Candidates []int64 `json:"candidates"`
	}
	if err = decode(w, r, &body); err != nil {
		return err
	}
	if len(body.Rules) == 0 || len(body.Rules) > 64 || len(body.Candidates) > 100 {
		return fail(400, "条件预览参数无效")
	}
	tm, err := a.model(r.Context(), target)
	if err != nil {
		return err
	}
	if err = a.secureModel(r, tm); err != nil {
		return err
	}
	count := func(rules []any, candidates bool) (int64, []int64, error) {
		clause, more, e := a.referenceRules(r, field, rules, len(tm.Args), record)
		if e != nil {
			return 0, nil, e
		}
		args := append(append([]any{}, tm.Args...), more...)
		scope, more, e := a.referenceReadScope(r, target, &field, len(args))
		if e != nil {
			return 0, nil, e
		}
		args = append(args, more...)
		fixed, more, e := a.referenceCondition(r, &field, target, record, len(args))
		if e != nil {
			return 0, nil, e
		}
		args = append(args, more...)
		where := "(" + clause + ") AND (" + scope + ") AND (" + fixed + ")"
		if meta.HasColumn(target, "isactive") {
			where += " AND isactive='Y'"
		}
		query := "select id from (select " + project(tm) + " from " + meta.Quote(target) + " where " + where + ") selected"
		var total int64
		if e = a.db(r.Context()).QueryRow(r.Context(), "select count(*) from ("+query+") counted", args...).Scan(&total); e != nil {
			return 0, nil, e
		}
		ids := []int64{}
		if candidates && len(body.Candidates) > 0 {
			args = append(args, body.Candidates)
			rows, e := a.db(r.Context()).Query(r.Context(), query+fmt.Sprintf(" where id=ANY($%d::bigint[])", len(args)), args...)
			if e != nil {
				return 0, nil, e
			}
			defer rows.Close()
			for rows.Next() {
				var id int64
				if e = rows.Scan(&id); e != nil {
					return 0, nil, e
				}
				ids = append(ids, id)
			}
			if e = rows.Err(); e != nil {
				return 0, nil, e
			}
		}
		return total, ids, nil
	}
	included, ids, err := count(body.Rules, true)
	if err != nil {
		return err
	}
	// Track explicitly excluded members separately from records never included.
	inverse := []any{map[string]any{"ids": []any{}}}
	for _, raw := range body.Rules {
		rule := raw.(map[string]any)
		copy := map[string]any{}
		for k, v := range rule {
			copy[k] = v
		}
		copy["exclude"] = rule["exclude"] != true
		inverse = append(inverse, copy)
	}
	excluded, excludedIDs, err := count(inverse, true)
	if err != nil {
		return err
	}
	write(w, 200, map[string]any{"included": included, "excluded": excluded, "ids": ids, "excluded_ids": excludedIDs})
	return nil
}
