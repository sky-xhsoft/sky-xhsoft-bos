package app

import (
	"bytes"
	"context"
	"net/http/httptest"
	"net/url"
	"testing"

	"xh-sky/server/internal/listops"
)

func m4Link(t *testing.T, c *apiTest, id, table int64, path, key string) {
	t.Helper()
	execSQL(t, c, `insert into sys_column(id,sys_table_id,dbname,description,coltype,mask,isactive,xhsky_source)
 values($1,$2,$3,$4,'VARCHAR2(80)','0010111111','Y',jsonb_build_object('physical',false,'key',$4::text))`, id, table, path, key)
	t.Cleanup(func() { execSQL(t, c, "delete from sys_column where id=$1", id) })
}

func TestReferenceCopyImportExport(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	r := httptest.NewRequest("GET", "/api/a", nil)
	r = r.WithContext(context.WithValue(ctx, userKey, identity{ID: 1}))
	engine := c.app.listopsEngine(r)
	m4Link(t, c, 119940, 10003, "SYS_TABLE_ID;SYS_TABLECATEGORY_ID;SYS_SUBSYSTEM_ID", "m4_subsystem")
	target := c.create("sys_table", map[string]any{"name": "m4_a_target", "description": "M4目标描述", "mask": "Q", "sys_tablecategory_id": 100})
	fixturePhysicalForm(t, c.db, "m4_a_target", "m4_field", "m4_import")
	id := c.create("sys_column", map[string]any{"sys_table_id": target, "dbname": "M4_FIELD", "description": "M4引用",
		"coltype": "VARCHAR2(80)", "mask": "1111111111", "show_comments": "N"})
	query := listops.Query{Scope: "selected", IDs: []string{id}}
	plan := c.plan("sys_column", "copy", listops.PrepareRequest{Query: query})
	if len(plan.Rows) != 1 || plan.Rows[0].Record.Values["m4_subsystem__label"] != "系统管理" ||
		plan.Rows[0].Record.Values["sys_table_id__label"] != "M4目标描述" {
		t.Fatalf("copy lost common reference projection: %+v", plan.Rows)
	}
	var exportPermission *int64
	if err := c.db.QueryRow(ctx, "select (select permission from b_groupperm where group_id=1 and sys_directory_id=110200)").
		Scan(&exportPermission); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if exportPermission == nil {
			execSQL(t, c, "delete from b_groupperm where group_id=1 and sys_directory_id=110200")
		} else {
			execSQL(t, c, "update b_groupperm set permission=$1 where group_id=1 and sys_directory_id=110200", *exportPermission)
		}
	})
	execSQL(t, c, `insert into b_groupperm(group_id,sys_directory_id,permission) values(1,110200,19)
 on conflict(group_id,sys_directory_id) do update set permission=b_groupperm.permission|16`)
	var artifact listops.Artifact
	c.json("POST", "/a/lists/sys_column/exports", listops.ExportRequest{Query: query, Format: "csv",
		Columns: []string{"sys_table_id", "m4_subsystem"}, Filename: "M4_LABELS_" + listops.NewID()[:8]}, 200, &artifact)
	download := c.send("GET", "/a/files/"+artifact.ID, nil)
	if download.Code != 200 || !bytes.Contains(download.Body.Bytes(), []byte("M4目标描述")) ||
		!bytes.Contains(download.Body.Bytes(), []byte("系统管理")) {
		t.Fatalf("export lost reference labels: %d %s", download.Code, download.Body.String())
	}
	var old *string
	// Find the source reference by name; do not rely on another module's column ID.
	var source int64
	if err := c.db.QueryRow(ctx, "select id,filter from sys_column where sys_table_id=10003 and dbname='SYS_TABLE_ID'").Scan(&source, &old); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { execSQL(t, c, "update sys_column set filter=$1 where id=$2", old, source) })
	execSQL(t, c, "update sys_column set filter='SYS_TABLE.NAME=''m4_a_target''' where id=$1", source)
	publishFixtureChanges(t, c)
	sheet := listops.Sheet{Name: "M4", Rows: [][]string{{"sys_table_id", "dbname", "description", "coltype", "mask", "show_comments"},
		{"m4_a_target", "M4_IMPORT", "导入引用", "VARCHAR2(80)", "1111111111", "N"},
		{"SYS_TABLE", "M4_DENIED", "被过滤引用", "VARCHAR2(80)", "1111111111", "N"},
		{"M4目标描述", "M4_DK", "不能按描述反查", "VARCHAR2(80)", "1111111111", "N"}}}
	imported, err := engine.PrepareImport(ctx, "sys_column", sheet, listops.ImportOptions{Mode: "create", Strategy: "per-row"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { execSQL(t, c, "delete from a_list_operation where id=$1", imported.ID) })
	if len(imported.Rows) != 3 || imported.Rows[0].Error != "" || imported.Rows[1].Error == "" || imported.Rows[2].Error == "" {
		t.Fatalf("import AK/filter/DK parity: %+v", imported.Rows)
	}
	out := c.execute(imported, listops.ExecuteRequest{Key: "m4-import-reference", SkipInvalid: true})
	if out.Succeeded != 1 || out.Skipped != 2 {
		t.Fatal(out)
	}
	var row map[string]any
	c.json("GET", "/data/sys_column/"+out.Rows[0].ID, nil, 200, &row)
	if row["m4_subsystem_label"] != "系统管理" || str(row["sys_table_id"]) != target {
		t.Fatal(row)
	}
}

