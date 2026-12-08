package catalog_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/published"
	"xh-sky/server/internal/security"
	"xh-sky/server/internal/store"
)

func TestPermissionScopesUsePublishedMaster(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var name string
	if err = db.QueryRow(ctx, "select current_database()").Scan(&name); err != nil || !store.IsTestDatabase(name) {
		t.Fatal("isolated test database required", err)
	}
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	exec := func(q string) {
		t.Helper()
		if _, err := tx.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	const directory = 988961
	exec(`insert into public.sys_directory(id,name,description,sys_tablecategory_id,sys_table_id,isactive)
		select 988961,'O2_SCOPE','已发布目录',sys_tablecategory_id,187912,'Y' from public.sys_directory where id=110202`)
	prior, err := published.Publish(ctx, tx, nil, "permission scope fixture")
	if err != nil {
		t.Fatal(err)
	}
	// The draft changes both the directory and the type of a published numeric field.
	exec(`update public.sys_directory set sys_table_id=10011,description='草稿目录' where id=988961;
		update public.sys_column set coltype='VARCHAR(64)' where id=187918`)
	matrix := func(wantTable, wantLabel string) {
		t.Helper()
		m, err := catalog.PermissionMatrix(ctx, tx, 1, 1)
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range m.Rows {
			if row.DirectoryID == directory {
				if row.Table != wantTable || row.Label != wantLabel {
					t.Fatalf("matrix master %s/%s, want %s/%s", row.Table, row.Label, wantTable, wantLabel)
				}
				return
			}
		}
		t.Fatal("published sys_directory missing from permissions")
	}
	matrix("sys_org", "已发布目录")
	save := func(scope security.Scope, filters ...security.Scope) error {
		t.Helper()
		policy, err := security.BeginPolicy(ctx, tx, true)
		if err != nil {
			t.Fatal(err)
		}
		defer policy.Rollback(ctx)
		v, err := security.Version(ctx, policy)
		if err != nil {
			t.Fatal(err)
		}
		if err = catalog.SavePermissions(ctx, policy, 1, 1, v.Policy, []catalog.Grant{{DirectoryID: directory, Permission: 1, Scope: &scope,
			Filters: filters}}, nil); err != nil {
			return err
		}
		return policy.Commit(ctx)
	}
	if err := save(security.OrganizationScope("sys_subsystem_id")); err == nil || !strings.Contains(err.Error(), "sys_subsystem_id") {
		t.Fatalf("draft-only field accepted or incorrect error: %v", err)
	}
	if err := save(security.Scope{Kind: "true"}, security.OrganizationScope("parent_org_id")); err != nil {
		t.Fatal(err)
	}
	var auditTable, auditLabel string
	if err = tx.QueryRow(ctx, `select details#>>'{changes,0,table}',details#>>'{changes,0,directory}' from b_audit
		where operation='permissions' and target_id=1 order by id desc limit 1`).Scan(&auditTable, &auditLabel); err != nil ||
		auditTable != "sys_org" || auditLabel != "已发布目录" {
		t.Fatal(auditTable, auditLabel, err)
	}
	reject := func(reason string) {
		t.Helper()
		_, err := published.Publish(ctx, tx, nil, "invalid sys_directory master")
		var validation *published.ValidationError
		if !errors.As(err, &validation) {
			t.Fatalf("expected refused publication: %v", err)
		}
		for _, issue := range validation.Issues {
			if issue.RecordID == directory && issue.RecordTable == "sys_directory" && issue.Field == "sys_table_id" && strings.Contains(issue.Reason,
				"权限组 1") && strings.Contains(issue.Reason, reason) {
				current, err := published.Current(ctx, tx)
				if err != nil || current.Version != prior.Version {
					t.Fatalf("rejected publication changed version: %v %v", current, err)
				}
				return
			}
		}
		t.Fatalf("missing issue %s: %v", reason, err)
	}
	reject("parent_org_id")
	// A field common to both tables must also keep a compatible type.
	exec(`update public.sys_column set coltype='NUMBER(10)' where sys_table_id=10011 and dbname='NAME'`)
	if err := save(security.Scope{Kind: "predicate", Field: "name", Op: "eq", Values: []any{"1"}}); err != nil {
		t.Fatal(err)
	}
	reject("name 的类型")
	if err := save(security.OrganizationScope("id")); err != nil {
		t.Fatal(err)
	}
	exec(`update public.sys_column c set coltype=r.coltype from xhsky_meta_runtime.sys_column r
		where c.id=r.id and (c.id=187918 or (c.sys_table_id=10011 and c.dbname='NAME'))`)
	if _, err := published.Publish(ctx, tx, nil, "compatible sys_directory master"); err != nil {
		t.Fatal(err)
	}
	matrix("sys_tablecategory", "草稿目录")
}
