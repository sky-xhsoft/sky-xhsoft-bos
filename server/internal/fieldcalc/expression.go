// Package fieldcalc compiles field calculations against a candidate registry.
// The parser is used only for syntax. Every executable operator is emitted here.
package fieldcalc

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"xh-sky/server/internal/formrules"
	"xh-sky/server/internal/meta"
)

var decimal = regexp.MustCompile(`^-?[0-9]{1,50}(\.[0-9]{1,30})?$`)

type term struct{ sql, kind string }
type compiler struct {
	form, source formrules.Form
	formID       int64
	params       map[string]Parameter
	dependencies map[string]bool
	bindings     map[string]string
	related      map[string]formrules.Form
	references   map[string]string
	arguments    []string
}

func (c *compiler) literal(s string) string {
	i := len(c.arguments)
	c.arguments = append(c.arguments, s)
	return fmt.Sprintf("($2::jsonb->>%d)", i)
}
func fieldKind(k string) string {
	switch k {
	case "varchar", "bpchar", "name", "text":
		return "text"
	case "bool", "date", "number":
		return k
	}
	return ""
}
func (c *compiler) field(f formrules.Form, key, alias string) (term, error) {
	col, ok := f.Fields[key]
	kind := fieldKind(col.Kind)
	if !ok || !meta.ValidIdentifier(key) || kind == "" {
		return term{}, fmt.Errorf("字段不可用：%s.%s", f.Name, key)
	}
	c.dependencies[f.Name+"."+key] = true
	sql := alias + "." + meta.Quote(key)
	if kind == "number" {
		sql = "(" + sql + ")::numeric"
	}
	return term{sql, kind}, nil
}
func (c *compiler) expression(input string) (term, error) {
	if len(input) > 2048 || input == "" {
		return term{}, fmt.Errorf("表达式须为 1–2048 字节")
	}
	tree, err := parser.ParseExpr(input)
	if err != nil {
		return term{}, fmt.Errorf("表达式语法无效")
	}
	return c.node(tree, 0)
}
func unify(a, b string) string {
	if a == b || b == "null" {
		return a
	}
	if a == "null" {
		return b
	}
	return ""
}
func (c *compiler) node(node ast.Expr, depth int) (term, error) {
	if depth > 32 {
		return term{}, fmt.Errorf("表达式嵌套超过 32 层")
	}
	next := func(e ast.Expr) (term, error) { return c.node(e, depth+1) }
	switch n := node.(type) {
	case *ast.ParenExpr:
		return next(n.X)
	case *ast.Ident:
		switch n.Name {
		case "null":
			return term{"NULL", "null"}, nil
		case "true", "false":
			return term{n.Name, "bool"}, nil
		}
		return c.field(c.form, n.Name, "($1)")
	case *ast.BasicLit:
		if (n.Kind == token.INT || n.Kind == token.FLOAT) && decimal.MatchString(n.Value) {
			return term{c.literal(n.Value) + "::numeric", "number"}, nil
		}
		if n.Kind == token.STRING {
			s, err := strconv.Unquote(n.Value)
			if err == nil && !strings.ContainsRune(s, 0) {
				return term{c.literal(s), "text"}, nil
			}
		}
	case *ast.SelectorExpr:
		space, ok := n.X.(*ast.Ident)
		if !ok {
			break
		}
		if field := c.bindings[space.Name+"."+n.Sel.Name]; field != "" {
			return c.field(c.form, field, "($1)")
		}
		if space.Name == "detail" && c.source.Name != "" {
			return c.field(c.source, n.Sel.Name, "d")
		}
		if space.Name == "param" {
			p, ok := c.params[n.Sel.Name]
			if !ok {
				return term{}, fmt.Errorf("未知表单参数：%s", n.Sel.Name)
			}
			tenant, org := "null::bigint", "null::bigint"
			if c.form.Tenant {
				tenant = "($1).sys_client_id"
			}
			if _, ok := c.form.Fields["sys_org_id"]; ok {
				org = "($1).sys_org_id"
			}
			typ := parameterTypes[p.Type]
			sql := fmt.Sprintf("xhsky_calc.parameter_value(%d,%s,%s,%s)::%s", c.formID, c.literal(n.Sel.Name), tenant, org, typ.cast)
			return term{sql, typ.kind}, nil
		}
		if target, ok := c.related[space.Name]; ok && meta.ValidIdentifier(space.Name) && meta.ValidIdentifier(target.Name) {
			field := n.Sel.Name
			col := target.Fields[field]
			kind := fieldKind(col.Kind)
			if kind == "" || !meta.ValidIdentifier(field) {
				return term{}, fmt.Errorf("无效的关联条件字段：%s.%s", space.Name, field)
			}
			c.dependencies[c.form.Name+"."+space.Name] = true
			c.references[space.Name+"."+field] = target.Name
			sql := "(select linked." + meta.Quote(field) + " from public." + meta.Quote(target.Name) + " linked where linked.id=($1)." + meta.Quote(space.Name) + ")"
			return term{sql, kind}, nil
		}
	case *ast.UnaryExpr:
		x, err := next(n.X)
		if err != nil {
			return term{}, err
		}
		if n.Op == token.NOT && x.kind == "bool" {
			return term{"(not " + x.sql + ")", "bool"}, nil
		}
		if n.Op == token.SUB && x.kind == "number" {
			return term{"(-(" + x.sql + "))", "number"}, nil
		}
	case *ast.BinaryExpr:
		x, err := next(n.X)
		if err != nil {
			return term{}, err
		}
		y, err := next(n.Y)
		if err != nil {
			return term{}, err
		}
		op := n.Op.String()
		kind := unify(x.kind, y.kind)
		switch n.Op {
		case token.ADD, token.SUB, token.MUL, token.QUO:
			if kind != "number" {
				break
			}
			if n.Op == token.QUO {
				y.sql = "nullif(" + y.sql + ",0)"
			}
			return term{"(" + x.sql + " " + op + " " + y.sql + ")", kind}, nil
		case token.EQL, token.NEQ, token.GTR, token.GEQ, token.LSS, token.LEQ:
			if kind == "" {
				break
			}
			if n.Op == token.EQL {
				op = "is not distinct from"
			}
			if n.Op == token.NEQ {
				op = "is distinct from"
			}
			return term{"(" + x.sql + " " + op + " " + y.sql + ")", "bool"}, nil
		case token.LAND, token.LOR:
			if kind != "bool" {
				break
			}
			if n.Op == token.LAND {
				op = "and"
			} else {
				op = "or"
			}
			return term{"(" + x.sql + " " + op + " " + y.sql + ")", "bool"}, nil
		}
	case *ast.CallExpr:
		fn, ok := n.Fun.(*ast.Ident)
		if !ok || n.Ellipsis.IsValid() || len(n.Args) > 3 {
			break
		}
		args := make([]term, len(n.Args))
		for i, a := range n.Args {
			v, err := next(a)
			if err != nil {
				return term{}, err
			}
			args[i] = v
		}
		switch fn.Name {
		case "choose":
			if len(args) == 3 && args[0].kind == "bool" {
				if k := unify(args[1].kind, args[2].kind); k != "" {
					return term{"(case when " + args[0].sql + " then " + args[1].sql + " else " + args[2].sql + " end)", k}, nil
				}
			}
		case "coalesce":
			if len(args) == 2 {
				if k := unify(args[0].kind, args[1].kind); k != "" {
					return term{"coalesce(" + args[0].sql + "," + args[1].sql + ")", k}, nil
				}
			}
		case "round":
			if len(args) == 2 && args[0].kind == "number" {
				if lit, ok := n.Args[1].(*ast.BasicLit); ok && lit.Kind == token.INT {
					precision, err := strconv.Atoi(lit.Value)
					if err == nil && precision >= 0 && precision <= 12 {
						return term{fmt.Sprintf("round(%s,%d)", args[0].sql, precision), "number"}, nil
					}
				}
			}
		}
	}
	return term{}, fmt.Errorf("表达式包含未支持的运算或不兼容的类型")
}

