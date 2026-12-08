package app

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"strings"
	"testing"
	"xh-sky/server/internal/store"

	"xh-sky/server/internal/security"
)

func execSQL(t *testing.T, c *apiTest, sql string, args ...any) {
	t.Helper()
	if _, err := c.db.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func TestReference_MultiHopFieldScopeAndIDAKParity(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	var expectedName string
	if err := c.db.QueryRow(ctx, "select truename from sys_users where id=1").Scan(&expectedName); err != nil {
		t.Fatal(err)
	}
	var people []Ref
	c.json("GET", "/references/10085?id=1", nil, 200, &people)
	if len(people) != 1 || people[0].Label != expectedName {
		t.Fatal("MASK-zero legacy DK must fall back to the readable user name", people)
	}
	// A virtual column goes through table -> category -> subsystem (three links).
	const id = 119900
	execSQL(t, c, `insert into sys_column(id,sys_table_id,dbname,description,coltype,mask,isactive,xhsky_source)
 values($1,10003,'SYS_TABLE_ID;SYS_TABLECATEGORY_ID;SYS_SUBSYSTEM_ID;NAME','B三跳子系统','VARCHAR2(80)','0010101000','Y',
 '{"physical":false,"key":"virtual_b_three"}')`, id)
	t.Cleanup(func() { execSQL(t, c, "delete from sys_column where id=$1", id) })
	var row map[string]any
	c.json("GET", "/data/sys_column/121", nil, 200, &row)
	if row["virtual_b_three"] != "系统管理" {
		t.Fatal("three-hop value", row["virtual_b_three"])
	}
	var oldProps *string
	if err := c.db.QueryRow(ctx, "select props from sys_column where sys_table_id=14443 and dbname='NAME'").Scan(&oldProps); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		execSQL(t, c, "update sys_column set props=$1 where sys_table_id=14443 and dbname='NAME'", oldProps)
	})
	execSQL(t, c, `update sys_column set props='{"sgrade":999}' where sys_table_id=14443 and dbname='NAME'`)
	c.json("GET", "/data/sys_column/121", nil, 200, &row)
	// decode into a fresh map: absent JSON fields must not retain previous values.
	row = nil
	c.json("GET", "/data/sys_column/121", nil, 200, &row)
	if _, ok := row["virtual_b_three"]; ok {
		t.Fatal("hidden terminal leaked")
	}
	execSQL(t, c, "update sys_column set props=$1 where sys_table_id=14443 and dbname='NAME'", oldProps)
	var oldScope []byte
	var existed bool
	_ = c.db.QueryRow(ctx, "select exists(select 1 from b_groupperm where group_id=1 and sys_directory_id=110205)").Scan(&existed)
	if !existed {
		execSQL(t, c, "insert into b_groupperm(group_id,sys_directory_id,permission) values(1,110205,3)")
		t.Cleanup(func() { execSQL(t, c, "delete from b_groupperm where group_id=1 and sys_directory_id=110205") })
	}
	if err := c.db.QueryRow(ctx, "select sqlfilter from b_groupperm where group_id=1 and sys_directory_id=110205").Scan(&oldScope); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		execSQL(t, c, "update b_groupperm set sqlfilter=$1 where group_id=1 and sys_directory_id=110205", oldScope)
	})
	execSQL(t, c, `update b_groupperm set sqlfilter='{"kind":"false"}' where group_id=1 and sys_directory_id=110205`)
	row = nil
	c.json("GET", "/data/sys_column/121", nil, 200, &row)
	if row["virtual_b_three"] != nil {
		t.Fatal("hidden referenced row leaked", row)
	}
	execSQL(t, c, "update b_groupperm set sqlfilter=$1 where group_id=1 and sys_directory_id=110205", oldScope)

	c.manualPublication = true // Publish the reference filter together with its fixture forms.
	group := c.create("sys_table", map[string]any{"name": "b_r3_ak", "description": "相同描述", "mask": "Q", "sys_tablecategory_id": 100})
	other := c.create("sys_table", map[string]any{"name": "b_r3_other", "description": "相同描述", "mask": "Q", "sys_tablecategory_id": 100})
	fixturePhysicalForm(t, c.db, "b_r3_ak", "b3")
	fixturePhysicalForm(t, c.db, "b_r3_other")
	var refColumn int64
	var oldFilter *string
	if err := c.db.QueryRow(ctx, `select id,filter from sys_column where sys_table_id=10003 and dbname='SYS_TABLE_ID'`).
		Scan(&refColumn, &oldFilter); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { execSQL(t, c, "update sys_column set filter=$1 where id=$2", oldFilter, refColumn) })
	execSQL(t, c, `update sys_column set filter='SYS_TABLE.NAME=''b_r3_ak''' where id=$1`, refColumn)
	publishMetadata(t, c)
	execSQL(t, c, "update sys_table set isactive='Y' where id in($1,$2)", group, other)
	var refs []Ref
	path := "/references/10010?source_table=sys_column&source_field=sys_table_id&q=b_r3"
	c.json("GET", path, nil, 200, &refs)
	if len(refs) != 1 || str(refs[0].ID) != group || refs[0].AK != "b_r3_ak" {
		t.Fatal(refs)
	}
	created := c.create("sys_column", map[string]any{"sys_table_id__name": "b_r3_ak", "dbname": "B3", "description": "AK写入",
		"coltype": "VARCHAR2(80)", "mask": "1111111111", "show_comments": "N"})
	row = nil
	c.json("GET", "/data/sys_column/"+created, nil, 200, &row)
	if str(row["sys_table_id"]) != group || row["sys_table_id_label"] != "相同描述" {
		t.Fatal(row)
	}
	for _, value := range []any{other, map[string]any{"ak": "b_r3_other"}} {
		c.json("PATCH", "/data/sys_column/"+created, map[string]any{"sys_table_id": value}, 422, nil)
	}
	c.json("PATCH", "/data/sys_column/"+created, map[string]any{"sys_table_id__description": "相同描述"}, 422, nil)
	// The picker applies the exact same source filter to its ordinary list path.
	var data struct {
		Rows []map[string]any `json:"rows"`
	}
	c.json("GET", "/data/sys_table?source_table=sys_column&source_field=sys_table_id", nil, 200, &data)
	if len(data.Rows) != 1 || str(data.Rows[0]["id"]) != group {
		t.Fatal(data)
	}
	_ = other
}

