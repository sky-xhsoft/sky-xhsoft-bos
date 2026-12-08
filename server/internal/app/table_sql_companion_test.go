package app

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"
)

// These tests exercise initialization of an empty companion on a publishable form.
func emptyCompanionForm(t *testing.T, c *apiTest, name string) string {
	t.Helper()
	c.manualPublication = true
	parent := c.create("sys_table", map[string]any{"name": name, "description": "表SQL初始化", "mask": "Q", "sys_tablecategory_id": 100})
	path := "/forms/" + parent + "/table-sql"
	var state formSQLState
	c.json("POST", path+"/generate", map[string]string{"source": "R"}, 200, &state)
	c.json("POST", path+"/execute", map[string]string{"sql_create": state.SQL}, 200, &state)
	t.Cleanup(func() { execSQL(t, c, "drop table "+sqlTableName(name)) })
	execSQL(t, c, "delete from sys_tablesql where id=$1", state.RowID)
	c.manualPublication = false
	return parent
}

func TestTableSQLMetadataAndInitialization(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	var m Model
	c.json("GET", "/meta/sys_tablesql", nil, 200, &m)
	if m.ID != 10101 || m.Mask != "MQ" || !m.InitializeEmpty {
		t.Fatalf("SQL table: %+v", m)
	}
	for key, length := range map[string]int{"sql_create": 0, "sql_drop": 0, "sql_log": 0} {
		if f := m.field(key); f == nil || f.MaxLength != length || f.DisplayType != "textarea" {
			t.Fatal(key, f)
		}
	}
	if f := m.field("sqlaction"); f != nil && (f.Mask != "0000000000" || f.Required) {
		t.Fatal("SQLACTION", f)
	}
	var count int
	if err := c.db.QueryRow(ctx, "select count(*) from sys_column where sys_table_id=10101").Scan(&count); err != nil || count != 13 {
		t.Fatal(count, err)
	}
	var rule string
	if err := c.db.QueryRow(ctx, `select concat_ws('/',mask,ismenuobj,parent_table_id,sys_directory_id,has_trig_am,trig_am)
 from sys_table where id=10101`).Scan(&rule); err != nil || rule != "MQ/N/10010/110203/N/ad_tablesql_am" {
		t.Fatal(rule, err)
	}
	c.json("GET", "/meta/sys_table", nil, 200, &m)
	found, fields := false, false
	for _, tab := range m.Tabs {
		if tab.Table == "sys_tablesql" {
			found = tab.Component == "table-sql" && tab.Assoc == "1" && tab.Inline == "Y" && tab.DisplayMode == "T" && tab.ForeignKey == "sys_table_id"
		}
		if tab.Table == "sys_column" {
			fields = true
		}
	}
	if !found || !fields {
		t.Fatal("SQL/field tabs", m.Tabs)
	}
	parent := emptyCompanionForm(t, c, "cx2_sql_init")
	query := "?parent_table=sys_table&parent_id=" + parent
	path := "/data/sys_tablesql"
	var rows struct {
		Total int `json:"total"`
	}
	c.json("GET", path+query, nil, 200, &rows)
	if rows.Total != 0 {
		t.Fatal("GET must not invent SQL rows", rows)
	}
	c.json("POST", path+query, map[string]any{"sys_table_id": parent, "sqlaction": "C"}, 403, nil)
	c.json("POST", path+"/initialize", nil, 400, nil)
	c.json("POST", path+"/initialize?parent_table=sys_column&parent_id=119", nil, 400, nil)
	var row map[string]any
	c.json("POST", path+"/initialize"+query, nil, 201, &row)
	id := str(row["id"])
	c.json("POST", path+"/initialize"+query, nil, 200, &row)
	if str(row["id"]) != id {
		t.Fatal("repeat initialization changed ID", row)
	}
	c.json("GET", path+query, nil, 200, &rows)
	if rows.Total != 1 {
		t.Fatal("one-to-one", rows)
	}
	c.json("GET", path+"/"+id+query, nil, 200, &row)
	if str(row["sys_table_id"]) != parent || row["sql_create"] != nil || number(row["ownerid"]) != 1 {
		t.Fatal(row)
	}
	c.json("PATCH", path+"/"+id+query, map[string]any{"sys_table_id": 10010}, 422, nil)
	c.json("PATCH", path+"/"+id+query, map[string]any{"sql_drop": strings.Repeat("x", 401)}, 200, nil)
	for _, key := range []string{"sql_create", "sql_log"} {
		c.json("PATCH", path+"/"+id+query, map[string]any{key: "CREATE TABLE cx2_must_not_execute(id int);"}, 422, nil)
	}
	var safe bool
	if err := c.db.QueryRow(ctx,
		"select to_regclass('cx2_must_not_execute') is null and to_regclass('sys_tablesql') is not null").Scan(&safe); err != nil || !safe {
		t.Fatal(safe, err)
	}
	c.json("DELETE", path+"/"+id, nil, 403, nil)
	c.json("GET", path+"/"+id+"?parent_table=sys_table&parent_id=10010", nil, 404, nil)
	var permission int
	if err := c.db.QueryRow(ctx, "select permission from b_groupperm where group_id=1 and sys_directory_id=110203").Scan(&permission); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		execSQL(t, c, "update b_groupperm set permission=$1 where group_id=1 and sys_directory_id=110203", permission)
	})
	execSQL(t, c, "update b_groupperm set permission=1 where group_id=1 and sys_directory_id=110203")
	m = Model{} // omitted false capability must not retain an earlier decoded true value.
	c.json("GET", "/meta/sys_tablesql", nil, 200, &m)
	if m.Mask != "Q" || m.InitializeEmpty {
		t.Fatal("read-only capability", m.Mask, m.InitializeEmpty)
	}
	c.json("POST", path+"/initialize"+query, nil, 403, nil)
	c.json("PATCH", path+"/"+id+query, map[string]any{"sql_log": "forbidden"}, 403, nil)
}