func TestReferenceContextAndMultiHop(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	trigger := c.create("sys_trigger", map[string]any{"name": "M4_TRIGGER", "description": "M4定时器标签", "cron": "0 0 9 * * ?", "timezone": "UTC"})
	other := c.create("sys_trigger", map[string]any{"name": "M4_OTHER", "description": "M4另一定时器", "cron": "0 0 10 * * ?", "timezone": "UTC"})
	var source int64
	var old *string
	if err := c.db.QueryRow(ctx, "select id,filter from sys_column where sys_table_id=12237 and dbname='SYS_TRIGGER_ID'").Scan(&source, &old); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { execSQL(t, c, "update sys_column set filter=$1 where id=$2", old, source) })
	execSQL(t, c, "update sys_column set filter='SYS_TRIGGER.NAME=@SYS_PROCESSQUEUE.DESCRIPTION@' where id=$1", source)
	queue := c.create("sys_processqueue", map[string]any{"name": "M4_QUEUE", "description": "M4_TRIGGER", "proctype": "O",
		"max_procs": -1, "sys_trigger_id": map[string]any{"ak": "M4_TRIGGER"}})
	var refs []Ref
	path := "/references/12236?source_table=sys_processqueue&source_field=sys_trigger_id&record=" + url.QueryEscape(`{"description":"M4_TRIGGER"}`)
	c.json("GET", path+"&ak=M4_TRIGGER", nil, 200, &refs)
	if len(refs) != 1 || str(refs[0].ID) != trigger || refs[0].AK != "M4_TRIGGER" || refs[0].Label != "M4定时器标签" {
		t.Fatal(refs)
	}
	c.json("GET", path+"&id="+other, nil, 200, &refs)
	if len(refs) != 0 {
		t.Fatal("C ID lookup bypassed dynamic source filter", refs)
	}
	var row map[string]any
	c.json("GET", "/data/sys_processqueue/"+queue, nil, 200, &row)
	c.json("PATCH", "/data/sys_processqueue/"+queue, map[string]any{"version": row["version"], "sys_trigger_id__name": "M4_TRIGGER"}, 200, nil)
	c.json("GET", "/data/sys_processqueue/"+queue, nil, 200, &row)
	c.json("PATCH", "/data/sys_processqueue/"+queue, map[string]any{"version": row["version"], "sys_trigger_id__name": "M4_OTHER"}, 422, nil)
	c.json("PATCH", "/data/sys_processqueue/"+queue, map[string]any{"version": row["version"], "description": "M4_OTHER"}, 422, nil)
	c.json("GET", "/data/sys_processqueue/"+queue, nil, 200, &row)
	if row["description"] != "M4_TRIGGER" || row["sys_trigger_id_label"] != "M4定时器标签" {
		t.Fatal("retained reference validation did not roll back", row)
	}
	m4Link(t, c, 129941, 12239, "SYS_PROCESSQUEUE_ID;SYS_TRIGGER_ID;NAME", "m4_trigger_name")
	m4Link(t, c, 129942, 12239, "SYS_PROCESSQUEUE_ID;SYS_TRIGGER_ID", "m4_trigger_ref")
	execSQL(t, c, `insert into sys_pinstance(id,sys_client_id,sys_org_id,orderno,sys_processqueue_id,sys_process_id,sys_user_id,record_no,state,isactive)
 values(129940,1,1,1,$1,120252,1,'M4-INSTANCE','U','Y')`, queue)
	t.Cleanup(func() { execSQL(t, c, "delete from sys_pinstance where id=129940") })
	c.json("GET", "/data/sys_pinstance/129940", nil, 200, &row)
	if row["m4_trigger_name"] != "M4_TRIGGER" || row["m4_trigger_ref_label"] != "M4定时器标签" {
		t.Fatal("C instance bypassed shared chain compiler", row)
	}
	c.json("GET", "/references/12239?id=129940", nil, 200, &refs)
	if len(refs) != 1 || refs[0].Label != "M4-INSTANCE" {
		t.Fatal("C instance fallback label changed", refs)
	}
	var queueField, version int64
	var queueFilter *string
	if err := c.db.QueryRow(ctx, "select id,filter from sys_column where sys_table_id=12239 and dbname='SYS_PROCESSQUEUE_ID'").
		Scan(&queueField, &queueFilter); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { execSQL(t, c, "update sys_column set filter=$1 where id=$2", queueFilter, queueField) })
	execSQL(t, c, "update sys_column set filter='SYS_PROCESSQUEUE.NAME=@SYS_PINSTANCE.RECORD_NO@' where id=$1", queueField)
	publishFixtureChanges(t, c)
	if err := c.db.QueryRow(ctx, "select version from sys_process where id=120252").Scan(&version); err != nil {
		t.Fatal(err)
	}
	sub, err := c.app.System.ResolveSubject(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.app.System.CreateInstance(ctx, sub, 120252, number(queue), version, "wrong-queue", nil, "m4-invalid-instance"); err == nil {
		t.Fatal("C dedicated create-instance route bypassed dynamic reference validation")
	}
	created, err := c.app.System.CreateInstance(ctx, sub, 120252, number(queue), version, "M4_QUEUE", nil, "m4-valid-instance")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		execSQL(t, c, "delete from sys_pinstance_para where sys_pinstance_id=$1", created)
		execSQL(t, c, "delete from sys_pinstance where id=$1", created)
		execSQL(t, c, "delete from xhsky_c_request where key='m4-valid-instance'")
	})
	execSQL(t, c, "update sys_trigger set isactive='N' where id=$1", trigger)
	c.json("GET", "/data/sys_pinstance/129940", nil, 200, &row)
	if row["m4_trigger_ref_label"] != "M4定时器标签" {
		t.Fatal("historical references disappeared with candidate deactivation", row)
	}
	c.json("GET", path+"&ak=M4_TRIGGER", nil, 200, &refs)
	if len(refs) != 0 {
		t.Fatal("inactive candidate accepted", refs)
	}
}

