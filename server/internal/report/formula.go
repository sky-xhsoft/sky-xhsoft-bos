package report

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"strings"
)

var decimalLiteral = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?$`)

// FormulaSQL accepts arithmetic only. resolve supplies already authorized aggregate
// expressions; identifiers, literals and operators can never introduce SQL syntax.
func FormulaSQL(value string, resolve func(string) (string, error)) (string, error) {
	if !strings.HasPrefix(value, "=") || len(value) > 255 {
		return "", fmt.Errorf("未迁移：计算列仅支持以=开头的四则运算公式")
	}
	expr, err := parser.ParseExpr(strings.TrimSpace(value[1:]))
	if err != nil {
		return "", fmt.Errorf("计算公式语法无效")
	}
	var walk func(ast.Expr, int) (string, error)
	walk = func(e ast.Expr, depth int) (string, error) {
		if depth > 32 {
			return "", fmt.Errorf("计算公式嵌套过深")
		}
		switch n := e.(type) {
		case *ast.ParenExpr:
			return walk(n.X, depth+1)
		case *ast.Ident:
			return resolve(strings.ToUpper(n.Name))
		case *ast.BasicLit:
			if decimalLiteral.MatchString(n.Value) {
				return "(" + n.Value + "::numeric)", nil
			}
		case *ast.UnaryExpr:
			if n.Op == token.ADD || n.Op == token.SUB {
				x, err := walk(n.X, depth+1)
				return "(" + n.Op.String() + x + ")", err
			}
		case *ast.BinaryExpr:
			if n.Op != token.ADD && n.Op != token.SUB && n.Op != token.MUL && n.Op != token.QUO {
				break
			}
			x, err := walk(n.X, depth+1)
			if err != nil {
				return "", err
			}
			y, err := walk(n.Y, depth+1)
			if err != nil {
				return "", err
			}
			if n.Op == token.QUO {
				y = "nullif(" + y + ",0)"
			}
			if len(x)+len(y) > 32768 {
				return "", fmt.Errorf("计算公式展开超过限制")
			}
			return "(" + x + n.Op.String() + y + ")", nil
		}
		return "", fmt.Errorf("计算公式只能包含数值、度量变量、括号和四则运算")
	}
	return walk(expr, 0)
}

func FactExpressions(facts []Fact, fields map[int64]string) ([]string, error) {
	byName, states, resolved := map[string]Fact{}, map[string]int{}, map[string]string{}
	for _, f := range facts {
		byName[strings.ToUpper(f.ValueName)] = f
	}
	var resolve func(string) (string, error)
	resolve = func(name string) (string, error) {
		if states[name] == 1 {
			return "", fmt.Errorf("计算公式存在循环依赖：%s", name)
		}
		if states[name] == 2 {
			return resolved[name], nil
		}
		f, ok := byName[name]
		if !ok {
			return "", fmt.Errorf("计算公式引用未知或不可见的度量：%s", name)
		}
		states[name] = 1
		var value string
		if f.UserFact != "" {
			var err error
			value, err = FormulaSQL(f.UserFact, resolve)
			if err != nil {
				return "", err
			}
		} else {
			column, ok := fields[f.ColumnID]
			if !ok {
				return "", fmt.Errorf("汇总字段不可访问")
			}
			switch f.Function {
			case "SUM", "AVG", "MIN", "MAX", "COUNT":
				value = f.Function + "(" + column + ")"
			case "VAR":
				value = "var_samp(" + column + ")"
			case "STDEV":
				value = "stddev_samp(" + column + ")"
			case "MEDIAN":
				// PostgreSQL percentile_cont casts numeric to float; ordered numeric
				// arrays preserve exact decimals, including the even-count midpoint.
				a := "array_agg(" + column + " order by " + column + ") filter(where " + column + " is not null)"
				n := "count(" + column + ")"
				value = "(((" + a + ")[(" + n + "+1)/2]+(" + a + ")[(" + n + "+2)/2])/2::numeric)"
			default:
				return "", fmt.Errorf("未迁移的统计函数：%s", f.Function)
			}
		}
		states[name], resolved[name] = 2, value
		return value, nil
	}
	out := []string{}
	for _, f := range facts {
		v, err := resolve(strings.ToUpper(f.ValueName))
		if err != nil {
			return nil, err
		}
		if len(v) > 32768 {
			return nil, fmt.Errorf("计算公式展开超过限制")
		}
		out = append(out, v)
	}
	return out, nil
}
