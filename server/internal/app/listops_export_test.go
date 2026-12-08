package app

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"xh-sky/server/internal/listops"
)

func TestExportSampleAndPresets(t *testing.T) {
	c := newAPITest(t)
	for _, name := range []string{"D10B-2", "D10B-4", "D10B-1", "D10B-3"} {
		c.create("sys_dw_tools", map[string]any{"name": name, "sys_dw_link": name})
	}
	const base = "/a/lists/sys_dw_tools"
	query := listops.Query{Sort: "name", Direction: "desc", Filter: map[string]any{"name": "D10B-"}}
	var sample listops.ExportSample
	c.json("POST", base+"/exports/preview", map[string]any{"query": query}, 200, &sample)
	if sample.Sort != "name" || sample.Direction != "desc" || sample.Total != 4 || len(sample.Rows) != 3 || sample.Rows[0]["name"] != "D10B-4" || sample.Rows[2]["name"] != "D10B-2" {
		t.Fatal(sample)
	}
	for _, sep := range []string{"TAB", `\t`, "\t", " "} {
		var file listops.Artifact
		c.json("POST", base+"/exports", listops.ExportRequest{Query: query, Columns: []string{"name", "sys_dw_link"}, Format: "txt", Separator: sep, Filename: listops.NewID()}, 200, &file)
		data := c.send("GET", "/a/files/"+file.ID, nil)
		if file.Rows != 4 || !bytes.Contains(data.Body.Bytes(), []byte("D10B-4"+sep+"D10B-4\r\n")) {
			t.Fatal(file, data.Code)
		}
	}
	preset := listops.ExportPreset{Name: "D10B", Columns: []string{"sys_dw_link"}, FieldOrder: []string{"sys_dw_link", "name"}, Format: "txt", Separator: "\t"}
	separators := map[string]string{"D10B": "\t", "D10B-legacy": "TAB", "D10B-custom": `\t`}
	for name, sep := range separators {
		preset.FieldOrder = []string{"sys_dw_link", "name"}
		preset.Separator = sep
		preset.Name = name
		if name == "D10B-legacy" {
			preset.FieldOrder = nil
		}
		c.json("POST", base+"/export-presets", preset, 200, nil)
	}
	var saved struct{ Presets []listops.ExportPreset }
	c.json("GET", base+"/export-presets", nil, 200, &saved)
	seen := 0
	for _, p := range saved.Presets {
		sep, ok := separators[p.Name]
		if !ok {
			continue
		}
		if len(p.Columns) != 1 || p.Columns[0] != "sys_dw_link" || p.Separator != sep || p.Format != "txt" {
			t.Fatal(p)
		}
		if p.Name == "D10B" && (len(p.FieldOrder) != 2 || p.FieldOrder[1] != "name") {
			t.Fatal(p)
		}
		seen++
	}
	if seen != len(separators) {
		t.Fatal(saved)
	}
}

func TestChildExportFieldProjection(t *testing.T) {
	c := newAPITest(t)
	group := c.create("sys_limitvalue_group", map[string]any{"name": "D10B-parent"})
	c.create("sys_limitvalue", map[string]any{"sys_limitvalue_group_id": group, "value": "D10B", "description": "D10B-value"})
	const grantWhere = " where group_id=1 and sys_directory_id=110201"
	var permission *int64
	if err := c.db.QueryRow(context.Background(), "select (select permission from b_groupperm"+grantWhere+")").Scan(&permission); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if permission == nil {
			execSQL(t, c, "delete from b_groupperm"+grantWhere)
		} else {
			execSQL(t, c, "update b_groupperm set permission=$1"+grantWhere, *permission)
		}
	})
	execSQL(t, c, `insert into b_groupperm(group_id,sys_directory_id,permission) values(1,110201,19)
 on conflict(group_id,sys_directory_id) do update set permission=b_groupperm.permission|16`)
	const where = " where sys_table_id=10004 and dbname='DESCRIPTION'"
	var mask string
	if err := c.db.QueryRow(context.Background(), "select mask from sys_column"+where).Scan(&mask); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { execSQL(t, c, "update sys_column set mask=$1"+where, mask) })
	execSQL(t, c, "update sys_column set mask='1100100000'"+where)
	const base = "/a/lists/sys_limitvalue"
	var caps struct{ Schema listops.Schema }
	c.json("GET", base+"/capabilities", nil, 200, &caps)
	field := caps.Schema.Field("description")
	if field == nil || !field.Export || field.ChildExportBlocked != "明细列表未显示（字段 MASK 第 6 位未开启）" {
		t.Fatal(field)
	}
	query := listops.Query{Filter: map[string]any{"value": "D10B"}, Parent: &listops.Parent{Table: "sys_limitvalue_group", ID: group}}
	checkSample := func(wantVisible bool) {
		t.Helper()
		var sample listops.ExportSample
		c.json("POST", base+"/exports/preview", map[string]any{"query": query}, 200, &sample)
		if len(sample.Rows) != 1 {
			t.Fatal(sample)
		}
		value, visible := sample.Rows[0]["description"]
		if visible != wantVisible || (visible && value != "D10B-value") {
			t.Fatal(sample)
		}
	}
	checkSample(false)
	file := listops.ExportRequest{Query: query, Columns: []string{"description"}, Format: "csv", Filename: listops.NewID()}
	for path, body := range map[string]any{
		"/exports":        file,
		"/export-presets": map[string]any{"name": "D10B-child", "columns": []string{"description"}, "format": "csv", "parent": query.Parent},
	} {
		var rejection struct{ Error string }
		c.json("POST", base+path, body, 422, &rejection)
		if !strings.Contains(rejection.Error, field.ChildExportBlocked) {
			t.Fatal(path, rejection)
		}
	}
	query.Parent = nil
	checkSample(true)
	file.Query = query
	c.json("POST", base+"/exports", file, 200, nil)
}
