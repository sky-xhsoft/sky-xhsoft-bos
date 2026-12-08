package security

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"xh-sky/server/internal/meta"
	"xh-sky/server/migrations"
)

// Only tokenize syntax we can resolve. No unparsed input is copied into SQL.
// Markers are internal bound record values produced by BindLegacyRecord.
var conditionToken = regexp.MustCompile(`^(?:[ \t\n\r]+|'(?:[^']|'')*'|[A-Za-z][A-Za-z0-9_]*|[0-9]+(?:\.[0-9]+)?|\$[A-Za-z_][A-Za-z_0-9]*\$` +
	`|\x00[0-9]+\x00|<>|!=|<=|>=|[=<>(),.+*/%-])`)

type conditionCompiler struct {
	tokens  []string
	pos     int
	has     func(string, string) bool
	subject Subject
	values  []any
	args    *[]any
	offset  int
}

func compileLegacySQL(s Scope, table, alias string, subject Subject, args *[]any, offset int, has func(string, string) bool) (string, error) {
	if _, err := LegacySQLScope(table, legacySQLMarker.ReplaceAllString(s.SQL, "0")); err != nil {
		return "", err
	}
	if !meta.ValidIdentifier(table) || migrations.ForbiddenTable(table) || !has(table, "id") || s.Field != "" && !strings.EqualFold(s.Field, table) {
		return "", Invalid("过滤条件所属表未发布或受保护：" + table)
	}
	if alias == "" {
		if subject.registry != nil {
			alias = subject.registry.Storage(table)
		} else {
			alias = table
		}
	}
	c := conditionCompiler{has: has, subject: subject, values: s.Values, args: args, offset: offset}
	for rest := s.SQL; len(rest) > 0; {
		t := conditionToken.FindString(rest)
		if t == "" {
			return "", Invalid("过滤条件含无法确认的 SQL 引用")
		}
		if strings.TrimSpace(t) != "" {
			c.tokens = append(c.tokens, t)
		}
		rest = rest[len(t):]
	}
	expr, err := c.expression(table, alias, 0)
	if err != nil {
		return "", err
	}
	if c.pos != len(c.tokens) {
		return "", Invalid("过滤条件含未解析的 SQL")
	}
	return "(" + expr + ")", nil
}

func (c *conditionCompiler) peek() string {
	if c.pos == len(c.tokens) {
		return ""
	}
	return strings.ToLower(c.tokens[c.pos])
}

func (c *conditionCompiler) take() string {
	if c.pos == len(c.tokens) {
		return ""
	}
	t := c.tokens[c.pos]
	c.pos++
	return t
}

func (c *conditionCompiler) bind(value any) string {
	*c.args = append(*c.args, value)
	return fmt.Sprintf("$%d", c.offset+len(*c.args))
}

func (c *conditionCompiler) field(table, alias, raw string) (string, error) {
	key := strings.ToLower(raw)
	if !meta.ValidIdentifier(key) || migrations.SensitiveColumn(key) || !c.has(table, key) {
		return "", Invalid("过滤条件引用未发布或受保护的字段：" + table + "." + key)
	}
	return meta.Quote(alias) + "." + meta.Quote(key), nil
}

