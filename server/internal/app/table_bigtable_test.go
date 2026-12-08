package app

import (
	"context"
	"net/url"
	"testing"
)

// R4 T3: an ISBIG table returns no rows and a notice until a condition is given; a child
// list (parent scope) and a filtered query run normally.
func TestBigTableNeedsFilter(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	set := func(table, value string) {
		t.Helper()
		if _, err := c.db.Exec(ctx, "update sys_table set isbig=$1 where name=$2", value, table); err != nil {
			t.Fatal(err)
		}
	}
	set("SYS_TABLE", "Y")
	set("SYS_COLUMN", "Y")
	t.Cleanup(func() { set("SYS_TABLE", "N"); set("SYS_COLUMN", "N") })
	var out map[string]any
	c.json("GET", "/data/sys_table", nil, 200, &out)
	if out["message"] != bigTableMessage || number(out["total"]) != 0 || len(out["rows"].([]any)) != 0 {
		t.Fatalf("unfiltered big table %v", out)
	}
	var blank map[string]any
	c.json("GET", "/data/sys_table?filter="+url.QueryEscape(`{"name":{"input":""},"isactive":null}`), nil, 200, &blank)
	if blank["message"] != bigTableMessage {
		t.Fatalf("blank filter queried %v", blank)
	}
	var filtered map[string]any
	c.json("GET", "/data/sys_table?filter="+url.QueryEscape(`{"name":{"input":"SYS_TABLE"}}`), nil, 200, &filtered)
	if _, ok := filtered["message"]; ok || number(filtered["total"]) < 1 {
		t.Fatalf("filtered big table %v", filtered)
	}
	var child map[string]any
	c.json("GET", "/data/sys_column?parent_table=sys_table&parent_id=10010", nil, 200, &child)
	if _, ok := child["message"]; ok || number(child["total"]) < 1 {
		t.Fatalf("child list of big table %v", child)
	}
}
