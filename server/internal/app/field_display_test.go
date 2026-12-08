package app

import (
	"context"
	"encoding/json"
	"testing"
)

func TestDisplayDefaults(t *testing.T) {
	for _, tc := range []struct {
		name string
		f    Field
		want [3]int
	}{
		{"short", Field{Type: "text", MaxLength: 128}, [3]int{1, 1, 20}},
		{"wide", Field{Type: "text", MaxLength: 129}, [3]int{1, 2, 80}},
		{"wide boundary", Field{Type: "text", MaxLength: 256}, [3]int{1, 2, 80}},
		{"long", Field{Type: "text", MaxLength: 257}, [3]int{6, 2, 60}},
		{"scope-condition", Field{Type: "text", DisplayType: "scope-condition", MaxLength: 400}, [3]int{6, 2, 60}},
		{"configured scope-condition", Field{Type: "text", DisplayType: "scope-condition", MaxLength: 400, DisplayRows: 2, DisplayCols: 3, DisplayWidth: 42}, [3]int{2, 3, 42}},
		// json-form is a structured control: no text defaults, configured sizes apply.
		{"json-form", Field{Type: "text", DisplayType: "json-form", MaxLength: 400}, [3]int{1, 1, 20}},
		{"configured json-form", Field{Type: "text", DisplayType: "json-form", DisplayRows: 6, DisplayCols: 2, DisplayWidth: 60}, [3]int{6, 2, 60}},
		{"reference", Field{Type: "text", MaxLength: 400, Reference: 10010}, [3]int{1, 1, 20}},
		{"options", Field{Type: "text", MaxLength: 400, OptionGroup: 1}, [3]int{1, 1, 20}},
		{"number", Field{Type: "number", MaxLength: 400}, [3]int{1, 1, 20}},
		{"explicit", Field{Type: "text", MaxLength: 400, DisplayRows: 1, DisplayCols: 1, DisplayWidth: 12}, [3]int{1, 1, 12}},
		{"rows", Field{Type: "text", DisplayRows: 3, DisplayCols: 2}, [3]int{3, 2, 60}},
		{"single column multiline", Field{Type: "text", DisplayRows: 3}, [3]int{3, 1, 20}},
		{"invalid sizes", Field{Type: "text", DisplayRows: -1, DisplayCols: -2, DisplayWidth: -3}, [3]int{1, 1, 20}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.f.resolveDisplaySetting()
			if got := [3]int{tc.f.DisplayRows, tc.f.DisplayCols, tc.f.DisplayWidth}; got != tc.want {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
}

func TestModelDisplaySettings(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	tx, err := c.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	ctx = context.WithValue(ctx, transactionKey{}, tx)
	_, err = tx.Exec(ctx, `update sys_column set displayrows=3, displaycols=2, displaywidth=34,
 comments='<b>字段说明</b>', show_comments='Y' where sys_table_id=10010 and dbname='DESCRIPTION'`)
	if err != nil {
		t.Fatal(err)
	}
	for _, flag := range []any{"Y", "N", nil} {
		if _, err = tx.Exec(ctx, `update sys_column set show_comments=$1
 where sys_table_id=10010 and dbname='DESCRIPTION'`, flag); err != nil {
			t.Fatal(err)
		}
		publishTestMetadata(t, tx)
		m, err := c.app.model(ctx, "sys_table")
		if err != nil {
			t.Fatal(err)
		}
		f := m.field("description")
		if f == nil || f.DisplayRows != 3 || f.DisplayCols != 2 || f.DisplayWidth != 34 ||
			f.Comments != "<b>字段说明</b>" || f.ShowComments != (flag == "Y") {
			t.Fatalf("configured field: %+v", f)
		}
		// The JSON contract includes sizes, comments and false (not an omitted flag).
		raw, _ := json.Marshal(f)
		var wire map[string]any
		if err = json.Unmarshal(raw, &wire); err != nil {
			t.Fatal(err)
		}
		if wire["display_rows"] != float64(3) || wire["display_cols"] != float64(2) ||
			wire["display_width"] != float64(34) || wire["comments"] != f.Comments || wire["show_comments"] != (flag == "Y") {
			t.Fatalf("wire field: %s", raw)
		}
		if f = m.field("filter"); f.DisplayRows != 6 || f.DisplayCols != 2 || f.DisplayWidth != 60 {
			t.Fatalf("long-text defaults: %+v", f)
		}
	}
}
