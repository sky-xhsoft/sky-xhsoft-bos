package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"xh-sky/server/internal/meta"
)

// Rules are ordered set operations, never SQL. Each target query is reauthorized
// and compiled with the source field's fixed filter at execution time.
func (a *App) compileSelectionFilter(r *http.Request, m *Model, q url.Values) (string, []any, error) {
	filters := map[string]any{}
	if raw := q.Get("filter"); raw != "" {
		if len(raw) > 12000 || json.Unmarshal([]byte(raw), &filters) != nil {
			return "", nil, fail(400, "查询条件无效")
		}
	}
	selections := map[string][]any{}
	for key, value := range filters {
		f := m.field(key)
		obj, ok := value.(map[string]any)
		if _, _, typed := typedInput(obj); ok && typed {
			continue
		}
		if f != nil && f.Multiple && f.Reference > 0 && value != nil && value != "" {
			if !ok {
				obj = map[string]any{"ids": []any{value}}
			}
			if _, has := obj["rules"]; !has {
				ids, valid := obj["ids"].([]any)
				if !valid {
					return "", nil, fail(400, "引用选择无效")
				}
				rules := []any{}
				if len(ids) > 0 {
					rules = append(rules, map[string]any{"ids": ids, "exclude": obj["exclude"] == true})
				}
				if excluded, has := obj["excluded_ids"]; has {
					rules = append(rules, map[string]any{"ids": excluded, "exclude": true})
				}
				if len(rules) == 0 {
					delete(filters, key)
					continue
				}
				obj["rules"] = rules
			}
		}
		if obj == nil {
			continue
		}
		raw, has := obj["rules"]
		if !has {
			continue
		}
		rules, ok := raw.([]any)
		if f == nil || f.Reference == 0 || f.Expr == "" || !ok || len(rules) == 0 || len(rules) > 64 {
			return "", nil, fail(400, "引用条件规则无效")
		}
		selections[key] = rules
		delete(filters, key)
	}
	ordinary, _ := json.Marshal(filters)
	where, args, err := compileFilter(m, url.Values{"filter": {string(ordinary)}})
	if err != nil {
		return "", nil, err
	}
	keys := []string{}
	for key := range selections {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		f := *m.field(key)
		if f.Multiple {
			f.Expr = "w_link.target_id"
		}
		clause, more, err := a.referenceRules(r, f, selections[key], len(args), filters)
		if err != nil {
			return "", nil, err
		}
		if f.Multiple {
			owner := meta.Quote(m.Name) + ".id"
			link := fmt.Sprintf("column_id=%d AND owner_id=", f.ID) + owner
			fallback := strings.ReplaceAll(clause, "w_link.target_id", m.field(key).Expr)
			clause = "(EXISTS(select 1 from w_reference_link w_link where " + link + " AND (" + clause + ")) OR (" +
				"NOT EXISTS(select 1 from w_reference_set where " + link + ") AND (" + fallback + ")))"
		}
		where += " AND (" + clause + ")"
		args = append(args, more...)
	}
	return where, args, nil
}

func (a *App) referenceRules(r *http.Request, f Field, rules []any, offset int, record map[string]any) (string, []any, error) {
	target := meta.TableName(f.targetID())
	if target == "" {
		return "", nil, fail(422, "该引用尚不支持条件选择")
	}
	if err := a.allow(r, target, "Q"); err != nil {
		return "", nil, err
	}
	tm, err := a.model(r.Context(), target)
	if err != nil {
		return "", nil, err
	}
	if err = a.secureModel(r, tm); err != nil {
		return "", nil, err
	}
	if len(f.ReferenceParents) > 0 && record == nil {
		return "", nil, fail(422, "依赖引用条件需要对象上下文")
	}
	args := []any{}
	result := "TRUE"
	for _, raw := range rules {
		rule, ok := raw.(map[string]any)
		if !ok {
			return "", nil, fail(400, "引用条件规则无效")
		}
		if rule["exclude"] != true {
			result = "FALSE"
			break
		}
	}
	for _, raw := range rules {
		rule, ok := raw.(map[string]any)
		if !ok {
			return "", nil, fail(400, "引用条件规则无效")
		}
		for key := range rule {
			if key != "filter" && key != "ids" && key != "exclude" && key != "label" && key != "count" {
				return "", nil, fail(400, "未知引用条件参数")
			}
		}
		if x, has := rule["exclude"]; has {
			if _, ok := x.(bool); !ok {
				return "", nil, fail(400, "引用排除标记无效")
			}
		}
		predicate := ""
		if rawIDs, has := rule["ids"]; has {
			if _, mixed := rule["filter"]; mixed {
				return "", nil, fail(400, "引用规则不可同时包含ID和条件")
			}
			ids, ok := rawIDs.([]any)
			if !ok {
				return "", nil, fail(400, "引用选择无效")
			}
			parsed := make([]int64, 0, len(ids))
			for _, id := range ids {
				n, e := rowID(str(id))
				if e != nil {
					return "", nil, e
				}
				parsed = append(parsed, n)
			}
			args = append(args, parsed)
			predicate = fmt.Sprintf("COALESCE(%s = ANY($%d::bigint[]),FALSE)", f.Expr, offset+len(args))
		} else {
			filter, ok := rule["filter"].(map[string]any)
			if !ok {
				return "", nil, fail(400, "引用条件无效")
			}
			for _, v := range filter {
				if obj, ok := v.(map[string]any); ok {
					if _, nested := obj["rules"]; nested {
						return "", nil, fail(400, "不支持嵌套条件选择")
					}
				}
			}
			b, _ := json.Marshal(filter)
			clause, subArgs, e := compileFilter(tm, url.Values{"filter": {string(b)}})
			if e != nil {
				return "", nil, e
			}
			scope, more, e := a.referenceReadScope(r, target, &f, len(subArgs))
			if e != nil {
				return "", nil, e
			}
			subArgs = append(subArgs, more...)
			clause += " AND " + scope
			fixed, more, e := a.referenceCondition(r, &f, target, record, len(subArgs))
			if e != nil {
				return "", nil, e
			}
			subArgs = append(subArgs, more...)
			clause += " AND " + fixed
			if meta.HasColumn(target, "isactive") {
				clause += " AND isactive='Y'"
			}
			query := "select id from (select " + project(tm) + " from " + meta.Quote(target) + " where " + clause + ") w_selection"
			predicate = "COALESCE(" + f.Expr + " IN (" + shiftParameters(query, offset+len(args)) + "),FALSE)"
			args = append(args, subArgs...)
		}
		if rule["exclude"] == true {
			result = "(" + result + " AND NOT (" + predicate + "))"
		} else {
			result = "(" + result + " OR (" + predicate + "))"
		}
	}
	// Explicit IDs and exclusion-only rules must obey the same target visibility
	// as condition rules; otherwise they can reveal hidden relation membership.
	scope, scopedArgs, err := a.referenceReadScope(r, target, &f, len(tm.Args))
	if err != nil {
		return "", nil, err
	}
	visibleArgs := append(append([]any{}, tm.Args...), scopedArgs...)
	fixed, more, err := a.referenceCondition(r, &f, target, record, len(visibleArgs))
	if err != nil {
		return "", nil, err
	}
	visibleArgs = append(visibleArgs, more...)
	visible := "select id from (select " + project(tm) + " from " + meta.Quote(target) + " where (" + scope + ") AND (" + fixed + ")) w_visible"
	result = "(" + result + ") AND COALESCE(" + f.Expr + " IN (" + shiftParameters(visible, offset+len(args)) + "),FALSE)"
	return result, append(args, visibleArgs...), nil
}
