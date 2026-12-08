package app

import (
	"fmt"
	"reflect"
	"testing"
)

func TestFieldVisible(t *testing.T) {
	when := []FieldCondition{{Field: "kind", Op: "in", Values: []string{"button", "obj_button"}}, {Field: "name", Op: "present"}}
	for _, tc := range []struct {
		record map[string]any
		want   bool
	}{
		{map[string]any{"kind": "button", "name": "x"}, true},
		{map[string]any{"kind": "text", "name": "x"}, false},
		{map[string]any{"kind": "button", "name": " "}, false},
		{map[string]any{"name": "x"}, false},
	} {
		if got := fieldVisible(when, tc.record); got != tc.want {
			t.Errorf("%v: got %v", tc.record, got)
		}
	}
	for _, tc := range []struct {
		c      FieldCondition
		record map[string]any
		want   bool
	}{
		{FieldCondition{Field: "n", Op: "eq", Value: "1"}, map[string]any{"n": int64(1)}, true},
		{FieldCondition{Field: "n", Op: "ne", Value: "1"}, map[string]any{"n": nil}, false},
		{FieldCondition{Field: "n", Op: "empty"}, map[string]any{}, true},
		{FieldCondition{Field: "n", Op: "bogus"}, map[string]any{"n": "1"}, false},
	} {
		if got := fieldVisible([]FieldCondition{tc.c}, tc.record); got != tc.want {
			t.Errorf("%+v %v: got %v", tc.c, tc.record, got)
		}
	}
}

// H6: the migrated field configuration reaches the model, and CLEAR_WHEN_HIDDEN
// is applied by the server when a button field stops being a button.
func TestFieldDisplayConfiguration(t *testing.T) {
	c := newAPITest(t)
	var m Model
	c.json("GET", "/meta/sys_column", nil, 200, &m)
	if f := m.field("action_id"); f == nil || !f.ClearWhenHidden ||
		!reflect.DeepEqual(f.VisibleWhen, []FieldCondition{{Field: "displaytype", Op: "in", Values: []string{"button", "obj_button"}}}) {
		t.Fatalf("action_id: %+v", f)
	}
	c.json("GET", "/meta/sys_action", nil, 200, &m)
	if f := m.field("managed_options"); f == nil || f.DisplayType != "json-form" ||
		f.DisplayProps["schema"] == nil {
		t.Fatalf("managed_options: %+v", f)
	}
	if f := m.field("filter"); f == nil || f.DisplayType != "scope-condition" ||
		fmt.Sprint(f.DisplayProps["target_path_tables"]) != "[sys_table]" {
		t.Fatalf("filter: %+v", f)
	}
	c.json("GET", "/meta/sys_table", nil, 200, &m)
	if f := m.field("filter"); f == nil || fmt.Sprint(f.DisplayProps["target_path_tables"]) != "[sys_table]" {
		t.Fatalf("self filter: %+v", f)
	}
	if f := m.field("show_legends"); f == nil || f.DisplayType != "legend-select" || !f.Multiple {
		t.Fatalf("show_legends: %+v", f)
	}
	c.json("GET", "/meta/au_phase_user", nil, 200, &m)
	if f := m.field("userlink"); f == nil || f.DisplayType != "target-field" ||
		fmt.Sprint(f.DisplayProps["target_path_tables"]) != "[au_phase au_process sys_table]" || f.DisplayProps["value"] != "key" {
		t.Fatalf("userlink: %+v", f)
	}
	c.json("GET", "/meta/au_phase", nil, 200, &m)
	if f := m.field("filterobj"); f == nil || f.DisplayType != "condition" || fmt.Sprint(f.DisplayProps["target_path_tables"]) != "[au_process sys_table]" {
		t.Fatalf("filterobj: %+v", f)
	}
	if f := m.field("userfilter"); f == nil || f.DisplayType != "multi-ref-json" || fmt.Sprint(f.DisplayProps["reference_id"]) != "10085" {
		t.Fatalf("userfilter: %+v", f)
	}
	c.json("GET", "/meta/sys_param", nil, 200, &m)
	if f := m.field("value"); f == nil || f.DisplayType != "typed-value" || f.DisplayProps["type_field"] != "valuetype" || !f.ShowComments {
		t.Fatalf("value: %+v", f)
	}
	c.json("GET", "/meta/sys_notice2", nil, 200, &m)
	if f := m.field("recipients"); f == nil || f.DisplayType != "line-list" || f.DisplayProps["item_key"] != "addresses" {
		t.Fatalf("recipients: %+v", f)
	}

	id := c.fixtureID("select id from public.sys_column where action_id is not null and lower(displaytype)='button' order by id limit 1")
	var action int64
	var display, description string
	var interpreter *string
	if err := c.db.QueryRow(t.Context(), "select action_id,displaytype,description,interpreter from public.sys_column where id=$1", id).Scan(&action, &display, &description, &interpreter); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		execSQL(t, c, "update public.sys_column set action_id=$2,displaytype=$3,description=$4,interpreter=$5 where id=$1", id, action, display, description, interpreter)
		publishMetadata(t, c)
	})
	// The legacy column check requires a translator on button fields.
	execSQL(t, c, "update public.sys_column set interpreter='h6' where id=$1", id)
	bound := func() (v *int64) {
		if err := c.db.QueryRow(t.Context(), "select action_id from public.sys_column where id=$1", id).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	path := fmt.Sprintf("/data/sys_column/%d", id)
	// Neither the field nor its condition is in the request: nothing is examined.
	c.json("PATCH", path, map[string]any{"description": description + "·"}, 200, nil)
	if v := bound(); v == nil || *v != action {
		t.Fatal("unrelated update changed the action", v)
	}
	// A hidden field keeps no value, even when the request does not name it.
	c.json("PATCH", path, map[string]any{"displaytype": "text"}, 200, nil)
	if v := bound(); v != nil {
		t.Fatal("hidden action kept", *v)
	}
	execSQL(t, c, "update public.sys_column set action_id=$2,displaytype='button' where id=$1", id, action)
	// A supplied value for a hidden field is cleared too.
	c.json("PATCH", path, map[string]any{"displaytype": "text", "action_id": action}, 200, nil)
	if v := bound(); v != nil {
		t.Fatal("hidden action stored", *v)
	}
}

func TestActionDisplayOptionsSave(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	id := c.create("sys_action", map[string]any{
		"name": "I5_DISPLAY_TEST", "description": "条件与选项", "actiontype": "managed", "displaytype": "objbutton", "sys_table_id": 10010, "scripts": "return {};", "saveobj": "none", "priority": 1,
	})
	options := map[string]any{"permission": "assign", "parameters": []any{map[string]any{"key": "target", "label": "目标"}}}
	path := "/data/sys_action/" + id
	c.json("PATCH", path, map[string]any{"managed_options": options, "filter": `{"kind":"true"}`}, 200, nil)
	var row map[string]any
	c.json("GET", path, nil, 200, &row)
	if !reflect.DeepEqual(row["managed_options"], options) || row["filter"] != `{"kind":"true"}` {
		t.Fatal("saved options or condition", row["managed_options"], row["filter"])
	}
	c.json("PATCH", path, map[string]any{"managed_options": "[]"}, 422, nil)
}
