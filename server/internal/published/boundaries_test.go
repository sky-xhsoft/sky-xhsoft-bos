package published_test

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/published"
	"xh-sky/server/internal/store"
	"xh-sky/server/internal/testutil"
)

// A publication rejects all offending records together, including a table and
// a physical field that were never part of the compiled registry.
func TestPublicationRejectsUnsafeMetadata(t *testing.T) {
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
	version, err := published.Current(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	_, err = tx.Exec(ctx, `
		create table public.a2_form(id bigint);
		insert into sys_table(id,name,description,isactive,xhsky_layouts) values
		  (989701,'A2_FORM','test','Y','[]'),(989702,'XHSKY_SESSION','test','N','[]');
		insert into sys_column(id,sys_table_id,dbname,isactive,mask,xhsky_source) values
		  (989701,989701,'ID','Y','0000000000','{}'),(989702,989701,'NEW_FIELD','Y','0000000000','{"physical":false}'),
		  (989703,989701,'PASSWORD_HASH','Y','0000000000','{}');
		update sys_column set isactive='N' where id=187901;
		update sys_column set obtainmanner='operate' where id=187902;
		update sys_column set obtainmanner='sysdate' where id=187903;
		update sys_column set defaultvalue='992' where id=187909;
		create table public.a2_private(id bigint, password text);
		insert into sys_table(id,name,isactive,filter) values(989710,'A2_PRIVATE','Y','PASSWORD is null');
		insert into sys_column(id,sys_table_id,dbname,isactive,mask) values
			(989711,989710,'ID','Y','0000000000'),(989712,989710,'PASSWORD','Y','0000000000');
		update sys_table set filter='ID in (select ID from XHSKY_SESSION)' where id=989701;
		update sys_table set realtable_id=(select id from sys_table where name='SYS_USERS') where id=989701;
		insert into xhsky_meta_published(snapshot,publisher)
		  select jsonb_set(snapshot,'{sys_column}',(snapshot->'sys_column')||'[{"id":989704,"sys_table_id":989701,"dbname":"SYS_ORG_ID","isactive":"Y"}]')||
		    jsonb_build_object('sys_table',(snapshot->'sys_table')||'[{"id":989701,"name":"A2_FORM"}]'),'prior boundary test'
		  from xhsky_meta_published order by version desc limit 1;

	`)
	if err != nil {
		t.Fatal(err)
	}
	prior, err := published.Current(ctx, tx)
	if err != nil || prior.Version <= version.Version {
		t.Fatal(prior, err)
	}
	_, err = published.Publish(ctx, tx, nil, "boundary test")
	var validation *published.ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("expected validation error, got %v", err)
	}
	for _, want := range []struct{ table, field, reason string }{
		{"a2_form", "NEW_FIELD", "请先在表SQL页签生成并执行创建语句"}, {"a2_form", "PASSWORD_HASH", "禁止新增敏感字段"},
		{"a2_form", "filter", "受保护的表"}, {"a2_private", "filter", "受保护的字段"},
		{"sys_refbytable", "SYS_CLIENT_ID", "默认值与服务器身份冲突"}, {"sys_option", "SYS_ORG_ID", "服务器身份"}, {"sys_process", "SYS_CLIENT_ID", "服务器身份"},
		{"a2_private", "PASSWORD", "禁止新增敏感字段"}, {"xhsky_session", "name", "禁止登记和发布系统内部表"}, {"sys_option", "sys_client_id", "启用物理隔离字段"},
		{"a2_form", "sys_org_id", "启用物理隔离字段"}, {"a2_form", "realtable_id", "普通业务基表"}, {"a2_form", "realtable_id", "物理隔离字段不一致"},
	} {
		found := false
		for _, issue := range validation.Issues {
			if issue.Table == want.table && issue.Field == want.field && strings.Contains(issue.Reason, want.reason) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("missing issue %+v in %v", want, validation)
		}
	}
	existing, err := published.DeploymentCatalog(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	definitions, err := published.CaptureInstalledDefinitions(ctx, tx, existing)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = published.PublishDeployment(ctx, tx, definitions); err == nil ||
		!strings.Contains(err.Error(), "a2_private / PASSWORD：禁止新增敏感字段") {
		t.Fatalf("deployment treated a pre-existing draft credential as installed: %v", err)
	}
	current, err := published.Current(ctx, tx)
	if err != nil || current.Version != prior.Version {
		t.Fatalf("rejected version advanced: %v %v", current, err)
	}
}

func TestBoundaryMigrationPublishesInstalledDefinitions(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var database string
	if err = db.QueryRow(ctx, "select current_database()").Scan(&database); err != nil || !store.IsTestDatabase(database) {
		t.Fatal("isolated test database required", err)
	}
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	// Keep one customized field ID. Other rows stand for an installation that
	// predates 1007, with all six physical relations already in public.
	if _, err = tx.Exec(ctx, `update public.sys_column set id=989777,isactive='N' where id=187909;
		delete from public.sys_column where id between 187901 and 187911`); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../../migrations/1007_metadata_boundaries.sql")
	if err != nil {
		t.Fatal(err)
	}
	// Replay the original migration's field-ID logic against the renamed schema,
	// under the product names that 1051 installed (CurrentSchemaSQL).
	names := strings.NewReplacer(
		"public.ad_column", "public.sys_column", "public.ad_table", "public.sys_table",
		"'ad_column'", "'sys_column'", "ad_table_id", "sys_table_id",
		"AD_OPTION", "SYS_OPTION", "AD_PROCESS", "SYS_PROCESS", "AD_REFBYTABLE", "SYS_REFBYTABLE",
		"AD_TRIGGER", "SYS_TRIGGER", "AD_CLIENT_ID", "SYS_CLIENT_ID", "AD_ORG_ID", "SYS_ORG_ID",
	)
	if _, err = tx.Exec(ctx, testutil.CurrentSchemaSQL(names.Replace(string(raw)))); err != nil {
		t.Fatal(err)
	}
	if _, err = published.Publish(ctx, tx, nil, "migration test"); err != nil {
		t.Fatal(err)
	}
	var count int
	var kept bool
	if err = tx.QueryRow(ctx, `select count(*),xhsky_legacy.seed_identity_deleted('sys_column',187909)
		from xhsky_meta_runtime.sys_column where (id between 187901 and 187911 or id=989777)
		and isactive='Y' and dbname in ('SYS_CLIENT_ID','SYS_ORG_ID')`).Scan(&count, &kept); err != nil || count != 11 || !kept {
		t.Fatalf("fields=%d customized identity preserved=%t err=%v", count, kept, err)
	}
}

func TestNewFormPublishesOnlyEnabledPhysicalColumns(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var database string
	if err = db.QueryRow(ctx, "select current_database()").Scan(&database); err != nil || !store.IsTestDatabase(database) {
		t.Fatal("isolated test database required", err)
	}
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `create table public.a2_form(id bigint,name text,old_field text,unregistered text);
		insert into sys_table(id,name,description,isactive,mask,sys_tablecategory_id,xhsky_layouts,filter)
		  values (989701,'A2_FORM','new form','Y','Q',100,'[]','{"kind":"predicate","field":"name","op":"eq","values":["test"]}');
		insert into sys_column(id,sys_table_id,dbname,isactive,mask,xhsky_source,displaytype) values
		  (989701,989701,'ID','Y','0000000000','{"physical":false}',null),
		  (989702,989701,'NAME','Y','1111111111','{}','text'),
		  (989703,989701,'(A2_FORM.ID+100)','Y','1111111111','{"physical":true,"key":"unregistered"}','hr'),
		  (989704,989701,'OLD_FIELD','N','1111111111','{}','text');`)
	if err != nil {
		t.Fatal(err)
	}
	v, err := published.Publish(ctx, tx, nil, "new form")
	if err != nil {
		t.Fatal(err)
	}
	s := meta.NewRegistryStore()
	if err = s.Load(ctx, tx); err != nil {
		t.Fatal(err)
	}
	got := s.Current().Columns("a2_form")
	if s.Current().Version() != v.Version || !slices.Equal(got, []string{"id", "name"}) {
		t.Fatalf("published columns %v", got)
	}
}
