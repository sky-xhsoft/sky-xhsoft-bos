package security

import (
	"strings"
	"testing"
)

func TestScopeCompiler_BoundValuesWhitelistedFieldsAndComplexity(t *testing.T) {
	compile := func(scope Scope, table, alias string, subject Subject, offset int) (string, []any, error) {
		return CompileScopeWithFields(scope, table, alias, subject, offset, func(name, key string) bool {
			return name == "sys_table" && (key == "id" || key == "name")
		})
	}
	scope := Scope{Kind: "and", Terms: []Scope{
		{Kind: "predicate", Field: "id", Op: "in", Values: []any{float64(1000001), "2"}},
		{Kind: "predicate", Field: "name", Op: "contains", Values: []any{"x%'; DROP TABLE sys_users --"}},
	}}
	sql, args, e := compile(scope, "sys_table", "sys_table", Subject{UserID: 1}, 2)
	if e != nil {
		t.Fatal(e)
	}
	if len(args) != 3 || args[0] != "1000001" || !strings.Contains(sql, "$5") {
		t.Fatal(sql, args)
	}
	if strings.Contains(sql, "DROP") || !strings.Contains(args[2].(string), `\%`) {
		t.Fatal("injection or wildcard escaped binding failed", sql, args)
	}
	bad := []Scope{{Kind: "predicate", Field: "password_hash", Op: "eq", Values: []any{1}}, {Kind: "not"}, {Kind: "and"},
		{Kind: "predicate", Field: "id", Op: "eq", Context: "operatorid"}, {Kind: "sql"}}
	for _, scope := range bad {
		if _, _, e := compile(scope, "sys_table", "", Subject{}, 0); e == nil {
			t.Fatal("unsafe scope accepted", scope)
		}
	}
	nested := Scope{Kind: "true"}
	for range 20 {
		nested = Scope{Kind: "not", Terms: []Scope{nested}}
	}
	if _, _, e := compile(nested, "sys_table", "", Subject{}, 0); e == nil {
		t.Fatal("unbounded nesting")
	}
	if _, e := ParseScope("id=1 OR 1=1"); e == nil {
		t.Fatal("raw SQL accepted")
	}
	if _, e := ParseScope(`{"kind":"true"} {"kind":"false"}`); e == nil {
		t.Fatal("trailing scope accepted")
	}
	for op, expected := range map[string]string{"in": "FALSE", "notIn": "TRUE"} {
		sql, args, e := compile(Scope{Kind: "predicate", Field: "id", Op: op}, "sys_table", "", Subject{}, 0)
		if e != nil || sql != expected || len(args) != 0 {
			t.Fatal("empty set semantics", op, sql, args, e)
		}
	}
}
