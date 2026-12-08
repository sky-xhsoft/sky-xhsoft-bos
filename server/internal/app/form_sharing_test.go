package app

import (
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/listops"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/published"
	"xh-sky/server/internal/testutil"
)

func TestSelfServiceSharedForm(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	ctx := context.Background()
	const name = "u1_shared_visits"
	id := c.create("sys_table", map[string]any{"name": name, "description": "共享表", "sys_tablecategory_id": 100, "mask": "AMDQ",
		"props": `{"cross_tenant_shared":true,"layout":"initial"}`})
	execSQL(t, c, "update sys_table set isactive='N' where id=$1", id)
	publishMetadata(t, c)
	execSQL(t, c, "update sys_table set isactive='Y' where id=$1", id)
	path := "/forms/" + id + "/table-sql"
	var state formSQLState
	set := func(shared bool, code int) {
		t.Helper()
		c.json("POST", path+"/sharing", map[string]bool{"cross_tenant_shared": shared}, code, &state)
	}
	column := func(key string) string {
		t.Helper()
		var cid string
		if err := c.db.QueryRow(ctx, "select id::text from sys_column where sys_table_id=$1 and lower(dbname)=$2", id, key).Scan(&cid); err != nil {
			t.Fatal(err)
		}
		return "/data/sys_column/" + cid
	}
	tenant, org := column("sys_client_id"), column("sys_org_id")
	c.json("GET", path, nil, 200, &state)
	if state.Sharing == nil || state.Sharing.Shared || !state.Sharing.CanEdit {
		t.Fatal(state.Sharing)
	}
	c.json("DELETE", tenant, nil, 422, nil)
	c.json("PATCH", org, map[string]string{"isactive": "N"}, 422, nil)
	execSQL(t, c, "delete from b_security_admin where user_id=1")
	t.Cleanup(func() { execSQL(t, c, "insert into b_security_admin(user_id) values(1) on conflict do nothing") })
	set(true, 403)
	c.json("PATCH", "/data/sys_table/"+id, map[string]string{"props": `{"cross_tenant_shared":true}`}, 403, nil)
	execSQL(t, c, "insert into b_security_admin(user_id) values(1)")
	set(true, 200)
	c.json("PATCH", "/data/sys_table/"+id, map[string]string{"props": `{"layout":"changed"}`}, 200, nil)
	c.json("GET", path, nil, 200, &state)
	if !state.Sharing.Shared {
		t.Fatal("stale props cleared sharing")
	}
	set(false, 200)
	c.json("PATCH", "/data/sys_table/"+id, map[string]string{"props": `{"cross_tenant_shared":true,"layout":"wide"}`}, 200, nil)
	c.json("GET", path, nil, 200, &state)
	if state.Sharing.Shared {
		t.Fatal("stale props re-enabled sharing")
	}
	c.json("DELETE", org, nil, 422, nil)
	set(true, 200)
	if state.Sharing == nil || !state.Sharing.Shared || !state.Sharing.CanEdit {
		t.Fatal(state.Sharing)
	}
	var kept string
	if err := c.db.QueryRow(ctx, "select props::jsonb->>'layout' from sys_table where id=$1", id).Scan(&kept); err != nil || kept != "wide" {
		t.Fatal(kept, err)
	}
	for _, p := range []string{tenant, org} {
		c.json("DELETE", p, nil, 200, nil)
	}
	c.json("POST", path+"/generate", map[string]string{"source": "R"}, 200, &state)
	if !state.CanExecute || strings.Contains(state.SQL, `"sys_client_id"`) || strings.Contains(state.SQL, `"sys_org_id"`) {
		t.Fatal(state)
	}
	c.json("POST", path+"/execute", map[string]string{"sql_create": state.SQL}, 200, &state)
	t.Cleanup(func() { execSQL(t, c, "drop table "+sqlTableName(name)) })
	const privateName = "u1_private_visits"
	privateID := c.create("sys_table", map[string]any{"name": privateName, "description": "隔离表", "sys_tablecategory_id": 100, "mask": "AMDQ"})
	privatePath := "/forms/" + privateID + "/table-sql"
	var private formSQLState
	c.json("POST", privatePath+"/generate", map[string]string{"source": "R"}, 200, &private)
	c.json("POST", privatePath+"/execute", map[string]string{"sql_create": private.SQL}, 200, nil)
	t.Cleanup(func() { execSQL(t, c, "drop table "+sqlTableName(privateName)) })

	var mask string
	if err := c.db.QueryRow(ctx, "select mask from sys_column where id=39737").Scan(&mask); err != nil {
		t.Fatal(err)
	}
	execSQL(t, c, "update sys_column set mask='1111111111' where id=39737")
	t.Cleanup(func() { execSQL(t, c, "update sys_column set mask=$1 where id=39737", mask) })
	c.json("POST", "/b/commands/RELOAD_SCHEMA", map[string]bool{"confirmed": true}, 200, nil)
	c.json("GET", path, nil, 200, &state)
	if state.Sharing == nil || !state.Sharing.Shared || state.Sharing.CanEdit || !state.Menu.Published {
		t.Fatal(state)
	}
	copyPlan := c.plan("sys_table", "copy", listops.PrepareRequest{Query: listops.Query{IDs: []string{id}}})
	if len(copyPlan.Rows) != 1 {
		t.Fatalf("expected one copy draft, got %d", len(copyPlan.Rows))
	}
	var props map[string]any
	if err := decodeTest([]byte(str(copyPlan.Rows[0].Draft["props"])), &props); err != nil || props["layout"] != "wide" {
		t.Fatal(props, err)
	}
	if _, ok := props[meta.SharedFormKey]; ok {
		t.Fatal("copy draft inherited sharing", props)
	}
	set(false, 409)
	c.json("POST", privatePath+"/sharing", map[string]bool{"cross_tenant_shared": true}, 409, nil)
	c.json("PATCH", "/data/sys_table/"+privateID, map[string]string{"props": `{"cross_tenant_shared":true}`}, 200, nil)
	c.json("PATCH", "/data/sys_table/"+id, map[string]string{"props": `{"layout":"new"}`}, 200, nil)
	c.json("PATCH", "/data/sys_table/"+id, map[string]string{"props": `{"cross_tenant_shared":true,"layout":"new"}`}, 200, nil)
	// The publication gate also checks the prior policy if a draft came from
	// outside the normal save path. Keep the original runtime version in use.
	execSQL(t, c, "update sys_table set props='{}' where id=$1", id)
	c.json("POST", path+"/generate", map[string]string{"source": "R"}, 422, nil)
	c.json("POST", path+"/execute", map[string]string{"sql_create": state.SQL}, 422, nil)
	rejected := c.send("POST", "/b/commands/RELOAD_SCHEMA", map[string]bool{"confirmed": true})
	if rejected.Code != 422 || !strings.Contains(rejected.Body.String(), "需要迁移") {
		t.Fatal(rejected.Code, rejected.Body.String())
	}
	execSQL(t, c, `update sys_table set props='{"cross_tenant_shared":true}' where id=$1`, id)
	var record map[string]any
	c.json("POST", "/data/"+name, map[string]any{}, 201, &record)
	c.json("GET", "/data/"+name+"/"+str(record["id"]), nil, 200, nil)

	// A separate tenant and group receive only read permission for the same
	// directory. Exercise the normal detail handler with that real subject.
	tx, err := c.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	reg, err := meta.TransactionRegistry(ctx, tx)
	if err != nil || !reg.CrossTenantShared(name) || reg.HasColumn(name, "sys_client_id") || reg.HasColumn(name, "sys_org_id") {
		t.Fatal("shared runtime policy", err)
	}
	// Batch updates and imports use these two gates for preview and execution.
	admin := httptest.NewRequestWithContext(context.WithValue(ctx, userKey, identity{ID: 1}), "POST", "/api/a/lists/sys_table", nil)
	kernel := listopsKernel{app: c.app, request: admin}
	edit := listops.Mutation{ID: id, Values: map[string]any{"props": "{}"}}
	if err = kernel.Validate(ctx, tx, "sys_table", edit); err != nil {
		t.Fatal("bulk preview", err)
	}
	if _, err = kernel.Write(ctx, tx, "sys_table", edit); err != nil {
		t.Fatal("bulk write", err)
	}
	var preserved bool
	if err = tx.QueryRow(ctx, "select (props::jsonb->>'cross_tenant_shared')::boolean from sys_table where id=$1", id).Scan(&preserved); err != nil || !preserved {
		t.Fatal("bulk write lost shared flag", err)
	}
	var uid, gid int64
	if err = tx.QueryRow(ctx, `insert into xhsky_user(username,display_name,password_hash,sys_client_id,sys_org_id)
		values('u1sharedreader','共享表读者','unused',998,null) returning id`).Scan(&uid); err != nil {
		t.Fatal(err)
	}
	if err = tx.QueryRow(ctx, "insert into xhsky_group(name,sys_client_id) values('U1 reader',998) returning id").Scan(&gid); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, "insert into xhsky_group_user(group_id,user_id) values($1,$2)", gid, uid); err != nil {
		t.Fatal(err)
	}
	rctx := context.WithValue(ctx, transactionKey{}, tx)
	rctx = context.WithValue(rctx, userKey, identity{ID: uid})
	r := httptest.NewRequestWithContext(rctx, "GET", fmt.Sprintf("/api/data/%s/%v", name, record["id"]), nil)
	r.SetPathValue("table", name)
	r.SetPathValue("id", str(record["id"]))
	if err = c.app.authorizeRecord(r, name, "Q", number(record["id"])); err == nil {
		t.Fatal("foreign subject without grant could read")
	}
	if _, err = tx.Exec(ctx, "insert into b_groupperm(group_id,sys_directory_id,permission) select $1,sys_directory_id,1 from sys_table where id=$2",
		gid, id); err != nil {
		t.Fatal(err)
	}
	if err = c.app.authorizeRecord(r, name, "Q", number(record["id"])); err != nil {
		t.Fatal("foreign subject with grant", err)
	}
	out := httptest.NewRecorder()
	if err = c.app.get(out, r); err != nil {
		t.Fatal(err)
	}
	var otherRecord map[string]any
	if err = decodeTest(out.Body.Bytes(), &otherRecord); err != nil || str(otherRecord["id"]) != str(record["id"]) {
		t.Fatal(otherRecord, err)
	}
}

