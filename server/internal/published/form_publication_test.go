package published_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/published"
	"xh-sky/server/internal/security"
	"xh-sky/server/internal/store"
	"xh-sky/server/internal/testutil"
)

func formPublicationTx(t *testing.T) (context.Context, pgx.Tx) {
	t.Helper()
	ctx := context.Background()
	db, err := store.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	var name string
	if err = db.QueryRow(ctx, "select current_database()").Scan(&name); err != nil || !store.IsTestDatabase(name) {
		t.Fatal("isolated test database required", err)
	}
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	return ctx, tx
}

func TestInactiveSelfServiceDraftPublication(t *testing.T) {
	ctx, tx := formPublicationTx(t)
	exec := func(sql string) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	exec(`insert into sys_table(id,name,description,sys_tablecategory_id,isactive,mask)
		values(1980020,'F1_DRAFT','draft',100,'N','Q');
		insert into sys_column(sys_table_id,dbname,isactive,mask)
		select 1980020,k,'Y','0000000000' from unnest(array['ID','SYS_ORG_ID','SYS_CLIENT_ID']) k`)
	check := func(registered bool) {
		t.Helper()
		r := meta.NewRegistryStore()
		if err := r.Load(ctx, tx); err != nil {
			t.Fatal(err)
		}
		var recorded bool
		err := tx.QueryRow(ctx, "select exists(select from xhsky_form_sharing_history where sys_table_id=1980020)").Scan(&recorded)
		if err != nil || r.Current().HasTable("f1_draft") != registered || recorded != registered {
			t.Fatalf("expected registered=%t, registry=%t ledger=%t err=%v", registered, r.Current().HasTable("f1_draft"), recorded, err)
		}
	}
	if _, err := published.Publish(ctx, tx, nil, "F1"); err != nil {
		t.Fatal(err)
	}
	check(false)
	exec("update sys_table set description='edited' where id=1980020")
	if _, err := published.PublishDeployment(ctx, tx, published.InstallationDefinitions{}); err != nil {
		t.Fatal(err)
	}
	check(false)
	// An inactive draft still has to declare an existing physical boundary.
	exec(`create table f1_draft(sys_org_id bigint);
		update sys_column set isactive='N' where sys_table_id=1980020 and dbname='SYS_ORG_ID'`)
	checkBoundary := func() {
		t.Helper()
		_, err := published.Publish(ctx, tx, nil, "F1")
		var invalid *published.ValidationError
		if errors.As(err, &invalid) {
			for _, issue := range invalid.Issues {
				if issue.RecordID == 1980020 && issue.Field == "sys_org_id" {
					return
				}
			}
		}
		t.Fatalf("expected missing organization boundary, got %v", err)
	}
	checkBoundary()
	exec("update sys_column set isactive='Y' where sys_table_id=1980020 and dbname='SYS_ORG_ID'")
	if _, err := published.Publish(ctx, tx, nil, "F1"); err != nil {
		t.Fatal(err)
	}
	check(false)
	exec("alter table f1_draft drop column sys_org_id")
	checkBoundary() // The preceding snapshot had the physical boundary.
	exec(`alter table f1_draft add sys_org_id bigint, add sys_client_id bigint;
		update sys_table set props='{"cross_tenant_shared":true}' where id=1980020`)
	if _, err := published.Publish(ctx, tx, nil, "F1"); err != nil {
		t.Fatal(err)
	}
	check(false)
	// Only physical DDL changed since the last snapshot. Deployment must still
	// register the ID and persist its first policy, even for an inactive form.
	exec("alter table f1_draft add id bigint")
	if _, err := published.PublishDeployment(ctx, tx, published.InstallationDefinitions{}); err != nil {
		t.Fatal(err)
	}
	check(true)
	var shared bool
	if err := tx.QueryRow(ctx, "select cross_tenant_shared from xhsky_form_sharing_history where sys_table_id=1980020").Scan(&shared); err != nil || !shared {
		t.Fatal("first registered policy", shared, err)
	}
}

