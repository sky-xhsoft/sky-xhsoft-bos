package app

import (
	"context"
	"reflect"
	"testing"
)

func TestListOptionStylesMetadataAndDemo(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	var m Model
	c.json("GET", "/meta/q4_test_fields", nil, 200, &m)
	if got := m.OptionStyles[110104]; len(got) != 4 || got[0].Value != "1" || got[0].CSSClass != "muted" || got[2].CSSClass != "warning" {
		t.Fatalf("status styles: %+v", got)
	}
	c.json("GET", "/meta/sys_limitvalue", nil, 200, &m)
	if f := m.field("cssclass"); f == nil || f.DisplayType != "select" || f.OptionGroup != 186500 {
		t.Fatalf("style editor: %+v", f)
	}
	var id int64
	if err := c.db.QueryRow(ctx, "select id from sys_limitvalue where sys_limitvalue_group_id=974050 and value='H'").Scan(&id); err != nil {
		t.Fatal(err)
	}
	// Dictionary editing cannot save a CSS declaration or selector as a choice.
	c.json("PATCH", "/data/sys_limitvalue/"+str(id), map[string]any{"cssclass": "success"}, 200, nil)
	t.Cleanup(func() { c.db.Exec(ctx, "update sys_limitvalue set cssclass='danger' where id=$1", id) })
	c.json("PATCH", "/data/sys_limitvalue/"+str(id), map[string]any{"cssclass": "color:red;display:none"}, 422, nil)
}

func TestListOptionStylesScopeAndOrder(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	// Hidden and password fields must not publish style definitions. Groups are
	// queried in one batch, and the same group on two columns remains one dictionary.
	m := &Model{Fields: []Field{
		{Key: "visible", OptionGroup: 110104, Expr: "status", Mask: "1111111111"},
		{Key: "same", OptionGroup: 110104, Expr: "status", Mask: "1111111111"},
		{Key: "hidden", OptionGroup: 974050, Expr: "priority", Mask: "1111001111"},
		{Key: "secret", OptionGroup: 130100, Expr: "password", Mask: "1111111111", Password: true},
	}}
	if err := c.app.listOptionStyles(ctx, m); err != nil {
		t.Fatal(err)
	}
	if len(m.OptionStyles) != 1 || len(m.OptionStyles[110104]) != 4 {
		t.Fatal(m.OptionStyles)
	}
	got := []string{}
	for _, item := range m.OptionStyles[110104] {
		got = append(got, item.Value)
	}
	if !reflect.DeepEqual(got, []string{"1", "2", "3", "4"}) {
		t.Fatal(got)
	}
}

func TestListOptionStylesHistoricalOptions(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	group := c.create("sys_limitvalue_group", map[string]any{"name": "CX2-3历史样式选项"})
	c.create("sys_limitvalue", map[string]any{"sys_limitvalue_group_id": group, "value": "A", "description": "后项", "orderno": 20, "cssclass": "info"})
	historical := c.create("sys_limitvalue", map[string]any{
		"sys_limitvalue_group_id": group, "value": "Z", "description": "停用历史项", "orderno": 10, "cssclass": "danger",
	})
	// ISACTIVE is server-owned on creation; prepare a historical row at the DB boundary.
	if _, err := c.db.Exec(ctx, "update sys_limitvalue set isactive='N' where id=$1", historical); err != nil {
		t.Fatal(err)
	}
	c.create("sys_limitvalue", map[string]any{"sys_limitvalue_group_id": group, "value": "B", "description": "无样式", "orderno": 0})
	var groupID int64
	if err := c.db.QueryRow(ctx, "select id from sys_limitvalue_group where id=$1", group).Scan(&groupID); err != nil {
		t.Fatal(err)
	}
	m := &Model{Fields: []Field{{Key: "choice", OptionGroup: groupID, Expr: "choice", Mask: "1111111111"}}}
	if err := c.app.listOptionStyles(ctx, m); err != nil {
		t.Fatal(err)
	}
	items := m.OptionStyles[groupID]
	if len(items) != 2 || items[0].Value != "Z" || items[0].Label != "停用历史项" || items[1].Value != "A" {
		t.Fatal(items)
	}
	m.Fields = nil
	if err := c.app.listOptionStyles(ctx, m); err != nil || len(m.OptionStyles) != 0 {
		t.Fatalf("stale styles after permission removal: %+v %v", m.OptionStyles, err)
	}
}