func TestReference_DynamicContextAndRetainedChild(t *testing.T) {
	c := newAPITest(t)
	var refs []Ref
	path := "/references/18033?source_table=sys_columnsgrade&source_field=sys_column_id&record="
	c.json("GET", path+url.QueryEscape(`{"sys_table_id":10010}`), nil, 200, &refs)
	if len(refs) == 0 {
		t.Fatal("empty dynamic references")
	}
	for _, ref := range refs {
		var table int64
		if err := c.db.QueryRow(context.Background(), "select sys_table_id from sys_column where id=$1", ref.ID).Scan(&table); err != nil || table != 10010 {
			t.Fatal(table, err)
		}
	}
	c.json("GET", path+url.QueryEscape(`{}`), nil, 200, &refs)
	if len(refs) != 0 {
		t.Fatal("missing parent widened selection")
	}
	c.json("POST", "/data/sys_columnsgrade", map[string]any{"sys_table_id": 10010, "sys_column_id": 20, "sgrade": 1}, 422, nil)
	var column int64
	var old *string
	if err := c.db.QueryRow(context.Background(), `select id,filter from sys_column
 where sys_table_id=10010 and dbname='SYS_DIRECTORY_ID'`).Scan(&column, &old); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { execSQL(t, c, "update sys_column set filter=$1 where id=$2", old, column) })
	execSQL(t, c, `update sys_column set filter='SYS_DIRECTORY.SYS_TABLECATEGORY_ID=@SYS_TABLE.SYS_TABLECATEGORY_ID@' where id=$1`, column)
	// Changing only the parent cannot retain a now-incompatible existing FK.
	c.json("PATCH", "/data/sys_table/10010", map[string]any{"sys_tablecategory_id": 110000}, 422, nil)
	var category int64
	if err := c.db.QueryRow(context.Background(), "select sys_tablecategory_id from sys_table where id=10010").Scan(&category); err != nil || category != 100 {
		t.Fatal("failed dependent validation changed the record", category, err)
	}
}

