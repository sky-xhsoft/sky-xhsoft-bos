package app

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/listops"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/published"
	"xh-sky/server/internal/security"
)

func TestPublicationBetweenPollAndPolicyLock(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	writer, err := c.db.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Release()
	const table = "a2_lock_form"
	publish := func(sql string) {
		t.Helper()
		tx, err := writer.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		if _, err = tx.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
		if _, err = published.Publish(ctx, tx, nil, "a2 lock fixture"); err != nil {
			t.Fatal(err)
		}
		if err = tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
	publish(`create table public.a2_lock_form(id bigint);
		insert into public.sys_table(id,name,description,isactive,mask,sys_tablecategory_id,xhsky_layouts)
		values(989741,'A2_LOCK_FORM','test','Y','Q',100,'[]');
		insert into public.sys_column(id,sys_table_id,dbname,isactive,mask) values(989741,989741,'ID','Y','0000000000')`)
	defer func() {
		publish(`delete from public.sys_column where sys_table_id=989741;
			delete from public.sys_table where id=989741; drop table public.a2_lock_form`)
		if err := meta.Load(ctx, c.db); err != nil {
			t.Error(err)
		}
	}()
	meta.MarkStale()
	if err = meta.Poll(ctx, c.db); err != nil {
		t.Fatal(err)
	}
	before := meta.Current()
	if !before.HasTable(table) || before.HasColumn(table, "sys_client_id") {
		t.Fatal("incorrect first publication")
	}
	// The publisher uses a dedicated connection. No listener or second request
	// poll can refresh the registry before the business transaction takes its lock.
	publish(`alter table public.a2_lock_form add column sys_client_id bigint,add column sys_org_id bigint;
		insert into public.sys_column(id,sys_table_id,dbname,isactive,mask,obtainmanner) values
		(989742,989741,'SYS_CLIENT_ID','Y','0000000000','object'),(989743,989741,'SYS_ORG_ID','Y','0000000000','object');
		insert into public.a2_lock_form values(1,41,42),(2,51,42),(3,41,52)`)
	if meta.Current() != before {
		t.Fatal("test requires the pre-publication process cache")
	}
	r := httptest.NewRequest("POST", "/api/a2-test", nil)
	r = r.WithContext(context.WithValue(r.Context(), userKey, identity{ID: 1}))
	r.AddCookie(c.cookie)
	err = c.app.withSnapshot(httptest.NewRecorder(), r, func(_ http.ResponseWriter, r *http.Request) error {
		tx := c.app.db(r.Context()).(pgx.Tx)
		reg, err := meta.TransactionRegistry(r.Context(), tx)
		if err != nil || reg.Version() <= before.Version() || !reg.HasColumn(table, "sys_org_id") {
			t.Fatalf("bound registry %v %v", reg, err)
		}
		child, err := tx.Begin(ctx)
		if err != nil {
			return err
		}
		defer child.Rollback(ctx)
		nested, err := meta.TransactionRegistry(ctx, child)
		if err != nil || nested != reg {
			t.Fatal("savepoint did not inherit registry", err)
		}
		if _, err = child.Exec(ctx, "update xhsky_user set sys_client_id=41,sys_org_id=42 where id=1"); err != nil {
			return err
		}
		sub, err := security.LoadSubject(ctx, child, 1)
		if err != nil {
			return err
		}
		yes := security.Scope{Kind: "true"}
		svc := security.Service{DB: child}
		where, args, err := svc.Where(ctx, sub, table, security.Decision{Allowed: true, RowScope: &yes, LogicalScope: yes}, 0)
		if err != nil {
			return err
		}
		var ids []int64
		if err = child.QueryRow(ctx, "select array_agg(id order by id) from public.a2_lock_form where "+where, args...).Scan(&ids); err != nil ||
			len(ids) != 1 || ids[0] != 1 {
			t.Fatalf("visible IDs %v, err %v", ids, err)
		}
		// Test the old SQL subquery independently of Where: its own FROM must be
		// scoped even when its enclosing SELECT has no tenant predicate.
		rule, err := security.LegacySQLScope(table, "id in (select id from a2_lock_form where id>0 or id<0)")
		if err != nil {
			return err
		}
		query, params, err := security.CompileScope(rule, table, table, sub, 0)
		if err != nil {
			return err
		}
		if err = child.QueryRow(ctx, "select array_agg(id order by id) from public.a2_lock_form where "+query, params...).Scan(&ids); err != nil ||
			len(ids) != 1 || ids[0] != 1 {
			t.Fatalf("subquery IDs %v, err %v", ids, err)
		}
		// Legacy conflicting rules never overwrite the trusted value, including a
		// hidden field. The savepoint rolls back the test-only identity change.
		model := &Model{Name: table, Fields: []Field{{Key: "sys_client_id", Physical: true, Type: "number", Obtain: "operate"}, {Key: "sys_org_id",
			Physical: true, Type: "number", Obtain: "sysdate"}}}
		values, err := c.app.prepareMutation(r, child, model, 0, nil, nil, 0, false)
		if err != nil || str(values["sys_client_id"]) != "41" || str(values["sys_org_id"]) != "42" {
			t.Fatalf("server values %v %v", values, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// An unsafe committed version must stop the request before its handler runs.
	if _, err = writer.Exec(ctx, `update xhsky_meta_runtime.sys_column set isactive='N' where id=989743;
		insert into xhsky_meta_published(snapshot,publisher) select snapshot,'unsafe a2 fixture' from xhsky_meta_published order by version desc limit 1`); err != nil {
		t.Fatal(err)
	}
	err = c.app.withSnapshot(httptest.NewRecorder(), r, func(http.ResponseWriter, *http.Request) error { t.Fatal("unsafe request ran"); return nil })
	if err == nil || !strings.Contains(err.Error(), "sys_org_id") {
		t.Fatal(err)
	}
}

func TestDirectoryGraphTenantSnapshots(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	tx, err := security.BeginPolicy(ctx, c.db, true)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	svc := security.Service{DB: tx}
	_, err = tx.Exec(ctx, `delete from xhsky_meta_runtime.sys_refbytable where sys_table_id=(select id from xhsky_meta_runtime.sys_table where name='SYS_SUBSYSTEM');
		insert into xhsky_meta_runtime.sys_refbytable(id,sys_table_id,sys_refby_table_id,sys_refby_column_id,sys_client_id,isactive)
		select 989751,p.id,t.id,c.id,41,'Y' from xhsky_meta_runtime.sys_table p,xhsky_meta_runtime.sys_table t,xhsky_meta_runtime.sys_column c
		where p.name='SYS_SUBSYSTEM' and t.name='SYS_TABLECATEGORY' and c.sys_table_id=t.id and c.dbname='SYS_SUBSYSTEM_ID'`)
	if err != nil {
		t.Fatal(err)
	}
	check := func(tenant int64, visible bool) {
		t.Helper()
		if _, err := tx.Exec(ctx, "update public.xhsky_user set sys_client_id=$1 where id=1", tenant); err != nil {
			t.Fatal(err)
		}
		sub, err := security.LoadSubject(ctx, tx, 1)
		if err != nil {
			t.Fatal(err)
		}
		snap, err := security.WithReadSnapshot(ctx, tx, 1)
		if err != nil {
			t.Fatal(err)
		}
		for _, mode := range []context.Context{ctx, snap} {
			path, err := svc.DirectoryPath(mode, sub.ClientID, "sys_subsystem", "sys_tablecategory")
			if visible && (err != nil || len(path) != 1 || path[0].Key != "sys_subsystem_id") || !visible && err == nil {
				t.Fatalf("tenant %d: %v %v", tenant, path, err)
			}
			yes := security.Scope{Kind: "true"}
			_, _, err = svc.Where(mode, sub, "sys_tablecategory", security.Decision{Allowed: true, ScopeTable: "sys_subsystem", RowScope: &yes, LogicalScope: yes}, 0)
			if (err == nil) != visible {
				t.Fatalf("tenant %d inherited scope: %v", tenant, err)
			}
		}
	}
	check(41, true)
	check(51, false)
	if _, err = tx.Exec(ctx, "update xhsky_meta_runtime.sys_refbytable set sys_client_id=0 where id=989751"); err != nil {
		t.Fatal(err)
	}
	check(51, true)
}

func TestSharedDirectoryBindingRequiresSharedPath(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	tx, err := security.BeginPolicy(ctx, c.db, true)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `update public.xhsky_user set sys_client_id=41 where id=1;
		update public.sys_table set sys_directory_id=110205 where id=10011;
		update public.sys_refbytable set isactive='N' where sys_table_id=14443;
		insert into public.sys_refbytable(id,sys_table_id,sys_refby_table_id,sys_refby_column_id,sys_client_id,isactive)
		select 989761,14443,10011,id,41,'Y' from public.sys_column where sys_table_id=10011 and dbname='SYS_SUBSYSTEM_ID'`)
	if err != nil {
		t.Fatal(err)
	}
	check := func(shared bool) {
		t.Helper()
		for _, binding := range []struct {
			table string
			id    int64
		}{{"sys_table", 10011}, {"sys_directory", 110205}} {
			err := catalog.ValidateDirectoryBindings(ctx, tx, binding.table, binding.id, 1)
			if shared && err != nil || !shared && (err == nil || !strings.Contains(err.Error(), "共享关联路径")) {
				t.Fatalf("%s shared=%v: %v", binding.table, shared, err)
			}
		}
		_, err := published.Publish(ctx, tx, nil, "directory binding fixture")
		if shared && err != nil || !shared && (err == nil || !strings.Contains(err.Error(), "共享关联路径")) {
			t.Fatalf("publish shared=%v: %v", shared, err)
		}
	}
	check(false)
	if _, err = tx.Exec(ctx, "update public.sys_refbytable set sys_client_id=null where id=989761"); err != nil {
		t.Fatal(err)
	}
	check(true)
	checkRejected := func(reason, field string) {
		t.Helper()
		for _, binding := range []struct {
			table string
			id    int64
		}{{"sys_table", 10011}, {"sys_directory", 110205}} {
			err := catalog.ValidateDirectoryBindings(ctx, tx, binding.table, binding.id, 1)
			if err == nil || !strings.Contains(err.Error(), reason) || !strings.Contains(err.Error(), field) {
				t.Fatalf("%s accepted or wrong reason: %v", binding.table, err)
			}
		}
		_, err := published.Publish(ctx, tx, nil, "invalid inherited binding")
		var validation *published.ValidationError
		if errors.As(err, &validation) {
			for _, issue := range validation.Issues {
				if issue.RecordID == 10011 && issue.Field == field && strings.Contains(issue.Reason, reason) {
					return
				}
			}
		}
		t.Fatalf("missing publication issue %s/%s: %v", field, reason, err)
	}
	if _, err = tx.Exec(ctx, `insert into public.sys_refbytable(id,sys_table_id,sys_refby_table_id,sys_refby_column_id,sys_client_id,isactive)
		select 989762,14443,10011,id,41,'Y' from public.sys_column where sys_table_id=10011 and dbname='OWNERID'`); err != nil {
		t.Fatal(err)
	}
	checkRejected("租户 41 合并共享与私有关联后：目录主从映射不唯一", "sys_directory_id")
	if _, err = tx.Exec(ctx, `update public.sys_refbytable set isactive='N' where id=989762;
		insert into public.sys_table(id,name,description,isactive,xhsky_layouts,sys_directory_id) values(989763,'O2_DRAFT','停用草稿','N','[]',110205);
		update public.sys_table set sys_directory_id=null,parent_table_id=989763 where id=14443;
		update public.sys_table set sys_directory_id=null,parent_table_id=14443 where id=10011`); err != nil {
		t.Fatal(err)
	}
	checkRejected("989763 无法从候选注册表解析", "parent_table_id")
}

func TestSaveUsesPublishedMappingUnderPolicyLock(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	publisher, err := c.db.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer publisher.Release()
	publish := func(sql string) {
		t.Helper()
		tx, err := publisher.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		if _, err = tx.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
		if _, err = published.Publish(ctx, tx, nil, "a2 mapping fixture"); err != nil {
			t.Fatal(err)
		}
		if err = tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
	const logical = "a2_mapped_view"
	publish(`create table public.a2_old_base(id bigint primary key,name text);
		create table public.a2_new_base(id bigint generated by default as identity primary key,name text);
		create view public.a2_mapped_view as select id,name from public.a2_old_base;
		insert into public.a2_old_base values(45,'old');insert into public.a2_new_base values(45,'new');
		insert into public.sys_directory(id,name,isactive) values(989773,'A2_MAPPING','Y');
		insert into public.b_groupperm(group_id,sys_directory_id,permission) values(1,989773,3);
		insert into public.sys_table(id,name,description,isactive,mask,sys_tablecategory_id,xhsky_layouts,sys_directory_id,realtable_id)
		values(989770,'A2_OLD_BASE','old','Y','Q',100,'[]',989773,null),(989771,'A2_NEW_BASE','new','Y','AMDQ',100,'[]',989773,null),
			(989772,'A2_MAPPED_VIEW','view','Y','AMDQ',100,'[]',989773,989770);
		insert into public.sys_column(id,sys_table_id,dbname,description,coltype,isactive,mask,modifiable,obtainmanner)
		select 989780+(t.id-989770)*2+f.n,t.id,f.k,f.k,f.typ,'Y','1111111111','Y','byPage' from public.sys_table t,
			(values(0,'ID','NUMBER(10)'),(1,'NAME','VARCHAR2(80)')) f(n,k,typ) where t.id between 989770 and 989772`)
	defer func() {
		publish(`delete from public.b_groupperm where sys_directory_id=989773;
			delete from public.sys_column where sys_table_id between 989770 and 989772;
			delete from public.sys_table where id between 989770 and 989772;delete from public.sys_directory where id=989773;
			drop view public.a2_mapped_view;drop table public.a2_old_base,public.a2_new_base`)
		if err := meta.Load(ctx, c.db); err != nil {
			t.Error(err)
		}
	}()
	if err = meta.Load(ctx, c.db); err != nil {
		t.Fatal(err)
	}
	publish(`create or replace view public.a2_mapped_view as select id,name from public.a2_new_base;
			update public.sys_table set realtable_id=989771 where id=989772`)
	tx, err := security.BeginPolicy(ctx, c.db, true)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	reg, err := meta.TransactionRegistry(ctx, tx)
	if err != nil || reg.RealTable(logical) != "a2_new_base" || meta.Current().RealTable(logical) != "a2_old_base" {
		t.Fatal("expected committed mapping and delayed process cache", err)
	}
	ctx = context.WithValue(context.WithValue(ctx, transactionKey{}, tx), userKey, identity{ID: 1})
	r := httptest.NewRequestWithContext(ctx, "PATCH", "/api/data/"+logical+"/45", nil)
	r.SetPathValue("table", logical)
	m, err := c.app.model(ctx, logical)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.app.saveWithinTx(r, tx, m, 45, map[string]any{"name": "saved"}, nil, 0, mutationOptions{}); err != nil {
		t.Fatal(err)
	}
	var old, new string
	if err = tx.QueryRow(ctx, "select a.name,b.name from public.a2_old_base a join public.a2_new_base b using(id) where a.id=45").Scan(&old,
		&new); err != nil || old != "old" || new != "saved" {
		t.Fatalf("old=%q new=%q err=%v", old, new, err)
	}
	t.Run("ListopsPreviewAndCopySourceVersion", func(t *testing.T) {
		var oldVersion, newVersion string
		err := tx.QueryRow(ctx, "select a.xmin::text,b.xmin::text from public.a2_old_base a join public.a2_new_base b using(id) where a.id=45").Scan(&oldVersion,
			&newVersion)
		if err != nil || oldVersion == newVersion || meta.Current().RealTable(logical) != "a2_old_base" {
			t.Fatal("fixture requires distinct row versions and the stale process mapping", err)
		}
		k := listopsKernel{app: c.app, request: r}
		rows, err := k.Query(k.WithTx(ctx, tx), logical, listops.Query{Scope: "selected", IDs: []string{"45"}})
		if err != nil || len(rows) != 1 || rows[0].Version != newVersion {
			t.Fatalf("preview expected row version %s, got %v, err %v", newVersion, rows, err)
		}
		copySource := listops.Mutation{CopyFrom: "45", Values: map[string]any{"name": "copy"}, Version: oldVersion}
		_, err = k.Write(ctx, tx, logical, copySource)
		if e, ok := err.(*apiError); !ok || e.status != 409 {
			t.Fatalf("expected stale source version conflict, got %v", err)
		}
		copySource.Version = rows[0].Version
		id, err := k.Write(ctx, tx, logical, copySource)
		if err != nil {
			t.Fatal(err)
		}
		var copied string
		if err = tx.QueryRow(ctx, "select name from public.a2_new_base where id=$1", id).Scan(&copied); err != nil || copied != "copy" {
			t.Fatalf("copied row %s: name %q, err %v", id, copied, err)
		}
	})
}
