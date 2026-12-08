package app

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"xh-sky/server/internal/listops"
)

func TestLogicalStorageAndSecurity(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, e := c.db.Exec(ctx, sql, args...); e != nil {
			t.Fatal(e)
		}
	}
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, `delete from b_groupperm where sys_directory_id in(971020,971220);
 update sys_table set filter=null,mask='AMDQ' where id=971000;
 update sys_column set mask='1111111111',modifiable='Y',coltype='VARCHAR2(128)',props=null where id=971002;
 update sys_column set nullable='Y',defaultvalue=null,props=null where id=971008;`)
	})
	var m Model
	c.json("GET", "/meta/q4_test_tree_east", nil, 200, &m)
	if m.RealTable != "q4_test_tree_node" || m.Label != "东区逻辑树" || m.field("private_note") != nil || m.field("name").Label != "东区名称" {
		t.Fatalf("logical model %+v", m)
	}
	var data struct {
		Rows  []map[string]any `json:"rows"`
		Total int              `json:"total"`
	}
	data.Rows = nil
	c.json("GET", "/data/q4_test_tree_east?tree=1", nil, 200, &data)
	if data.Total != 6 {
		t.Fatalf("logical filter count %+v", data)
	}
	for _, r := range data.Rows {
		if r["region"] != "EAST" {
			t.Fatal(r)
		}
	}
	c.json("GET", "/data/q4_test_tree_east/971105", nil, 404, nil)
	c.json("PATCH", "/data/q4_test_tree_east/971105", map[string]any{"name": "must not change"}, 403, nil)
	c.json("DELETE", "/data/q4_test_tree_east/971105", nil, 403, nil)
	c.json("POST", "/data/q4_test_tree_east", map[string]any{"name": "BB2-bad", "private_note": "injected"}, 403, nil)
	id := c.create("q4_test_tree_east", map[string]any{"name": "BB2-created"})
	var name, region string
	var count int
	if e := c.db.QueryRow(ctx, "select name,region,callback_count from q4_test_tree_node where id=$1", id).Scan(&name, &region, &count); e != nil {
		t.Fatal(e)
	}
	if name != "BB2-created" || region != "EAST" || count != 1 {
		t.Fatalf("real storage/callback: %s %s %d", name, region, count)
	}
	c.json("PATCH", "/data/q4_test_tree_east/"+id, map[string]any{"name": "BB2-updated"}, 200, nil)
	c.json("PATCH", "/data/q4_test_tree_east/"+id, map[string]any{"region": "NORTH"}, 403, nil)
	c.json("POST", "/data/q4_test_tree_east", map[string]any{"name": "BB2-outside", "region": "NORTH"}, 403, nil)
	c.json("POST", "/data/q4_test_tree_east", map[string]any{"name": "拒绝保存"}, 422, nil)
	if e := c.db.QueryRow(ctx, "select name,region,callback_count from q4_test_tree_node where id=$1", id).Scan(&name, &region, &count); e != nil {
		t.Fatal(e)
	}
	if name != "BB2-updated" || region != "EAST" || count != 2 {
		t.Fatal("failed writes were not rolled back")
	}
	var leaked int
	c.db.QueryRow(ctx, "select count(*) from q4_test_tree_node where name in('BB2-outside','拒绝保存')").Scan(&leaked)
	if leaked != 0 {
		t.Fatal("failed create persisted")
	}
	// Real rules cannot be weakened by changing a logical field or omitting a field.
	exec("update sys_column set coltype='VARCHAR2(4)' where id=971002")
	c.json("PATCH", "/data/q4_test_tree_east/"+id, map[string]any{"name": "too-long"}, 422, nil)
	exec("update sys_column set coltype='VARCHAR2(128)',mask='1010111111',modifiable='N' where id=971002")
	c.json("PATCH", "/data/q4_test_tree_east/"+id, map[string]any{"name": "denied"}, 422, nil)
	exec("update sys_column set mask='1111111111',modifiable='Y',props='{\"sgrade\":999}' where id=971002")
	m = Model{}
	c.json("GET", "/meta/q4_test_tree_east", nil, 200, &m)
	if m.field("name") != nil {
		t.Fatal("real grade bypass")
	}
	var hiddenRow map[string]any
	c.json("GET", "/data/q4_test_tree_east/"+id, nil, 200, &hiddenRow)
	if _, ok := hiddenRow["name"]; ok {
		t.Fatal("real grade leaked through logical row")
	}
	exec("update sys_column set props=null where id=971002")
	exec("update sys_column set nullable='N',defaultvalue='private-default',props='{\"sgrade\":999}' where id=971008")
	withDefault := c.create("q4_test_tree_east", map[string]any{"name": "BB2-default"})
	var hidden string
	c.db.QueryRow(ctx, "select private_note from q4_test_tree_node where id=$1", withDefault).Scan(&hidden)
	if hidden != "private-default" {
		t.Fatal("real hidden default omitted")
	}
	exec("update sys_column set defaultvalue=null where id=971008")
	c.json("POST", "/data/q4_test_tree_east", map[string]any{"name": "BB2-required"}, 422, nil)
	exec("update sys_column set nullable='Y',props=null where id=971008")
	// Both logical and real scopes, including tenant boundaries on omitted fields.
	exec(`insert into b_groupperm(group_id,sys_directory_id,permission,sqlfilter,fkfilters)
 values(1,971020,31,'{"kind":"predicate","field":"id","op":"eq","values":[971102]}','[]'),
 (1,971220,31,'{"kind":"true"}','[]')`)
	data.Rows = nil
	c.json("GET", "/data/q4_test_tree_east?tree=1", nil, 200, &data)
	if data.Total != 1 || number(data.Rows[0]["id"]) != 971102 {
		t.Fatalf("real scope bypass %+v", data)
	}
	if _, ok := data.Rows[0]["parent_id"]; ok {
		t.Fatal("hidden parent id leaked")
	}
	c.json("GET", "/references/971200", nil, 200, &data.Rows)
	if len(data.Rows) != 1 {
		t.Fatal("reference scope bypass")
	}
	c.json("GET", "/data/q4_test_tree_east?filter="+url.QueryEscape(`{"id":971105}`), nil, 200, &data)
	if data.Total != 0 {
		t.Fatal("request filter replaced policy")
	}
	c.json("PATCH", "/data/q4_test_tree_east/"+id, map[string]any{"name": "out-of-scope"}, 403, nil)
	c.json("POST", "/data/q4_test_tree_east", map[string]any{"name": "BB2-out-of-scope"}, 403, nil)
	exec("update b_groupperm set permission=0 where sys_directory_id=971020")
	c.json("GET", "/data/q4_test_tree_east", nil, 403, nil)
	data.Rows = nil
	c.json("GET", "/references/971200", nil, 200, &data.Rows)
	if len(data.Rows) != 0 {
		t.Fatal("denied real table leaked reference options")
	}
	var menu []map[string]any
	c.json("GET", "/menu", nil, 200, &menu)
	for _, item := range menu {
		if item["table"] == "q4_test_tree_east" {
			t.Fatal("logical menu bypass")
		}
	}
	exec("delete from b_groupperm where sys_directory_id in(971020,971220)")
	exec("update q4_test_tree_node set sys_client_id=9876 where id=$1", id)
	c.json("GET", "/data/q4_test_tree_east/"+id, nil, 404, nil)
	exec("update q4_test_tree_node set sys_client_id=null where id=$1", id)
	exec(`update sys_table set filter='{"kind":"predicate","field":"id","op":"eq","values":[971104]}' where id=971000`)
	c.json("GET", "/data/q4_test_tree_east", nil, 200, &data)
	if data.Total != 0 {
		t.Fatal("real FILTER bypass")
	}
	exec("update sys_table set filter=null where id=971000")
	// Compiled publication cannot be changed by configuration; cycles cannot recurse in callbacks.
	for _, patch := range []map[string]any{{"realtable_id": nil}, {"realtable_id": 10010}, {"realtable_id": 971200}} {
		c.json("PATCH", "/data/sys_table/971200", patch, 422, nil)
	}
	// Batch edits and copies reuse the same validation/physical version/real storage path.
	plan := c.plan("q4_test_tree_east", "selected", listops.PrepareRequest{Query: listops.Query{IDs: []string{id}}})
	result := c.execute(plan, listops.ExecuteRequest{Key: "bb2-selected-001", Rows: []map[string]any{{"name": "BB2-batch"}}})
	if result.Succeeded != 1 {
		t.Fatalf("batch %+v", result)
	}
	copyPlan := c.plan("q4_test_tree_east", "copy", listops.PrepareRequest{Query: listops.Query{IDs: []string{id}}})
	draft := copyPlan.Rows[0].Draft
	draft["name"] = "BB2-copy"
	copied := c.execute(copyPlan, listops.ExecuteRequest{Key: "bb2-copy-001", Rows: []map[string]any{draft}})
	if copied.Succeeded != 1 {
		t.Fatalf("copy %+v", copied)
	}
	c.cleanup("q4_test_tree_east", copied.Rows[0].ID)
	// Changing the real policy after preview is checked on execute, not trusted from the plan.
	blocked := c.plan("q4_test_tree_east", "selected", listops.PrepareRequest{Query: listops.Query{IDs: []string{id}}})
	exec("update sys_table set mask='Q' where id=971000")
	response := c.send("POST", "/a/operations/"+blocked.ID+"/execute",
		listops.ExecuteRequest{Key: "bb2-revoked-001", Rows: []map[string]any{{"name": "BB2-denied"}}})
	if response.Code == 200 && !strings.Contains(response.Body.String(), `"succeeded":0`) {
		t.Fatal(response.Body.String())
	}
	exec("update sys_table set mask='AMDQ' where id=971000")
	c.json("DELETE", "/data/q4_test_tree_east/"+id, nil, 200, nil)
	var exists bool
	c.db.QueryRow(ctx, "select exists(select 1 from q4_test_tree_node where id=$1)", id).Scan(&exists)
	if exists {
		t.Fatal(fmt.Sprint("logical delete left real row ", id))
	}
}
