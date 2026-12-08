package store_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"xh-sky/server/internal/published"
	"xh-sky/server/internal/store"
)

func TestSystemFormUpgradePublication(t *testing.T) {
	ctx := context.Background()
	db := installedTestPool(t)
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)

	exec := func(sql string) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	publish := func() int64 {
		t.Helper()
		v, err := published.Publish(ctx, tx, nil, "deployment")
		if err != nil {
			t.Fatal(err)
		}
		return v.Version
	}
	checkReport := func(version int64, want published.UpgradeConflict) {
		t.Helper()
		history, err := published.History(ctx, tx)
		if err != nil {
			t.Fatal(err)
		}
		if len(history) == 0 || history[0].Version != version || !reflect.DeepEqual(history[0].UpgradeConflicts, []published.UpgradeConflict{want}) {
			t.Fatalf("publication %d: unexpected conflict history: %+v", version, history)
		}
	}

	// 1013 shipped field 24 with width 20, description 表内名称 and NULL comments.
	exec(`update sys_column set displaywidth=30 where id=24`)
	const delta = `select xhsky_upgrade_system_form('s4_first.sql','sys_column',24,
		'{"displaywidth":20,"description":"表内名称","comments":null}',
		'{"displaywidth":30,"description":"物理列名","comments":"S4"}','{"sys_table_id":10003,"table_name":"SYS_COLUMN","dbname":"DBNAME"}')`
	exec(delta)
	first := publish()
	var ok bool
	if err := tx.QueryRow(ctx, `select displaywidth=30 and description='物理列名' and comments='S4'
		from xhsky_meta_runtime.sys_column where id=24`).Scan(&ok); err != nil || !ok {
		t.Fatal("published properties", ok, err)
	}
	checkReport(first, published.UpgradeConflict{Migration: "s4_first.sql", Relation: "sys_column", RecordID: 24, Skipped: []string{"displaywidth"},
		Reason: "customized"})

	// A previous customization survives the next product version as well.
	// Even a user value equal to the new target is distinguishable from a replay.
	const next = `select xhsky_upgrade_system_form('s4_next.sql','sys_column',24,'{"displaywidth":30}','{"displaywidth":40}','{"sys_table_id":10003` +
		`,"table_name":"SYS_COLUMN","dbname":"DBNAME"}')`
	exec(next)
	second := publish()
	if second <= first {
		t.Fatal("no publication for conflict-only upgrade")
	}
	checkReport(second, published.UpgradeConflict{Migration: "s4_next.sql", Relation: "sys_column", RecordID: 24, Skipped: []string{"displaywidth"},
		Reason: "customized"})
	exec(delta)
	exec(next)
	if v := publish(); v != second {
		t.Fatalf("replay created v%d after v%d", v, second)
	}
	if err := tx.QueryRow(ctx, `select c.displaywidth=30 and s.customized and s.product_value='40' and s.applied_value is null
		from sys_column c join xhsky_form_upgrade_property s on s.record_id=c.id
		where c.id=24 and s.relation_name='sys_column' and s.property='displaywidth'`).Scan(&ok); err != nil || !ok {
		t.Fatal("second upgrade overwrote customization", ok, err)
	}
	sp, err := tx.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, err = sp.Exec(ctx, `select xhsky_resume_product_property('sys_column',24,'displaywidth','{"sys_table_id":10003,"table_name":"SYS_COLUMN"`+
		`,"dbname":"DBNAME"}')`)
	if err == nil || !strings.Contains(err.Error(), "save the current product default") {
		t.Fatalf("resumed without restoring the product value: %v", err)
	}
	if err := sp.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	exec(`update sys_column set displaywidth=40 where id=24;
		select xhsky_resume_product_property('sys_column',24,'displaywidth','{"sys_table_id":10003,"table_name":"SYS_COLUMN","dbname":"DBNAME"}');
		select xhsky_upgrade_system_form('s4_third.sql','sys_column',24,'{"displaywidth":40}','{"displaywidth":50}','{"sys_table_id":10003` +
		`,"table_name":"SYS_COLUMN","dbname":"DBNAME"}')`)
	if err := tx.QueryRow(ctx, `select c.displaywidth=50 and not s.customized and s.applied_value='50'
		from sys_column c join xhsky_form_upgrade_property s on s.record_id=c.id
		where c.id=24 and s.relation_name='sys_column' and s.property='displaywidth'`).Scan(&ok); err != nil || !ok {
		t.Fatal("resuming product updates", ok, err)
	}
	exec(`update sys_column set displaywidth=60 where id=24;
		select xhsky_upgrade_system_form('s4_fourth.sql','sys_column',24,'{"displaywidth":50}','{"displaywidth":60}','{"sys_table_id":10003` +
		`,"table_name":"SYS_COLUMN","dbname":"DBNAME"}')`)
	if err := tx.QueryRow(ctx, `select customized and applied_value='50' and product_value='60'
		from xhsky_form_upgrade_property where relation_name='sys_column' and record_id=24 and property='displaywidth'`).Scan(&ok); err != nil || !ok {
		t.Fatal("skipping a release lost the last applied value", ok, err)
	}
}