func TestSelfServiceRestoreBoundaries(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	ctx := context.Background()
	const name = "u1_restore_boundaries"
	id := c.create("sys_table", map[string]any{"name": name, "description": "恢复隔离字段", "sys_tablecategory_id": 100, "mask": "AMDQ"})
	path := "/forms/" + id + "/table-sql"
	var state formSQLState
	set := func(shared bool) {
		t.Helper()
		c.json("POST", path+"/sharing", map[string]bool{"cross_tenant_shared": shared}, 200, &state)
	}
	definitions := func() string {
		t.Helper()
		var result string
		err := c.db.QueryRow(ctx, `select jsonb_object_agg(c.dbname,to_jsonb(c)-array['id','creationdate','modifieddate','ownerid','modifierid'])::text
			from public.sys_column c where c.sys_table_id=$1 and lower(c.dbname) in ('sys_client_id','sys_org_id')`, id).Scan(&result)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	original := definitions()
	var tenant, org string
	if err := c.db.QueryRow(ctx, `select max(id) filter(where lower(dbname)='sys_client_id')::text,
		max(id) filter(where lower(dbname)='sys_org_id')::text from sys_column where sys_table_id=$1`, id).Scan(&tenant, &org); err != nil {
		t.Fatal(err)
	}
	set(true)
	execSQL(t, c, "update sys_column set isactive='N' where id=$1", tenant)
	set(false)
	var active string
	if err := c.db.QueryRow(ctx, "select isactive from sys_column where id=$1", tenant).Scan(&active); err != nil || active != "Y" {
		t.Fatal("disabled field was not restored in place", active, err)
	}
	set(true)
	c.json("DELETE", "/data/sys_column/"+tenant, nil, 200, nil)
	c.json("DELETE", "/data/sys_column/"+org, nil, 200, nil)
	c.json("POST", path+"/generate", map[string]string{"source": "R"}, 200, &state)
	c.json("POST", path+"/execute", map[string]string{"sql_create": state.SQL}, 200, &state)
	t.Cleanup(func() { execSQL(t, c, "drop table "+sqlTableName(name)) })
	// Reject just this fixture's second restored definition. The first definition
	// and the flag must roll back along with it.
	execSQL(t, c, "alter table public.sys_column add constraint u1_restore_failure check (name <> 'U1_RESTORE_BOUNDARIES.SYS_ORG_ID') not valid")
	t.Cleanup(func() { execSQL(t, c, "alter table public.sys_column drop constraint if exists u1_restore_failure") })
	rejected := c.send("POST", path+"/sharing", map[string]bool{"cross_tenant_shared": false})
	if rejected.Code < 400 {
		t.Fatalf("restore failure returned %d", rejected.Code)
	}
	c.json("GET", path, nil, 200, &state)
	var count int
	if err := c.db.QueryRow(ctx, "select count(*) from sys_column where sys_table_id=$1 and lower(dbname) in ('sys_client_id','sys_org_id')",
		id).Scan(&count); err != nil || count != 0 || !state.Sharing.Shared {
		t.Fatal("partial cancellation", count, state.Sharing, err)
	}
	execSQL(t, c, "alter table public.sys_column drop constraint u1_restore_failure")
	set(false)
	if state.Sharing.Shared || len(state.Fields) != 2 || !state.CanGenerate || state.Menu.PhysicalReady {
		t.Fatal(state)
	}
	if restored := definitions(); restored != original {
		t.Fatalf("restored definitions differ\noriginal %s\nrestored %s", original, restored)
	}
	c.json("POST", path+"/generate", map[string]string{"source": "R"}, 200, &state)
	if !state.CanExecute || !strings.Contains(state.SQL, `ADD COLUMN "sys_org_id"`) || !strings.Contains(state.SQL, `ADD COLUMN "sys_client_id"`) {
		t.Fatal(state.SQL)
	}
	c.json("POST", path+"/execute", map[string]string{"sql_create": state.SQL}, 200, &state)
	if !state.Menu.PhysicalReady || len(state.Fields) != 0 {
		t.Fatal(state)
	}
	c.json("POST", "/b/commands/RELOAD_SCHEMA", map[string]bool{"confirmed": true}, 200, nil)
}

func TestSelfServiceSharingSurvivesDraftDeletion(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	tx, err := c.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	// Use a small valid inactive draft. Keeping both physical and declared
	// isolation columns allows publication with either flag absent the ID lock.
	const name = "u1_restored_draft"
	exec("create table public.u1_restored_draft(id bigint primary key,sys_org_id bigint,sys_client_id bigint)")
	var id int64
	if err = tx.QueryRow(ctx, `insert into public.sys_table(name,description,sys_tablecategory_id,isactive,mask)
	values($1,'恢复同 ID',100,'N','Q') returning id`, name).Scan(&id); err != nil {
		t.Fatal(err)
	}
	addColumns := func() {
		t.Helper()
		exec(`insert into public.sys_column(sys_table_id,dbname,isactive,coltype,mask)
		select $1,k,'Y','number(10)','0000000000' from unnest(array['ID','SYS_ORG_ID','SYS_CLIENT_ID']) k`, id)
	}
	addColumns()
	first, err := published.Publish(ctx, tx, nil, "u1-history")
	if err != nil {
		t.Fatal(err)
	}
	exec("delete from public.sys_column where sys_table_id=$1", id)
	exec("delete from public.sys_table where id=$1", id)
	if _, err = published.Publish(ctx, tx, nil, "u1-removed"); err != nil {
		t.Fatal(err)
	}
	// Recreate the pre-1017 upgrade case inside this rollback-only test.
	// Only an older snapshot contains the deleted ID.
	var original bool
	if err = tx.QueryRow(ctx, "select cross_tenant_shared from public.xhsky_form_sharing_history where sys_table_id=$1",
		id).Scan(&original); err != nil || original {
		t.Fatal("first publication policy", original, err)
	}
	migration, err := os.ReadFile("../../migrations/1017_form_sharing_history.sql")
	if err != nil {
		t.Fatal(err)
	}
	exec("alter table public.xhsky_form_sharing_history rename to u1_before_sharing_backfill")
	exec(testutil.CurrentSchemaSQL(string(migration)))
	// Simulate expiry of the only snapshot containing this ID.
	exec("delete from public.xhsky_meta_published where version=$1", first.Version)
	exec(`insert into public.sys_table(id,name,description,sys_tablecategory_id,isactive,mask,props)
	values($1,$2,'恢复同 ID',100,'N','Q','{"cross_tenant_shared":true}')`, id, name)
	addColumns()
	if err = catalog.ValidateSave(ctx, tx, 1, "sys_table", id, map[string]any{"description": "恢复后修改"}); err == nil || !strings.Contains(err.Error(), "需要迁移") {
		t.Fatal("ordinary save on restored draft", err)
	}
	plan, err := planFormSQL(ctx, tx, id)
	if err != nil || plan.sharing == nil || plan.sharing.Published == nil || *plan.sharing.Published || !strings.Contains(plan.invalid, "需要迁移") {
		t.Fatal(plan, err)
	}
	if _, err = published.Publish(ctx, tx, nil, "u1-restored"); err == nil || !strings.Contains(err.Error(), "需要迁移") {
		t.Fatal("publish changed policy after restoring ID", err)
	}
	exec("update public.sys_table set props='{}' where id=$1", id)
	if _, err = published.Publish(ctx, tx, nil, "u1-restored-original"); err != nil {
		t.Fatal(err)
	}
}
