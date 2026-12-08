package app

import (
	"context"
	"testing"
)

// LST-01: SYS_TABLE.PROPS list_defaults (1057) is inherited by every layout of
// the table, including personal views and their own default for the field.
func TestTableListDefaultsInheritedByViews(t *testing.T) {
	c := newAPITest(t)
	var created struct {
		ID int64 `json:"id"`
	}
	c.json("POST", "/views/sys_dw_tools", map[string]any{"view": map[string]any{
		"name": "H11b个人视图" + c.csrf[:6], "defaults": map[string]any{"isactive": "N"},
		"selections": []map[string]string{{"c": "SYS_DW_TOOLS.NAME", "d": "名称", "key": "name"}},
		"conditions": []any{}, "orders": []any{},
	}}, 200, &created)
	t.Cleanup(func() { _, _ = c.db.Exec(context.Background(), "delete from xhsky_user_view where -id=$1", created.ID) })
	var model Model
	c.json("GET", "/meta/sys_dw_tools", nil, 200, &model)
	personal := false
	for _, l := range model.Layouts {
		if l.Defaults["isactive"] != "Y" {
			t.Fatalf("layout %d lacks the table default: %+v", l.ID, l.Defaults)
		}
		personal = personal || l.ID == created.ID
	}
	if !personal || len(model.Layouts) < 2 {
		t.Fatalf("personal view missing: %+v", model.Layouts)
	}
	var screen struct {
		Query listScreenQuery `json:"query"`
	}
	c.json("GET", "/data/sys_dw_tools?screen=1", nil, 200, &screen)
	if screen.Query.Filter["isactive"] != "Y" {
		t.Fatalf("first screen filter: %+v", screen.Query.Filter)
	}
}
