package app

import (
	"context"
	"fmt"
	"testing"
)

// R5: object tabs come from SYS_REFBYTABLE; SYS_TABLE has a 关联表 tab; inactive rows are
// hidden; FILTER decides per master record; a missing child key falls back to the column
// that references the master PK; saves are validated.
func TestRefByTableTabs(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	tabs := func(table string) []Tab {
		var m Model
		c.json("GET", "/meta/"+table, nil, 200, &m)
		return m.Tabs
	}
	has := func(list []Tab, table, label string) *Tab {
		for i := range list {
			if list[i].Table == table && (label == "" || list[i].Label == label) {
				return &list[i]
			}
		}
		return nil
	}
	table := tabs("sys_table")
	if has(table, "sys_column", "字段") == nil || has(table, "sys_refbytable", "关联表") == nil {
		t.Fatalf("sys_table tabs %+v", table)
	}
	if fk := has(table, "sys_refbytable", ""); fk.ForeignKey != "sys_table_id" {
		t.Fatalf("关联表 key %+v", fk)
	}
	// The 关联表 tab lists this table's rows through the generic child list.
	var rows map[string]any
	c.json("GET", "/data/sys_refbytable?parent_table=sys_table&parent_id=10010", nil, 200, &rows)
	if number(rows["total"]) < 2 {
		t.Fatalf("SYS_TABLE 关联表 rows %v", rows)
	}

	// A new row on SYS_SUBSYSTEM (14443) → SYS_TABLECATEGORY without a key column: the key
	// falls back to SYS_TABLECATEGORY.SYS_SUBSYSTEM_ID, which references SYS_SUBSYSTEM.ID.
	_, _ = c.db.Exec(ctx, "delete from sys_refbytable where description='R5-类别'")
	var created map[string]any
	c.json("POST", "/data/sys_refbytable", map[string]any{
		"sys_table_id": 14443, "sys_refby_table_id": 10011, "description": "R5-类别", "orderno": 90,
		"assoctype": "n", "inlinemode": "Y",
		// Filters use the safe scope format (raw legacy SQL is not executed).
		"filter": `{"kind":"predicate","field":"name","op":"eq","values":["R5-none"]}`,
	}, 201, &created)
	id := fmt.Sprint(created["id"])
	var saved map[string]any
	c.json("GET", "/data/sys_refbytable/"+id, nil, 200, &saved)
	if saved["displaymode"] != "T" {
		t.Fatalf("displaymode default: %v", saved)
	}
	t.Cleanup(func() { _, _ = c.db.Exec(ctx, "delete from sys_refbytable where id=$1", id) })
	tab := has(tabs("sys_subsystem"), "sys_tablecategory", "R5-类别")
	if tab == nil || tab.ForeignKey != "sys_subsystem_id" || tab.Filter == "" {
		t.Fatalf("new tab %+v", tab)
	}
	// FILTER hides the tab for subsystem 1 (name is not R5-none); without it, it shows.
	var shown struct {
		Tabs []string `json:"tabs"`
	}
	c.json("GET", "/meta/sys_subsystem/tabs?id=1", nil, 200, &shown)
	count := func() int {
		n := 0
		for _, table := range shown.Tabs {
			if table == "sys_tablecategory" {
				n++
			}
		}
		return n
	}
	if count() != 1 { // only the unfiltered 表类别 tab
		t.Fatalf("filtered tab shown %v", shown.Tabs)
	}
	c.json("PATCH", "/data/sys_refbytable/"+id, map[string]any{"filter": ""}, 200, nil)
	c.json("GET", "/meta/sys_subsystem/tabs?id=1", nil, 200, &shown)
	if count() != 2 {
		t.Fatalf("unfiltered tab hidden %v", shown.Tabs)
	}
	// Placement is independently validated and published; editing retains its five codes.
	for _, mode := range []string{"Y", "N", "B", "NP", "NS"} {
		c.json("PATCH", "/data/sys_refbytable/"+id, map[string]any{"inlinemode": mode, "displaymode": "I"}, 200, nil)
		got := has(tabs("sys_subsystem"), "sys_tablecategory", "R5-类别")
		if got == nil || got.Inline != mode || got.DisplayMode != "I" {
			t.Fatalf("independent editor/placement: %+v", got)
		}
	}
	for _, mode := range []string{"I", "T", "unknown"} {
		c.json("PATCH", "/data/sys_refbytable/"+id, map[string]any{"inlinemode": mode}, 422, nil)
	}
	c.json("PATCH", "/data/sys_refbytable/"+id, map[string]any{"displaymode": "Y"}, 422, nil)
	c.json("PATCH", "/data/sys_refbytable/"+id, map[string]any{"displaymode": "T"}, 200, nil)
	// Inactive rows disappear from the model.
	c.json("PATCH", "/data/sys_refbytable/"+id, map[string]any{"isactive": "N"}, 200, nil)
	if has(tabs("sys_subsystem"), "sys_tablecategory", "R5-类别") != nil {
		t.Fatal("inactive tab still shown")
	}
	// Validation: key column must belong to the related table; ASSOCTYPE is 1 / n.
	c.json("PATCH", "/data/sys_refbytable/"+id, map[string]any{"sys_refby_column_id": 121}, 422, nil)
	c.json("PATCH", "/data/sys_refbytable/"+id, map[string]any{"assoctype": "x"}, 422, nil)
	c.json("PATCH", "/data/sys_refbytable/"+id, map[string]any{"filter": "1=1; select 1"}, 422, nil)
}

// 0868 publishes placement separately, without overloading the old editor field.
func TestCRMRelationshipDisplay(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	var contact, quote, config Model
	c.json("GET", "/meta/crm_contact", nil, 200, &contact)
	c.json("GET", "/meta/crm_quote", nil, 200, &quote)
	c.json("GET", "/meta/sys_refbytable", nil, 200, &config)
	if f := config.field("inlinemode"); f == nil || f.Default != "Y" || f.Label != "内嵌编辑" || f.OptionGroup != 180002 || f.Comments != "" || f.ShowComments {
		t.Fatalf("restored editor: %+v", f)
	}
	if f := config.field("displaymode"); f == nil || f.Default != "T" || f.Label != "展现方式" || f.OptionGroup != 186801 || !f.Physical {
		t.Fatalf("published placement: %+v", f)
	}
	for _, tc := range []struct {
		model                        Model
		table, foreign, mode, inline string
	}{
		{contact, "crm_contact_pref", "contact_id", "I", "Y"},
		{contact, "crm_activity", "contact_id", "T", "N"},
		{quote, "crm_quote_line", "quote_id", "I", "Y"},
	} {
		found := false
		for _, tab := range tc.model.Tabs {
			if tab.Table == tc.table {
				found = true
				if tab.ForeignKey != tc.foreign || tab.DisplayMode != tc.mode || tab.Inline != tc.inline {
					t.Fatalf("%s: %+v", tc.table, tab)
				}
			}
		}
		if !found {
			t.Fatalf("missing %s relation", tc.table)
		}
	}
	var editors, placements string
	if err := c.db.QueryRow(ctx, `select string_agg(value,',' order by value)
 from sys_limitvalue where sys_limitvalue_group_id=180002`).Scan(&editors); err != nil || editors != "B,N,NP,NS,Y" {
		t.Fatal(editors, err)
	}
	if err := c.db.QueryRow(ctx, `select string_agg(value,',' order by value)
 from sys_limitvalue where sys_limitvalue_group_id=186801`).Scan(&placements); err != nil || placements != "H,I,T" {
		t.Fatal(placements, err)
	}
}
