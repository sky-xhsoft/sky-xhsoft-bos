package app

import (
	"context"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"xh-sky/server/internal/listops"
)

// For every published table, the import template's header row must be read back by the
// import as the same fields: the names are unique, and a file made from the template maps.
func TestImportTemplateHeadersMapEveryTable(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	r := httptest.NewRequest("GET", "/api/a", nil)
	r = r.WithContext(context.WithValue(ctx, userKey, identity{ID: 1, Name: "admin"}))
	engine := c.app.listopsEngine(r)
	rows, err := c.db.Query(ctx, "select name from xhsky_meta_runtime.sys_table order by name")
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var name string
		if err = rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, name)
	}
	rows.Close()
	sort.Strings(tables)
	var problems []string
	checked, skipped := 0, 0
	for _, listed := range tables {
		table := strings.ToLower(listed)
		for _, mode := range []string{"create", "update"} {
			action := "A"
			if mode == "update" {
				action = "M"
			}
			schema, err := engine.Kernel.Describe(r.Context(), table, action)
			if err != nil {
				// Configuration tables without a logical publication have no list to import into.
				if listops.PublicError(err) == "未发布的逻辑表" {
					skipped++
				} else if isPermissionError(err) {
					// No import page either: the data rules forbid this operation.
					skipped++
				} else {
					problems = append(problems, table+" "+mode+": "+listops.PublicError(err))
				}
				continue
			}
			headers, required, err := listops.ImportTemplate(schema, mode)
			if err != nil {
				continue
			}
			checked++
			seen := map[string]bool{}
			for _, h := range headers {
				if seen[h] {
					problems = append(problems, table+" "+mode+": 表头重名 "+h)
				}
				seen[h] = true
			}
			sheet, err := listops.ParseFile("template.xls", listops.XLSTemplate(table, headers, required), ',')
			if err != nil {
				problems = append(problems, table+" "+mode+": 模板无法读取 "+err.Error())
				continue
			}
			options := listops.ImportOptions{Mode: mode}
			if mode == "update" {
				// The import page asks for the update key; use the table's first published key.
				if len(schema.UniqueKeys) == 0 {
					continue
				}
				options.UniqueKey = schema.UniqueKeys[0]
			}
			if _, err = engine.PrepareImport(r.Context(), table, sheet, options); err != nil &&
				!isNoRowsError(err) && !isPermissionError(err) {
				problems = append(problems, table+" "+mode+": "+listops.PublicError(err))
			}
		}
	}
	if checked == 0 {
		t.Fatalf("no table checked: %d listed, %d skipped, problems %v", len(tables), skipped, problems)
	}
	t.Logf("checked %d templates, skipped %d unpublished", checked, skipped)
	for _, p := range problems {
		t.Error(p)
	}
}

// Tables whose data rules forbid import have no import page, so they have nothing to match.
func isPermissionError(err error) bool {
	return listops.PublicError(err) == "表读写规则不允许此操作"
}

func isNoRowsError(err error) bool {
	return listops.PublicError(err) == "文件没有数据行"
}

// A template filled in Excel, saved as .xls and uploaded must import the same record
// as the CSV path: text and number cells, header mapped, one row created.
func TestImportTemplateXLSRoundTrip(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	r := httptest.NewRequest("GET", "/api/a", nil)
	r = r.WithContext(context.WithValue(ctx, userKey, identity{ID: 1, Name: "admin"}))
	engine := c.app.listopsEngine(r)
	schema, err := engine.Kernel.Describe(r.Context(), "sys_listuiconf", "A")
	if err != nil {
		t.Fatal(err)
	}
	headers, _, err := listops.ImportTemplate(schema, "create")
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]listops.ExportCell{
		"name":        {Kind: listops.KindText, Text: "XLS-ROUNDTRIP-01"},
		"liststyle":   {Kind: listops.KindText, Text: "TABLE"},
		"morestyle":   {Kind: listops.KindText, Text: "NONE"},
		"searchbox":   {Kind: listops.KindText, Text: "NONE"},
		"showtitle":   {Kind: listops.KindText, Text: "N"},
		"columncount": {Kind: listops.KindNumber, Number: 2},
		"pagesize":    {Kind: listops.KindNumber, Number: 10},
	}
	row := []listops.ExportCell{}
	for _, field := range schema.Fields {
		if !field.Create {
			continue
		}
		row = append(row, values[field.Key])
	}
	if len(row) != len(headers) {
		t.Fatalf("template has %d columns, row %d", len(headers), len(row))
	}
	t.Cleanup(func() { execSQL(t, c, "delete from sys_listuiconf where name=$1", "XLS-ROUNDTRIP-01") })
	filled := listops.XLS(headers, [][]listops.ExportCell{row})
	sheet, err := listops.ParseFile("sys_listuiconf.xls", filled, ',')
	if err != nil {
		t.Fatal(err)
	}
	p, err := engine.PrepareImport(r.Context(), "sys_listuiconf", sheet, listops.ImportOptions{Mode: "create", Strategy: "per-row"})
	if err != nil {
		t.Fatal(err)
	}
	if p.Rows[0].Error != "" {
		t.Fatal("row rejected:", p.Rows[0].Error)
	}
	out := c.execute(p, listops.ExecuteRequest{Key: "xls-roundtrip-01"})
	if out.Succeeded != 1 {
		t.Fatal(out)
	}
	var pagesize int
	if err = c.db.QueryRow(ctx, "select pagesize from sys_listuiconf where name='XLS-ROUNDTRIP-01'").Scan(&pagesize); err != nil || pagesize != 10 {
		t.Fatal("imported record", pagesize, err)
	}
}
