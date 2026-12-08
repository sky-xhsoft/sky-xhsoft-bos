package security

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"
	"xh-sky/server/migrations"

	"xh-sky/server/internal/meta"
)

// SQL conditions as the original writes them in SYS_TABLE.FILTER (QueryRequestImpl
// includeFilter), SYS_COLUMN.FILTER (字段过滤器, the referenced table's lookup) and
// SYS_REFBYTABLE.FILTER. The original appends the text to the query after replacing
// $variables$ (QueryUtils.replaceVariables) and @TABLE.COLUMN@ (current record values).
//
// The new system keeps that, with limits (user decision 2026-11-14): one condition
// expression only — no ";", comments or backslashes, and no statements or functions that
// write, lock or reach outside the query (insert / update / delete / DDL / grant / copy /
// pg_* / dblink …). Variables and record values are bound parameters, never text. The
// table name used as qualifier (TABLE.COLUMN) points at the query's table or alias.

var (
	legacySQLForbidden = regexp.MustCompile(`(?i)\b(insert|update|delete|merge|drop|alter|create|truncate|grant|revoke|` +
		`execute|exec|call|copy|vacuum|analyze|reindex|cluster|lock|listen|notify|prepare|deallocate|declare|fetch|` +
		`do|set|reset|commit|rollback|savepoint|begin|into|returning|pg_[a-z_]*|lo_[a-z_]*|dblink[a-z_]*|` +
		`current_setting|set_config|query_to_xml|xpath)\b`)
	legacySQLVariable = regexp.MustCompile(`\$[A-Za-z_][A-Za-z0-9_]*\$`)
	legacySQLRecord   = regexp.MustCompile(`@([A-Za-z_][A-Za-z0-9_]*)\.([A-Za-z_][A-Za-z0-9_]*)@`)
	legacySQLMarker   = regexp.MustCompile(`\x00(\d+)\x00`)
)

// VariableResolver resolves a user's 用户环境变量 ($NAME$, upper-cased) for SQL conditions.
// The app sets it (b.LoadSessionVariables); without it only the built-in variables work.
var VariableResolver func(ctx context.Context, db DB, userID int64, name string) (string, bool)

// VariableLoader loads the complete variable set once for a batched read snapshot.
var VariableLoader func(context.Context, DB, int64) (map[string]string, error)

// IsLegacySQL reports whether a filter is written as the original's SQL condition.
func IsLegacySQL(raw string) bool {
	raw = strings.TrimSpace(raw)
	return raw != "" && !strings.HasPrefix(raw, "{")
}

// LegacySQLScope validates an SQL condition; qualifier is the table its TABLE.COLUMN names.
func LegacySQLScope(qualifier, raw string) (Scope, error) {
	raw = strings.TrimSpace(raw)
	if len(raw) > 4000 {
		return Scope{}, Invalid("过滤条件过长")
	}
	if strings.ContainsAny(raw, ";\\\x00") || strings.Contains(raw, "--") || strings.Contains(raw, "/*") {
		return Scope{}, Invalid("过滤条件只能是一个条件表达式（不允许分号、注释）")
	}
	if m := legacySQLForbidden.FindString(raw); m != "" {
		return Scope{}, Invalid("过滤条件含不允许的关键字：" + m)
	}
	if strings.Count(raw, "'")%2 != 0 || strings.Count(raw, "(") != strings.Count(raw, ")") {
		return Scope{}, Invalid("过滤条件引号或括号不匹配")
	}
	return Scope{Kind: "sql", Field: strings.ToLower(qualifier), SQL: raw}, nil
}

// BindLegacyRecord replaces @TABLE.COLUMN@ with the record's values (source = TABLE).
// An empty value makes the whole condition false, as the original's lookup returns nothing.
func BindLegacyRecord(s Scope, source string, record map[string]any) (Scope, error) {
	return BindLegacyRecordWithFields(s, source, record, meta.HasColumn)
}

func BindLegacyRecordWithFields(s Scope, source string, record map[string]any, has func(string, string) bool) (Scope, error) {
	var bad error
	empty := false
	values := append([]any{}, s.Values...)
	s.SQL = legacySQLRecord.ReplaceAllStringFunc(s.SQL, func(m string) string {
		parts := legacySQLRecord.FindStringSubmatch(m)
		if !strings.EqualFold(parts[1], source) {
			bad = Invalid("过滤条件引用了其它表的当前值：" + m)
			return m
		}
		key := strings.ToLower(parts[2])
		if migrations.ForbiddenTable(source) || migrations.SensitiveColumn(key) || !has(source, key) {
			bad = Invalid("过滤条件引用未发布或受保护的当前字段：" + m)
			return m
		}
		v := record[key]
		if v == nil || v == "" {
			empty = true
		}
		values = append(values, v)
		return fmt.Sprintf("\x00%d\x00", len(values)-1)
	})
	if bad != nil {
		return s, bad
	}
	if empty {
		return Scope{Kind: "false"}, nil
	}
	s.Values = values
	return s, nil
}

// Bind variables as data, including the legacy quoted spelling.
func legacyVariable(subject Subject, v string) (any, error) {
	switch strings.ToUpper(v) {
	case "$USER_ID$":
		return subject.UserID, nil
	case "$SYS_CLIENT_ID$":
		return subject.ClientID, nil
	case "$SYS_ORG_ID$":
		return subject.OrgID, nil
	case "$SYSDATE$":
		return time.Now().Format("2006/01/02"), nil
	case "$SYSDATENUM$":
		return time.Now().Format("20060102"), nil
	}
	if value, ok := subject.Variables[strings.ToUpper(v)]; ok {
		return value, nil
	}
	if subject.variable != nil {
		if value, ok := subject.variable(strings.ToUpper(v)); ok {
			return value, nil
		}
	}
	return nil, Invalid("过滤条件的变量在新系统中没有值：" + v)
}
