package store_test

import (
	"context"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/published"
	"xh-sky/server/internal/store"
	"xh-sky/server/internal/testutil"
)

func TestOrganizationMigrationFreshAndExisting(t *testing.T) {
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
	exec := func(sql string) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	// Compare every runtime field except installation timestamps, plus the live grant.
	// reference_label_configured is backfilled by 1038, which this replay of 1009 does not run.
	snapshot := func() string {
		t.Helper()
		const q = `select jsonb_build_array(
			(select to_jsonb(t)-'modifieddate'-'creationdate'-'reference_label_configured' from xhsky_meta_runtime.sys_table t where id=187912),
			(select jsonb_agg(to_jsonb(c)-'modifieddate'-'creationdate' order by id) from xhsky_meta_runtime.sys_column c where sys_table_id=187912 or id=1305),
			(select to_jsonb(d)-'modifieddate'-'creationdate' from xhsky_meta_runtime.sys_directory d where id=187927),
			(select permission from b_groupperm where group_id=1 and sys_directory_id=187927),
			(select to_jsonb(o)-'modifieddate'-'creationdate' from sys_org o where id=1))::text`
		var value string
		if err := tx.QueryRow(ctx, q).Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	// The first publication contains both the self-reference and SYS_USERS links.
	var firstPublication bool
	if err := tx.QueryRow(ctx, `select snapshot->'sys_table' @> '[{"id":187912,"istree":"Y"}]'
		and snapshot->'sys_column' @> '[{"id":187918,"ref_column_id":187913}]'
		and snapshot->'sys_column' @> '[{"id":187919,"ref_column_id":1303},{"id":187922,"ref_column_id":1303},{"id":187923,"ref_column_id":1303}]'
		from xhsky_meta_published where publisher='deployment' order by version limit 1`).Scan(&firstPublication); err != nil || !firstPublication {
		t.Fatal("invalid first organization publication", err)
	}
	fresh := snapshot()
	var installed bool
	if err := tx.QueryRow(ctx, `select
		exists(select from xhsky_meta_runtime.sys_table t join xhsky_meta_runtime.sys_directory d on d.id=t.sys_directory_id
			join b_groupperm p on p.sys_directory_id=d.id and p.group_id=1 and p.permission=3
			where t.name='SYS_ORG' and t.istree='Y' and t.sys_tablecategory_id=110000 and t.pk_column_id=187913
			and t.parent_column_id=187918 and t.summary_column_id=187920 and d.sys_table_id=t.id)
		and (select count(*)=14 from xhsky_meta_runtime.sys_column where sys_table_id=187912)
		and (select count(*)=3 from xhsky_meta_runtime.sys_column where id in (187919,187922,187923) and ref_column_id=1303)
		and exists(select from xhsky_meta_runtime.sys_column where id=1305 and ref_column_id=187913 and nullable='N')
		and exists(select from sys_org where id=1 and sys_client_id=1 and issummary='N' and name='总部')
		and to_regprocedure('xhsky_legacy.o1_link_user_org()') is null`).Scan(&installed); err != nil || !installed {
		t.Fatal("incomplete initial installation", err)
	}

	exec(`update sys_column set ref_column_id=76,mask='0000000000',nullable='Y',modifiable='N',filter=null,
			xhsky_source=xhsky_source || '{"reference_table":10006}'::jsonb where id=1305;
		delete from b_groupperm where sys_directory_id=187927;
		delete from sys_directory where id=187927;
		delete from sys_column where sys_table_id=187912;
		delete from sys_table where id=187912;
		drop table sys_org;
		drop function xhsky_legacy.check_org_parent();
		update xhsky_user set sys_org_id=null where id=1;
		insert into xhsky_user(username,password_hash,display_name,sys_org_id) values
			('o1_zero','','zero',0),('o1_positive','','positive',81);`)
	// Install the legacy fixture as its own deployment so the upgrade is validated
	// against a published SYS_USERS field 1305 pointing to 76, not the fresh O1 snapshot.
	exec("delete from xhsky_meta_published")
	installEarlierFixtureSnapshot(t, ctx, tx, "deployment")
	exec(earlierMigrationForCurrentSchema(t, "1009_organization.sql"))
	exec("set constraints all immediate")
	if _, err = published.Publish(ctx, tx, nil, "deployment"); err != nil {
		t.Fatal(err)
	}
	if upgraded := snapshot(); upgraded != fresh {
		t.Fatalf("upgraded installation differs from initial installation\nfresh:    %s\nupgraded: %s", fresh, upgraded)
	}
	if err := tx.QueryRow(ctx, `select (select count(*)=2 from xhsky_user where (id=1 or username='o1_zero') and sys_org_id=1)
		and exists(select from xhsky_user where username='o1_positive' and sys_org_id=81)
		and to_regprocedure('xhsky_legacy.o1_link_user_org()') is null`).Scan(&installed); err != nil || !installed {
		t.Fatal("upgrade backfill or hook cleanup", err)
	}
	exec(`insert into sys_org(id,sys_client_id,name,parent_org_id) values(81,1,'分部',1),(82,1,'门店',81)`)
	for _, sql := range []string{
		"update sys_org set parent_org_id=82 where id=1",
		"insert into sys_org(sys_client_id,name,parent_org_id) values(2,'跨租户',1)",
		"insert into sys_org(sys_client_id,name,parent_org_id) values(1,'分部',1)",
		"insert into sys_org(sys_client_id,name) values(1,'总部')",
	} {
		sp, err := tx.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = sp.Exec(ctx, sql); err == nil {
			t.Fatal("invalid organization accepted", sql)
		}
		if err = sp.Rollback(ctx); err != nil {
			t.Fatal(err)
		}
	}
}

// The fixture represents a publication made before today's validation rules.
func installEarlierFixtureSnapshot(t *testing.T, ctx context.Context, tx pgx.Tx, publisher string, later ...string) {
	t.Helper()
	snapshot, err := published.Capture(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	for _, table := range later {
		delete(snapshot, table)
	}
	if err = published.Install(ctx, tx, snapshot); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, "insert into xhsky_meta_published(snapshot,publisher,change_summary) values($1,$2,'{}')", raw, publisher); err != nil {
		t.Fatal(err)
	}
}

// These replay tests use the installed schema supplied by go-test.sh. Translate
// complete table and column names in the historical SQL to rehearse its DML
// and constraints there. The template installation runs the original files.
// The product's own former names (bos_) are translated as well (1051).
func earlierMigrationForCurrentSchema(t *testing.T, file string) string {
	t.Helper()
	sql, err := os.ReadFile("../../migrations/" + file)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../testfixtures/testdata/rename_map.json")
	if err != nil {
		t.Fatal(err)
	}
	type rename struct{ Old, New string }
	var plan struct {
		Tables  []rename
		Columns []rename
	}
	if err := json.Unmarshal(raw, &plan); err != nil {
		t.Fatal(err)
	}
	names := map[string]string{}
	for _, entries := range [][]rename{plan.Tables, plan.Columns} {
		for _, entry := range entries {
			names[strings.ToLower(entry.Old)] = strings.ToLower(entry.New)
		}
	}
	renamed := regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`).ReplaceAllStringFunc(string(sql), func(token string) string {
		if name := names[strings.ToLower(token)]; name != "" {
			if token == strings.ToUpper(token) {
				return strings.ToUpper(name)
			}
			return name
		}
		return token
	})
	return testutil.CurrentSchemaSQL(renamed)
}
