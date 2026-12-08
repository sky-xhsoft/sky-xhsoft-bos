package app

import (
	"context"
	"testing"
)

// Exercise the draft editor, the published model and the command's ordinary
// endpoints. Roll fixture changes back through publication after the test.
func TestFormUIBindingPublication(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	const id = 974000
	const path = "/forms/974000/ui-bindings"
	t.Cleanup(func() {
		execSQL(t, c, "delete from sys_form_ui_binding where sys_table_id=$1 and component_key='text' and slot='notice'", id)
		publishMetadata(t, c)
	})
	var settings struct {
		Components map[string]string
		Bindings   []uiDraft
	}
	c.json("GET", path, nil, 200, &settings)
	if settings.Components["text"] == "" || settings.Components["identity-management"] != "" {
		t.Fatal(settings)
	}
	draft := uiDraft{Slot: "object-details", Component: "identity-management", Active: "Y", Props: map[string]any{}}
	c.json("PUT", path, draft, 422, nil)
	draft.Component = "missing"
	c.json("PUT", path, draft, 422, nil)
	draft.Slot = "notice"
	draft.Component = "text"
	draft.Props = map[string]any{"text": "新表单说明"}
	draft.Priority = 9
	var saved struct{ ID int64 }
	c.json("PUT", path, draft, 200, &saved)
	check := func(want string) {
		var m Model
		c.json("GET", "/meta/q4_test_fields", nil, 200, &m)
		if got, _ := m.UI["notice"].(string); got != want {
			t.Fatalf("notice=%q, want %q", got, want)
		}
	}
	check("")
	publishMetadata(t, c)
	check("新表单说明")
	c.json("GET", path, nil, 200, &settings)
	for _, b := range settings.Bindings {
		if b.ID == saved.ID {
			draft = b
		}
	}
	if draft.Version == "" {
		t.Fatal("missing draft version")
	}
	draft.Props["text"] = "<script>"
	c.json("PUT", path, draft, 422, nil)
	draft.Props["text"] = "已停用"
	draft.Active = "N"
	c.json("PUT", path, draft, 200, nil)
	c.json("PUT", path, draft, 409, nil)
	check("新表单说明")
	publishMetadata(t, c)
	check("")
	var tools Model
	c.json("GET", "/meta/sys_dw_tools", nil, 200, &tools)
	if tools.DownloadSource["link"] != "sys_dw_link" || tools.DownloadSource["table"] != "sys_dw_tools" || tools.DownloadSource["sort"] != "id" {
		t.Fatal(tools.DownloadSource)
	}
}

func TestCommandBindingPublication(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	var settings struct{ Bindings []commandDraft }
	const path = "/b/command-bindings"
	c.json("GET", path, nil, 200, &settings)
	var b commandDraft
	for _, entry := range settings.Bindings {
		if entry.Key == "WIKI" {
			b = entry
		}
	}
	if b.ID == 0 {
		t.Fatal(settings)
	}
	original := b
	t.Cleanup(func() {
		execSQL(t, c, `update sys_command_binding set label=$1,description=$2,order_no=$3,isactive=$4,directory_id=$5 where id=$6`, original.Label, original.Description, original.Order, original.Active, original.Directory, original.ID)
		publishMetadata(t, c)
	})
	b.Key = "WEBSQL"
	c.json("PUT", path, b, 422, nil)
	b.Key = "WIKI"
	b.Label = "现场帮助"
	b.Order = -10
	b.Directory = 87
	c.json("PUT", path, b, 200, nil)
	publishMetadata(t, c)
	var page struct {
		Commands []struct{ Name, Label string }
	}
	c.json("GET", "/b/catalog/sys_syscommand", nil, 200, &page)
	if len(page.Commands) == 0 || page.Commands[0].Label != "现场帮助" {
		t.Fatal(page)
	}
	var grant int
	if err := c.db.QueryRow(context.Background(), "select permission from b_groupperm where group_id=1 and sys_directory_id=$1", b.Directory).Scan(&grant); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		execSQL(t, c, "update b_groupperm set permission=$1 where group_id=1 and sys_directory_id=$2", grant, b.Directory)
	})
	execSQL(t, c, "update b_groupperm set permission=0 where group_id=1 and sys_directory_id=$1", b.Directory)
	c.json("POST", "/b/commands/WIKI", map[string]any{}, 403, nil)
	c.json("GET", "/b/commands/WIKI/audit", nil, 403, nil)
	execSQL(t, c, "update b_groupperm set permission=$1 where group_id=1 and sys_directory_id=$2", grant, b.Directory)
	c.json("GET", path, nil, 200, &settings)
	for _, entry := range settings.Bindings {
		if entry.Key == "WIKI" {
			b = entry
		}
	}
	b.Active = "N"
	c.json("PUT", path, b, 200, nil)
	publishMetadata(t, c)
	c.json("POST", "/b/commands/WIKI", map[string]any{}, 403, nil)
	c.json("GET", "/b/commands/WIKI/audit", nil, 403, nil)
	c.json("GET", "/b/catalog/sys_syscommand", nil, 200, &page)
	for _, cmd := range page.Commands {
		if cmd.Name == "WIKI" {
			t.Fatal("disabled command was listed")
		}
	}
}

