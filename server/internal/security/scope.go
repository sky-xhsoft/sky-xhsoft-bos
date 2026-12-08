package security

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"
	"xh-sky/server/internal/meta"
)

const maxScopeValues = 100

// CompileScope accepts only published identifiers, bounded ASTs and bound values.
// offset is the number of already-bound parameters in the caller's query.
func CompileScope(scope Scope, table, alias string, subject Subject, offset int) (string, []any, error) {
	registry := subject.registry
	if registry == nil {
		registry = meta.Current()
	}
	subject.registry = registry
	return CompileScopeWithFields(scope, table, alias, subject, offset, registry.HasColumn)
}

// CompileScopeWithFields validates a publication against its candidate field set.
func CompileScopeWithFields(scope Scope, table, alias string, subject Subject, offset int, hasColumn func(string, string) bool) (string, []any, error) {
	args := []any{}
	nodes := 0
	var visit func(Scope, int) (string, error)
	visit = func(s Scope, depth int) (string, error) {
		nodes++
		if nodes > 256 || depth > 16 {
			return "", Invalid("范围过滤过于复杂")
		}
		switch s.Kind {
		case "true":
			return "TRUE", nil
		case "false":
			return "FALSE", nil
		case "and", "or", "not":
			if len(s.Terms) == 0 || (s.Kind == "not" && len(s.Terms) != 1) {
				return "", Invalid("范围逻辑缺少条件")
			}
			parts := []string{}
			for _, term := range s.Terms {
				part, e := visit(term, depth+1)
				if e != nil {
					return "", e
				}
				parts = append(parts, part)
			}
			if s.Kind == "not" {
				return "NOT (" + parts[0] + ")", nil
			}
			return "(" + strings.Join(parts, " "+strings.ToUpper(s.Kind)+" ") + ")", nil
		case "predicate":
			if !hasColumn(table, s.Field) {
				return "", Invalid("范围字段未发布：" + s.Field)
			}
			key := meta.Quote(s.Field)
			if alias != "" {
				key = meta.Quote(alias) + "." + key
			}
			values := s.Values
			if s.Context != "" {
				if len(values) != 0 {
					return "", Invalid("上下文与常量不可同时指定")
				}
				switch s.Context {
				case "userId":
					values = []any{subject.UserID}
				case "clientId":
					values = []any{subject.ClientID}
				case "orgAndDescendants":
					return organizationPredicate(key, s.Op, s.ancestors, subject, &args, offset)
				case "orgId":
					values = []any{subject.OrgID}
				default:
					return "", Invalid("未注册的用户变量")
				}
			}
			if s.Op == "isNull" || s.Op == "notNull" {
				if len(values) != 0 {
					return "", Invalid("空值判断不接受参数")
				}
				if s.Op == "isNull" {
					return key + " IS NULL", nil
				}
				return key + " IS NOT NULL", nil
			}
			operators := map[string]string{"eq": "=", "ne": "<>", "gt": ">", "gte": ">=", "lt": "<", "lte": "<=", "in": "IN", "notIn": "NOT IN", "contains": "ILIKE"}
			op, ok := operators[s.Op]
			if !ok {
				return "", Invalid("范围操作符未注册")
			}
			if len(values) == 0 && s.Op == "in" {
				return "FALSE", nil
			}
			if len(values) == 0 && s.Op == "notIn" {
				return "TRUE", nil
			}
			if len(values) == 0 || len(values) > maxScopeValues || (s.Op != "in" && s.Op != "notIn" && len(values) != 1) {
				return "", Invalid("范围参数数量无效")
			}
			marks := []string{}
			for _, v := range values {
				switch v.(type) {
				case string, float64, int, int64, json.Number, bool:
				default:
					return "", Invalid("范围参数类型无效")
				}
				if s.Op == "contains" {
					v = "%" + strings.NewReplacer("\\", "\\\\", "%", "\\%", "_", "\\_").Replace(fmt.Sprint(v)) + "%"
				}
				text := fmt.Sprint(v)
				if number, ok := v.(float64); ok {
					text = strconv.FormatFloat(number, 'f', -1, 64)
				}
				args = append(args, text)
				marks = append(marks, fmt.Sprintf("$%d", offset+len(args)))
			}
			if s.Op == "in" || s.Op == "notIn" {
				return key + " " + op + " (" + strings.Join(marks, ",") + ")", nil
			}
			return key + " " + op + " " + marks[0], nil
		case "accessRelation":
			if s.relation == nil || subject.relationBoundary == nil {
				return "", Invalid("关系权限缺少服务端判定上下文")
			}
			sql, values, err := compileAccessRule(*s.relation, table, alias, subject, offset+len(args), hasColumn)
			args = append(args, values...)
			return sql, err
		case "sql":
			return compileLegacySQL(s, table, alias, subject, &args, offset, hasColumn)
		default:
			return "", Invalid("范围过滤尚未迁移为安全规则")
		}
	}
	sql, e := visit(scope, 0)
	return sql, args, e
}
func ParseScope(raw string) (Scope, error) {
	if strings.TrimSpace(raw) == "" {
		return Scope{Kind: "true"}, nil
	}
	var s Scope
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	if e := decoder.Decode(&s); e != nil {
		return s, Invalid("SQLFILTER 尚未迁移为安全范围规则")
	}
	if decoder.Decode(&struct{}{}) != io.EOF {
		return s, Invalid("SQLFILTER 仅允许一个安全范围对象")
	}
	// SQL conditions come only from the original's text form (LegacySQLScope validates it).
	var hasSQL func(Scope) bool
	hasSQL = func(x Scope) bool {
		if x.Kind == "sql" || x.SQL != "" {
			return true
		}
		for _, t := range x.Terms {
			if hasSQL(t) {
				return true
			}
		}
		return false
	}
	if hasSQL(s) {
		return s, Invalid("安全范围规则不能包含 SQL 条件")
	}
	return s, nil
}

// ValidateScopeTypes applies the same predicate rules to published and candidate fields.
func ValidateScopeTypes(scope Scope, fieldType func(string) (string, error)) error {
	if scope.Kind == "predicate" {
		kind, err := fieldType(scope.Field)
		if err != nil {
			return err
		}
		if scope.Context == "orgAndDescendants" && kind != "number" {
			return Invalid("当前组织及下级仅适用于数字字段")
		}
		if scope.Op == "contains" && kind != "text" {
			return Invalid("文字包含仅适用于文本字段")
		}
		for _, v := range scope.Values {
			text := fmt.Sprint(v)
			switch kind {
			case "number":
				n, e := strconv.ParseFloat(text, 64)
				if e != nil || math.IsInf(n, 0) || math.IsNaN(n) {
					return Invalid("范围值必须是有限数字")
				}
			case "date":
				if _, e := time.Parse("2006-01-02", text); e != nil {
					if _, e = time.Parse(time.RFC3339, text); e != nil {
						return Invalid("范围日期无效")
					}
				}
			}
		}
	}
	for _, term := range scope.Terms {
		if e := ValidateScopeTypes(term, fieldType); e != nil {
			return e
		}
	}
	return nil
}
