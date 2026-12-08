// Package query compiles conditions typed in query forms with the original XH-SKY syntax.
package query

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Typed query conditions follow the original XH-SKY rules (docs/history/对照/查询加载多选对照.md Q1–Q4):
//   - nds.query.Expression.parseORExpr splits list inputs on space / comma / tab into OR terms
//     (more than 20 terms become IN), unless the input starts with "=", is a date, is a quoted
//     string, starts with IS / IN, or starts with "$";
//   - nds.query.QueryUtils.toSQLClause compiles each term by column type;
//   - ISUPPERCASE columns upper-case the input (Expression constructor).
//
// Every value is bound as a parameter; IS only accepts NULL / NOT NULL.
// The wire format is {"input": "..."} (list and lookup forms) or {"quick": "..."} (child-table
// quick search, which is a single Expression without the OR split).

type conditionBuilder struct {
	args []any
}

func (b *conditionBuilder) bind(v any, cast string) string {
	b.args = append(b.args, v)
	return fmt.Sprintf("$%d%s", len(b.args), cast)
}

// Target is the column a typed condition applies to.
type Target struct {
	Expr  string // quoted SQL column expression
	Type  string // "text", "number" or "date"
	Upper bool   // ISUPPERCASE: the input is upper-cased
}

// Reference is set when the condition is typed into a reference field: the text matches the
// referenced table's AK (QueryUtils.parseConditionInColumnLinkForUI appends the AK column).
type Reference struct {
	Column string // the reference column of the queried table
	Table  string // quoted referenced table
}

// Error is an invalid typed condition (HTTP 400 with the message).
type Error struct{ Message string }

func (e *Error) Error() string { return e.Message }

func invalid(message string) error { return &Error{message} }

// Compile returns the SQL for raw and the arguments appended after base. split applies the
// list form's OR split (Expression.parseORExpr); the child-table quick search does not split.
func Compile(target Target, ref *Reference, raw string, split bool, base []any) (string, []any, error) {
	b := &conditionBuilder{args: base}
	var clause string
	var err error
	if split {
		clause, err = b.orExpr(target, raw)
	} else {
		clause, err = b.clause(target, raw)
	}
	if err != nil {
		return "", nil, err
	}
	if ref != nil {
		clause = ref.Column + " IN (SELECT id FROM " + ref.Table + " WHERE " + clause + ")"
	}
	return clause, b.args, nil
}

var tokenSplit = regexp.MustCompile(`[ ,\t]+`)

func (b *conditionBuilder) orExpr(t Target, s string) (string, error) {
	upper := strings.ToUpper(s)
	switch {
	case strings.HasPrefix(s, "="), t.Type == "date":
		return b.clause(t, s)
	case t.Type == "text" && len(s) > 1 && strings.HasPrefix(s, `"`) && strings.HasSuffix(s, `"`):
		return b.clause(t, s[1:len(s)-1])
	case strings.HasPrefix(upper, "IS "), strings.HasPrefix(upper, "IN "), strings.HasPrefix(s, "$"):
		return b.clause(t, s)
	}
	tokens := []string{}
	for _, token := range tokenSplit.Split(s, -1) {
		if strings.TrimSpace(token) != "" {
			tokens = append(tokens, token)
		}
	}
	if len(tokens) == 0 {
		return "TRUE", nil
	}
	if len(tokens) > 20 {
		return b.inList(t, tokens)
	}
	parts := []string{}
	for _, token := range tokens {
		c, err := b.clause(t, token)
		if err != nil {
			return "", err
		}
		parts = append(parts, c)
	}
	if len(parts) == 1 {
		return parts[0], nil
	}
	return "(" + strings.Join(parts, " OR ") + ")", nil
}

func (b *conditionBuilder) inList(t Target, values []string) (string, error) {
	if len(values) == 0 || len(values) > 1000 {
		return "", invalid("查询条件无效")
	}
	marks := []string{}
	for _, v := range values {
		v = strings.TrimSpace(v)
		if len(v) > 1 && (v[0] == '\'' && v[len(v)-1] == '\'' || v[0] == '"' && v[len(v)-1] == '"') {
			v = v[1 : len(v)-1]
		}
		if t.Upper {
			v = strings.ToUpper(v)
		}
		value, err := b.typed(t, v)
		if err != nil {
			return "", err
		}
		marks = append(marks, value)
	}
	return t.Expr + " IN (" + strings.Join(marks, ",") + ")", nil
}

