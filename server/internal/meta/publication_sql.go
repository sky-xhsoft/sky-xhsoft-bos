package meta

import "strings"

type sqlToken struct {
	start, end int
	word       string
	literal    bool
}

// PublishedSQL binds subqueries in configured SQL conditions to published
// relations too. String literals and business-table relations stay unchanged.
func PublishedSQL(sql string) string {
	tokens := []sqlToken{}
	for i := 0; i < len(sql); {
		if strings.ContainsRune(" \n\r\t", rune(sql[i])) {
			i++
			continue
		}
		start := i
		literal := sql[i] == '\''
		if sql[i] == '\'' || sql[i] == '"' {
			quote := sql[i]
			i++
			for i < len(sql) {
				if sql[i] == quote {
					i++
					if i < len(sql) && sql[i] == quote {
						i++
						continue
					}
					break
				}
				i++
			}
		} else if sqlWord(sql[i]) {
			for i < len(sql) && sqlWord(sql[i]) {
				i++
			}
		} else {
			i++
		}
		word := strings.ToLower(strings.Trim(sql[start:i], "\""))
		tokens = append(tokens, sqlToken{start, i, word, literal})
	}
	type clause struct{ from, relation bool }
	stack := []clause{{}}
	var out strings.Builder
	last := 0
	for i := 0; i < len(tokens); i++ {
		t := tokens[i]
		if t.literal {
			continue
		}
		c := &stack[len(stack)-1]
		switch t.word {
		case "(":
			c.relation = false
			stack = append(stack, clause{})
			continue
		case ")":
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
			continue
		case "from", "join":
			c.from, c.relation = true, true
			continue
		case "where", "group", "order", "having", "limit", "union", "intersect", "except", "window":
			c.from, c.relation = false, false
			continue
		case ",":
			if c.from {
				c.relation = true
			}
			continue
		case "lateral", "only":
			if c.relation {
				continue
			}
		}
		if !c.relation {
			continue
		}
		c.relation = false
		name, end := t.word, t.end
		if i+2 < len(tokens) && tokens[i+1].word == "." {
			if name != "public" && name != "xhsky_meta_runtime" {
				continue
			}
			name, end = tokens[i+2].word, tokens[i+2].end
			i += 2
		}
		if !IsConfiguration(name) {
			continue
		}
		out.WriteString(sql[last:t.start])
		out.WriteString(RuntimeRelation(name))
		last = end
	}
	out.WriteString(sql[last:])
	return out.String()
}
func sqlWord(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '$'
}
