package published

import (
	"context"
	"fmt"
	"strings"

	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

// PostgreSQL Parse/Describe checks names and types without executing a condition.
// A savepoint per condition lets us collect every error without aborting publication.
func validateSQL(ctx context.Context, db security.DB, s Snapshot, subject security.Subject, declared, physical fieldSet,
	legacy legacyDefinitions) ([]Issue, error) {
	issues := []Issue{}
	tables, columns := index(s["sys_table"]), index(s["sys_column"])
	seen := map[string]error{}
	check := func(relation string, row map[string]any, source, target, field, raw string) error {
		if strings.TrimSpace(raw) == "" {
			return nil
		}
		if !meta.ValidIdentifier(target) || physical[target] == nil || !declared.has(target, "id") {
			issues = append(issues, recordIssue(relation, row, source, field, "过滤条件引用的目标表没有已登记的物理表或主键"))
			return nil
		}
		scope, err := security.ParseTableScope(target, raw)
		if err == nil && scope.Kind == "sql" {
			values := map[string]any{}
			for key := range declared[source] {
				values[key] = "1"
			}
			scope, err = security.BindLegacyRecordWithFields(scope, source, values, declared.has)
		}
		var bind func(*security.Scope)
		bind = func(term *security.Scope) {
			if strings.HasPrefix(term.Context, "record.") {
				key := strings.TrimPrefix(term.Context, "record.")
				if !declared.has(source, key) {
					err = fmt.Errorf("过滤条件引用的当前字段不存在：%s", key)
				}
				term.Context, term.Values = "", []any{"1"}
			}
			for i := range term.Terms {
				bind(&term.Terms[i])
			}
		}
		bind(&scope)
		var condition string
		if err == nil {
			condition, _, err = security.CompileScopeWithFields(scope, target, target, subject, 0, declared.has)
		}
		if err == nil {
			// Resolve candidate relations against physical draft tables, including the
			// initial deployment before any runtime projection exists.
			condition = strings.ReplaceAll(condition, "xhsky_meta_runtime.", "public.")
			query := "select 1 from public." + meta.Quote(target) + " as " + meta.Quote(target) + " where " + condition
			cached, ok := seen[query]
			if ok {
				err = cached
			} else {
				tx, e := db.Begin(ctx)
				if e != nil {
					return e
				}
				_, err = tx.Prepare(ctx, "", query)
				if e = tx.Rollback(ctx); e != nil {
					return e
				}
				seen[query] = err
			}
		}
		if err != nil {
			issues = append(issues, recordIssue(relation, row, strings.ToUpper(source), field, "过滤条件不能编译："+err.Error()))
		}
		return nil
	}
	for _, table := range s["sys_table"] {
		name, raw := strings.ToLower(text(table["name"])), text(table["filter"])
		if !validateForm(table, declared, physical) {
			continue
		}
		if err := check("sys_table", table, name, name, "filter", raw); err != nil {
			return nil, err
		}
	}
	for _, column := range s["sys_column"] {
		table := tables[integer(column["sys_table_id"])]
		raw := text(column["filter"])
		if strings.TrimSpace(raw) == "" || column["isactive"] != "Y" || !validateForm(table, declared, physical) {
			continue
		}
		target := integer(object(column["xhsky_source"])["reference_table"])
		if bound := integer(column["reference_target_table_id"]); bound > 0 {
			target = bound
		} else if ref := columns[integer(column["ref_column_id"])]; ref != nil {
			target = integer(ref["sys_table_id"])
		}
		owner, targetName := strings.ToLower(text(table["name"])), strings.ToLower(text(tables[target]["name"]))
		// Some original business references have no installed target. They have no
		// executable filter. Retain only the identical dormant definition.
		base, baseline := legacy.field(table, column)
		if tables[target] == nil && target != 0 && baseline.tables[target] == nil && base != nil && raw == text(base["filter"]) &&
			target == integer(object(base["xhsky_source"])["reference_table"]) {
			continue
		}
		if err := check("sys_column", column, owner, targetName, text(column["dbname"])+" / filter", raw); err != nil {
			return nil, err
		}
	}
	return issues, nil
}
