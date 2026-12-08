package app

import (
	"errors"

	"xh-sky/server/internal/query"
)

// legacyInputCondition adapts a model field to the typed-condition compiler (internal/query).
// Reference fields match the referenced table's AK; an invalid input is a 400.
func legacyInputCondition(f *Field, raw string, split bool, base []any) (string, []any, error) {
	target := query.Target{Expr: f.Expr, Type: f.Type, Upper: f.Uppercase}
	var ref *query.Reference
	if f.Reference > 0 {
		if f.RefAKExpr == "" {
			return "", nil, fail(400, f.Label+"不支持输入查询")
		}
		target = query.Target{Expr: f.RefAKExpr, Type: f.RefAKType, Upper: f.RefAKUpper}
		ref = &query.Reference{Column: f.Expr, Table: f.RefTable}
	}
	sql, args, err := query.Compile(target, ref, raw, split, base)
	var invalid *query.Error
	if errors.As(err, &invalid) {
		return "", nil, fail(400, invalid.Message)
	}
	return sql, args, err
}