// Old snapshots could contain an inactive draft's planned ID and boundaries
// even when the draft had never had physical storage.
func TestLegacyDraftFirstRegistration(t *testing.T) {
	ctx, tx := formPublicationTx(t)
	exec := func(sql string) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	exec(`insert into sys_table(id,name,description,sys_tablecategory_id,isactive,mask)
		values(1980030,'F1_LEGACY_DRAFT','draft',100,'N','Q'),(1980033,'F1_UNBUILT','draft',100,'N','Q'),
		      (1980034,'F1_REAL_INACTIVE','registered',100,'N','Q'),
		      (1980035,'F1_REMOVED_STORAGE','registered',100,'N','Q');
		create table f1_removed_storage(id bigint,sys_org_id bigint,sys_client_id bigint);
		insert into sys_column(sys_table_id,dbname,isactive,mask)
		select 1980035,k,'Y','0000000000' from unnest(array['ID','SYS_ORG_ID','SYS_CLIENT_ID']) k;
		insert into sys_tablesql(sys_table_id,last_execution) values(1980035,'{"success":true,"operation":"create_table"}');
		create table f1_real_inactive(id bigint,sys_org_id bigint,sys_client_id bigint);
		insert into sys_column(sys_table_id,dbname,isactive,mask) values(1980033,'ID','Y','0000000000');
		insert into sys_column(sys_table_id,dbname,isactive,mask)
		select 1980034,k,'Y','0000000000' from unnest(array['ID','SYS_ORG_ID','SYS_CLIENT_ID']) k;
		insert into sys_column(sys_table_id,dbname,isactive,mask)
		select 1980030,k,'Y','0000000000' from unnest(array['ID','SYS_ORG_ID','SYS_CLIENT_ID']) k`)
	if _, err := published.Publish(ctx, tx, nil, "legacy setup"); err != nil {
		t.Fatal(err)
	}
	t.Run("recorded sharing ledger is required", func(t *testing.T) {
		missing, err := tx.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer missing.Rollback(ctx)
		if _, err := missing.Exec(ctx, "alter table public.xhsky_form_sharing_history rename to f1_missing_ledger"); err != nil {
			t.Fatal(err)
		}
		_, err = published.PublishDeployment(ctx, missing, published.InstallationDefinitions{})
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "42P01" || !strings.Contains(pgErr.Message, "xhsky_form_sharing_history") {
			t.Fatalf("deployment should reject a missing sharing ledger after 1017, got %v", err)
		}
	})
	// Strip the storage observations only in this rollback-only test fixture.
	exec(`update xhsky_meta_published p set published_at=published_at-interval '1 microsecond',snapshot=jsonb_set(snapshot,'{sys_column}',
		(select jsonb_agg(case when c->>'sys_table_id' in ('1980030','1980033','1980034','1980035')
			then c-'xhsky_physical'-'xhsky_unbuilt_boundary' else c end order by ord)
		 from jsonb_array_elements(snapshot->'sys_column') with ordinality rows(c,ord)))
		where version=(select max(version) from xhsky_meta_published)`)
	if _, err := published.PublishDeployment(ctx, tx, published.InstallationDefinitions{}); err != nil {
		t.Fatalf("legacy definitions blocked deployment: %v", err)
	}
	r := meta.NewRegistryStore()
	if err := r.Load(ctx, tx); err != nil || r.Current().HasTable("f1_legacy_draft") {
		t.Fatalf("legacy draft registered or prevented registry loading: %v", err)
	}
	// Keep only the legacy snapshot for 1020. One built draft was in that
	// snapshot without storage, the other has never been in any snapshot.
	exec("delete from xhsky_meta_published where version=(select max(version) from xhsky_meta_published)")
	const createTable = `CREATE TABLE "public"."f1_legacy_draft" (id bigint);`
	exec(createTable)
	err := security.AuditEvent(ctx, tx, 1, "table_sql.execute", 1980030, map[string]any{
		"table": "f1_legacy_draft", "sql": createTable, "result": "执行成功",
	})
	if err != nil {
		t.Fatal(err)
	}
	exec(`drop table f1_removed_storage;
		delete from sys_column where sys_table_id=1980030 and dbname<>'ID';
		update sys_table set props='{"cross_tenant_shared":true}' where id=1980030;
		insert into sys_table(id,name,description,sys_tablecategory_id,isactive,mask,props)
		values(1980031,'F1_BUILT_DRAFT','shared',100,'Y','Q','{"cross_tenant_shared":true}');
		insert into sys_column(sys_table_id,dbname,isactive,mask) values(1980031,'ID','Y','0000000000');
		create table f1_built_draft(id bigint)`)
	// Reproduce the real pre-1017 state inside this rollback-only test. Record
	// its application time just as the migration runner does after the SQL.
	legacyMigration, err := os.ReadFile("../../migrations/1017_form_sharing_history.sql")
	if err != nil {
		t.Fatal(err)
	}
	exec("alter table public.xhsky_form_sharing_history rename to f1_before_1017")
	exec(testutil.CurrentSchemaSQL(string(legacyMigration)))
	exec("update public.xhsky_migration set applied_at=clock_timestamp() where name='1017_form_sharing_history.sql'")
	countPolicy := func(query string, want int) {
		t.Helper()
		var got int
		if err := tx.QueryRow(ctx, query).Scan(&got); err != nil || got != want {
			t.Fatalf("count for %s: got=%d want=%d err=%v", query, got, want, err)
		}
	}
	countPolicy("select count(*) from xhsky_form_sharing_history where sys_table_id in (1980030,1980033,1980034,1980035) and not cross_tenant_shared", 4)
	migration, err := os.ReadFile("../../migrations/1020_form_publication_policy.sql")
	if err != nil {
		t.Fatal(err)
	}
	exec(testutil.CurrentSchemaSQL(string(migration)))
	countPolicy("select count(*) from xhsky_form_sharing_history where sys_table_id=1980033", 0)
	countPolicy("select count(*) from xhsky_form_sharing_history where sys_table_id in (1980034,1980035) and not cross_tenant_shared", 2)
	var count int
	if err := tx.QueryRow(ctx, "select count(*) from xhsky_form_sharing_history where sys_table_id in (1980030,1980031)").Scan(&count); err != nil || count != 0 {
		t.Fatalf("1020 locked a built draft before registration: count=%d err=%v", count, err)
	}
	if _, err := published.PublishDeployment(ctx, tx, published.InstallationDefinitions{}); err != nil {
		t.Fatal(err)
	}
	if err := r.Load(ctx, tx); err != nil {
		t.Fatal(err)
	}
	if err := catalog.ValidateSave(ctx, tx, 1, "sys_table", 1980033, map[string]any{"name": "f1_renamed"}); err != nil {
		t.Fatalf("corrected draft rename: %v", err)
	}
	exec("update sys_table set name='f1_renamed' where id=1980033")
	if _, err := published.Publish(ctx, tx, nil, "renamed legacy draft"); err != nil {
		t.Fatal(err)
	}
	countPolicy("select count(*) from xhsky_meta_runtime.sys_table where id=1980033 and name='f1_renamed'", 1)
	countPolicy("select count(*) from xhsky_form_sharing_history where sys_table_id=1980033", 0)
	for _, name := range []string{"f1_legacy_draft", "f1_built_draft"} {
		if !r.Current().HasTable(name) || !r.Current().CrossTenantShared(name) {
			t.Fatalf("missing shared registration for %s", name)
		}
	}
	if err := tx.QueryRow(ctx, "select count(*) from xhsky_form_sharing_history where sys_table_id in (1980030,1980031) and cross_tenant_shared").
		Scan(&count); err != nil || count != 2 {
		t.Fatalf("first registration: shared rows=%d err=%v", count, err)
	}
	// Even without a later ledger row, these snapshots explicitly record the
	// physical ID for both the active and inactive registered form.
	exec("delete from xhsky_form_sharing_history where sys_table_id in (1980030,1980031)")
	exec(testutil.CurrentSchemaSQL(string(migration)))
	if err := tx.QueryRow(ctx, "select count(*) from xhsky_form_sharing_history where sys_table_id in (1980030,1980031) and cross_tenant_shared").
		Scan(&count); err != nil || count != 2 {
		t.Fatalf("backfill of confirmed registrations: shared rows=%d err=%v", count, err)
	}
}

