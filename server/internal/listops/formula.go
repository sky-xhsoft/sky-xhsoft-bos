package listops

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"math/big"
	"slices"
	"strings"
	"time"
)

type scalar struct {
	n    *big.Rat
	date *time.Time
}

func Formula(expression string, old map[string]any, fields []FieldSpec, now time.Time) (any, error) {
	return evaluateFormula(expression, old, fields, now, nil)
}

func evaluateFormula(expression string, old map[string]any, fields []FieldSpec, now time.Time, read func(string)) (any, error) {
	if len(expression) > 1000 {
		return nil, Reject(422, "公式超过1000字符")
	}
	if !strings.HasPrefix(expression, "${") || !strings.HasSuffix(expression, "}") {
		return nil, Reject(422, "公式须使用 ${...}")
	}
	tree, err := parser.ParseExpr(expression[2 : len(expression)-1])
	if err != nil {
		return nil, Reject(422, "公式语法无效")
	}
	from := func(v any) (scalar, error) {
		s := fmt.Sprint(v)
		if len(s) > 80 {
			return scalar{}, Reject(422, "公式数值超出范围")
		}
		if n, ok := new(big.Rat).SetString(s); ok {
			return scalar{n: n}, nil
		}
		for _, layout := range []string{time.RFC3339, "2006-01-02"} {
			if d, err := time.Parse(layout, s); err == nil {
				return scalar{date: &d}, nil
			}
		}
		return scalar{}, Reject(422, "公式引用的旧值为空或不是数字/日期")
	}
	var eval func(ast.Expr) (scalar, error)
	eval = func(node ast.Expr) (scalar, error) {
		switch n := node.(type) {
		case *ast.ParenExpr:
			return eval(n.X)
		case *ast.BasicLit:
			if n.Kind != token.INT && n.Kind != token.FLOAT {
				return scalar{}, Reject(422, "公式仅支持数字、旧值、日期及四则运算")
			}
			if strings.ContainsAny(n.Value, "eExX_") || len(n.Value) > 64 {
				return scalar{}, Reject(422, "公式仅接受普通十进制数值")
			}
			return from(n.Value)
		case *ast.Ident:
			if n.Name == "sysdate" {
				d := now
				return scalar{date: &d}, nil
			}
			if n.Name == "OLD" {
				if read != nil {
					read("__old")
				}
				return from(old["__old"])
			}
		case *ast.SelectorExpr:
			if ident, ok := n.X.(*ast.Ident); ok && ident.Name == "OLD" {
				matches := []string{}
				for _, f := range fields {
					if f.Key == n.Sel.Name || f.Label == n.Sel.Name {
						if !f.Read {
							return scalar{}, Reject(403, "公式引用字段不可读")
						}
						matches = append(matches, f.Key)
					}
				}
				if len(matches) != 1 {
					return scalar{}, Reject(422, "公式字段不存在或名称有歧义")
				}
				if read != nil {
					read(matches[0])
				}
				return from(old[matches[0]])
			}
		case *ast.UnaryExpr:
			value, err := eval(n.X)
			if err != nil {
				return scalar{}, err
			}
			if value.n == nil {
				return scalar{}, Reject(422, "日期不支持一元运算")
			}
			if n.Op == token.ADD {
				return value, nil
			}
			if n.Op == token.SUB {
				return scalar{n: new(big.Rat).Neg(value.n)}, nil
			}
		case *ast.BinaryExpr:
			left, err := eval(n.X)
			if err != nil {
				return scalar{}, err
			}
			right, err := eval(n.Y)
			if err != nil {
				return scalar{}, err
			}
			if left.date != nil && right.n != nil && (n.Op == token.ADD || n.Op == token.SUB) {
				if !right.n.IsInt() || !right.n.Num().IsInt64() {
					return scalar{}, Reject(422, "日期增减须为整数天")
				}
				days := right.n.Num().Int64()
				if days < -366000 || days > 366000 {
					return scalar{}, Reject(422, "日期增减超出范围")
				}
				if n.Op == token.SUB {
					days = -days
				}
				d := left.date.AddDate(0, 0, int(days))
				return scalar{date: &d}, nil
			}
			if left.n == nil || right.n == nil {
				return scalar{}, Reject(422, "日期仅支持增减天数")
			}
			result := new(big.Rat)
			switch n.Op {
			case token.ADD:
				result.Add(left.n, right.n)
			case token.SUB:
				result.Sub(left.n, right.n)
			case token.MUL:
				result.Mul(left.n, right.n)
			case token.QUO:
				if right.n.Sign() == 0 {
					return scalar{}, Reject(422, "公式不能除以零")
				}
				result.Quo(left.n, right.n)
			default:
				return scalar{}, Reject(422, "不支持的公式运算")
			}
			return scalar{n: result}, nil
		}
		return scalar{}, Reject(422, "公式不支持SQL、函数调用或跨表引用")
	}
	result, err := eval(tree)
	if err != nil {
		return nil, err
	}
	if result.date != nil {
		return result.date.Format("2006-01-02"), nil
	}
	if result.n == nil {
		return nil, Reject(422, "公式没有结果")
	}
	if result.n.Num().BitLen() > 256 || result.n.Denom().BitLen() > 256 {
		return nil, Reject(422, "公式结果超出范围")
	}
	decimal := result.n.FloatString(12)
	check, _ := new(big.Rat).SetString(decimal)
	if check.Cmp(result.n) != 0 {
		return nil, Reject(422, "公式结果无法精确表示为12位以内的小数")
	}
	decimal = strings.TrimRight(strings.TrimRight(decimal, "0"), ".")
	if decimal == "" || decimal == "-0" {
		decimal = "0"
	}
	return decimal, nil
}
func Assign(values map[string]any, assignments map[string]Assignment, fields []FieldSpec, now time.Time) (map[string]any, error) {
	return assign(values, assignments, fields, now, nil)
}

func assign(values map[string]any, assignments map[string]Assignment, fields []FieldSpec, now time.Time, inputs map[string][]string) (map[string]any, error) {
	patch := map[string]any{}
	for key, assignment := range assignments {
		var f *FieldSpec
		for i := range fields {
			if fields[i].Key == key {
				f = &fields[i]
				break
			}
		}
		if f == nil || !f.Modify {
			return nil, fieldError(key)
		}
		switch assignment.Mode {
		case "value":
			patch[key] = assignment.Value
		case "null":
			patch[key] = nil
		case "empty":
			if f.Type != "text" {
				return nil, Reject(422, f.Label+"不支持空字符串")
			}
			patch[key] = ""
		case "formula":
			if f.Type != "number" && f.Type != "date" {
				return nil, Reject(422, f.Label+"不支持公式")
			}
			old := map[string]any{}
			for k, v := range values {
				old[k] = v
			}
			old["__old"] = values[key]
			var read func(string)
			if inputs != nil {
				inputs[key] = []string{}
				read = func(input string) {
					if input == "__old" {
						input = key
					}
					if !slices.Contains(inputs[key], input) {
						inputs[key] = append(inputs[key], input)
					}
				}
			}
			value, err := evaluateFormula(fmt.Sprint(assignment.Value), old, fields, now, read)
			if err != nil {
				return nil, err
			}
			patch[key] = value
		default:
			return nil, Reject(422, "赋值方式无效")
		}
	}
	if len(patch) == 0 {
		return nil, Reject(422, "请至少启用一个修改字段")
	}
	return patch, nil
}