func TestMetadataReferencesAndRefByChains(t *testing.T) {
	c := newAPITest(t)
	accordion := c.create("sys_accordion", map[string]any{"name": "表SQL引用测试分类", "sys_tablecategory_id": 100, "orderno": "25"})
	for _, source := range []string{"sys_table", "sys_column", "sys_tablesql"} {
		var m Model
		c.json("GET", "/meta/"+source, nil, 200, &m)
		for _, f := range m.Fields {
			if f.Reference == 0 || !f.Physical {
				continue
			}
			t.Run(source+"/"+f.Key, func(t *testing.T) {
				if f.ReferenceName == "" {
					t.Fatal("unpublished reference", f)
				}
				record := `{"id":10010,"sys_table_id":10010}`
				var expectedID string
				switch source + "/" + f.Key {
				case "sys_table/sys_accordion_id":
					record = `{"id":10010,"sys_tablecategory_id":100}`
					expectedID = accordion
				case "sys_column/action_id":
					// Button actions are selectable only for their own form.
					triggerForm := c.fixtureID("select id from sys_table where name='SYS_TRIGGER'")
					record = fmt.Sprintf(`{"sys_table_id":%d}`, triggerForm)
					expectedID = "188005" // jobs.trigger.check
				}
				query := "?source_table=" + source + "&source_field=" + f.Key + "&record=" + url.QueryEscape(record)
				var refs []Ref
				c.json("GET", fmt.Sprintf("/references/%d%s", f.Reference, query), nil, 200, &refs)
				if len(refs) == 0 {
					t.Fatal("empty reference candidates", f.Key)
				}
				selected := 0
				if expectedID != "" {
					selected = slices.IndexFunc(refs, func(ref Ref) bool { return str(ref.ID) == expectedID })
					if selected < 0 {
						t.Fatalf("expected reference candidate %s in %+v", expectedID, refs)
					}
				}
				c.json("GET", "/meta/"+f.ReferenceName, nil, 200, nil)
				c.json("GET", "/data/"+f.ReferenceName+query, nil, 200, nil)                                 // picker
				c.json("GET", fmt.Sprintf("/data/%s/%d", f.ReferenceName, refs[selected].ID), nil, 200, nil) // jump
			})
		}
		for _, f := range m.Fields {
			if f.OptionGroup == 0 {
				continue
			}
			var count int
			if err := c.db.QueryRow(context.Background(),
				"select count(*) from sys_limitvalue where sys_limitvalue_group_id=$1 and isactive='Y'", f.OptionGroup).Scan(&count); err != nil || count == 0 {
				t.Fatal(source, f.Key, f.OptionGroup, count, err)
			}
		}
	}
	var m Model
	c.json("GET", "/meta/sys_refbytable", nil, 200, &m)
	for _, key := range []string{"link_38fa3b58414644c0", "link_75909949309ce0e8", "virtual_22639"} {
		if f := m.field(key); f == nil || f.Physical || f.Modifiable {
			t.Fatal("virtual field", key, f)
		}
	}
	var row map[string]any
	c.json("GET", "/data/sys_refbytable/3", nil, 200, &row)
	if row["link_38fa3b58414644c0"] != "表SQL" || row["link_75909949309ce0e8"] != "元数据层" {
		t.Fatal("reference values", row)
	}
	var props *string
	if err := c.db.QueryRow(context.Background(), "select props from sys_column where id=155").Scan(&props); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { execSQL(t, c, "update sys_column set props=$1 where id=155", props) })
	execSQL(t, c, `update sys_column set props='{"sgrade":999}' where id=155`)
	row = nil
	c.json("GET", "/data/sys_refbytable/3", nil, 200, &row)
	if _, ok := row["link_75909949309ce0e8"]; ok {
		t.Fatal("hidden chain terminal leaked", row)
	}
	if row["link_38fa3b58414644c0"] != "表SQL" {
		t.Fatal("unrelated chain lost", row)
	}
}

