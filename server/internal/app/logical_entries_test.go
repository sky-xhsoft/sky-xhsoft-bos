package app

import (
	"context"
	"fmt"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/listops"
)

func TestLogicalExportChildrenAndCallbackBoundary(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := c.db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
		publishMetadata(t, c)
	}
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, `delete from b_groupperm where sys_directory_id in(971020,971220);
 delete from sys_refbytable where id=971240;
 update sys_column set summethod=null where id=971205;
 update sys_column set displaytype=null where id=971203;
 update sys_table set has_trig_am='N',trig_am=null where id=971200;
 delete from xhsky_lifecycle_legacy where form_id=971200 and event='AM' and program='BB_LOGICAL_OVERRIDE';
 delete from xhsky_legacy.callback where name='BB_LOGICAL_OVERRIDE';
 drop function if exists xhsky_legacy.bb_logical_override(bigint)`)
	})
	exec(`insert into b_groupperm(group_id,sys_directory_id,permission,sqlfilter,fkfilters)
 values(1,971020,31,'{"kind":"predicate","field":"id","op":"eq","values":[971102]}','[]'),
 (1,971220,31,'{"kind":"true"}','[]');
 update sys_column set summethod='sum' where id=971205`)
	var result struct {
		Total    int
		Rows     []map[string]any
		Subtotal map[string]any
	}
	c.json("GET", "/data/q4_test_tree_east?subtotal=1", nil, 200, &result)
	if result.Total != 1 || fmt.Sprint(result.Subtotal["orderno"]) != fmt.Sprint(result.Rows[0]["orderno"]) {
		t.Fatalf("aggregate scope bypass %+v", result)
	}
	r := httptest.NewRequest("GET", "/api/a", nil)
	r = r.WithContext(context.WithValue(ctx, userKey, identity{ID: 1, Name: "admin"}))
	engine := c.app.listopsEngine(r)
	artifact, err := engine.Export(ctx, "q4_test_tree_east", listops.ExportRequest{
		Query: listops.Query{Scope: "result"}, Format: "csv", Columns: []string{"name"}, Filename: "BB_EAST_" + listops.NewID()[:8],
	})
	if err != nil {
		t.Fatal(err)
	}
	_, content, err := engine.Download(ctx, artifact.ID)
	if err != nil {
		t.Fatal(err)
	}
	sheet, err := listops.ParseFile("bb.csv", content, ',')
	if err != nil || len(sheet.Rows) != 2 || sheet.Rows[0][0] != "东区名称" || sheet.Rows[1][0] != "上海" {
		t.Fatalf("export scope/label: %+v %v", sheet, err)
	}
	exec("update b_groupperm set permission=3 where sys_directory_id=971020")
	// A file in the export directory stays the user's file; new exports need the export right.
	if _, err = engine.Export(ctx, "q4_test_tree_east", listops.ExportRequest{Query: listops.Query{Scope: "result"},
		Format: "csv", Columns: []string{"name"}, Filename: "BB_EAST_" + listops.NewID()[:8]}); err == nil {
		t.Fatal("real export revocation bypass")
	}
	exec("delete from b_groupperm where sys_directory_id in(971020,971220)")
	// The parent path and child tree query must both retain the logical filter.
	exec(`insert into sys_refbytable(id,sys_table_id,sys_refby_table_id,sys_refby_column_id,description,assoctype,isactive)
 values(971240,971200,971200,971203,'下级节点','n','Y')`)
	var m Model
	c.json("GET", "/meta/q4_test_tree_east", nil, 200, &m)
	if len(m.Tabs) != 1 || m.Tabs[0].Table != "q4_test_tree_east" {
		t.Fatal(m.Tabs)
	}
	result.Rows = nil
	c.json("GET", "/data/q4_test_tree_east?tree=1&parent_table=q4_test_tree_east&parent_id=971100", nil, 200, &result)
	if result.Total != 1 || number(result.Rows[0]["id"]) != 971101 {
		t.Fatalf("child filter bypass %+v", result)
	}
	c.json("GET", "/data/q4_test_tree_east?tree=1&parent_table=q4_test_tree_east&parent_id=971104", nil, 403, nil)
	child := c.create("q4_test_tree_east", map[string]any{"name": "BB-child"})
	c.json("PATCH", "/data/q4_test_tree_east/"+child, map[string]any{"parent_id": 971101}, 200, nil)
	c.json("PATCH", "/data/q4_test_tree_east/"+child+"?parent_table=q4_test_tree_east&parent_id=971101", map[string]any{"name": "BB-child-edited"}, 200, nil)
	// Simulate a registered callback changing the row's scope; the final check rolls back everything.
	c.app.MutationHook = func(_ context.Context, tx pgx.Tx, event MutationEvent) error {
		if event.Table == "q4_test_tree_east" && event.Stage == "AM" {
			_, err := tx.Exec(ctx, "update q4_test_tree_node set region='NORTH' where id=$1", event.ID)
			return err
		}
		return nil
	}
	c.json("PATCH", "/data/q4_test_tree_east/"+child, map[string]any{"name": "callback-scope-escape"}, 403, nil)
	c.app.MutationHook = nil
	var saved map[string]any
	c.json("GET", "/data/q4_test_tree_east/"+child, nil, 200, &saved)
	if saved["name"] != "BB-child-edited" || saved["region"] != "EAST" {
		t.Fatal("callback boundary rollback", saved)
	}
	// Metadata validation rejects unregistered callbacks before they can run.
	if _, err := c.db.Exec(ctx, "update sys_table set has_trig_am='Y',trig_am='BB_UNREGISTERED' where id=971200"); err == nil {
		t.Fatal("unregistered logical callback accepted")
	}
	exec(`create function xhsky_legacy.bb_logical_override(p_id bigint) returns void language sql
 set search_path=pg_catalog,public as 'update q4_test_tree_node set callback_count=callback_count+10 where id=p_id';
 insert into xhsky_legacy.callback(name,fn,source_lines,source_sha256,note)
 values('BB_LOGICAL_OVERRIDE','bb_logical_override','test','test','controlled test fixture');
 insert into xhsky_lifecycle_legacy(form_id,form_name,event,program,output)
 values(971200,'q4_test_tree_east','AM','BB_LOGICAL_OVERRIDE','void');
 update sys_table set has_trig_am='Y',trig_am='BB_LOGICAL_OVERRIDE' where id=971200`)
	var before, after int
	if err := c.db.QueryRow(ctx, "select callback_count from q4_test_tree_node where id=$1", child).Scan(&before); err != nil {
		t.Fatal(err)
	}
	c.json("PATCH", "/data/q4_test_tree_east/"+child, map[string]any{"name": "BB-local-callback"}, 200, nil)
	if err := c.db.QueryRow(ctx, "select callback_count from q4_test_tree_node where id=$1", child).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after-before != 10 {
		t.Fatal("logical callback did not replace inherited callback", before, after)
	}
	// Runtime display configuration cannot enable a different multi-value storage model.
	exec("update sys_column set displaytype='popup-multi' where id=971203")
	c.json("GET", "/meta/q4_test_tree_east", nil, 422, nil)
	exec("update sys_column set displaytype=null where id=971203")
}
