package store_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"xh-sky/server/internal/store"
)

func installedTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	db, err := store.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	var name string
	if err := db.QueryRow(ctx, "select current_database()").Scan(&name); err != nil || !store.IsTestDatabase(name) {
		t.Fatal("isolated package database required", err)
	}
	t.Chdir("../..")
	return db
}

func TestInstallKeepsUnpublishedDraft(t *testing.T) {
	ctx := context.Background()
	db := installedTestPool(t)
	if err := store.Install(ctx, db); err != nil {
		t.Fatal(err)
	}
	var version int64
	var draft, live string
	if err := db.QueryRow(ctx, `select (select max(version) from xhsky_meta_published),t.description,r.description
        from sys_table t join xhsky_meta_runtime.sys_table r using(id) where t.id=10010`).Scan(&version, &draft, &live); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec(ctx, "update sys_table set description=$1 where id=10010", draft); err != nil {
			t.Error(err)
		}
	})
	changed := live + " S1 unpublished"
	if _, err := db.Exec(ctx, "update sys_table set description=$1 where id=10010", changed); err != nil {
		t.Fatal(err)
	}
	if err := store.Install(ctx, db); err != nil {
		t.Fatal(err)
	}
	var kept bool
	if err := db.QueryRow(ctx, `select (select max(version) from xhsky_meta_published)=$1 and t.description=$2 and r.description=$3
        from sys_table t join xhsky_meta_runtime.sys_table r using(id) where t.id=10010`, version, changed, live).Scan(&kept); err != nil || !kept {
		t.Fatal("install published or discarded a saved draft", err)
	}
}

func TestDeploymentKeepsRevokedSystemGrants(t *testing.T) {
	ctx := context.Background()
	db := installedTestPool(t)
	var mask string
	if err := db.QueryRow(ctx, "delete from xhsky_group_permission where group_id=1 and table_name='sys_table' returning mask").Scan(&mask); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec(ctx, "insert into xhsky_group_permission values(1,'sys_table',$1) on conflict do nothing", mask); err != nil {
			t.Error(err)
		}
	})
	// Only remove records created as part of the package database installation.
	var membership int64
	if err := db.QueryRow(ctx, "delete from xhsky_group_user where user_id=1 and group_id=1 returning group_id").Scan(&membership); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec(ctx, "insert into xhsky_group_user(user_id,group_id) values(1,1) on conflict do nothing"); err != nil {
			t.Error(err)
		}
	})
	t.Setenv("XHSKY_ADMIN_PASSWORD", "")
	if err := store.Install(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	var kept bool
	if err := db.QueryRow(ctx, `select not exists(select from xhsky_group_user where user_id=1 and group_id=1)
        and not exists(select from xhsky_group_permission where group_id=1 and table_name='sys_table')`).Scan(&kept); err != nil || !kept {
		t.Fatal("deployment restored revoked system access", err)
	}
}