func (b *conditionBuilder) typed(t Target, v string) (string, error) {
	switch t.Type {
	case "number":
		if !numberRE.MatchString(v) {
			return "", invalid("数字格式错误：" + v)
		}
		return b.bind(v, "::numeric"), nil
	case "date":
		ts, err := legacyDate(v, false)
		if err != nil {
			return "", err
		}
		return b.bind(ts, "::timestamp"), nil
	}
	return b.bind(v, "::text"), nil
}

var numberRE = regexp.MustCompile(`^[+-]?(\d+\.?\d*|\.\d+)$`)

// parseOperator / parseStringExcludeOperator: leading spaces, > < =, and IN / NOT IN / IS.
func splitOperator(s string) (string, string) {
	i := 0
	for i < len(s) && strings.ContainsRune(" ><=", rune(s[i])) {
		i++
	}
	rest := strings.ToUpper(s[i:])
	for _, word := range []string{"NOT IN", "IN", "IS"} {
		if strings.HasPrefix(rest, word) && (len(rest) == len(word) || rest[len(word)] == ' ' || rest[len(word)] == '(') {
			return s[:i+len(word)], s[i+len(word):]
		}
	}
	return s[:i], s[i:]
}

func (b *conditionBuilder) clause(t Target, s string) (string, error) {
	if t.Upper {
		s = strings.ToUpper(s)
	}
	switch t.Type {
	case "number":
		return b.numberClause(t, s)
	case "date":
		return b.dateClause(t, s)
	}
	return b.textClause(t, s)
}

func trimOperator(op string) string { return strings.ReplaceAll(op, " ", "") }

// Keyword operators shared by every type.
func (b *conditionBuilder) keyword(t Target, op, rest string) (string, bool, error) {
	switch strings.ToUpper(trimOperator(op)) {
	case "IS":
		switch strings.ToUpper(strings.Join(strings.Fields(rest), " ")) {
		case "NULL":
			return t.Expr + " IS NULL", true, nil
		case "NOT NULL":
			return t.Expr + " IS NOT NULL", true, nil
		}
		return "", true, invalid("查询条件无效：IS 只支持 NULL / NOT NULL")
	case "IN", "NOTIN":
		list := strings.TrimSpace(rest)
		if !strings.HasPrefix(list, "(") || !strings.HasSuffix(list, ")") {
			return "", true, invalid("查询条件无效：IN 需要括号")
		}
		values := []string{}
		for _, v := range strings.Split(list[1:len(list)-1], ",") {
			if strings.TrimSpace(v) != "" {
				values = append(values, v)
			}
		}
		c, err := b.inList(t, values)
		if err == nil && strings.EqualFold(trimOperator(op), "NOTIN") {
			c = strings.Replace(c, " IN (", " NOT IN (", 1)
		}
		return c, true, err
	}
	return "", false, nil
}

func notEqual(s string) (string, bool) {
	for _, p := range []string{"!=", "！＝", "<>"} {
		if strings.HasPrefix(s, p) {
			return strings.TrimSpace(s[len(p):]), true
		}
	}
	return "", false
}

func unquote(v string) string {
	if len(v) > 1 && (v[0] == '\'' && v[len(v)-1] == '\'' || v[0] == '"' && v[len(v)-1] == '"') {
		return v[1 : len(v)-1]
	}
	return v
}

func (b *conditionBuilder) textClause(t Target, s string) (string, error) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "=") || strings.HasPrefix(s, "＝") {
		v := strings.TrimPrefix(strings.TrimPrefix(s, "="), "＝")
		return t.Expr + " = " + b.bind(v, "::text"), nil
	}
	if v, ok := notEqual(s); ok {
		return t.Expr + " <> " + b.bind(unquote(v), "::text"), nil
	}
	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "is ") || strings.HasPrefix(lower, "in ") || strings.HasPrefix(lower, "not in ") {
		op, rest := splitOperator(s)
		if c, handled, err := b.keyword(t, op, rest); handled {
			return c, err
		}
	}
	wildcard := strings.ContainsAny(s, "*?？")
	pattern := strings.NewReplacer("*", "%", "?", "_", "？", "_").Replace(s)
	if !wildcard && !strings.Contains(pattern, "%") {
		// query.wildcard.match defaults to "both".
		pattern = "%" + pattern + "%"
	}
	return t.Expr + "::text LIKE " + b.bind(pattern, "::text"), nil
}

