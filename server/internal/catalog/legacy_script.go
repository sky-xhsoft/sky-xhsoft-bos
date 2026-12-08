package catalog

import (
	"regexp"
	"strconv"
	"strings"

	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

// SYS_ACTION scripts of the original run in the page (ListButtonAction / ObjButtonAction
// toHTML write them into onclick; WebActionImpl code 4 evals a returned script). The new
// system never evaluates script text: a script is parsed against the page functions the
// original's actions use, and the browser performs only the resulting steps.
//
//	pc.navigate('15435' | 'SYS_TABLE' | url [, target])   portalcontrol.navigate: a value
//	    without "." is a table (id or name) whose list opens; otherwise a URL
//	popup_window(url [, target]) / window.open(url [, target]) / showObject(url, w, h) /
//	showDialog(url, ...) / art.dialog.open(url, ...)     open a URL
//	gc.refreshGrid() / pc.refreshGrid()                   refresh the list
//	window.location.reload()                              refresh the page
//	alert(text) / msgbox(text)                            show a message
//	window.close()                                        close (code 99)
//
// Arguments after the ones used may be literals, identifiers or object literals; they are
// ignored. Anything else (var, if, function, other calls) is refused with its statement.

var tableName = regexp.MustCompile(`^(\d+|[A-Za-z_][A-Za-z0-9_]*)$`)

// ScriptStep is one page operation of a parsed legacy script.
type ScriptStep struct {
	Kind   string `json:"kind"` // navigate | open | refresh | reload | message | close
	Table  string `json:"table,omitempty"`
	URL    string `json:"url,omitempty"`
	Target string `json:"target,omitempty"`
	Text   string `json:"text,omitempty"`
}

// ParseLegacyScript turns a js action script into page steps.
func ParseLegacyScript(script string) ([]ScriptStep, error) {
	script = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(script), "javascript:"))
	statements, err := splitTop(script, ';')
	if err != nil {
		return nil, err
	}
	steps := []ScriptStep{}
	for _, raw := range statements {
		statement := strings.TrimSpace(raw)
		if statement == "" {
			continue
		}
		step, err := parseCall(statement)
		if err != nil {
			return nil, err
		}
		if step.Kind == "navigate" && !tableName.MatchString(step.Table) {
			return nil, security.Invalid("脚本要打开的表无效：" + clip(step.Table))
		}
		if step.Kind == "open" && !sameSiteOrHTTP(step.URL) {
			return nil, security.Invalid("脚本打开的地址只能是 http / https 或站内路径：" + clip(step.URL))
		}
		steps = append(steps, step)
	}
	if len(steps) == 0 {
		return nil, security.Invalid("脚本为空")
	}
	return steps, nil
}

// LegacyTarget is pc.navigate's first argument: a table (id or name) or a URL.
func LegacyTarget(value, target string) ScriptStep {
	value = strings.TrimSpace(value)
	if !strings.Contains(value, ".") && !strings.Contains(value, "/") {
		return ScriptStep{Kind: "navigate", Table: value}
	}
	return ScriptStep{Kind: "open", URL: value, Target: target}
}

func parseCall(statement string) (ScriptStep, error) {
	refuse := func() (ScriptStep, error) {
		return ScriptStep{}, security.Invalid("脚本含新系统不支持的语句：" + clip(statement))
	}
	open := strings.IndexByte(statement, '(')
	if open <= 0 || !strings.HasSuffix(statement, ")") {
		return refuse()
	}
	name := strings.TrimSpace(statement[:open])
	args, err := splitTop(statement[open+1:len(statement)-1], ',')
	if err != nil {
		return refuse()
	}
	text := func(i int) (string, bool) {
		if i >= len(args) {
			return "", false
		}
		return literal(strings.TrimSpace(args[i]))
	}
	switch name {
	case "pc.navigate":
		value, ok := text(0)
		if !ok {
			return refuse()
		}
		target, _ := text(1)
		// "15435@div" carries the target after "@" (portalcontrol.navigate).
		if i := strings.IndexByte(value, '@'); i > 0 {
			value, target = value[:i], value[i+1:]
		}
		return LegacyTarget(value, target), nil
	case "popup_window", "window.open", "showObject", "showDialog", "art.dialog.open":
		url, ok := text(0)
		if !ok || url == "" {
			return refuse()
		}
		target := ""
		if name == "popup_window" || name == "window.open" {
			target, _ = text(1)
		}
		return ScriptStep{Kind: "open", URL: url, Target: target}, nil
	case "gc.refreshGrid", "pc.refreshGrid":
		return ScriptStep{Kind: "refresh"}, nil
	case "window.location.reload":
		return ScriptStep{Kind: "reload"}, nil
	case "window.close":
		return ScriptStep{Kind: "close"}, nil
	case "alert", "msgbox":
		value, ok := text(0)
		if !ok {
			return refuse()
		}
		return ScriptStep{Kind: "message", Text: value}, nil
	}
	return refuse()
}

// literal reads a quoted string, number or boolean.
func literal(raw string) (string, bool) {
	if len(raw) >= 2 && (raw[0] == '\'' || raw[0] == '"') && raw[len(raw)-1] == raw[0] {
		body := raw[1 : len(raw)-1]
		var b strings.Builder
		for i := 0; i < len(body); i++ {
			if body[i] == '\\' && i+1 < len(body) {
				i++
				switch body[i] {
				case 'n':
					b.WriteByte('\n')
				case 't':
					b.WriteByte('\t')
				default:
					b.WriteByte(body[i])
				}
				continue
			}
			if body[i] == raw[0] {
				return "", false // an unescaped quote: concatenation or code
			}
			b.WriteByte(body[i])
		}
		return b.String(), true
	}
	if _, err := strconv.ParseFloat(raw, 64); err == nil {
		return raw, true
	}
	if raw == "true" || raw == "false" {
		return raw, true
	}
	return "", false
}

// splitTop splits at sep outside quotes and brackets.
func splitTop(s string, sep byte) ([]string, error) {
	parts := []string{}
	depth, start := 0, 0
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"':
			quote = c
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
			if depth < 0 {
				return nil, security.Invalid("脚本括号不匹配")
			}
		case sep:
			if depth == 0 {
				parts = append(parts, s[start:i])
				start = i + 1
			}
		}
	}
	if quote != 0 || depth != 0 {
		return nil, security.Invalid("脚本引号或括号不匹配")
	}
	return append(parts, s[start:]), nil
}

func clip(s string) string {
	r := []rune(s)
	if len(r) > 60 {
		return string(r[:60]) + "…"
	}
	return s
}

// resolveTable maps pc.navigate's table (SYS_TABLE id or name) to a published table key.
func resolveTable(value string) string {
	if id, err := strconv.ParseInt(value, 10, 64); err == nil {
		return meta.TableName(id)
	}
	key := strings.ToLower(strings.TrimSpace(value))
	if meta.HasTable(key) {
		return key
	}
	return ""
}

// sameSiteOrHTTP accepts http(s) URLs and same-site paths, as configured images do.
func sameSiteOrHTTP(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		return true
	}
	return strings.HasPrefix(lower, "/") && !strings.HasPrefix(lower, "//") && !strings.ContainsAny(lower, "\\\n\r")
}
