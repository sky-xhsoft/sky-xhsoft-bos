package listops

import (
	"reflect"
	"strconv"
	"testing"
)

func TestScope_PageSelectedResultDistinct(t *testing.T) {
	all := []string{}
	for i := 1; i <= 23; i++ {
		all = append(all, strconv.Itoa(i))
	}
	for _, tc := range []struct {
		scope string
		ids   []string
		count int
	}{{"page", all[:10], 10}, {"selected", []string{"9", "2"}, 2}, {"result", nil, 23}} {
		got, err := ResolveScope(ScopeRequest{Scope: tc.scope, IDs: tc.ids}, all)
		if err != nil || got.Count != tc.count {
			t.Fatalf("%s: %+v %v", tc.scope, got, err)
		}
		if tc.scope == "selected" && !reflect.DeepEqual(got.IDs, tc.ids) {
			t.Fatal("selected order must remain frozen")
		}
	}
}

func TestScope_ParentAndPolicyCannotBeOverridden(t *testing.T) {
	for _, ids := range [][]string{{"2"}, {"1", "1"}, {"-1"}, {"01"}, {"1 OR 1=1"}, {"9223372036854775808"}} {
		if _, err := ResolveScope(ScopeRequest{Scope: "selected", IDs: ids}, []string{"1"}); err == nil {
			t.Fatal("out-of-scope, duplicated or invalid ID accepted", ids)
		}
	}
	for _, req := range []ScopeRequest{{Scope: "sql"}, {Scope: "result", IDs: []string{"1"}}, {Scope: "selected"}} {
		if _, err := ResolveScope(req, []string{"1"}); err == nil {
			t.Fatal("invalid scope accepted", req)
		}
	}
	if got, err := ResolveScope(ScopeRequest{Scope: "page"}, nil); err != nil || got.Count != 0 || got.IDs == nil {
		t.Fatal("empty page must be an explicit empty result", got, err)
	}
	if _, err := ResolveScope(ScopeRequest{Scope: "result"}, make([]string, MaxScopeRows+1)); err == nil {
		t.Fatal("oversized result must fail instead of truncating")
	}
}