func TestTableSQLInitializationScopeAndConcurrency(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	parent := emptyCompanionForm(t, c, "cx2_sql_concurrent")
	path := "/data/sys_tablesql/initialize?parent_table=sys_table&parent_id=" + parent
	results := make(chan int, 4)
	for range 4 {
		go func() { results <- c.send("POST", path, nil).Code }()
	}
	created := 0
	for range 4 {
		status := <-results
		if status == 201 {
			created++
		} else if status != 200 {
			t.Errorf("concurrent initialize status: %d", status)
		}
	}
	if created != 1 {
		t.Fatal("expected exactly one creation", created)
	}
	var count int
	if err := c.db.QueryRow(ctx, "select count(*) from sys_tablesql where sys_table_id=$1", parent).Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
	// A real SQL writer also cannot bypass the one-to-one constraint.
	if _, err := c.db.Exec(ctx, "insert into sys_tablesql(sys_table_id) values($1)", parent); err == nil {
		t.Fatal("missing unique constraint")
	}
	empty := emptyCompanionForm(t, c, "cx2_sql_scope")
	var filter *string
	if err := c.db.QueryRow(ctx, "select filter from sys_table where id=10101").Scan(&filter); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { execSQL(t, c, "update sys_table set filter=$1 where id=10101", filter) })
	execSQL(t, c, "update sys_table set filter='SYS_TABLESQL.SYS_TABLE_ID=10010' where id=10101")
	c.json("POST", path, nil, 403, nil) // existing but hidden companion is not disclosed
	c.json("POST", "/data/sys_tablesql/initialize?parent_table=sys_table&parent_id="+empty, nil, 403, nil)
	if err := c.db.QueryRow(ctx, "select count(*) from sys_tablesql where sys_table_id=$1", empty).Scan(&count); err != nil || count != 0 {
		t.Fatal("denied initialization did not roll back", count, err)
	}
	execSQL(t, c, "update sys_table set filter=$1 where id=10101", filter)
	publishFixtureChanges(t, c) // Publish the restored row scope before testing the independent relation draft.
	var assoc string
	if err := c.db.QueryRow(ctx, "select assoctype from sys_refbytable where id=3").Scan(&assoc); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { execSQL(t, c, "update sys_refbytable set assoctype=$1 where id=3", assoc) })
	c.manualPublication = true
	execSQL(t, c, "update sys_refbytable set assoctype='n' where id=3")
	c.json("POST", "/b/commands/RELOAD_SCHEMA", map[string]bool{"confirmed": true}, 422, nil)
	// The previous published one-to-one remains usable after the rejected draft.
	c.json("POST", path, nil, 200, nil)
	c.json("GET", "/forms/"+parent+"/table-sql", nil, 200, nil)
}
