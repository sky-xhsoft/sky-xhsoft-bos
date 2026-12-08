package app

import (
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"xh-sky/server/internal/meta"
)

func bound(raw string, def, max int) (int, error) {
	if raw == "" {
		return def, nil
	}
	v, e := strconv.Atoi(raw)
	if e != nil || v < 1 || v > max {
		return 0, fail(400, "分页参数无效")
	}
	return v, nil
}

func rowID(s string) (int64, error) {
	n, e := strconv.ParseInt(s, 10, 64)
	if e != nil || n < 1 {
		return 0, fail(400, "记录ID无效")
	}
	return n, nil
}

func compileFilter(m *Model, q url.Values) (string, []any, error) {
	filters := map[string]any{}
	if raw := q.Get("filter"); raw != "" {
		if len(raw) > 12000 || json.Unmarshal([]byte(raw), &filters) != nil {
			return "", nil, fail(400, "查询条件无效")
		}
	}
	keys := []string{}
	for k := range filters {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	where := []string{}
	args := append([]any{}, m.Args...)
	for _, key := range keys {
		f := m.field(key)
		if f == nil || f.Expr == "" {
			return "", nil, fail(400, "查询字段未发布")
		}
		v := filters[key]
		if v == nil || v == "" {
			continue
		}
		expr := f.Expr
		add := func(op string, value any) {
			args = append(args, value)
			where = append(where, expr+op+fmt.Sprintf("$%d", len(args)))
		}
		if values, ok := v.([]any); ok {
			if f.OptionGroup == 0 || len(values) > 1000 {
				return "", nil, fail(400, "选项多选条件无效")
			}
			marks := []string{}
			for _, value := range values {
				normalized, err := validateType(*f, value)
				if err != nil {
					return "", nil, err
				}
				args = append(args, normalized)
				marks = append(marks, fmt.Sprintf("$%d", len(args)))
			}
			if len(marks) > 0 {
				where = append(where, expr+" IN ("+strings.Join(marks, ",")+")")
			}
			continue
		}
		if rng, ok := v.(map[string]any); ok {
			if input, quick, has := typedInput(rng); has {
				if input == "" {
					continue
				}
				clause, more, err := legacyInputCondition(f, input, !quick, args)
				if err != nil {
					return "", nil, err
				}
				args = more
				where = append(where, "("+clause+")")
				continue
			}
			if _, has := rng["rules"]; has {
				return "", nil, fail(400, "引用条件需要授权编译")
			}
			if raw, has := rng["ids"]; has {
				if f.Reference == 0 {
					return "", nil, fail(400, "只有引用条件支持多选")
				}
				ids, ok := raw.([]any)
				if !ok || len(ids) > 1000 {
					return "", nil, fail(400, "引用选择无效")
				}
				marks := []string{}
				for _, id := range ids {
					n, e := rowID(str(id))
					if e != nil {
						return "", nil, e
					}
					args = append(args, n)
					marks = append(marks, fmt.Sprintf("$%d", len(args)))
				}
				if len(marks) > 0 {
					op := " IN "
					if rng["exclude"] == true {
						op = " NOT IN "
					}
					clause := expr + op + "(" + strings.Join(marks, ",") + ")"
					if rng["exclude"] == true {
						clause = "(" + clause + " OR " + expr + " IS NULL)"
					}
					where = append(where, clause)
				}
				if excluded, has := rng["excluded_ids"]; has {
					ids, ok := excluded.([]any)
					if !ok || len(ids) > 1000 {
						return "", nil, fail(400, "排除引用选择无效")
					}
					marks := []string{}
					for _, id := range ids {
						n, e := rowID(str(id))
						if e != nil {
							return "", nil, e
						}
						args = append(args, n)
						marks = append(marks, fmt.Sprintf("$%d", len(args)))
					}
					if len(marks) > 0 {
						where = append(where, "("+expr+" NOT IN ("+strings.Join(marks, ",")+") OR "+expr+" IS NULL)")
					}
				}
				continue
			}

			if f.Type != "number" && f.Type != "date" {
				return "", nil, fail(400, "字段不支持范围")
			}
			for k := range rng {
				if k != "min" && k != "max" {
					return "", nil, fail(400, "范围参数无效")
				}
			}
			for _, k := range []string{"min", "max"} {
				if x, ok := rng[k]; ok && x != nil && x != "" {
					if _, e := validateType(*f, x); e != nil {
						return "", nil, e
					}
					op := ">="
					if k == "max" {
						op = "<="
					}
					if f.Type == "date" && k == "max" && len(str(x)) == 10 {
						args = append(args, str(x))
						where = append(where, expr+" < ("+fmt.Sprintf("$%d", len(args))+"::date + interval '1 day')")
					} else {
						add(op, x)
					}
				}
			}
		} else if f.Reference > 0 || f.OptionGroup > 0 || f.Type != "text" {
			if _, e := validateType(*f, v); e != nil {
				return "", nil, e
			}
			add("=", v)
		} else {
			// User '%' and '_' are literal search characters, never SQL operators.
			escaped := strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(str(v))
			add(" ILIKE ", "%"+escaped+"%")
		}
	}
	if len(where) == 0 {
		return "true", args, nil
	}
	return strings.Join(where, " AND "), args, nil
}

// Read the authorized expressions so every policy parameter retains its SQL
// type context. projectRow applies the exact response scene before decoration.
// typedInput reads {"input": text} (list / lookup form, OR split) or {"quick": text}
// (child-table quick search, single expression).
func typedInput(v map[string]any) (string, bool, bool) {
	if raw, has := v["quick"]; has {
		return strings.TrimSpace(str(raw)), true, true
	}
	if raw, has := v["input"]; has {
		return strings.TrimSpace(str(raw)), false, true
	}
	return "", false, false
}

func project(m *Model) string {
	cols := []string{}
	for _, f := range m.Fields {
		if f.Expr != "" && (f.Key == "id" || readableScene(f)) {
			cols = append(cols, f.Expr+" AS "+meta.Quote(f.Key))
		}
	}
	return strings.Join(cols, ",")
}

func projectRow(m *Model, row map[string]any, scene int) {
	for _, f := range m.Fields {
		if f.Key != "id" && !bit(f.Mask, scene) {
			delete(row, f.Key)
		}
	}
}