func TestSystemFormUpgradeLifecycle(t *testing.T) {
	ctx := context.Background()
	db := installedTestPool(t)
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	// Test-only IDs, in a rolled-back transaction. Supply the physical relation
	// up front just as an actual migration adding an active form would.
	const add = `
		create table s4_form_example (id bigint primary key);
		select xhsky_upgrade_system_form('s4_add.sql','sys_table',990015,null,
			'{"name":"S4_FORM_EXAMPLE","description":"S4","sys_tablecategory_id":100,"isactive":"Y"}');
		select xhsky_upgrade_system_form('s4_add.sql','sys_column',990016,null,
			'{"dbname":"ID","sys_table_id":990015,"isactive":"Y","mask":"0000000000","obtainmanner":"pk"}','{"table_name":"S4_FORM_EXAMPLE"}');`
	const retire = `select xhsky_upgrade_system_form('s4_retire.sql','sys_table',990015,'{"isactive":"Y"}','{"isactive":"N"}','{"name":"S4_FORM_EXAMPLE"}');
		select xhsky_upgrade_system_form('s4_retire.sql','sys_column',990016,'{"isactive":"Y"}','{"isactive":"N"}','{"sys_table_id":990015` +
		`,"table_name":"S4_FORM_EXAMPLE","dbname":"ID"}')`
	if _, err := tx.Exec(ctx, add); err != nil {
		t.Fatal(err)
	}
	if _, err := published.Publish(ctx, tx, nil, "deployment"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, retire); err != nil {
		t.Fatal(err)
	}
	if _, err := published.Publish(ctx, tx, nil, "deployment"); err != nil {
		t.Fatal(err)
	}
	var ok bool
	if err := tx.QueryRow(ctx, `select c.isactive='N' and t.isactive='N' and c.xhsky_source='{}' and t.xhsky_layouts='[]'
		from xhsky_meta_runtime.sys_column c join xhsky_meta_runtime.sys_table t on c.sys_table_id=t.id
		where c.id=990016 and t.id=990015`).Scan(&ok); err != nil || !ok {
		t.Fatal("retired column and defaults", ok, err)
	}

	// An unavailable record and a new product ID already occupied on site
	// are both skipped. A later delta must not adopt the occupying row.
	if _, err := tx.Exec(ctx, `
		select xhsky_upgrade_system_form('s4_missing.sql','sys_column',990017,'{"description":null}','{"description":"S4"}');
		select xhsky_upgrade_system_form('s4_same_name.sql','sys_column',990019,null,'{"dbname":"id","sys_table_id":990015}','{"table_name":"S4_FORM_EXAMPLE"}');
		select xhsky_upgrade_system_form('s4_occupied.sql','sys_table',990015,null,'{"name":"OTHER_FORM"}');
		select xhsky_upgrade_system_form('s4_later.sql','sys_table',990015,'{"isactive":"N"}','{"isactive":"Y"}');
		select xhsky_upgrade_system_form('s4_later.sql','sys_column',990018,null,'{"dbname":"FIELD","sys_table_id":990015}')`); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `select
		(select isactive='N' and name='S4_FORM_EXAMPLE' from sys_table where id=990015)
		and not exists(select from sys_column where id in (990017,990018,990019))
		and exists(select from xhsky_form_upgrade where migration='s4_same_name.sql' and reason='occupied_name')
		and (select count(*) from xhsky_form_upgrade where migration in ('s4_missing.sql','s4_occupied.sql','s4_later.sql')
			and reason in ('missing_record','occupied_id','missing_system_parent'))=4`).Scan(&ok); err != nil || !ok {
		t.Fatal("missing or occupied records", ok, err)
	}
	if _, err := tx.Exec(ctx, `select xhsky_upgrade_system_form('s4_user.sql','sys_column',1000001,'{"description":null}','{"description":"S4"}')`); err == nil {
		t.Fatal("upgrade accepted a user-range ID")
	}
}

