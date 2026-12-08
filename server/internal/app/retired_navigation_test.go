package app

import (
	"context"
	"testing"

	"xh-sky/server/internal/store"
)

func TestNavigationSeedAndMenu(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	t.Chdir("../..")
	for range 2 {
		if err := store.Install(ctx, c.db); err != nil {
			t.Fatal(err)
		}
	}
	for _, schema := range []string{"public", "xhsky_meta_runtime"} {
		for table, where := range map[string]string{
			"sys_subsystem":     "id in(2,4,140009)",
			"sys_tablecategory": "id=140008", "sys_accordion": "id=110011",
			"xhsky_lookup": "table_id=22887",
		} {
			var n int
			if err := c.db.QueryRow(ctx, "select count(*) from "+schema+"."+table+" where "+where).Scan(&n); err != nil || n != 0 {
				t.Fatal(schema, table, n, err)
			}
		}
	}
	var items []map[string]any
	c.json("GET", "/menu", nil, 200, &items)
	crm, ba := false, false
	for _, item := range items {
		if item["subsystem"] == "智能办公" || item["subsystem"] == "报表中心" {
			t.Fatal("retired menu", item)
		}
		crm = crm || item["table"] == "crm_account"
		ba = ba || item["subsystem"] == "报表分析"
	}
	if !crm || !ba {
		t.Fatal("retained menus missing", crm, ba)
	}
}