func TestParameterAndWorkflowUseSharedSelfReferenceChain(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	var owner *int64
	if err := c.db.QueryRow(ctx, "select ownerid from xhsky_user where id=1").Scan(&owner); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { execSQL(t, c, "update xhsky_user set ownerid=$1 where id=1", owner) })
	execSQL(t, c, "update xhsky_user set ownerid=1 where id=1")
	parameter := c.create("sys_param", map[string]any{"name": "M4_SHARED_PARAM", "description": "M4参数", "valuetype": "S",
		"value": "text", "defaultvalue": "text", "parmtype": "B", "valuelist": "text", "description_dis": "text"})
	document := c.create("q4_test_document", map[string]any{"name": "M4_SHARED_DOCUMENT", "amount_cents": 100})
	for i, fixture := range []struct{ table, id string }{{"sys_param", parameter}, {"q4_test_document", document}} {
		var model Model
		c.json("GET", "/meta/"+fixture.table, nil, 200, &model)
		m4Link(t, c, int64(119945+i), model.ID, "OWNERID;OWNERID;NAME", "m4_owner_chain")
		var row map[string]any
		c.json("GET", "/data/"+fixture.table+"/"+fixture.id, nil, 200, &row)
		if row["m4_owner_chain"] != "admin" {
			t.Fatalf("%s did not use common self-reference chain: %v", fixture.table, row)
		}
	}
	var original *string
	if err := c.db.QueryRow(ctx, "select props from sys_column where sys_table_id=10085 and dbname='NAME'").Scan(&original); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		execSQL(t, c, "update sys_column set props=$1 where sys_table_id=10085 and dbname='NAME'", original)
	})
	execSQL(t, c, `update sys_column set props='{"sgrade":999}' where sys_table_id=10085 and dbname='NAME'`)
	for _, fixture := range []struct{ table, id string }{{"sys_param", parameter}, {"q4_test_document", document}} {
		var row map[string]any
		c.json("GET", "/data/"+fixture.table+"/"+fixture.id, nil, 200, &row)
		if _, leaked := row["m4_owner_chain"]; leaked {
			t.Fatalf("%s leaked a revoked terminal field", fixture.table)
		}
	}
}

func TestRuntimeAndLookupExactReferences(t *testing.T) {
	c := newAPITest(t)
	execSQL(t, c, "insert into xhsky_lookup(table_id,id,label) values(22061,129949,'M4精确历史引用')")
	t.Cleanup(func() { execSQL(t, c, "delete from xhsky_lookup where table_id=22061 and id=129949") })
	var refs []Ref
	c.json("GET", "/references/22061?id=129949&limit=1", nil, 200, &refs)
	if len(refs) != 1 || refs[0].ID != 129949 || refs[0].Label != "M4精确历史引用" {
		t.Fatal("lookup exact ID was ignored", refs)
	}
	c.json("GET", "/references/22061?id=129948&limit=1", nil, 200, &refs)
	if len(refs) != 0 {
		t.Fatal("lookup returned a different ID", refs)
	}
	// Runtime phases keep their explicit opinion/definition scope and use the
	// common phase projection (including its multi-hop parameter bindings).
	c.json("GET", "/references/12537?id=999999999&limit=1", nil, 200, &refs)
	if len(refs) != 0 {
		t.Fatal("runtime phase exact ID was ignored", refs)
	}
}
