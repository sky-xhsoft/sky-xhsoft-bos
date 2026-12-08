package meta

import (
	"reflect"
	"testing"
)

// I1: navigation targets written in url.
func TestParseNavURL(t *testing.T) {
	for _, tc := range []struct {
		raw    string
		target bool
		valid  bool
		want   NavTarget
	}{
		{"", false, true, NavTarget{}},
		{"https://example.invalid/a?b=1", false, true, NavTarget{}},
		{"/legacy/page.jsp", false, true, NavTarget{}},
		{"command:RELOAD_SCHEMA", false, true, NavTarget{}},
		{"crm:/home", true, false, NavTarget{}},
		{"crm:home?flag", true, false, NavTarget{}},
		{"javascript:alert(1)", false, true, NavTarget{}},
		{"crm:home", true, true, NavTarget{Kind: NavPage, Key: "crm:home", Props: map[string]any{}}},
		{" crm:board?table=crm_opportunity ", true, true, NavTarget{Kind: NavPage, Key: "crm:board", Props: map[string]any{"table": "crm_opportunity"}}},
		{"page:portal?portalId=12&title=CRM%20首页&wide=true", true, true, NavTarget{Kind: NavPage, Key: "page:portal", Props: map[string]any{"portalId": int64(12), "title": "CRM 首页", "wide": true}}},
		{"page:system-commands", true, true, NavTarget{Kind: NavPage, Key: SystemCommandsPage, Props: map[string]any{}}},
		{"report:5", true, true, NavTarget{Kind: NavReport, ID: 5}},
		{"report:5?template=1", true, true, NavTarget{Kind: NavReport, ID: 5, Bound: true}},
		{"portal:7", true, true, NavTarget{Kind: NavPortal, ID: 7}},
		{"table:SYS_Portal?layout=3", true, true, NavTarget{Kind: NavTable, Key: "sys_portal", Layout: 3}},
		{"page:managed", true, false, NavTarget{}},
		{"crm:Home", true, false, NavTarget{}},
		{"crm:home?", true, false, NavTarget{}},
		{"crm:home?onClick=x", true, false, NavTarget{}},
		{"crm:home?class=x", true, false, NavTarget{}},
		{"crm:home?a=1&a=2", true, false, NavTarget{}},
		{"crm:home?a[b]=1", true, false, NavTarget{}},
		{"report:05", true, false, NavTarget{}},
		{"report:5?layout=1", true, false, NavTarget{}},
		{"portal:-1", true, false, NavTarget{}},
		{"table:1x", true, false, NavTarget{}},
		{"table:x?layout=a", true, false, NavTarget{}},
	} {
		got, target, err := ParseNavURL(tc.raw)
		if target != tc.target || (err == nil) != tc.valid {
			t.Fatalf("%q: target=%v err=%v", tc.raw, target, err)
		}
		if tc.valid && target && !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("%q: %+v", tc.raw, got)
		}
	}
	if TablePage("crm:board?table=x") != "crm:board" || TablePage("report:5") != "" || TablePage("https://x") != "" {
		t.Fatal("TablePage")
	}
}
