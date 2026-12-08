package app

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

func TestLegendSelectionMetadataAndPublication(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	ctx := context.Background()
	var original string
	if err := c.db.QueryRow(ctx, "select coalesce(show_legends,'') from sys_table where id=974000").Scan(&original); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := c.db.Exec(ctx, "update sys_table set show_legends=$1 where id=974000", original); err != nil {
			t.Error(err)
		}
		publishMetadata(t, c)
	})
	var m Model
	c.json("GET", "/meta/sys_table", nil, 200, &m)
	f := m.field("show_legends")
	if f == nil || f.DisplayType != "legend-select" || !f.Multiple || !f.Physical || !f.ShowComments || !strings.Contains(f.Comments, "重新装载") {
		t.Fatalf("editor: %+v", f)
	}
	var choices []legendChoice
	c.json("GET", "/data/sys_table/974000/legend-choices", nil, 200, &choices)
	keys := map[string]bool{}
	for _, v := range choices {
		keys[v.Value] = true
	}
	if !keys["priority"] || !keys["status"] || !keys["au_state"] || keys["color"] || keys["name"] {
		t.Fatal(choices)
	}
	c.json("GET", "/data/q4_test_fields/974201/legend-choices", nil, 404, nil)
	c.json("GET", "/data/sys_table/999999999/legend-choices", nil, 403, nil)
	c.json("PATCH", "/data/sys_table/974000", map[string]any{"show_legends": "name"}, 422, nil)
	c.json("GET", "/meta/q4_test_fields", nil, 200, &m)
	before := m.ShowLegends
	c.json("PATCH", "/data/sys_table/974000", map[string]any{"show_legends": "au_state,au_state"}, 200, nil)
	c.json("GET", "/meta/q4_test_fields", nil, 200, &m)
	if m.ShowLegends != before {
		t.Fatalf("draft leaked: %q -> %q", before, m.ShowLegends)
	}
	publishMetadata(t, c)
	c.json("GET", "/meta/q4_test_fields", nil, 200, &m)
	if m.ShowLegends != "au_state" {
		t.Fatal(m.ShowLegends)
	}
	// Styles remain available to cells even when their field is not selected for legends.
	if len(m.OptionStyles[974050]) != 3 || len(m.OptionStyles[110104]) != 4 {
		t.Fatal(m.OptionStyles)
	}
	c.json("PATCH", "/data/sys_table/974000", map[string]any{"show_legends": ""}, 200, nil)
	c.json("GET", "/meta/q4_test_fields", nil, 200, &m)
	if m.ShowLegends != "au_state" {
		t.Fatal("cleared draft leaked", m.ShowLegends)
	}
	publishMetadata(t, c)
	m = Model{}
	c.json("GET", "/meta/q4_test_fields", nil, 200, &m)
	if m.ShowLegends != "" {
		t.Fatal(m.ShowLegends)
	}
}

func TestLegendSelectionCandidatesNormalizationAndSeed(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	var order int64
	if err := c.db.QueryRow(ctx, "select orderno from sys_column where id=187800").Scan(&order); err != nil || order != 215 {
		t.Fatalf("legend field order: %d %v", order, err)
	}
	tx, err := c.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	for _, query := range []string{
		"update sys_table set show_legends='deleted_key,priority' where id=974000",
		"update sys_column set isactive='N' where sys_table_id=974000 and dbname='PRIORITY'",
		"update sys_limitvalue set cssclass='  ' where sys_limitvalue_group_id=110104",
		"update sys_column set xhsky_source='{}' where sys_table_id=974000 and dbname='AU_STATE'",
	} {
		if _, err = tx.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	choices, err := tableLegendChoices(ctx, tx, 974000)
	if err != nil {
		t.Fatal(err)
	}
	hasApproval := false
	for _, v := range choices {
		if v.Value == "au_state" {
			hasApproval = true
		}
		if v.Value == "priority" || v.Value == "status" {
			t.Fatal(choices)
		}
	}
	if !hasApproval {
		t.Fatal("ordinary draft field without seed provenance lost", choices)
	}
	got, err := normalizeLegendSelection(ctx, tx, 974000, " priority, deleted_key,au_state,au_state ")
	if err != nil || got != "au_state,deleted_key,priority" {
		t.Fatalf("normalize %q %v", got, err)
	}
	if _, err = normalizeLegendSelection(ctx, tx, 974000, "status"); err == nil {
		t.Fatal("no-CSS group accepted")
	}
	if _, err = normalizeLegendSelection(ctx, tx, 974000, "foreign_key"); err == nil {
		t.Fatal("foreign field accepted")
	}
	// SQL style definitions retain CSS-bearing historical options but exclude empty CSS.
	if _, err = tx.Exec(ctx, "update sys_limitvalue set cssclass=null where sys_limitvalue_group_id=974050 and value='M'"); err != nil {
		t.Fatal(err)
	}
	publishTestMetadata(t, tx)
	m := &Model{Fields: []Field{{Key: "priority", OptionGroup: 974050, Expr: "priority", Mask: "1111111111"}}}
	if err = c.app.listOptionStyles(context.WithValue(ctx, transactionKey{}, tx), m); err != nil {
		t.Fatal(err)
	}
	values := []string{}
	for _, v := range m.OptionStyles[974050] {
		values = append(values, v.Value)
	}
	if !reflect.DeepEqual(values, []string{"H", "L"}) {
		t.Fatal(values)
	}
}