func TestManagedLegacyPageAndCompanionDisable(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	const directory = 1980712
	execSQL(t, c, `insert into sys_directory(id,name,description,sys_tablecategory_id,isactive,url)
 values($1,'F502_PAGE','命令入口',100,'Y','page:system-commands')`, directory)
	t.Cleanup(func() {
		execSQL(t, c, `delete from sys_form_ui_binding where sys_table_id=974000 and slot='page'`)
		execSQL(t, c, `delete from b_groupperm where sys_directory_id=$1`, directory)
		execSQL(t, c, `delete from sys_directory where id=$1`, directory)
		execSQL(t, c, `update sys_form_ui_binding set isactive='Y' where component_key in ('page:system-commands','table-sql')`)
		publishMetadata(t, c)
	})
	execSQL(t, c, `insert into b_groupperm(group_id,sys_directory_id,permission,sqlfilter,fkfilters)
 values(1,$1,1,'{"kind":"true"}','[]')`, directory)
	publishMetadata(t, c)
	check := func(want bool) {
		t.Helper()
		var menu []struct {
			Table  string
			Target struct{ Table string }
		}
		c.json("GET", "/menu", nil, 200, &menu)
		found := false
		for _, it := range menu {
			if it.Table == "managed:directory:1980712" {
				found = it.Target.Table == "page:system-commands"
			}
		}
		if found != want {
			t.Fatalf("legacy page visible=%t, expected %t", found, want)
		}
	}
	check(true)
	alias := uiDraft{Slot: "page", Component: "managed-page", Props: map[string]any{"target_id": 10009}, Active: "Y", Priority: 100}
	c.json("PUT", "/forms/974000/ui-bindings", alias, 200, nil)
	publishMetadata(t, c)
	var screen struct {
		Model Model
		Rows  []map[string]any
	}
	c.json("GET", "/data/q4_test_fields?screen=1&custom_page=1", nil, 200, &screen)
	if screen.Model.Page != "page:managed" || screen.Model.PageTarget == nil || screen.Model.PageTarget.Table != "sys_syscommand" || len(screen.Rows) != 0 {
		t.Fatalf("alias did not enter the target form: %v", screen.Model.PageTarget)
	}
	execSQL(t, c, "update b_groupperm set permission=0 where sys_directory_id=$1", directory)
	check(false)
	execSQL(t, c, "update b_groupperm set permission=1 where sys_directory_id=$1", directory)
	execSQL(t, c, `update sys_form_ui_binding set isactive='N' where component_key in ('page:system-commands','table-sql') or (sys_table_id=974000 and slot='page')`)
	publishMetadata(t, c)
	check(true)
	var m Model
	c.json("GET", "/meta/sys_syscommand", nil, 200, &m)
	if m.Page != "page:system-commands" {
		t.Fatal("form URL no longer opens the system commands", m.Page)
	}
	c.json("GET", "/meta/sys_tablesql", nil, 200, &m)
	if m.InitializeEmpty {
		t.Fatal("disabled companion still offers initialization")
	}
	c.json("POST", "/data/sys_tablesql/initialize?parent_table=sys_table&parent_id=10010", map[string]any{}, 404, nil)
}
