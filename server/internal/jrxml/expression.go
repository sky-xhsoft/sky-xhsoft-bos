package jrxml

import (
	"encoding/json"
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

var numeric = regexp.MustCompile(`^-?[0-9]+(?:\.[0-9]+)?$`)

type syntax struct {
	op, kind, name     string
	value              any
	left, right, third *syntax
}
type expression []*syntax
type environment struct{ fields, params, vars map[string]any }
type token struct {
	text       string
	literal    any
	kind, name string
}
type parser struct {
	tokens []token
	pos    int
}

func lex(raw string) ([]token, error) {
	if len(raw) > 4096 {
		return nil, fmt.Errorf("表达式超过4096字符")
	}
	out := []token{}
	for i := 0; i < len(raw); {
		c := raw[i]
		if c == ' ' || c == '\n' || c == '\r' || c == '\t' {
			i++
			continue
		}
		start := i
		switch {
		case c == '"':
			i++
			for i < len(raw) {
				if raw[i] == '\\' {
					i += 2
					continue
				}
				if raw[i] == '"' {
					i++
					break
				}
				i++
			}
			if i > len(raw) {
				return nil, fmt.Errorf("字符串无效")
			}
			value, err := strconv.Unquote(raw[start:i])
			if err != nil {
				return nil, fmt.Errorf("字符串无效")
			}
			out = append(out, token{text: "literal", literal: value})
		case c == '$':
			if i+3 >= len(raw) || !strings.ContainsRune("FPV", rune(raw[i+1])) || raw[i+2] != '{' {
				return nil, fmt.Errorf("不支持的参数引用")
			}
			end := strings.IndexByte(raw[i+3:], '}')
			if end < 0 {
				return nil, fmt.Errorf("引用缺少右括号")
			}
			end += i + 3
			name := raw[i+3 : end]
			if !identifier.MatchString(name) {
				return nil, fmt.Errorf("引用名称无效")
			}
			out = append(out, token{text: "reference", kind: raw[i+1 : i+2], name: name})
			i = end + 1
		case c >= '0' && c <= '9':
			for i < len(raw) && ((raw[i] >= '0' && raw[i] <= '9') || raw[i] == '.') {
				i++
			}
			value := raw[start:i]
			if !numeric.MatchString(value) || len(value) > 256 {
				return nil, fmt.Errorf("数字无效或超过256字符")
			}
			out = append(out, token{text: "literal", literal: json.Number(value)})
		default:
			matched := false
			for _, word := range []string{"true", "false", "null"} {
				if strings.HasPrefix(raw[i:], word) {
					var value any
					if word != "null" {
						value = word == "true"
					}
					out = append(out, token{text: "literal", literal: value})
					i += len(word)
					matched = true
					break
				}
			}
			if !matched && i+1 < len(raw) && contains("&& || == != <= >=", raw[i:i+2]) {
				out = append(out, token{text: raw[i : i+2]})
				i += 2
				matched = true
			}
			if !matched && strings.ContainsRune("()+-*/%<>!?:", rune(c)) {
				out = append(out, token{text: string(c)})
				i++
				matched = true
			}
			if !matched {
				return nil, fmt.Errorf("不支持的表达式：%s", raw[start:])
			}
		}
		if len(out) > 512 {
			return nil, fmt.Errorf("表达式节点过多")
		}
	}
	return append(out, token{text: "end"}), nil
}

var precedence = map[string]int{"?": 1, "||": 2, "&&": 3, "==": 4, "!=": 4, "<": 5, ">": 5, "<=": 5, ">=": 5, "+": 6, "-": 6, "*": 7, "/": 7, "%": 7}

func (p *parser) parse(min, depth int) (*syntax, error) {
	if depth > 32 {
		return nil, fmt.Errorf("表达式嵌套超过32层")
	}
	t := p.tokens[p.pos]
	p.pos++
	var n *syntax
	var err error
	switch t.text {
	case "literal", "reference":
		n = &syntax{op: t.text, value: t.literal, kind: t.kind, name: t.name}
	case "(":
		n, err = p.parse(1, depth+1)
		if err != nil {
			return nil, err
		}
		if p.tokens[p.pos].text != ")" {
			return nil, fmt.Errorf("表达式括号不匹配")
		}
		p.pos++
	case "!", "-", "+":
		n = &syntax{op: "unary" + t.text}
		n.left, err = p.parse(8, depth+1)
		if err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("表达式缺少值")
	}
	for {
		op := p.tokens[p.pos].text
		level := precedence[op]
		if level < min || level == 0 {
			break
		}
		p.pos++
		next := &syntax{op: op, left: n}
		if op == "?" {
			next.right, err = p.parse(1, depth+1)
			if err != nil {
				return nil, err
			}
			if p.tokens[p.pos].text != ":" {
				return nil, fmt.Errorf("三元表达式缺少冒号")
			}
			p.pos++
			next.third, err = p.parse(1, depth+1)
		} else {
			next.right, err = p.parse(level+1, depth+1)
		}
		if err != nil {
			return nil, err
		}
		n = next
	}
	return n, nil
}
func compile(raw string) (expression, error) {
	tokens, err := lex(raw)
	if err != nil {
		return nil, err
	}
	p := parser{tokens: tokens}
	n, err := p.parse(1, 0)
	if err != nil {
		return nil, err
	}
	if p.tokens[p.pos].text != "end" {
		return nil, fmt.Errorf("表达式尾部无效")
	}
	return expression{n}, nil
}
func (e expression) eval(env environment) (any, error) {
	if len(e) != 1 {
		return nil, fmt.Errorf("表达式为空")
	}
	return e[0].eval(env)
}
func (n *syntax) eval(env environment) (any, error) {
	if n.op == "literal" {
		return n.value, nil
	}
	if n.op == "reference" {
		source, key := env.fields, strings.ToLower(n.name)
		if n.kind == "P" {
			source, key = env.params, n.name
		}
		if n.kind == "V" {
			source, key = env.vars, n.name
		}
		v, ok := source[key]
		if !ok {
			return nil, fmt.Errorf("无法读取 $%s{%s}：未发布、无权限或未提供", n.kind, n.name)
		}
		return v, nil
	}
	left, err := n.left.eval(env)
	if err != nil {
		return nil, err
	}
	if n.op == "?" || n.op == "&&" || n.op == "||" || n.op == "unary!" {
		value, ok := left.(bool)
		if !ok {
			return nil, fmt.Errorf("条件须为布尔值")
		}
		switch n.op {
		case "?":
			if value {
				return n.right.eval(env)
			}
			return n.third.eval(env)
		case "unary!":
			return !value, nil
		case "&&":
			if !value {
				return false, nil
			}
		case "||":
			if value {
				return true, nil
			}
		}
		right, err := n.right.eval(env)
		if err != nil {
			return nil, err
		}
		b, ok := right.(bool)
		if !ok {
			return nil, fmt.Errorf("条件须为布尔值")
		}
		return b, nil
	}
	if strings.HasPrefix(n.op, "unary") {
		a, ok := decimal(left)
		if !ok {
			return nil, fmt.Errorf("一元运算须为数字")
		}
		if n.op == "unary-" {
			a.Neg(a)
		}
		return checkedDecimal(a)
	}
	right, err := n.right.eval(env)
	if err != nil {
		return nil, err
	}
	if n.op == "+" {
		_, l := left.(string)
		_, r := right.(string)
		if l || r {
			value := cell(left) + cell(right)
			if len(value) > 65536 {
				return nil, fmt.Errorf("表达式文本过长")
			}
			return value, nil
		}
	}
	if n.op == "==" || n.op == "!=" {
		equal := left == nil && right == nil
		if left != nil && right != nil {
			a, ok := decimal(left)
			b, bok := decimal(right)
			if ok && bok {
				equal = a.Cmp(b) == 0
			} else {
				equal = fmt.Sprintf("%T:%v", left, left) == fmt.Sprintf("%T:%v", right, right)
			}
		}
		if n.op == "!=" {
			equal = !equal
		}
		return equal, nil
	}
	a, aok := decimal(left)
	b, bok := decimal(right)
	if !aok || !bok {
		return nil, fmt.Errorf("%s 需要有限十进制数字", n.op)
	}
	switch n.op {
	case "+":
		a.Add(a, b)
	case "-":
		a.Sub(a, b)
	case "*":
		a.Mul(a, b)
	case "/":
		if b.Sign() == 0 {
			return nil, fmt.Errorf("不能除以零")
		}
		a.Quo(a, b)
	case "%":
		if !a.IsInt() || !b.IsInt() || b.Sign() == 0 {
			return nil, fmt.Errorf("取余需要整数且除数非零")
		}
		a.SetInt(new(big.Int).Rem(a.Num(), b.Num()))
	case "<":
		return a.Cmp(b) < 0, nil
	case ">":
		return a.Cmp(b) > 0, nil
	case "<=":
		return a.Cmp(b) <= 0, nil
	case ">=":
		return a.Cmp(b) >= 0, nil
	default:
		return nil, fmt.Errorf("不支持的运算")
	}
	return checkedDecimal(a)
}
func cell(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}
func decimal(v any) (*big.Rat, bool) {
	raw := cell(v)
	if len(raw) > 256 || !numeric.MatchString(raw) {
		return nil, false
	}
	return new(big.Rat).SetString(raw)
}
func decimalValue(v *big.Rat) json.Number {
	s := strings.TrimRight(strings.TrimRight(v.FloatString(10), "0"), ".")
	if s == "" || s == "-0" {
		s = "0"
	}
	return json.Number(s)
}
func checkedDecimal(v *big.Rat) (any, error) {
	s := decimalValue(v)
	if len(s) > 256 {
		return nil, fmt.Errorf("运算结果超过256字符")
	}
	return s, nil
}