func TestLegacyRegisteredFormRequiresTenantRepair(t *testing.T) {
	ctx, tx := formPublicationTx(t)
	_, err := tx.Exec(ctx, `create table f1_pre_a4(id bigint);
		insert into sys_table(id,name,description,sys_tablecategory_id,isactive,mask)
		values(1980032,'F1_PRE_A4','legacy',100,'Y','Q');
		insert into sys_column(sys_table_id,dbname,isactive,mask) values(1980032,'ID','Y','0000000000');
		update xhsky_meta_published set snapshot=jsonb_set(jsonb_set(snapshot,'{sys_table}',
			(snapshot->'sys_table')||'[{"id":1980032,"name":"F1_PRE_A4","isactive":"Y"}]'),'{sys_column}',
			(snapshot->'sys_column')||'[{"id":1980032,"sys_table_id":1980032,"dbname":"ID","isactive":"Y"}]')
			where version=(select max(version) from xhsky_meta_published)`)
	if err != nil {
		t.Fatal(err)
	}
	before, err := published.Current(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	query, err := os.ReadFile("preflight_form_boundaries.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, status := range []string{"Y", "N"} {
		if _, err := tx.Exec(ctx, "update sys_table set isactive=$1 where id=1980032", status); err != nil {
			t.Fatal(err)
		}
		rows, err := tx.Query(ctx, string(query))
		if err != nil {
			t.Fatal(err)
		}
		found := map[string]bool{}
		for rows.Next() {
			var id int64
			var name, active, key string
			var declared, physical bool
			if err := rows.Scan(&id, &name, &active, &key, &declared, &physical); err != nil {
				t.Fatal(err)
			}
			if id == 1980032 && name == "F1_PRE_A4" && active == status && !declared && !physical {
				found[key] = true
			}
		}
		if err := rows.Err(); err != nil || !found["sys_client_id"] || !found["sys_org_id"] {
			t.Fatalf("preflight status=%s missing=%v err=%v", status, found, err)
		}
		_, err = published.PublishDeployment(ctx, tx, published.InstallationDefinitions{})
		var invalid *published.ValidationError
		if !errors.As(err, &invalid) {
			t.Fatalf("expected actionable boundary diagnostics, got %v", err)
		}
		missing := map[string]bool{}
		for _, issue := range invalid.Issues {
			if issue.RecordID == 1980032 && issue.Table == "f1_pre_a4" && strings.Contains(issue.Reason, "preflight_form_boundaries.sql") {
				missing[issue.Field] = true
			}
		}
		after, err := published.Current(ctx, tx)
		if err != nil || before.Version != after.Version || !missing["sys_client_id"] || !missing["sys_org_id"] {
			t.Fatalf("unsafe legacy publication: status=%s before=%v after=%v issues=%v err=%v", status, before.Version, after.Version, invalid, err)
		}
	}
}

func TestSystemFormProductIdentity(t *testing.T) {
	ctx, tx := formPublicationTx(t)
	if _, err := tx.Exec(ctx, `insert into sys_table(id,name,description,isactive) values (990020,'F1_OCCUPANT','old','Y')`); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		migration, relation, before, after, identity string
		id                                           int
		mismatch                                     bool
	}{
		{"table_missing", "sys_table", `{"description":"old"}`, `{"description":"new"}`, "", 990020, true},
		{"table_retire", "sys_table", `{"isactive":"Y"}`, `{"isactive":"N"}`, `{"name":"F1_PRODUCT"}`, 990020, true},
		{"column_missing", "sys_column", "", `{"sys_table_id":990020,"dbname":"FIELD"}`, "", 990021, true},
		{"column_wrong", "sys_column", "", `{"sys_table_id":990020,"dbname":"FIELD"}`, `{"table_name":"F1_PRODUCT"}`, 990021, true},
		{"column_accept", "sys_column", "", `{"sys_table_id":990020,"dbname":"FIELD"}`, `{"table_name":"F1_OCCUPANT"}`, 990021, false},
		{"table_accept", "sys_table", `{"description":"old"}`, `{"description":"new"}`, `{"name":"F1_OCCUPANT"}`, 990020, false},
	} {
		_, err := tx.Exec(ctx, `select xhsky_upgrade_system_form($1,$2,$3,nullif($4,'')::jsonb,$5::jsonb,nullif($6,'')::jsonb)`,
			tc.migration, tc.relation, tc.id, tc.before, tc.after, tc.identity)
		if err != nil {
			t.Fatal(tc.migration, err)
		}
		var reason string
		if err = tx.QueryRow(ctx, "select coalesce(reason,'') from xhsky_form_upgrade where migration=$1", tc.migration).Scan(&reason); err != nil ||
			(tc.mismatch && reason != "identity_mismatch") || (!tc.mismatch && reason != "") {
			t.Fatalf("%s: reason=%q err=%v", tc.migration, reason, err)
		}
	}
	var ok bool
	err := tx.QueryRow(ctx, `select isactive='Y' and description='new'
		and exists(select from sys_column where id=990021 and sys_table_id=t.id and dbname='FIELD')
		from sys_table t where id=990020`).Scan(&ok)
	if err != nil || !ok {
		t.Fatal("upgraded records", ok, err)
	}
}