// Keywords in expressions cannot introduce a statement or name a relation.
// Parentheses are balanced by construction. PostgreSQL checks operand types.
func (c *conditionCompiler) expression(table, alias string, depth int) (string, error) {
	if depth > 32 {
		return "", Invalid("过滤条件嵌套过深")
	}
	var parts []string
	for c.peek() != "" && c.peek() != ")" {
		raw := c.take()
		word := strings.ToLower(raw)
		switch word {
		case "(":
			var expr string
			var err error
			if c.peek() == "select" {
				expr, err = c.subquery(depth + 1)
			} else {
				expr, err = c.expression(table, alias, depth+1)
			}
			if err != nil {
				return "", err
			}
			if c.take() != ")" {
				return "", Invalid("过滤条件括号不匹配")
			}
			parts = append(parts, "("+expr+")")
		case "and", "or", "not", "exists", "in", "is", "null", "true", "false", "like", "ilike", "between",
			"=", "!=", "<>", "<", "<=", ">=", ">", ",", "+", "-", "/", "%", "*":
			parts = append(parts, word)
		default:
			switch {
			case raw[0] == '\'' || raw[0] == '$':
				v := raw
				if raw[0] == '\'' {
					v = raw[1 : len(raw)-1]
				}
				if legacySQLVariable.FindString(v) == v && v != "" {
					value, err := legacyVariable(c.subject, v)
					if err != nil {
						return "", err
					}
					parts = append(parts, c.bind(value))
				} else {
					parts = append(parts, raw)
				}
			case raw[0] == 0:
				i, err := strconv.Atoi(raw[1 : len(raw)-1])
				if err != nil || i < 0 || i >= len(c.values) {
					return "", Invalid("过滤条件参数无效")
				}
				parts = append(parts, c.bind(c.values[i]))
			case raw[0] >= '0' && raw[0] <= '9':
				parts = append(parts, raw)
			default:
				if c.peek() == "." {
					// Column-grade references used this qualifier before the
					// published sys_column target replaced the legacy lookup.
					if word != table && !(table == "sys_column" && word == "ad_v_column") {
						return "", Invalid("过滤条件引用其它表：" + raw)
					}
					c.take()
					raw = c.take()
				}
				field, err := c.field(table, alias, raw)
				if err != nil {
					return "", err
				}
				if c.peek() == "(" {
					return "", Invalid("过滤条件含无法确认的函数")
				}
				parts = append(parts, field)
			}
		}
	}
	if len(parts) == 0 {
		return "", Invalid("过滤条件为空")
	}
	return strings.Join(parts, " "), nil
}

// Resolve a single-source SELECT against its own fields. No correlated lookup,
// join or additional FROM item can fall through to PostgreSQL's search path.
func (c *conditionCompiler) subquery(depth int) (string, error) {
	c.take() // SELECT
	first := strings.ToLower(c.take())
	column := first
	qualified := c.peek() == "."
	if qualified {
		c.take()
		column = strings.ToLower(c.take())
	}
	if !strings.EqualFold(c.take(), "from") {
		return "", Invalid("过滤条件子查询需要明确的字段和单一来源表")
	}
	table := strings.ToLower(c.take())
	if !meta.ValidIdentifier(table) || migrations.ForbiddenTable(table) || !c.has(table, "id") {
		return "", Invalid("过滤条件子查询引用未发布或受保护的表：" + table)
	}
	if qualified && first != table {
		return "", Invalid("过滤条件子查询字段不属于来源表")
	}
	value := "1"
	if column != "1" {
		var err error
		value, err = c.field(table, table, column)
		if err != nil {
			return "", err
		}
	}
	var terms []string
	if c.peek() == "where" {
		c.take()
		expr, err := c.expression(table, table, depth)
		if err != nil {
			return "", err
		}
		terms = append(terms, "("+expr+")")
	}
	if c.peek() != ")" {
		return "", Invalid("过滤条件子查询含无法确认的引用")
	}
	for _, member := range rowBoundaries(table, c.subject, true) {
		if !c.has(table, member.Field) {
			continue
		}
		condition, values, err := CompileScopeWithFields(readBoundary(table, c.subject, member), table, table, c.subject, c.offset+len(*c.args), c.has)
		if err != nil {
			return "", err
		}
		terms = append(terms, condition)
		*c.args = append(*c.args, values...)
	}
	relation := meta.RuntimeRelation(table)
	if !meta.IsConfiguration(table) {
		relation = "public." + meta.Quote(table)
	}
	query := "select " + value + " from " + relation + " as " + meta.Quote(table)
	if len(terms) > 0 {
		query += " where " + strings.Join(terms, " and ")
	}
	return query, nil
}