func TestSystemFormUpgradeRejectsForbiddenPublication(t *testing.T) {
	ctx := context.Background()
	db := installedTestPool(t)
	before, err := published.Current(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	// Exercise the real migration transaction and rollback, including its SQL receipt.
	t.Chdir(t.TempDir())
	if err := os.Mkdir("migrations", 0700); err != nil {
		t.Fatal(err)
	}
	const migration = "9999_s4_invalid.sql"
	err = os.WriteFile(filepath.Join("migrations", migration), []byte(`
		select xhsky_upgrade_system_form('9999_s4_invalid.sql','sys_table',990015,null,'{"name":"XHSKY_FORM_UPGRADE","isactive":"N"}');
		select xhsky_upgrade_system_form('9999_s4_invalid.sql','sys_column',990016,null,
			'{"dbname":"PASSWORD","sys_table_id":990015,"isactive":"N"}','{"table_name":"XHSKY_FORM_UPGRADE"}');`), 0600)
	if err != nil {
		t.Fatal(err)
	}
	var validation *published.ValidationError
	if err = store.Migrate(ctx, db); !errors.As(err, &validation) {
		t.Fatalf("expected publication validation to reject migration: %v", err)
	}
	var forbiddenTable, sensitiveField bool
	for _, issue := range validation.Issues {
		forbiddenTable = forbiddenTable || (issue.RecordID == 990015 && issue.Reason == "禁止登记和发布系统内部表")
		sensitiveField = sensitiveField || (issue.RecordID == 990016 && issue.Reason == "禁止新增敏感字段")
	}
	var rolledBack bool
	if err = db.QueryRow(ctx, `select (select max(version) from xhsky_meta_published)=$1
		and not exists(select from xhsky_form_upgrade where migration=$2)
		and not exists(select from xhsky_migration where name=$2)
		and not exists(select from sys_table where id=990015)
		and not exists(select from sys_column where id=990016)`, before.Version, migration).Scan(&rolledBack); err != nil || !rolledBack ||
		!forbiddenTable || !sensitiveField {
		t.Fatalf("rollback=%t, validation=%v, error=%v", rolledBack, validation, err)
	}
}

func TestSystemFormUpgradeIdentityAndTrigger(t *testing.T) {
	ctx := context.Background()
	db := installedTestPool(t)
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	for _, identity := range []string{
		`{}`,
		`{"sys_table_id":10003,"table_name":"OTHER","dbname":"DBNAME"}`,
		`{"sys_table_id":10010,"table_name":"SYS_TABLE","dbname":"DBNAME"}`,
		`{"sys_table_id":10003,"table_name":"SYS_COLUMN","dbname":"OTHER"}`,
	} {
		_, err := tx.Exec(ctx, `select xhsky_upgrade_system_form($1,'sys_column',24,'{"displaywidth":20}','{"displaywidth":32}',$2)`, "s4_identity_"+identity, identity)
		if err != nil {
			t.Fatal(err)
		}
	}
	var kept bool
	err = tx.QueryRow(ctx, `select (select displaywidth=20 from sys_column where id=24)
		and (select count(*) from xhsky_form_upgrade where migration like 's4_identity_%' and reason='identity_mismatch')=4`).Scan(&kept)
	if err != nil || !kept {
		t.Fatal("changed a different physical field", kept, err)
	}
	sp, err := tx.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// 1036 dropped the shipped notice_recipients_display_on_insert trigger, so install an
	// equivalent site trigger that rewrites the write (rolled back with the savepoint).
	if _, err = sp.Exec(ctx, `create function pg_temp.s4_rewrite_display() returns trigger language plpgsql as $$
		begin new.displaytype:='textarea'; return new; end $$;
		create trigger s4_rewrite before update of displaytype on sys_column for each row
		when (new.displaytype='xml' and new.id=63274) execute function pg_temp.s4_rewrite_display()`); err != nil {
		t.Fatal(err)
	}
	_, err = sp.Exec(ctx, `select xhsky_upgrade_system_form('s4_trigger','sys_column',63274,'{"displaytype":"textarea"}',
		'{"displaytype":"xml"}','{"sys_table_id":17655,"table_name":"SYS_NOTICE2","dbname":"RECIPIENTS_DESC"}')`)
	if err == nil || !strings.Contains(err.Error(), "write intercepted or rewritten") {
		t.Fatalf("expected intercepted write diagnostic, got %v", err)
	}
	if err = sp.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	err = tx.QueryRow(ctx, `select not exists(select from xhsky_form_upgrade where migration='s4_trigger')
		and not exists(select from xhsky_form_upgrade_property where record_id=63274)
		and (select displaytype='textarea' from sys_column where id=63274)`).Scan(&kept)
	if err != nil || !kept {
		t.Fatal("trigger rewrite was recorded as applied", kept, err)
	}
	if _, err = tx.Exec(ctx, `create function pg_temp.s4_cancel_insert() returns trigger language plpgsql as $$
		begin return null; end $$;
		create trigger s4_cancel before insert on sys_column for each row when (new.id=990026)
		execute function pg_temp.s4_cancel_insert()`); err != nil {
		t.Fatal(err)
	}
	sp, err = tx.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, err = sp.Exec(ctx, `select xhsky_upgrade_system_form('s4_cancel','sys_column',990026,null,
		'{"sys_table_id":10003,"dbname":"S4_CANCEL"}','{"table_name":"SYS_COLUMN"}')`)
	if err == nil || !strings.Contains(err.Error(), "write intercepted or rewritten") {
		t.Fatalf("expected zero-row diagnostic, got %v", err)
	}
	if err = sp.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	err = tx.QueryRow(ctx, `select not exists(select from xhsky_form_upgrade where migration='s4_cancel')
		and not exists(select from sys_column where id=990026)`).Scan(&kept)
	if err != nil || !kept {
		t.Fatal("cancelled insert was recorded as applied", kept, err)
	}
}

func TestSystemFormUpgradeHistoryBefore1015(t *testing.T) {
	ctx := context.Background()
	db := installedTestPool(t)
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	current, err := published.Current(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "alter table public.xhsky_form_upgrade rename to s4_hidden_ledger"); err != nil {
		t.Fatal(err)
	}
	rows, err := published.History(ctx, tx)
	if err != nil || len(rows) == 0 || rows[0].Version != current.Version || len(rows[0].UpgradeConflicts) != 0 {
		t.Fatal("history before installing ledger", rows, err)
	}
}

func TestSystemFormUpgradeRetirementDependencies(t *testing.T) {
	ctx := context.Background()
	db := installedTestPool(t)
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	// Establish a live reference and a live grant on the same non-ID field.
	if _, err = tx.Exec(ctx, `
		alter table public.sys_table add column s4_retire_target text;
		insert into sys_column(id,sys_table_id,dbname,coltype,mask,isactive)
			values(990027,10010,'S4_RETIRE_TARGET','VARCHAR2(80)','1111111111','Y');
		update sys_column set ref_column_id=990027 where id=24;
		update b_groupperm set sqlfilter='{"kind":"predicate","field":"s4_retire_target","op":"notNull"}'
			where sys_directory_id=110203 and group_id=1;
		update b_groupperm set fkfilters='[{"kind":"sql","field":"sys_trigger","sql":"id in (select id from sys_table where s4_retire_target is null)"}]'
			where sys_directory_id=120402 and group_id=1`); err != nil {
		t.Fatal(err)
	}
	if _, err = published.Publish(ctx, tx, nil, "before retirement"); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `select xhsky_upgrade_system_form('s4_retire','sys_column',990027,'{"isactive":"Y"}','{"isactive":"N"}',
		'{"sys_table_id":10010,"table_name":"SYS_TABLE","dbname":"S4_RETIRE_TARGET"}')`); err != nil {
		t.Fatal(err)
	}
	_, err = published.Publish(ctx, tx, nil, "deployment")
	var validation *published.ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("expected retirement rejection, got %v", err)
	}
	var ref, grant, linkedGrant bool
	for _, issue := range validation.Issues {
		ref = ref || issue.RecordID == 24 && strings.Contains(issue.Reason, "ref_column_id")
		linkedGrant = linkedGrant || issue.RecordID == 120402 && strings.Contains(issue.Reason, "现有授权引用停用字段")
		grant = grant || issue.RecordID == 110203 && strings.Contains(issue.Reason, "现有授权引用停用字段")
	}
	if !ref || !grant || !linkedGrant {
		t.Fatalf("missing retirement dependency: %v", validation)
	}
	// Resolve both dependencies and publish the same retirement.
	if _, err = tx.Exec(ctx, `update sys_column set ref_column_id=null where id=24;
		update b_groupperm set sqlfilter='{"kind":"true"}' where sys_directory_id=110203 and group_id=1;
		update b_groupperm set fkfilters='[]' where sys_directory_id=120402 and group_id=1`); err != nil {
		t.Fatal(err)
	}
	if _, err = published.Publish(ctx, tx, nil, "deployment"); err != nil {
		t.Fatal(err)
	}
}