func TestLayouts_PriorityPresentationAndRevocation(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	var original []byte
	var oldDefault *int64
	_ = c.db.QueryRow(ctx, "select view_id from xhsky_default_view where user_id=1 and table_name='sys_table'").Scan(&oldDefault)
	execSQL(t, c, "delete from xhsky_default_view where user_id=1 and table_name='sys_table'")
	var objectID *int64
	if err := c.db.QueryRow(ctx, "select xhsky_layouts,sys_objuiconf_id from sys_table where id=10010").Scan(&original, &objectID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		execSQL(t, c, "update sys_table set xhsky_layouts=$1,sys_objuiconf_id=$2 where id=10010", original, objectID)
		execSQL(t, c, "delete from b_display_binding where table_name='sys_table'")
		execSQL(t, c, "delete from xhsky_default_view where user_id=1 and table_name='sys_table'")
		if oldDefault != nil {
			execSQL(t, c, defaultViewSQL, 1, "sys_table", *oldDefault)
		}
	})
	var m Model
	c.json("GET", "/meta/sys_table", nil, 200, &m)
	if len(m.Layouts) < 2 {
		t.Fatal("missing source views")
	}
	ui := config("B_R3_UI")
	ui["pagesize"] = 20
	listID := c.create("sys_listuiconf", ui)
	objID := c.create("sys_objuiconf", map[string]any{"name": "B_R3_OBJECT", "cols": 2, "defaultaction": "VIEW", "tableparamname": "table", "pkparamname": "id"})
	c.json("PATCH", "/data/sys_table/10010", map[string]any{"sys_objuiconf_id": number(objID)}, 200, nil)
	c.json("DELETE", "/data/sys_objuiconf/"+objID, nil, 409, nil)
	var configRefs []Ref
	c.json("GET", "/references/14275?id="+objID, nil, 200, &configRefs)
	if len(configRefs) != 1 || configRefs[0].ID != number(objID) {
		t.Fatal("legacy object configuration reference did not resolve to A", configRefs)
	}
	t.Cleanup(func() {
		execSQL(t, c, "delete from b_display_binding where table_name='sys_table'")
		execSQL(t, c, "update sys_table set sys_objuiconf_id=$1 where id=10010", objectID)
	})
	// Configuration is independent of the QLC field list and filters.
	c.json("PUT", "/b/layouts/sys_table", map[string]any{"default_layout": m.Layouts[1].ID, "list_ui_id": number(listID), "revision": 0}, 200, nil)
	c.json("DELETE", "/data/sys_listuiconf/"+listID, nil, 409, nil)
	c.json("GET", "/meta/sys_table", nil, 200, &m)
	if m.DefaultSource != "system" || number(m.Display.List["pagesize"]) != 20 || number(m.Display.Object["cols"]) != 2 {
		t.Fatal(m.DefaultSource, m.Display)
	}
	l := m.Layouts[0]
	l.Name = "B_R3_PERSONAL"
	var saved map[string]any
	c.json("POST", "/views/sys_table", map[string]any{"view": l, "default": true}, 200, &saved)
	t.Cleanup(func() { execSQL(t, c, "delete from xhsky_user_view where id=$1", -number(saved["id"])) })
	c.json("GET", "/meta/sys_table", nil, 200, &m)
	if m.DefaultLayout != number(saved["id"]) || m.DefaultSource != "personal" {
		t.Fatal(m.DefaultLayout, m.DefaultSource)
	}
	c.json("PUT", "/b/layouts/sys_table", map[string]any{"default_layout": m.DefaultLayout, "revision": 1}, 422, nil)
	c.json("PUT", "/b/layouts/sys_table", map[string]any{"default_layout": 0, "revision": 0}, 409, nil)
	execSQL(t, c, "delete from xhsky_user_view where id=$1", -number(saved["id"]))
	c.json("GET", "/meta/sys_table", nil, 200, &m)
	if m.DefaultSource != "system" {
		t.Fatal("stale personal default not repaired", m.DefaultSource)
	}
}

func TestSystemCommands_RegistryPublicationAtomicityAndOwnGrant(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	var snapshot schemaSnapshot
	c.json("GET", "/b/commands/EXPORT_SCHEMA", nil, 200, &snapshot)
	if len(snapshot.Tables) < 30 {
		t.Fatal("incomplete export", len(snapshot.Tables))
	}
	for _, name := range []string{"WEBSQL", "SHELL", "I_INVOICE_ETL", "CHANGE_STATUS", "IMPORT_SCHEMA", "XH_EMP"} {
		t.Run(name, func(t *testing.T) {
			path := "/b/commands/" + name
			c.json("GET", path, nil, 404, nil)
			c.json("POST", path, map[string]any{}, 404, nil)
			c.json("GET", path+"/audit", nil, 404, nil)
		})
	}
	c.json("POST", "/b/commands/unknown", map[string]any{}, 404, nil)
	var sessions map[string]any
	c.json("POST", "/b/commands/LOGINUSER_LIST", map[string]any{}, 200, &sessions)
	raw, _ := json.Marshal(sessions)
	if strings.Contains(string(raw), "csrf") || strings.Contains(string(raw), "token") || len(sessions["rows"].([]any)) == 0 {
		t.Fatal(sessions)
	}
	c.json("POST", "/b/commands/WIKI", map[string]any{}, 200, nil)
	c.json("POST", "/b/commands/RELOAD_SCHEMA", map[string]any{"confirmed": true}, 200, nil)
	// Own export grant is separate from catalog READ and management capability.
	execSQL(t, c, "update b_groupperm set permission=1 where group_id=1 and sys_directory_id=2118")
	t.Cleanup(func() {
		execSQL(t, c, "update b_groupperm set permission=17 where group_id=1 and sys_directory_id=2118")
	})
	c.json("GET", "/b/commands/EXPORT_SCHEMA", nil, 403, nil)
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Chdir("../.."); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(cwd)
	if err = store.Migrate(ctx, c.db); err != nil {
		t.Fatal(err)
	}
	c.json("GET", "/b/commands/EXPORT_SCHEMA", nil, 403, nil)
	var versions security.Versions
	c.json("GET", "/b/versions", nil, 200, &versions)
	c.manualPublication = true
	name := "sys_accordion"
	execSQL(t, c, "update sys_table set filter='id=1; select 1' where lower(name)=$1", name)
	t.Cleanup(func() { execSQL(t, c, "update sys_table set filter=null where lower(name)=$1", name) })
	c.json("POST", "/b/commands/RELOAD_SCHEMA", map[string]any{"confirmed": true}, 422, nil)
	var after security.Versions
	c.json("GET", "/b/versions", nil, 200, &after)
	if after.Schema != versions.Schema {
		t.Fatal("failed reload advanced snapshot")
	}
}