func TestFormSharingHistoryCorrection(t *testing.T) {
	ctx, tx := formPublicationTx(t)
	migration, err := os.ReadFile("../../migrations/1020_form_publication_policy.sql")
	if err != nil {
		t.Fatal(err)
	}
	exec := func(sql string) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	exec(`delete from xhsky_meta_published;
		insert into sys_table(id,name,isactive,props) values
		(1980021,'F1_NEVER','N',null),(1980022,'F1_UNCERTAIN','N',null),
		(1980023,'F1_STORAGE','N','{"cross_tenant_shared":true}'),(1980024,'F1_REGISTERED','Y',null);
		create table f1_storage(other bigint);
		create table f1_registered(id bigint);
		create table f1_later_isolated(id bigint);
		insert into xhsky_form_sharing_history values(1980021,true),(1980022,false),(1980024,false),(1980025,true);
		insert into xhsky_meta_published(version,snapshot,publisher) overriding system value values
		(1,'{"sys_table":[{"id":1980021,"name":"F1_NEVER"},{"id":1980022,"name":"F1_UNCERTAIN"},{"id":1980024,"name":"F1_REGISTERED"},
		       {"id":1980026,"name":"F1_LATER_ISOLATED","isactive":"N","props":"{\"cross_tenant_shared\":true}"}],
		     "sys_column":[{"sys_table_id":1980026,"dbname":"ID","isactive":"Y"},{"sys_table_id":1980022,"dbname":"ID","isactive":"Y"}]}','F1'),
		(2,'{"sys_table":[{"id":1980024,"name":"F1_REGISTERED","isactive":"Y","props":"{\"cross_tenant_shared\":true}"},
		       {"id":1980026,"name":"F1_LATER_ISOLATED","isactive":"Y"}],
		     "sys_column":[{"sys_table_id":1980026,"dbname":"ID","isactive":"Y"},{"sys_table_id":1980024,"dbname":"ID","isactive":"Y"}]}','F1')`)
	exec(testutil.CurrentSchemaSQL(string(migration)))
	var ok bool
	err = tx.QueryRow(ctx, `select not exists(select from xhsky_form_sharing_history where sys_table_id=1980021)
		and (select not cross_tenant_shared from xhsky_form_sharing_history where sys_table_id=1980022)
		and not exists(select from xhsky_form_sharing_history where sys_table_id=1980023)
		and (select cross_tenant_shared from xhsky_form_sharing_history where sys_table_id=1980024)
		and (select not cross_tenant_shared from xhsky_form_sharing_history where sys_table_id=1980026)
		and (select cross_tenant_shared from xhsky_form_sharing_history where sys_table_id=1980025)`).Scan(&ok)
	if err != nil || !ok {
		t.Fatal("complete history correction", ok, err)
	}
	exec(`delete from xhsky_meta_published where version=1;
		insert into xhsky_form_sharing_history values(1980021,true);
		update xhsky_meta_published set snapshot=jsonb_set(snapshot,'{sys_table}',
			snapshot->'sys_table'||'[{"id":1980021,"name":"F1_NEVER"}]'::jsonb);
		delete from xhsky_form_sharing_history where sys_table_id=1980024`)
	exec(testutil.CurrentSchemaSQL(string(migration)))
	err = tx.QueryRow(ctx, `select (select cross_tenant_shared from xhsky_form_sharing_history where sys_table_id=1980021)
		and (select cross_tenant_shared from xhsky_form_sharing_history where sys_table_id=1980024)`).Scan(&ok)
	if err != nil || !ok {
		t.Fatal("incomplete history retention and registered snapshot backfill", ok, err)
	}
}
