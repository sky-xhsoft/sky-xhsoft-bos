package app

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"xh-sky/server/internal/catalog"
)

// SYS_COLUMN.DEFAULTVALUE as in the original (ColumnImpl.getDefaultValue + DefaultWebEvent):
// $NAME$ variables are replaced from the user's session variables (b.SessionVariables:
// $USER_ID$, $SYS_CLIENT_ID$, $SYSDATE$, $SYSDATENUM$, 用户环境变量…); a value starting with
// "=" is a BeanShell expression in the original ("retValue"+script). The new system does not
// evaluate scripts: "=" accepts a literal (number or quoted text) after variable replacement,
// which covers the original's data (no "=" default is configured there). A default that still
// holds an unknown variable or an unsupported script gives no default.
var defaultLiteral = regexp.MustCompile(`^(-?\d+(\.\d+)?|'[^']*'|"[^"]*")$`)

func (a *App) resolveDefaults(r *http.Request, m *Model) error {
	var vars catalog.SessionVariables
	for i := range m.Fields {
		f := &m.Fields[i]
		text, ok := f.Default.(string)
		if !ok || (!strings.Contains(text, "$") && !strings.HasPrefix(text, "=")) {
			continue
		}
		if vars == nil {
			loaded, err := catalog.LoadSessionVariables(r.Context(), a.db(r.Context()), current(r).ID, time.Now())
			if err != nil {
				return err
			}
			vars = loaded
		}
		f.Default = defaultValue(vars.Replace(text), f.Type)
	}
	return nil
}

func defaultValue(text, kind string) any {
	if strings.HasPrefix(text, "=") {
		expr := strings.TrimSpace(strings.TrimPrefix(text, "="))
		if !defaultLiteral.MatchString(expr) {
			return nil
		}
		if expr[0] == '\'' || expr[0] == '"' {
			text = expr[1 : len(expr)-1]
		} else {
			text = expr
		}
	}
	if catalog.Unresolved(text) {
		return nil
	}
	if kind == "date" {
		// $SYSDATE$ is yyyy/MM/dd; $SYSDATENUM$ yyyyMMdd.
		if t, err := time.Parse("2006/01/02", text); err == nil {
			return t.Format("2006-01-02")
		}
		if len(text) == 8 {
			if _, err := strconv.Atoi(text); err == nil {
				if t, err := time.Parse("20060102", text); err == nil {
					return t.Format("2006-01-02")
				}
			}
		}
	}
	return text
}