func TestDirectory_SharedMasterMultiHopAndLogicalFilter(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	sub := c.create("sys_subsystem", map[string]any{"name": "B_R3_SCOPE"})
	category := c.create("sys_tablecategory", map[string]any{"name": "B_R3_CAT", "sys_subsystem_id": number(sub)})
	var oldTabs, oldScope []byte
	var oldDirectory int64
	var existed bool
	_ = c.db.QueryRow(ctx, "select exists(select 1 from b_groupperm where group_id=1 and sys_directory_id=110205)").Scan(&existed)
	if !existed {
		execSQL(t, c, "insert into b_groupperm(group_id,sys_directory_id,permission) values(1,110205,3)")
		t.Cleanup(func() { execSQL(t, c, "delete from b_groupperm where group_id=1 and sys_directory_id=110205") })
	}
	if err := c.db.QueryRow(ctx, "select xhsky_tabs from sys_table where id=14443").Scan(&oldTabs); err != nil {
		t.Fatal(err)
	}
	if err := c.db.QueryRow(ctx, "select sys_directory_id from sys_table where id=10010").Scan(&oldDirectory); err != nil {
		t.Fatal(err)
	}
	if err := c.db.QueryRow(ctx, "select sqlfilter from b_groupperm where group_id=1 and sys_directory_id=110205").Scan(&oldScope); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		execSQL(t, c, "update sys_table set sys_directory_id=$1 where id=10010", oldDirectory)
		execSQL(t, c, "update sys_table set xhsky_tabs=$1 where id=14443", oldTabs)
		execSQL(t, c, "update b_groupperm set sqlfilter=$1 where group_id=1 and sys_directory_id=110205", oldScope)
	})
	execSQL(t, c, `update sys_table set xhsky_tabs='[{"table":"sys_tablecategory","foreign_key":"sys_subsystem_id"}]' where id=14443`)
	var catTabs []byte
	if err := c.db.QueryRow(ctx, "select xhsky_tabs from sys_table where id=10011").Scan(&catTabs); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { execSQL(t, c, "update sys_table set xhsky_tabs=$1 where id=10011", catTabs) })
	execSQL(t, c, `update sys_table set xhsky_tabs='[{"table":"sys_table","foreign_key":"sys_tablecategory_id"}]' where id=10011`)
	tableID := number(c.create("sys_table", map[string]any{
		"name": "b_r3_scope_record", "description": "范围记录", "mask": "Q", "sys_tablecategory_id": number(category),
	}))
	execSQL(t, c, "create table public.b_r3_scope_record (sys_client_id bigint, sys_org_id bigint)")
	t.Cleanup(func() { execSQL(t, c, "drop table public.b_r3_scope_record") })
	execSQL(t, c, "update sys_table set isactive='N' where id=$1", tableID)
	execSQL(t, c, "update sys_table set sys_directory_id=110205 where id=10010")
	execSQL(t, c, `update b_groupperm set sqlfilter='{"kind":"predicate","field":"name","op":"eq","values":["B_R3_SCOPE"]}'
 where group_id=1 and sys_directory_id=110205`)
	var data struct {
		Rows []map[string]any `json:"rows"`
	}
	c.json("GET", "/data/sys_table", nil, 200, &data)
	if len(data.Rows) != 1 || number(data.Rows[0]["id"]) != tableID {
		t.Fatal("master range did not reach grandchild", data)
	}
	c.json("GET", "/data/sys_table/10010", nil, 404, nil)
	// An intermediate logical filter also constrains the mapping.
	var oldFilter *string
	if err := c.db.QueryRow(ctx, "select filter from sys_table where id=10011").Scan(&oldFilter); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { execSQL(t, c, "update sys_table set filter=$1 where id=10011", oldFilter) })
	execSQL(t, c, `update sys_table set filter='{"kind":"false"}' where id=10011`)
	c.json("GET", "/data/sys_table", nil, 200, &data)
	if len(data.Rows) != 0 {
		t.Fatal("intermediate logical filter ignored", data)
	}
}

