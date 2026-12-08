package store_test

import (
	"context"
	"strings"
	"testing"

	"xh-sky/server/internal/published"
	"xh-sky/server/internal/store"
)

func TestAnnouncementMigrationFreshAndExisting(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var database string
	if err := db.QueryRow(ctx, "select current_database()").Scan(&database); err != nil || !store.IsTestDatabase(database) {
		t.Fatal("isolated test database required", err)
	}
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	// The template was built from an empty database by Migrate followed by Seed.
	const snapshot = `select jsonb_build_array(
		(select to_jsonb(t) from sys_table t where upper(name)='SYS_ANNOUNCEMENT'),
		(select jsonb_agg(to_jsonb(c) order by id) from sys_column c where sys_table_id=187801 and id between 187802 and 187814),
		(select to_jsonb(d) from sys_directory d where upper(name)='A_ANNOUNCEMENT_LIST'),
		(select to_jsonb(p) from b_groupperm p where group_id=1 and sys_directory_id=187815))::text`
	var fresh string
	if err := tx.QueryRow(ctx, snapshot).Scan(&fresh); err != nil {
		t.Fatal(err)
	}
	var valid bool
	if err := tx.QueryRow(ctx, `select exists(select from sys_table t join sys_directory d on d.id=t.sys_directory_id
		join b_groupperm p on p.sys_directory_id=d.id and p.group_id=1 and p.permission=3
		where t.id=187801 and d.id=187815 and d.sys_table_id=t.id and t.pk_column_id=187802
		and t.ak_column_id=t.pk_column_id and t.dk_column_id=t.pk_column_id)
		and (select count(*) from sys_column where sys_table_id=187801 and id between 187802 and 187814)=13
		and not exists(select from xhsky_group_permission where table_name='sys_announcement' and group_id=1)`).Scan(&valid); err != nil || !valid {
		t.Fatal("incomplete fresh announcement metadata", err)
	}

	if err := tx.QueryRow(ctx, `select
		to_regprocedure('xhsky_legacy.a3_link_announcement_audit_users()') is null
		and not exists(select from pg_trigger where tgrelid='public.sys_column'::regclass
			and tgname='a3_link_announcement_audit_users')
		and (select count(*) from sys_column c join sys_column u on u.id=c.ref_column_id
			join sys_table t on t.id=u.sys_table_id where c.sys_table_id=187801 and c.id in (187804,187805)
			and u.id=1303 and u.dbname='ID' and t.id=10085 and t.name='SYS_USERS')=2`).Scan(&valid); err != nil || !valid {
		t.Fatal("seed must resolve both audit references and remove its installation hook", err)
	}

	// Recreate the hand-registered form and a second group's restricted grant.
	// Move each dependent row while both parent IDs exist (non-deferred FKs).
	_, err = tx.Exec(ctx, `do $$
	declare t sys_table; d sys_directory;
	begin
		select * into strict t from sys_table where id=187801;
		t.id:=1000003;
		insert into sys_table select t.*;
		update sys_column set sys_table_id=t.id,id=id+812214 where sys_table_id=187801;
		update sys_column set ref_column_id=null where sys_table_id=t.id and dbname in ('OWNERID','MODIFIERID');
		select * into strict d from sys_directory where id=187815;
		delete from b_groupperm where sys_directory_id=d.id;
		delete from sys_directory where id=d.id;
		d.id:=1000005; d.sys_table_id:=t.id;
		insert into sys_directory select d.*;
		delete from sys_table where id=187801;
		update sys_table set sys_directory_id=d.id,pk_column_id=1000016,ak_column_id=1000016,dk_column_id=1000016 where id=t.id;
	end $$;
	insert into b_groupperm(group_id,sys_directory_id,permission,filterdesc) values(2,1000005,1,'保留范围');
	insert into xhsky_group_permission(group_id,table_name,mask) values(1,'sys_announcement','AMDQSUPV');
	insert into sys_columnsgrade(id,sys_table_id,sys_column_id) values(987654,1000003,1000023);
	alter table public.sys_announcement add column extra_ref text;
	insert into sys_column(id,sys_table_id,dbname,ref_column_id,isactive,mask,xhsky_source)
		values(987654,1000003,'EXTRA_REF',1000023,'Y','0000000000','{"reference_table":1000003}');
	update sys_column set xhsky_source=xhsky_source-'key'-'physical' where sys_table_id=1000003 and dbname='TITLE';`)
	if err != nil {
		t.Fatal(err)
	}
	installEarlierFixtureSnapshot(t, ctx, tx, "old announcement fixture")
	sql := earlierMigrationForCurrentSchema(t, "1008_announcement_metadata.sql")
	// A different field occupying 1303 must never become the audit target.
	wrongTarget, err := tx.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = wrongTarget.Exec(ctx, "update sys_column set dbname='OTHER_ID' where id=1303"); err != nil {
		t.Fatal(err)
	}
	if _, err = wrongTarget.Exec(ctx, sql); err == nil || !strings.Contains(err.Error(), "1303 does not identify SYS_USERS.ID") {
		t.Fatalf("unexpected migration result for mismatched target: %v", err)
	}
	if err = wrongTarget.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, sql); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, "set constraints all immediate"); err != nil {
		t.Fatal(err)
	}
	if _, err := published.Publish(ctx, tx, nil, "deployment"); err != nil {
		t.Fatal(err)
	}
	var upgraded string
	if err := tx.QueryRow(ctx, snapshot).Scan(&upgraded); err != nil || upgraded != fresh {
		t.Fatal("upgraded form, fields, sys_directory or permission differs from fresh installation", err)
	}
	if err := tx.QueryRow(ctx, `select exists(select from sys_columnsgrade where id=987654 and sys_table_id=187801 and sys_column_id=187809)
		and exists(select from sys_column where id=987654 and sys_table_id=187801 and ref_column_id=187809 and xhsky_source->>'reference_table'='187801')
		and exists(select from b_groupperm where group_id=2 and sys_directory_id=187815 and permission=1 and filterdesc='保留范围')
		and not exists(select from xhsky_group_permission where group_id=1 and table_name='sys_announcement')
		and not exists(select from sys_directory where id=1000005)
		and not exists(select from sys_table where id=1000003)
		and not exists(select from sys_column where id between 1000016 and 1000028)`).Scan(&valid); err != nil || !valid {
		t.Fatal("stale ID, reference or grant after migration", err)
	}
}
