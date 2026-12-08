package catalog

import (
	"regexp"
	"strings"

	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

var referenceEquality = regexp.MustCompile(`(?i)^([a-z_][a-z_0-9]*)\.([a-z_][a-z_0-9]*)\s*(=|<>)\s*('(?:[^']|'')*'|@[a-z_][a-z_0-9]*\.[a-z_][a-z_0-9]*@)$`)
var referenceNull = regexp.MustCompile(`(?i)^([a-z_][a-z_0-9]*)\.([a-z_][a-z_0-9]*)\s+IS\s+NOT\s+NULL$`)
var referenceAnd = regexp.MustCompile(`(?i)\s+AND\s+`)
var referenceVariable = regexp.MustCompile(`(?i)@([a-z_][a-z_0-9]*)\.([a-z_][a-z_0-9]*)@`)

func ReferenceDependencies(raw, source string) []string {
	keys := []string{}
	for _, match := range referenceVariable.FindAllStringSubmatch(raw, -1) {
		if strings.EqualFold(match[1], source) {
			keys = append(keys, strings.ToLower(match[2]))
		}
	}
	if scope, err := security.ParseScope(raw); err == nil {
		var visit func(security.Scope)
		visit = func(s security.Scope) {
			if strings.HasPrefix(s.Context, "record.") {
				keys = append(keys, strings.TrimPrefix(s.Context, "record."))
			}
			for _, term := range s.Terms {
				visit(term)
			}
		}
		visit(scope)
	}
	return keys
}

// ReferenceFilter translates the evidenced legacy subset; it never executes SQL.
// Dynamic values are the candidate record on writes, not client-supplied policy.
func ReferenceFilter(raw, source, target string, record map[string]any) (security.Scope, error) {
	scope, err := referenceStructured(raw, source, target, record)
	if err != nil && security.IsLegacySQL(raw) && err.Error() == "引用过滤尚未适配为安全规则" {
		// The original's 字段过滤器(sql): a condition on the referenced table, with
		// @SOURCE.COLUMN@ taken from the current record (user decision 2026-11-14).
		sqlScope, e := security.LegacySQLScope(target, strings.Trim(strings.TrimSpace(raw), " "))
		if e != nil {
			return sqlScope, e
		}
		return security.BindLegacyRecord(sqlScope, source, record)
	}
	return scope, err
}

func referenceStructured(raw, source, target string, record map[string]any) (security.Scope, error) {
	scope := security.Scope{Kind: "true"}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return scope, nil
	}
	if strings.HasPrefix(raw, "{") {
		var err error
		scope, err = security.ParseScope(raw)
		if err != nil {
			return scope, err
		}
	} else {
		scope = security.Scope{Kind: "and"}
		for _, clause := range referenceAnd.Split(strings.Trim(raw, "() "), -1) {
			term := security.Scope{Kind: "predicate"}
			if match := referenceNull.FindStringSubmatch(clause); match != nil {
				if !referenceTarget(match[1], target) {
					return scope, security.Invalid("引用过滤目标不匹配")
				}
				term.Field, term.Op = strings.ToLower(match[2]), "notNull"
			} else if match := referenceEquality.FindStringSubmatch(clause); match != nil {
				if !referenceTarget(match[1], target) {
					return scope, security.Invalid("引用过滤目标不匹配")
				}
				term.Field, term.Op = strings.ToLower(match[2]), "eq"
				if match[3] == "<>" {
					term.Op = "ne"
				}
				if strings.HasPrefix(match[4], "@") {
					v := referenceVariable.FindStringSubmatch(match[4])
					if !strings.EqualFold(v[1], source) {
						return scope, security.Invalid("引用过滤来源不匹配")
					}
					term.Context = "record." + strings.ToLower(v[2])
				} else {
					term.Values = []any{strings.ReplaceAll(match[4][1:len(match[4])-1], "''", "'")}
				}
			} else {
				return scope, security.Invalid("引用过滤尚未适配为安全规则")
			}
			scope.Terms = append(scope.Terms, term)
		}
	}
	var bind func(*security.Scope) error
	bind = func(s *security.Scope) error {
		if strings.HasPrefix(s.Context, "record.") {
			key := strings.TrimPrefix(s.Context, "record.")
			if meta.Check(source, key) != nil || len(s.Values) != 0 {
				return security.Invalid("引用动态字段未发布")
			}
			if record[key] == nil || record[key] == "" {
				*s = security.Scope{Kind: "false"}
				return nil
			}
			s.Values, s.Context = []any{record[key]}, ""
		}
		for i := range s.Terms {
			if err := bind(&s.Terms[i]); err != nil {
				return err
			}
		}
		return nil
	}
	return scope, bind(&scope)
}

func referenceTarget(source, target string) bool {
	return strings.EqualFold(source, target) || strings.EqualFold(source, "AD_V_COLUMN") && target == "sys_column"
}