func TestNavigation_ConfigConsumptionAndEmptyGroups(t *testing.T) {
	c := newAPITest(t)
	// Navigation fixtures belong to this test, never to development seeds.
	var empty struct {
		ID int64 `json:"id"`
	}
	c.json("POST", "/data/sys_accordion", map[string]any{
		"name": "B R3 empty navigation test", "sys_tablecategory_id": 100, "orderno": "1",
	}, 201, &empty)
	t.Cleanup(func() { execSQL(t, c, "delete from sys_accordion where id=$1", empty.ID) })
	// 使用本用例自建的业务子系统来改名与停用：系统管理子系统 1 承载系统表单、报表分析子系统 3 承载报表导航、
	// 客户关系子系统承载关系授权，停用它们会使发布校验失效。
	ctx := context.Background()
	var sub, subCategory int64
	if err := c.db.QueryRow(ctx, "insert into sys_subsystem(name,orderno,isactive) values('B R3 业务子系统',998,'Y') returning id").Scan(&sub); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { execSQL(t, c, "delete from sys_subsystem where id=$1", sub) })
	if err := c.db.QueryRow(ctx, "insert into sys_tablecategory(name,sys_subsystem_id,isactive) values('B R3 业务类别',$1,'Y') returning id", sub).Scan(&subCategory); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { execSQL(t, c, "delete from sys_tablecategory where id=$1", subCategory) })
	var subAccordion struct {
		ID int64 `json:"id"`
	}
	c.json("POST", "/data/sys_accordion", map[string]any{
		"name": "B R3 business empty navigation test", "sys_tablecategory_id": subCategory, "orderno": "1",
	}, 201, &subAccordion)
	t.Cleanup(func() { execSQL(t, c, "delete from sys_accordion where id=$1", subAccordion.ID) })
	execSQL(t, c, "update sys_subsystem set name='B R3 模块',orderno=999 where id=$1", sub)
	var nav struct {
		Modules    []map[string]any `json:"modules"`
		Accordions []map[string]any `json:"accordions"`
	}
	c.json("GET", "/b/navigation", nil, 200, &nav)
	// 客户关系, 报表分析, 系统管理 and this test's own module (智能办公 has no menus since 工作流 moved, 报表中心 was cancelled).
	if len(nav.Modules) != 4 || nav.Modules[len(nav.Modules)-1]["name"] != "B R3 模块" {
		t.Fatal(nav.Modules)
	}
	if len(nav.Accordions) == 0 {
		t.Fatal("empty configured accordion missing")
	}
	accordionID := str(number(nav.Accordions[0]["id"]))
	c.json("PATCH", "/data/sys_accordion/"+accordionID, map[string]any{"orderno": "invalid"}, 422, nil)
	var oldAccordionOrder *string
	if err := c.db.QueryRow(ctx, "select orderno from sys_accordion where id=$1", accordionID).Scan(&oldAccordionOrder); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		execSQL(t, c, "update sys_accordion set orderno=$1 where id=$2", oldAccordionOrder, accordionID)
	})
	execSQL(t, c, "update sys_accordion set orderno='legacy invalid' where id=$1", accordionID)
	c.json("GET", "/b/navigation", nil, 200, &nav)
	for _, item := range nav.Accordions {
		if str(number(item["id"])) == accordionID && number(item["order"]) != 0 {
			t.Fatal("invalid legacy order has no deterministic fallback", item)
		}
	}
	execSQL(t, c, "update sys_subsystem set isactive='N' where id=$1", sub)
	var menu []map[string]any
	c.json("GET", "/menu", nil, 200, &menu)
	for _, item := range menu {
		if int64(number(item["module"])) == sub {
			t.Fatal("disabled module still navigable")
		}
	}
	c.json("GET", "/b/navigation", nil, 200, &nav)
	for _, m := range nav.Modules {
		if int64(number(m["id"])) == sub {
			t.Fatal("disabled module still visible")
		}
	}
}