func (b *conditionBuilder) numberClause(t Target, s string) (string, error) {
	s = strings.TrimSpace(s)
	op, rest := splitOperator(s)
	if c, handled, err := b.keyword(t, op, rest); handled {
		return c, err
	}
	if strings.TrimSpace(op) == "" {
		if i := strings.Index(s, "~"); i > 0 {
			lo, err := b.typed(t, strings.TrimSpace(s[:i]))
			if err != nil {
				return "", err
			}
			hi, err := b.typed(t, strings.TrimSpace(s[i+1:]))
			if err != nil {
				return "", err
			}
			return t.Expr + " BETWEEN " + lo + " AND " + hi, nil
		}
		if v, ok := notEqual(s); ok {
			value, err := b.typed(t, v)
			if err != nil {
				return "", err
			}
			return t.Expr + " <> " + value, nil
		}
		value, err := b.typed(t, s)
		if err != nil {
			return "", err
		}
		return t.Expr + " = " + value, nil
	}
	operator, err := comparison(op)
	if err != nil {
		return "", err
	}
	value, err := b.typed(t, strings.TrimSpace(rest))
	if err != nil {
		return "", err
	}
	return t.Expr + " " + operator + " " + value, nil
}

func comparison(op string) (string, error) {
	switch trimOperator(op) {
	case "=", ">", "<", ">=", "<=", "<>":
		return trimOperator(op), nil
	case "=>":
		return ">=", nil
	case "=<":
		return "<=", nil
	}
	return "", invalid("查询条件无效：" + op)
}

func isDateNumber(s string) bool {
	if len(s) != 8 {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

var dateLayouts = []string{"2006/01/02 15:04:05", "20060102 15:04:05", "2006-01-02 15:04:05", "2006/01/02 15:04",
	"2006-01-02 15:04", "2006/1/2", "2006-01-02", "2006/01/02"}

// toDateTime / numberToDateTime: YYYYMMDD is a whole day (end-of-day when endOfDay).
func legacyDate(s string, endOfDay bool) (string, error) {
	s = strings.TrimSpace(s)
	if isDateNumber(s) {
		d, err := time.Parse("20060102", s)
		if err != nil {
			return "", invalid("日期格式错误：" + s)
		}
		if endOfDay {
			d = d.Add(24*time.Hour - time.Second)
		}
		return d.Format("2006-01-02 15:04:05"), nil
	}
	for _, layout := range dateLayouts {
		if d, err := time.Parse(layout, s); err == nil {
			if endOfDay && !strings.Contains(s, ":") {
				d = d.Add(24*time.Hour - time.Second)
			}
			return d.Format("2006-01-02 15:04:05"), nil
		}
	}
	return "", invalid("日期格式错误：" + s)
}

func (b *conditionBuilder) dateClause(t Target, s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "TRUE", nil
	}
	hyphen := strings.Index(s, "~")
	if hyphen < 0 || strings.ContainsRune("=><", rune(s[0])) {
		op, date := splitOperator(s)
		if c, handled, err := b.keyword(t, op, date); handled {
			return c, err
		}
		if strings.TrimSpace(op) == "" {
			if isDateNumber(strings.TrimSpace(date)) {
				lo, _ := legacyDate(date, false)
				hi, _ := legacyDate(date, true)
				return t.Expr + " BETWEEN " + b.bind(lo, "::timestamp") + " AND " + b.bind(hi, "::timestamp"), nil
			}
			v, err := legacyDate(date, false)
			if err != nil {
				return "", err
			}
			return t.Expr + " = " + b.bind(v, "::timestamp"), nil
		}
		operator, err := comparison(op)
		if err != nil {
			return "", err
		}
		// A date number compared with "<" uses the end of that day.
		v, err := legacyDate(date, isDateNumber(strings.TrimSpace(date)) && strings.Contains(operator, "<"))
		if err != nil {
			return "", err
		}
		return t.Expr + " " + operator + " " + b.bind(v, "::timestamp"), nil
	}
	lo, err := legacyDate(s[:hyphen], false)
	if err != nil {
		return "", err
	}
	hi, err := legacyDate(s[hyphen+1:], true)
	if err != nil {
		return "", err
	}
	return t.Expr + " BETWEEN " + b.bind(lo, "::timestamp") + " AND " + b.bind(hi, "::timestamp"), nil
}