// Run the real migration chain, including the first 1013 install and a later
// product file, in one deployment. Start with empty schemas to prevent installed definitions from granting a pre-existing exception.
func TestSystemFormUpgradeCannotClaimInstallExceptions(t *testing.T) {
	ctx := context.Background()
	db := installedTestPool(t)
	// This test temporarily exchanges whole schemas. Limit that operation to
	// the disposable per-package database created by scripts/go-test.sh.
	if db.Config().ConnConfig.Database != "xhsky_test_"+os.Getenv("GO_TEST_DB_TAG")+"store" {
		t.Skip("requires the disposable store package database from scripts/go-test.sh")
	}
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	t.Chdir(dir)
	if err = os.Mkdir("migrations", 0700); err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(root, "migrations", "[0-9][0-9][0-9][0-9]_*.sql"))
	if err != nil || len(files) == 0 {
		t.Fatal(files, err)
	}
	for _, file := range files {
		if filepath.Base(file)[:4] > "1015" {
			continue
		}
		if err = os.Symlink(file, filepath.Join("migrations", filepath.Base(file))); err != nil {
			t.Fatal(err)
		}
	}
	const invalid = `
		create table public.s4_private (id bigint primary key, password text, sys_org_id bigint);
		insert into sys_table(id,name,sys_tablecategory_id,isactive) values(181800,'S4_PRIVATE',100,'Y');
		insert into sys_column(id,sys_table_id,dbname,mask,coltype,obtainmanner,defaultvalue,isactive) values
			(181106,181800,'PASSWORD','0000000000','VARCHAR2(50)','byPage',null,'Y'),
			(990024,181800,'SYS_ORG_ID','0000000000','NUMBER(10)','trigger','1','Y'),
			(990025,181800,'ID','0000000000','NUMBER(10)','pk',null,'Y');
		-- Make an unexpected validation success rollback too. Never commit the replacement schemas.
		-- The chain stops at 1015, before 1051 renamed the product, so this file meets the former names.
		create function public.s4_unexpected_publish() returns trigger language plpgsql as $$
			begin raise exception 'invalid upgrade reached publication'; end $$;
		create trigger s4_unexpected before insert on bos_meta_published for each row execute function s4_unexpected_publish();`
	if err = os.WriteFile("migrations/9999_invalid_upgrade.sql", []byte(invalid), 0600); err != nil {
		t.Fatal(err)
	}
	// Preserve the installed package fixture, including its previous publications.
	// The migration creates all replacement objects in its own failed transaction.
	if _, err = db.Exec(ctx, `alter schema public rename to s4_saved_public;
		alter schema xhsky_meta_state rename to s4_saved_state;
		alter schema xhsky_meta_runtime rename to s4_saved_runtime;
		alter schema xhsky_legacy rename to s4_saved_legacy; create schema public`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec(ctx, `drop schema public restrict;
			alter schema s4_saved_public rename to public; alter schema s4_saved_runtime rename to xhsky_meta_runtime;
			alter schema s4_saved_legacy rename to xhsky_legacy; alter schema s4_saved_state rename to xhsky_meta_state`); err != nil {
			t.Error(err)
		}
	})
	var validation *published.ValidationError
	if err = store.Migrate(ctx, db); !errors.As(err, &validation) {
		t.Fatalf("expected A2 validation, got %v", err)
	}
	var isolation, sensitive bool
	for _, issue := range validation.Issues {
		isolation = isolation || issue.RecordID == 990024 && strings.Contains(issue.Reason, "隔离字段默认值")
		sensitive = sensitive || issue.RecordID == 181106 && strings.Contains(issue.Reason, "禁止新增敏感字段")
	}
	if !isolation || !sensitive {
		t.Fatalf("upgrade borrowed an initial installation exception: %v", validation)
	}
}
