package system

import (
	"context"
	"testing"
	"xh-sky/server/internal/security"
)

func TestUnifiedPermissionChecksIdentityAndFields(t *testing.T) {
	db := migratedDB(t)
	ctx := context.Background()
	tx, err := security.BeginPolicy(ctx, db, true)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	p := unifiedPermissions{}
	sub := Subject{UserID: 1, TenantID: 1, OrgID: 1}
	if err = p.Authorize(ctx, tx, sub, Resource{Table: "sys_trigger"}, "Q"); err != nil {
		t.Fatal(err)
	}
	if err = p.Authorize(ctx, tx, Subject{UserID: 1, TenantID: 2, OrgID: 1}, Resource{Table: "sys_trigger"}, "Q"); err == nil {
		t.Fatal("forged tenant accepted")
	}
	if err = p.CheckFields(ctx, tx, sub, Resource{Table: "sys_trigger"}, "M", []string{"id"}); err == nil {
		t.Fatal("system field writable")
	}
	if err = p.Authorize(ctx, tx, sub, Resource{Table: "sys_trigger"}, "invalid"); err == nil {
		t.Fatal("unknown operation allowed")
	}
}

func TestUnifiedPermissionsCompileRestrictedReferences(t *testing.T) {
	db := migratedDB(t)
	ctx := context.Background()
	tx, err := security.BeginPolicy(ctx, db, true)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	var user, group, allowed, denied, directory int64
	if err = tx.QueryRow(ctx, `insert into xhsky_user(username,display_name,password_hash)
 select 'C-restricted-reference','受限用户',password_hash from xhsky_user where id=1 returning id`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if err = tx.QueryRow(ctx, "insert into xhsky_group(name) values('C-restricted-reference') returning id").Scan(&group); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, "insert into xhsky_group_user(user_id,group_id) values($1,$2)", user, group); err != nil {
		t.Fatal(err)
	}
	if err = tx.QueryRow(ctx, "insert into sys_trigger(name,cron,timezone) values('C-scope-allowed','* * * * * ?','UTC') returning id").
		Scan(&allowed); err != nil {
		t.Fatal(err)
	}
	if err = tx.QueryRow(ctx, "insert into sys_trigger(name,cron,timezone) values('C-scope-denied','* * * * * ?','UTC') returning id").
		Scan(&denied); err != nil {
		t.Fatal(err)
	}
	if err = tx.QueryRow(ctx, "select sys_directory_id from sys_table where name='SYS_TRIGGER'").Scan(&directory); err != nil {
		t.Fatal(err)
	}
	scope := bodyJSON(map[string]any{"kind": "predicate", "field": "id", "op": "eq", "values": []any{allowed}})
	if _, err = tx.Exec(ctx, "insert into b_groupperm(group_id,sys_directory_id,permission,sqlfilter) values($1,$2,3,$3)", group, directory, scope); err != nil {
		t.Fatal(err)
	}
	svc := NewService(db)
	sub := Subject{UserID: user, TenantID: 1, OrgID: 1}
	rows, err := svc.Reference(WithTx(ctx, tx), sub, "sys_trigger", "C-scope", 10)
	if err != nil || len(rows) != 1 || integer(rows[0]["id"]) != allowed {
		t.Fatal("B scope missing from C references", rows, err)
	}
	if _, err = svc.Save(WithTx(ctx, tx), sub, "sys_trigger", denied, map[string]any{"version": 1, "description": "forbidden"}); err == nil {
		t.Fatal("restricted write allowed")
	}
	if _, err = tx.Exec(ctx, `update sys_column set props=jsonb_set(coalesce(nullif(props,'')::jsonb,'{}'::jsonb),'{sgrade}','100')::text
 where sys_table_id=(select id from sys_table where name='SYS_TRIGGER') and dbname='CRON'`); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Save(WithTx(ctx, tx), sub, "sys_trigger", allowed, map[string]any{"version": 1, "cron": "0 * * * * ?"}); err == nil {
		t.Fatal("hidden field writable")
	}
	if _, err = tx.Exec(ctx, `insert into b_groupperm(group_id,sys_directory_id,permission) values($1,2072,1)`, group); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.EffectiveParameter(WithTx(ctx, tx), sub, 120260, "sys_param"); err != nil {
		t.Fatal("visible parameter receipt denied", err)
	}
	if _, err = tx.Exec(ctx, `update sys_column set props=jsonb_set(coalesce(nullif(props,'')::jsonb,'{}'::jsonb),'{sgrade}','100')::text
 where sys_table_id=12729 and dbname='VALUE'`); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.EffectiveParameter(WithTx(ctx, tx), sub, 120260, "sys_param"); err == nil {
		t.Fatal("hidden value leaked through parameter receipt")
	}
}
