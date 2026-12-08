package app

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"xh-sky/server/internal/report"
)

var reportPath = regexp.MustCompile(`^[A-Z_][A-Z_0-9]*(;[A-Z_][A-Z_0-9]*){0,7}$`)
var reportNumber = regexp.MustCompile(`^-?[0-9]{1,30}(\.[0-9]{1,20})?$`)

func (a *App) reportField(r *http.Request, m *Model, link string, args *[]any) (Field, error) {
	prefix := strings.ToUpper(m.Name) + "."
	path := strings.TrimPrefix(strings.ToUpper(link), prefix)
	if !strings.HasPrefix(strings.ToUpper(link), prefix) || !reportPath.MatchString(path) {
		return Field{}, fail(422, "字段路径不属于事实表或格式无效")
	}
	if !strings.Contains(path, ";") {
		f := m.field(strings.ToLower(path))
		if f == nil || f.Expr == "" || !f.Physical || !readableScene(*f) {
			return Field{}, fail(403, "事实字段不可访问")
		}
		return *f, nil
	}
	var f Field
	expr, err := a.referenceChain(r, m, strings.Split(path, ";"), args, &f)
	if err != nil {
		return f, err
	}
	if expr == "" {
		return f, fail(403, "引用链字段不可访问")
	}
	f.Expr, f.Key, f.Label = expr, strings.ToLower(path), path
	return f, nil
}

func (a *App) reportResolveDimensions(r *http.Request, m *Model, d report.Definition, fields *[]report.DefinitionField) error {
	seen := map[string]bool{}
	for _, f := range *fields {
		seen[strings.ToLower(f.Key)] = true
	}
	for _, dim := range d.Dimensions {
		args := append([]any{}, m.Args...)
		f, err := a.reportField(r, m, dim.ColumnLink, &args)
		if err != nil {
			return err
		}
		if !seen[f.Key] {
			*fields = append(*fields, report.DefinitionField{ID: 0, Key: f.Key, Label: dim.Description, Type: f.Type})
			seen[f.Key] = true
		}
	}
	return nil
}

func (a *App) reportCompileFilters(r *http.Request, m *Model, filters []report.Filter, args *[]any) (string, error) {
	if len(filters) > 64 {
		return "", fail(422, "过滤条件超过64项")
	}
	parts := []string{"TRUE"}
	for _, filter := range filters {
		f, err := a.reportField(r, m, filter.Field, args)
		if err != nil {
			return "", err
		}
		op := filter.Op
		if op == "isNull" || op == "notNull" {
			if len(filter.Values) != 0 {
				return "", fail(422, "空值过滤不能带参数")
			}
			suffix := " IS NULL"
			if op == "notNull" {
				suffix = " IS NOT NULL"
			}
			parts = append(parts, "("+f.Expr+suffix+")")
			continue
		}
		allowed := map[string]string{"eq": "=",
			"ne":       "<>",
			"lt":       "<",
			"le":       "<=",
			"gt":       ">",
			"ge":       ">=",
			"in":       "IN",
			"notIn":    "NOT IN",
			"between":  "BETWEEN",
			"contains": "LIKE"}
		sqlop, ok := allowed[op]
		if !ok {
			return "", fail(422, "过滤运算符无效")
		}
		n := len(filter.Values)
		if n == 0 || n > 100 || (op == "between" && n != 2) || (op != "in" && op != "notIn" && op != "between" && n != 1) {
			return "", fail(422, "过滤值数量无效")
		}
		values := []string{}
		for _, v := range filter.Values {
			if len(v) > 1000 {
				return "", fail(422, "过滤值过长")
			}
			cast := "::text"
			switch f.Type {
			case "number":
				if !reportNumber.MatchString(v) || op == "contains" {
					return "", fail(422, "数值过滤格式无效")
				}
				cast = "::numeric"
			case "date":
				if _, err := time.Parse("2006-01-02", v); err != nil {
					return "", fail(422, "日期过滤须为YYYY-MM-DD")
				}
				if op == "contains" {
					return "", fail(422, "日期不支持包含过滤")
				}
				cast = "::date"
			}
			if op == "contains" {
				v = "%" + strings.NewReplacer("\\", "\\\\", "%", "\\%", "_", "\\_").Replace(v) + "%"
			}
			*args = append(*args, v)
			values = append(values, fmt.Sprintf("$%d%s", len(*args), cast))
		}
		value := values[0]
		if op == "in" || op == "notIn" {
			value = "(" + strings.Join(values, ",") + ")"
		}
		if op == "between" {
			value = values[0] + " AND " + values[1]
		}
		expr := f.Expr
		if f.Type == "date" {
			expr = "(" + expr + ")::date"
		}
		parts = append(parts, "("+expr+" "+sqlop+" "+value+")")
	}
	return strings.Join(parts, " AND "), nil
}