// CompileCondition uses the same published fields and typed parameters as field formulas.
func CompileCondition(form formrules.Form, formID int64, params map[string]Parameter, expression string) (string, []string, error) {
	c := compiler{form: form, formID: formID, params: params, dependencies: map[string]bool{}}
	v, err := c.expression(expression)
	if err != nil {
		return "", nil, err
	}
	if v.kind != "bool" {
		return "", nil, fmt.Errorf("流转条件必须返回布尔值")
	}
	return v.sql, c.arguments, nil
}

// ConditionFields returns the source columns a scheduled rule must authorize before evaluation.
func ConditionFields(form formrules.Form, expression string, bindings map[string]string, related map[string]formrules.Form) (string, []string, []string, map[string]string, error) {
	c := compiler{form: form, bindings: bindings, related: related, references: map[string]string{}, dependencies: map[string]bool{}}
	v, err := c.expression(expression)
	if err != nil {
		return "", nil, nil, nil, err
	}
	if v.kind != "bool" {
		return "", nil, nil, nil, fmt.Errorf("定时条件必须返回布尔值")
	}
	var fields []string
	for key := range c.dependencies {
		fields = append(fields, strings.TrimPrefix(key, form.Name+"."))
	}
	slices.Sort(fields)
	return v.sql, c.arguments, fields, c.references, nil
}
