package app

import (
	"context"
	"fmt"
	"net/url"
	"testing"
)

// querydef.jsp field tree: table columns, reference columns expand into the
// referenced table, and a saved chain (安全目录.类别) becomes a list column.
func TestViewColumnTreeAndChain(t *testing.T) {
	c := newAPITest(t)
	var root []ViewColumn
	c.json("GET", "/views/sys_table/columns", nil, 200, &root)
	find := func(list []ViewColumn, link string) *ViewColumn {
		for i := range list {
			if list[i].C == link {
				return &list[i]
			}
		}
		return nil
	}
	dir := find(root, "SYS_TABLE.SYS_DIRECTORY_ID")
	if dir == nil || !dir.Ref || find(root, "SYS_TABLE.DESCRIPTION") == nil {
		t.Fatalf("root columns %v", root)
	}
	if d := find(root, "SYS_TABLE.DESCRIPTION"); d.Ref {
		t.Fatal("plain column must not expand")
	}
	var children []ViewColumn
	c.json("GET", "/views/sys_table/columns?path="+url.QueryEscape("SYS_DIRECTORY_ID"), nil, 200, &children)
	chain := find(children, "SYS_TABLE.SYS_DIRECTORY_ID;SYS_TABLECATEGORY_ID")
	if chain == nil || chain.D != dir.D+"."+"类别" {
		t.Fatalf("children %v", children)
	}
	c.json("GET", "/views/sys_table/columns?path=DESCRIPTION", nil, 422, nil)
	c.json("GET", "/views/sys_table/columns?path=NOPE", nil, 422, nil)

	view := map[string]any{
		"name":       "T-chain-view",
		"selections": []map[string]string{{"c": "SYS_TABLE.NAME", "d": "名称"}, {"c": chain.C, "d": chain.D}},
		"conditions": []map[string]string{{"c": chain.C, "d": chain.D}},
		"orders":     []map[string]any{{"c": chain.C, "t": false}},
	}
	var created map[string]any
	c.json("POST", "/views/sys_table", map[string]any{"view": view}, 200, &created)
	id := fmt.Sprint(created["id"])
	t.Cleanup(func() {
		_, _ = c.db.Exec(context.Background(), "delete from xhsky_user_view where -id=$1", id)
	})
	var m Model
	c.json("GET", "/meta/sys_table", nil, 200, &m)
	var saved *Layout
	for i := range m.Layouts {
		if fmt.Sprint(m.Layouts[i].ID) == id {
			saved = &m.Layouts[i]
		}
	}
	if saved == nil || len(saved.Selections) != 2 || saved.Selections[1].Key == "" || len(saved.Conditions) != 1 {
		t.Fatalf("saved chain view %+v", saved)
	}
	if f := m.field(saved.Selections[1].Key); f == nil || f.Label != chain.D {
		t.Fatalf("chain field %+v", f)
	}
	bad := map[string]any{
		"name":       "T-chain-bad",
		"selections": []map[string]string{{"c": "SYS_TABLE.DESCRIPTION;NAME", "d": "x"}},
	}
	c.json("POST", "/views/sys_table", map[string]any{"view": bad}, 422, nil)
}
