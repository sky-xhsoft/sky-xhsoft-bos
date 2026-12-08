package catalog

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

// SessionVariables are the original's query-session attributes (QueryUtils.createQuerySession
// / QuerySessionImpl): $USER_ID$, $SYS_CLIENT_ID$, $SYS_ORG_ID$, $SYSDATE$ (yyyy/MM/dd),
// $SYSDATENUM$ (yyyyMMdd), plus every active 用户环境变量 (SYS_USER_ATTR): NAME is the
// variable, VALUE a column path from SYS_USERS (SYS_USERS.C_STORE_ID;NAME follows references).
// Names are upper-cased with the surrounding $ (QuerySessionImpl.getAttribute).
type SessionVariables map[string]string

func init() {
	security.VariableLoader = func(ctx context.Context, db security.DB, actor int64) (map[string]string, error) {
		vars, err := LoadSessionVariables(ctx, db, actor, time.Now())
		return map[string]string(vars), err
	}

	security.VariableResolver = func(ctx context.Context, db security.DB, actor int64, name string) (string, bool) {
		vars, err := LoadSessionVariables(ctx, db, actor, time.Now())
		if err != nil {
			return "", false
		}
		value, ok := vars[name]
		return value, ok
	}
}

// LoadSessionVariables resolves the variables for a user. A path that cannot be resolved in
// the new system (column not published, no value) leaves its variable unset, as the original
// logs and skips it.
func LoadSessionVariables(ctx context.Context, db security.DB, actor int64, now time.Time) (SessionVariables, error) {
	s, e := security.LoadSubject(ctx, db, actor)
	if e != nil {
		return nil, e
	}
	vars := SessionVariables{
		"$USER_ID$":    jsonNumber(s.UserID),
		"$SYSDATE$":    now.Format("2006/01/02"),
		"$SYSDATENUM$": now.Format("20060102"),
	}
	if s.ClientID != 0 {
		vars["$SYS_CLIENT_ID$"] = jsonNumber(s.ClientID)
	}
	if s.OrgID != 0 {
		vars["$SYS_ORG_ID$"] = jsonNumber(s.OrgID)
	}
	rows, e := db.Query(ctx, `select name,value from public.sys_user_attr where isactive='Y' and coalesce(value,'')<>'' and `+
		security.ConfigurationReadPredicate("sys_org_id", "$1", "$2")+
		` order by coalesce(sys_org_id,0),id`, s.ClientID, s.OrgID)
	if e != nil {
		return nil, e
	}
	type attr struct{ name, path string }
	attrs := []attr{}
	for rows.Next() {
		var a attr
		if e = rows.Scan(&a.name, &a.path); e != nil {
			rows.Close()
			return nil, e
		}
		attrs = append(attrs, a)
	}
	rows.Close()
	if e = rows.Err(); e != nil {
		return nil, e
	}
	for _, a := range attrs {
		name := "$" + strings.Trim(strings.ToUpper(strings.TrimSpace(a.name)), "$") + "$"
		if v, ok := resolveUserPath(ctx, db, actor, a.path); ok {
			vars[name] = v
		}
	}
	return vars, nil
}

// resolveUserPath reads SYS_USERS.COL[;COL…] for the user; each ";" follows the column's reference.
func resolveUserPath(ctx context.Context, db security.DB, actor int64, path string) (string, bool) {
	table, rest, ok := strings.Cut(strings.TrimSpace(path), ".")
	if !ok || !strings.EqualFold(table, "SYS_USERS") {
		return "", false
	}
	table = "sys_users"
	var id any = actor
	hops := strings.Split(rest, ";")
	for i, hop := range hops {
		column := strings.ToLower(strings.TrimSpace(hop))
		if meta.Check(table, column) != nil {
			return "", false
		}
		var v any
		relation := meta.RuntimeRelation(table)
		if e := db.QueryRow(ctx, "select "+meta.Quote(column)+" from "+relation+" where id=$1", id).Scan(&v); e != nil || v == nil {
			return "", false
		}
		if i == len(hops)-1 {
			return strings.TrimSpace(anyText(v)), true
		}
		var next string
		if e := db.QueryRow(ctx, `select lower(rt.name) from xhsky_meta_runtime.sys_column c join xhsky_meta_runtime.sys_table t on t.id=c.sys_table_id
 join xhsky_meta_runtime.sys_column rc on rc.id=c.ref_column_id join xhsky_meta_runtime.sys_table rt on rt.id=rc.sys_table_id
 where lower(t.name)=$1 and lower(c.dbname)=$2 and c.isactive='Y'`, table, column).Scan(&next); e != nil {
			return "", false
		}
		table, id = next, v
	}
	return "", false
}

// Replace substitutes $NAME$ variables as QueryUtils.replaceVariables: names are matched
// case-insensitively; an unknown $…$ stays in the text.
func (vars SessionVariables) Replace(text string) string {
	var b strings.Builder
	p := 0
	for p < len(text) {
		p1 := strings.IndexByte(text[p:], '$')
		if p1 < 0 {
			b.WriteString(text[p:])
			break
		}
		p1 += p
		p2 := strings.IndexByte(text[p1+1:], '$')
		if p2 < 0 {
			b.WriteString(text[p:])
			break
		}
		p2 += p1 + 1
		if v, ok := vars[strings.ToUpper(text[p1:p2+1])]; ok {
			b.WriteString(text[p:p1])
			b.WriteString(v)
			p = p2 + 1
			continue
		}
		b.WriteString(text[p:p2]) // keep the fake variable without its last $
		p = p2
	}
	return b.String()
}

// Unresolved reports whether text still holds a $…$ variable.
func Unresolved(text string) bool {
	i := strings.IndexByte(text, '$')
	return i >= 0 && strings.IndexByte(text[i+1:], '$') >= 0
}

func anyText(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case []byte:
		return string(t)
	case time.Time:
		return t.Format("2006/01/02")
	}
	return strings.TrimSpace(strings.Trim(strings.TrimSpace(jsonAny(v)), `"`))
}

func jsonAny(v any) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}
