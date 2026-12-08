package app

import (
	"fmt"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

func TestSortCompiler(t *testing.T) {
	a := &App{}
	m := &Model{Fields: []Field{{Key: "id", Expr: "id"}, {Key: "orderno", Expr: `"orderno"`},
		{Key: "name", Expr: `"name"`}, {Key: "hidden"}}}
	for _, tc := range []struct{ sort, direction, want string }{
		{"", "", `"orderno" ASC NULLS LAST,id ASC`},
		{"name,orderno", "asc,desc", `"name" ASC NULLS LAST,"orderno" DESC NULLS LAST,id ASC`},
		{"name,orderno", "", `"name" ASC NULLS LAST,"orderno" ASC NULLS LAST,id ASC`},
		{"id", "desc", "id DESC NULLS LAST"},
	} {
		got, _, err := a.listOrder(httptest.NewRequest("GET", "/", nil), m, tc.sort, tc.direction, nil)
		if err != nil || got != tc.want {
			t.Fatalf("%+v got %q: %v", tc, got, err)
		}
	}
	for _, tc := range []struct{ sort, direction string }{
		{"name;drop table xhsky_user", "asc"}, {"name,hidden", "asc,desc"}, {"name,unknown", "asc,desc"},
		{"name,name", "asc,desc"}, {"name,orderno", "asc"}, {"name", "desc;select 1"},
		{"name,", "asc,desc"}, {"name", "asc,desc"},
	} {
		if _, _, err := a.listOrder(httptest.NewRequest("GET", "/", nil), m, tc.sort, tc.direction, nil); err == nil {
			t.Fatalf("accepted invalid sorting: %+v", tc)
		}
	}
}

func TestMultiSortReferencePaginationAndScope(t *testing.T) {
	c := newAPITest(t)
	// Opposite ID/name order proves reference sorting uses DK instead of raw IDs.
	z := c.create("sys_limitvalue_group", map[string]any{"name": "T06-Z"})
	a := c.create("sys_limitvalue_group", map[string]any{"name": "T06-A"})
	ids := []string{}
	for i, values := range []struct {
		group string
		order any
		value string
	}{
		{a, 2, "A2"}, {a, 1, "A1"}, {a, nil, "A0"},
		{z, 1, "Z1"}, {z, 1, "Z2"}, {z, nil, "Z0"},
	} {
		ids = append(ids, c.create("sys_limitvalue", map[string]any{"sys_limitvalue_group_id": values.group,
			"orderno": values.order, "value": values.value, "description": fmt.Sprintf("T06-rows-%d", i)}))
	}
	filter := url.QueryEscape(`{"description":"T06-rows-"}`)
	query := "filter=" + filter + "&sort=sys_limitvalue_group_id,orderno,value&direction=asc,desc,asc"
	var all struct {
		Rows  []map[string]any
		Total int
	}
	c.json("GET", "/data/sys_limitvalue?"+query+"&page_size=100", nil, 200, &all)
	got := []string{}
	for _, row := range all.Rows {
		got = append(got, str(row["id"]))
	}
	if all.Total != 6 || !reflect.DeepEqual(got, ids) {
		t.Fatalf("reference/multisort/nulls order: %v want %v", got, ids)
	}
	for page := 1; page <= 3; page++ {
		var result struct{ Rows []map[string]any }
		c.json("GET", fmt.Sprintf("/data/sys_limitvalue?%s&page=%d&page_size=2", query, page), nil, 200, &result)
		for i, row := range result.Rows {
			if str(row["id"]) != ids[(page-1)*2+i] {
				t.Fatal(result)
			}
		}
		if len(result.Rows) != 2 {
			t.Fatal(result)
		}
	}
	// A copied row normally on the last page leads the first page only if it matches.
	c.json("GET", "/data/sys_limitvalue?"+query+"&page_size=2&first_id="+ids[5], nil, 200, &all)
	if all.Total != 6 || len(all.Rows) != 2 || str(all.Rows[0]["id"]) != ids[5] || str(all.Rows[1]["id"]) != ids[0] {
		t.Fatal("copy priority", all)
	}
	c.json("GET", "/data/sys_limitvalue?"+query+"&page_size=2&first_id="+ids[5]+"&first_id="+ids[3], nil, 200, &all)
	if all.Total != 6 || len(all.Rows) != 2 || str(all.Rows[0]["id"]) != ids[5] || str(all.Rows[1]["id"]) != ids[3] {
		t.Fatal("multi-copy priority", all)
	}
	c.json("GET", "/data/sys_limitvalue?"+query+"&page=2&page_size=2&first_id="+ids[5]+"&first_id="+ids[3], nil, 200, &all)
	if len(all.Rows) != 2 || str(all.Rows[0]["id"]) != ids[0] || str(all.Rows[1]["id"]) != ids[1] {
		t.Fatal("multi-copy pagination", all)
	}
	c.json("GET", "/data/sys_limitvalue?parent_table=sys_limitvalue_group&parent_id="+a+"&"+query+"&first_id="+ids[5], nil, 200, &all)
	if all.Total != 3 || str(all.Rows[0]["id"]) != ids[0] {
		t.Fatal("copy priority outside parent", all)
	}
	c.json("GET", "/data/sys_limitvalue?filter="+url.QueryEscape(`{"value":"A1"}`)+"&first_id="+ids[5], nil, 200, &all)
	if all.Total == 0 {
		t.Fatal("expected a matching row")
	}
	for _, row := range all.Rows {
		if str(row["id"]) == ids[5] {
			t.Fatal("copy priority bypassed filter", all)
		}
	}
	var scope struct{ IDs []string }
	c.json("GET", "/a/lists/sys_limitvalue/scope?scope=result&"+query, nil, 200, &scope)
	if !reflect.DeepEqual(scope.IDs, ids) {
		t.Fatalf("A scope differs from list: %v", scope.IDs)
	}
	// Stable ID tie breaking when all explicit sort keys match.
	c.json("GET", "/data/sys_limitvalue?filter="+filter+"&sort=orderno&direction=asc&page_size=100", nil, 200, &all)
	if str(all.Rows[0]["id"]) != ids[1] || str(all.Rows[1]["id"]) != ids[3] || str(all.Rows[2]["id"]) != ids[4] {
		t.Fatal("unstable ties", all.Rows)
	}
	for _, suffix := range []string{"sort=value,private&direction=asc,desc", "sort=value,orderno&direction=asc", "page_size=101"} {
		c.json("GET", "/data/sys_limitvalue?"+suffix, nil, 400, nil)
	}
	for _, size := range []int{10, 20, 30, 50, 100} {
		c.json("GET", fmt.Sprintf("/data/sys_limitvalue?filter=%s&page_size=%d", filter, size), nil, 200, &all)
		if all.Total != 6 || len(all.Rows) != 6 {
			t.Fatal(all)
		}
	}
	// Parent constraints remain fixed even with multiple sorting expressions.
	c.json("GET", "/data/sys_limitvalue?parent_table=sys_limitvalue_group&parent_id="+a+"&"+query, nil, 200, &all)
	if all.Total != 3 {
		t.Fatal(all)
	}
	for _, row := range all.Rows {
		if !strings.HasPrefix(str(row["value"]), "A") {
			t.Fatal(row)
		}
	}
}
