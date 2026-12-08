package security

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestG5OperationMapping(t *testing.T) {
	readRule := AccessRule{Operations: []Operation{Query, Claim}, Condition: Scope{Kind: "true"}}
	for _, c := range []struct {
		p       RelationPolicy
		allowed []Operation
	}{
		{RelationPolicy{}, []Operation{Query, Modify, BulkExport}},
		{RelationPolicy{Enabled: true}, nil},
		{RelationPolicy{Enabled: true, Rules: []AccessRule{readRule}}, []Operation{Query, Claim, BulkExport}},
	} {
		data, _ := json.Marshal(c.p)
		for _, op := range []Operation{Query, Modify, BulkExport, Claim, Assign, Delegate} {
			scope, err := grantScope([]byte(`{"kind":"true"}`), []byte("[]"), data, op)
			want := false
			for _, allowed := range c.allowed {
				want = want || op == allowed
			}
			if err != nil || (scope != nil) != want {
				t.Fatalf("%s %s = %v, %v", data, op, scope, err)
			}
		}
	}
}

func TestG5CorrelatedPath(t *testing.T) {
	pred := func(field, op string, v any) Scope {
		return Scope{Kind: "predicate", Field: field, Op: op, Values: []any{v}}
	}
	r := AccessRule{Operations: []Operation{Modify}, Condition: pred("state", "eq", "active"), Path: []AccessStep{
		{Table: "team", Direction: "forward", Field: "team_id", Condition: Scope{Kind: "true"}},
		{Table: "member", Direction: "reverse", Field: "team_id", Condition: Scope{Kind: "and", Terms: []Scope{
			{Kind: "predicate", Field: "user_id", Op: "eq", Context: "userId"}, pred("level", "eq", "WRITE"),
		}}},
	}}
	schema := map[string]map[string]AccessField{
		"object": {"id": {"number", ""}, "state": {"text", ""}, "team_id": {"number", "team"}},
		"team":   {"id": {"number", ""}},
		"member": {"id": {"number", ""}, "team_id": {"number", "team"}, "user_id": {"number", "sys_users"}, "level": {"text", ""}},
	}
	lookup := func(t, k string) (AccessField, error) {
		v, ok := schema[t][k]
		if !ok {
			return v, Invalid("unknown field")
		}
		return v, nil
	}
	p := RelationPolicy{Enabled: true, Rules: []AccessRule{r}}
	if err := p.Validate("object", lookup); err != nil {
		t.Fatal(err)
	}
	var visited []string
	s := Subject{UserID: 42, relationBoundary: func(table, alias string, offset int) (string, []any, error) {
		visited = append(visited, table)
		return "TRUE", nil, nil
	}}
	sql, args, err := compileAccessRule(r, "object", "b_access_1", s, 3, func(t, k string) bool { _, ok := schema[t][k]; return ok })
	if err != nil || !reflect.DeepEqual(args, []any{"active", "42", "WRITE"}) || !reflect.DeepEqual(visited, []string{"team", "member"}) {
		t.Fatal(sql, args, visited, err)
	}
	for _, fragment := range []string{`"b_access_1"."state" = $4`, `"b_access_1"."team_id"="b_access_0"."id"`, `"b_access_0"."id"="b_access_1_inner"."team_id"`, `"b_access_1_inner"."user_id" = $5`, `"b_access_1_inner"."level" = $6`} {
		if !strings.Contains(sql, fragment) {
			t.Fatal(sql)
		}
	}
	schema["member"]["team_id"] = AccessField{"number", "other"}
	if err := p.Validate("object", lookup); err == nil {
		t.Fatal("retargeted FK accepted")
	}
	schema["member"]["team_id"] = AccessField{"number", "team"}
	schema["member"]["user_id"] = AccessField{"number", "other"}
	if err := p.Validate("object", lookup); err == nil {
		t.Fatal("unrelated ID used as identity")
	}
}

func TestG5InvalidCondition(t *testing.T) {
	for _, c := range []Scope{{Kind: "sql", SQL: "true"}, {Kind: "true", SQL: "xyz"}, {Kind: "accessRelation"}, {Kind: "not"}, {Kind: "true", Field: "typo"}, {Kind: "predicate", Field: "id", Op: "unregistered"}} {
		p := RelationPolicy{Enabled: true, Rules: []AccessRule{{Operations: []Operation{Query}, Condition: c}}}
		if err := p.Validate("test", func(string, string) (AccessField, error) { return AccessField{"number", ""}, nil }); err == nil {
			t.Fatal(c)
		}
	}
}

func TestG5RequireExplicitPolicySwitch(t *testing.T) {
	for _, raw := range []string{`{}`, `{"rules":[]}`, `{"enabled":null}`, `{"enabled":true,"typo":true}`} {
		var p RelationPolicy
		if json.Unmarshal([]byte(raw), &p) == nil {
			t.Fatal("ambiguous relation policy accepted:", raw)
		}
	}
}
