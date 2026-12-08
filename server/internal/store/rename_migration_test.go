package store_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"xh-sky/server/internal/store"
	"xh-sky/server/internal/testutil"
)

const renameMigration = "../../migrations/1012_rename_forms_and_fields.sql"

func renameTestTx(t *testing.T) pgx.Tx {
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
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	return tx
}

func renameExec(t *testing.T, tx pgx.Tx, sql string) {
	t.Helper()
	if _, err := tx.Exec(context.Background(), sql); err != nil {
		t.Fatal(err)
	}
}

func renameCheck(t *testing.T, tx pgx.Tx, sql string, args ...any) {
	t.Helper()
	var ok bool
	if err := tx.QueryRow(context.Background(), sql, args...).Scan(&ok); err != nil || !ok {
		t.Fatalf("%s: %v (%v)", sql, ok, err)
	}
}

func renameSQLFile(t *testing.T, tx pgx.Tx, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// Migrations before 1051 name the product's former objects; the installed
	// test database carries the current names (reports/G2.md, "剩余命中与保留理由").
	renameExec(t, tx, testutil.CurrentSchemaSQL(string(data)))
}

// Replay the actual pre-1012 migrations. All schema changes roll back after the test.
func rename1011Tx(t *testing.T) pgx.Tx {
	t.Helper()
	tx := renameTestTx(t)
	renameExec(t, tx, `alter schema public rename to b2_saved_public;
		alter schema xhsky_legacy rename to b2_saved_legacy;
		alter schema xhsky_meta_runtime rename to b2_saved_runtime;
		do $$ begin if to_regnamespace('xhsky_meta_state') is not null then
			alter schema xhsky_meta_state rename to b2_saved_state; end if; end $$;
		create schema public`)
	files, err := filepath.Glob("../../migrations/[0-9][0-9][0-9][0-9]_*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range files {
		if path >= renameMigration {
			break
		}
		renameSQLFile(t, tx, path)
		renameExec(t, tx, "set constraints all immediate")
	}
	return tx
}

func requireRenamePreflightError(t *testing.T, tx pgx.Tx, expected ...string) {
	t.Helper()
	sp, err := tx.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	script, err := os.ReadFile(renameMigration)
	if err != nil {
		t.Fatal(err)
	}
	_, err = sp.Exec(context.Background(), testutil.CurrentSchemaSQL(string(script)))
	if err == nil {
		t.Fatal("1012 accepted an unsafe rename")
	}
	for _, fragment := range expected {
		if !strings.Contains(err.Error(), fragment) {
			t.Fatalf("missing diagnostic %q in %v", fragment, err)
		}
	}
	if err := sp.Rollback(context.Background()); err != nil {
		t.Fatal(err)
	}
	renameCheck(t, tx, `select to_regclass('public.ad_table') is not null and to_regclass('public.sys_table') is null`)
}

// Exercise the production SQL before first publication, including hooks absent
// from an installed database.
func TestRename1012BeforeFirstPublication(t *testing.T) {
	tx := rename1011Tx(t)
	renameExec(t, tx, `create view b2_reader as select ad_client_id from users;
		create table b2_extra(id bigint primary key,ad_report_id bigint,ad_client_id bigint,dw_img text);
		insert into ad_table(id,name) values(-11,'B2_EXTRA'),(-12,'AD_REPORT');
		insert into ad_column(id,ad_table_id,dbname,ref_column_id)
			values(-21,-12,'ID',null),(-22,-11,'AD_REPORT_ID',-21),(-23,-11,'AD_CLIENT_ID',null),(-24,-11,'DW_IMG',null);
		insert into b2_extra values(1,2,3,'DW_IMG');
		insert into a_export_preset(id,actor_id,table_name,name,columns,format)
			values('b2',1,'AD_TABLE','USERS','["AD_TABLECATEGORY_ID"]','csv');
		insert into xhsky_user(id,username,password_hash,display_name) values(1,'b2_test','','B2');
		insert into a_list_operation(id,actor_id,table_name,kind,metadata_revision,payload,expires_at)
			values('b2',1,'groups','modify','r','{"table":"groups","query":{"filter":{"name":"USERS","ad_client_id":1}}`+
		`,"rows":[{"draft":{"ad_client_id":"USERS"}}]}',now());
		insert into ad_tablesql(id,ad_table_id,sql_create) values(-25,-11,'select DW_IMG, AD_REPORT_ID from B2_EXTRA');
		insert into ad_report(id,ad_client_id,name) values(-1012,1,'B2');
		insert into bc_report_file(report_id,filename,content) values(-1012,'b2.jrxml',convert_to('select AD_TABLE_ID from AD_COLUMN','UTF8'));
		create function public.b2_ignore_write() returns trigger language plpgsql as $$ begin return new; end $$;
		create trigger b2_view_write instead of update on users for each row execute function public.b2_ignore_write();
		create temp table b2_trigger as select oid from pg_trigger where tgname='b2_view_write';
		grant select (ad_org_id) on users to public;
		create temp table b2_saved_view as select oid,relowner,relacl,reloptions from pg_class where oid='public.users'::regclass;
		create temp table b2_saved_column as select attacl from pg_attribute where attrelid='public.users'::regclass and attname='ad_org_id'`)
	// Execute a function that reads the original view row, then check that the
	// diagnostic lists every affected binding before any persistent rename.
	renameExec(t, tx, `create function public.b2_read_org() returns trigger language plpgsql as $$
		begin perform NEW.ad_org_id, OLD.ad_client_id; return new; end $$;
		create trigger b2_reads_fields instead of update on users for each row execute function b2_read_org();
		create trigger b2_reads_on_insert instead of insert on users for each row execute function b2_read_org();
		update users set ad_org_id=1 where id=1`)
	requireRenamePreflightError(t, tx, "custom view triggers", "users trigger b2_reads_fields",
		"users trigger b2_reads_on_insert", "b2_read_org()", "ad_client_id, ad_org_id")
	renameExec(t, tx, `create or replace function public.b2_read_org() returns trigger language plpgsql as $$
		begin perform NEW.sys_org_id, OLD.sys_client_id; return new; end $$`)
	// A destination occupied by a tenant object must roll back all preceding DDL.
	sp, err := tx.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	renameExec(t, sp, "create table sys_users(id integer)")
	script, err := os.ReadFile(renameMigration)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = sp.Exec(context.Background(), testutil.CurrentSchemaSQL(string(script))); err == nil {
		t.Fatal("occupied sys_users target accepted")
	}
	if err := sp.Rollback(context.Background()); err != nil {
		t.Fatal(err)
	}
	renameCheck(t, tx, `select to_regclass('public.ad_table') is not null and to_regclass('public.sys_table') is null`)
	renameSQLFile(t, tx, renameMigration)
	renameCheck(t, tx, `select c.oid=s.oid and c.relowner=s.relowner and c.relacl is not distinct from s.relacl
		and c.reloptions is not distinct from s.reloptions and
		(select attacl from pg_attribute where attrelid=c.oid and attname='sys_org_id')=(select attacl from b2_saved_column)
		from pg_class c cross join b2_saved_view s where c.oid='sys_users'::regclass`)
	renameCheck(t, tx, `select (select oid from b2_trigger)=(select oid from pg_trigger where tgrelid='sys_users'::regclass and tgname='b2_view_write')`)
	renameCheck(t, tx, `select (re_report_id,sys_client_id,dw_img)=(2,3,'DW_IMG') from b2_extra where id=1`)
	renameCheck(t, tx, `select array_agg(dbname order by id desc)=array['RE_REPORT_ID','SYS_CLIENT_ID','DW_IMG'] from sys_column where sys_table_id=-11`)
	renameCheck(t, tx, `select (table_name,name,columns)=('SYS_TABLE','USERS','["SYS_TABLECATEGORY_ID"]'::jsonb) from a_export_preset where id='b2'`)
	renameCheck(t, tx, `select table_name='sys_groups' and payload='{"table":"sys_groups","query":{"filter":{"name":"USERS","sys_client_id":1}}`+
		`,"rows":[{"draft":{"sys_client_id":"USERS"}}]}' from a_list_operation where id='b2'`)
	renameCheck(t, tx, `select sql_create='select DW_IMG, RE_REPORT_ID from B2_EXTRA' from sys_tablesql where id=-25`)
	renameCheck(t, tx, `select convert_from(content,'UTF8')='select SYS_TABLE_ID from SYS_COLUMN' from bc_report_file where report_id=-1012`)
	renameExec(t, tx, "select * from b2_reader limit 0; update sys_users set sys_org_id=1 where id=1")
	renameCheck(t, tx, `select reloptions @> array['security_barrier=true'] from pg_class where oid='sys_syscommand'::regclass`)
	renameCheck(t, tx, `select reloptions @> array['check_option=local'] from pg_class where oid='sys_v_param'::regclass`)
	renameExec(t, tx, `insert into sys_table(id,name,description) values(10085,'SYS_USERS','B2');
		insert into sys_column(id,sys_table_id,dbname) values(1303,10085,'ID'),(1305,10085,'SYS_ORG_ID');
		select xhsky_legacy.o1_link_user_org()`)
	renameCheck(t, tx, `select count(*)=2 from sys_column where id in (187804,187805) and ref_column_id=1303`)
	renameCheck(t, tx, `select ref_column_id=187913 from sys_column where id=1305`)
}

func TestRename1012AttachmentEncodingAndFreeText(t *testing.T) {
	tx := rename1011Tx(t)
	renameExec(t, tx, `
		insert into ad_table(id,name,props) values
			(-1012,'B2_EXTRA','{"notes":"groups of users in a Directory","field":"AD_CLIENT_ID"}');
		insert into ad_column(id,ad_table_id,dbname,name,comments,defaultvalue) values
			(-1012,-1012,'ID','groups of users','groups of users in a Directory: USERS, ad_client_id, USERSHIP','groups');
		insert into ad_report(id,ad_client_id,name) values(-1012,1,'B2');
		insert into ad_v_cxtab_category(id,name) values(-1012,'B2');
		insert into ad_v_cxtab(id,ad_client_id,name,ad_cxtab_category_id,ad_table_id,ad_processqueue_id)
			values(-1012,1,'B2',-1012,-1012,120250);
		insert into bc_report_file(report_id,filename,content)
			values(-1012,'gbk.jrxml',decode('b2e2cad441445f5441424c45','hex'));
		insert into bc_ba_template_file(cxtab_id,filename,content)
			values(-1012,'utf8.sql',convert_to('select AD_CLIENT_ID from USERS','UTF8'));
		insert into xhsky_meta_published(snapshot,publisher,change_summary)
		select jsonb_build_object(
			'ad_table',(select jsonb_agg(t) from ad_table t where id=-1012),
			'ad_column',(select jsonb_agg(to_jsonb(c) || jsonb_build_object('name','groups of users'))
				from ad_column c where id=-1012),
			'bc_report_file',(select jsonb_agg(f) from bc_report_file f where report_id=-1012),
			'bc_ba_template_file',(select jsonb_agg(f) from bc_ba_template_file f where cxtab_id=-1012)),
			'F5 fixture','{}'`)
	renameSQLFile(t, tx, renameMigration)
	renameCheck(t, tx, `select
		(select encode(content,'hex') from bc_report_file where report_id=-1012)='b2e2cad441445f5441424c45'
		and (select convert_from(content,'UTF8') from bc_ba_template_file where cxtab_id=-1012)
			='select SYS_CLIENT_ID from SYS_USERS'`)
	var name, defaultValue, comments, notes, field string
	err := tx.QueryRow(context.Background(), `select c.name,c.defaultvalue,c.comments,t.props::jsonb->>'notes',t.props::jsonb->>'field'
		from sys_column c join sys_table t on t.id=c.sys_table_id where c.id=-1012`).
		Scan(&name, &defaultValue, &comments, &notes, &field)
	if err != nil || name != "B2_EXTRA.ID" || defaultValue != "groups" ||
		comments != "groups of users in a Directory: SYS_USERS, sys_client_id, USERSHIP" ||
		notes != "groups of users in a Directory" || field != "SYS_CLIENT_ID" {
		t.Fatalf("migrated free text: name=%q default=%q comments=%q notes=%q field=%q (%v)",
			name, defaultValue, comments, notes, field, err)
	}
	renameCheck(t, tx, `select
		snapshot#>'{bc_report_file,0,content}'=(select to_jsonb(content) from bc_report_file where report_id=-1012)
		and snapshot#>'{bc_ba_template_file,0,content}'=(select to_jsonb(content) from bc_ba_template_file where cxtab_id=-1012)
		and snapshot#>>'{sys_column,0,name}'='groups of users'
		and snapshot#>>'{sys_column,0,comments}'=(select comments from sys_column where id=-1012)
		and snapshot#>>'{sys_table,0,props}'=(select props from sys_table where id=-1012)
		from xhsky_meta_published order by version desc limit 1`)
}

func TestRename1012PermissionScopes(t *testing.T) {
	tx := rename1011Tx(t)
	renameExec(t, tx, `update b_groupperm set
		sqlfilter=$json$ {"kind":"and","terms":[{"kind":"predicate","field":"ad_org_id","op":"eq","context":"orgId"},
		    {"kind":"not","terms":[{"kind":"predicate","field":"name","op":"in","values":["USERS","ad_org_id","O'Brien"]}]}]} $json$,
		fkfilters=$json$[{"kind":"predicate","field":"ad_client_id","op":"in","values":[1,2]},
		    {"kind":"sql","field":"ad_org","sql":"AD_ORG.AD_ORG_ID > 0 AND NAME IN ('USERS','O''Brien AD_ORG_ID') AND AD_CLIENT_ID='$AD_CLIENT_ID$'"}]$json$
		where group_id=1 and directory_id=187927;
		update ad_table set filter='{"kind":"and","terms":[{"kind":"predicate","field":"AD_CLIENT_ID","op":"eq","values":[1]},{"kind":"predicate"`+
		`,"field":"name","op":"eq","values":["AD_CLIENT_ID"]}]}' where id=187912;
		insert into b_audit(actor_id,operation,details) select 1,'permissions',
		    jsonb_build_object('changes',jsonb_build_array(jsonb_build_object('scope_before',sqlfilter,'fkfilters_after',fkfilters)))
		    from b_groupperm where group_id=1 and directory_id=187927`)
	renameSQLFile(t, tx, renameMigration)
	renameCheck(t, tx, `select sqlfilter=$json$ {"kind":"and","terms":[{"kind":"predicate","field":"sys_org_id","op":"eq","context":"orgId"},
		    {"kind":"not","terms":[{"kind":"predicate","field":"name","op":"in","values":["USERS","ad_org_id","O'Brien"]}]}]} $json$
		and fkfilters=$json$[{"kind":"predicate","field":"sys_client_id","op":"in","values":[1,2]},
		    {"kind":"sql","field":"sys_org","sql":"SYS_ORG.SYS_ORG_ID > 0 AND NAME IN ('USERS','O''Brien AD_ORG_ID') AND SYS_CLIENT_ID='$SYS_CLIENT_ID$'"}]$json$
		from b_groupperm where group_id=1 and sys_directory_id=187927`)
	renameCheck(t, tx, `select filter::jsonb='{"kind":"and","terms":[{"kind":"predicate","field":"SYS_CLIENT_ID","op":"eq","values":[1]}`+
		`,{"kind":"predicate","field":"name","op":"eq","values":["AD_CLIENT_ID"]}]}' from sys_table where id=187912`)
	renameCheck(t, tx, `select a.details#>'{changes,0,scope_before}'=p.sqlfilter and a.details#>'{changes,0,fkfilters_after}'=p.fkfilters
		from b_audit a cross join b_groupperm p where a.operation='permissions' and p.group_id=1 and p.sys_directory_id=187927`)
}

func TestRename1012F1DraftAndRuntime(t *testing.T) {
	tx := rename1011Tx(t)
	renameExec(t, tx, `create table b2_extra(id bigint,ad_report_id bigint);
		create table xhsky_meta_runtime.b2_extra (like public.b2_extra);
		create table b2_ordinary(ad_report_id text);
		insert into ad_table(id,name) values(-11,'B2_EXTRA'),(-12,'AD_REPORT'),(-13,'B2_ORDINARY');
		insert into ad_table(id,name,realtable_id) values(-14,'B2_ALIAS',-11);
		insert into ad_column(id,ad_table_id,dbname,ref_column_id) values
		    (-21,-12,'ID',null),(-22,-11,'AD_REPORT_ID',-21),(-23,-13,'AD_REPORT_ID',null);
		create table xhsky_meta_runtime.ad_table as table public.ad_table;
		create table xhsky_meta_runtime.ad_column as table public.ad_column;
		update xhsky_meta_runtime.ad_column set id=-24,ad_table_id=-14 where id=-22;
		insert into xhsky_meta_published(snapshot,publisher) select jsonb_build_object(
		    'ad_table',(select jsonb_agg(to_jsonb(t)) from xhsky_meta_runtime.ad_table t),
		    'ad_column',(select jsonb_agg(to_jsonb(c)) from xhsky_meta_runtime.ad_column c),
		    'b2_extra','[{"id":1,"ad_report_id":123}]'::jsonb),'deployment';
		update ad_column set ref_column_id=null where id=-22`)
	requireRenamePreflightError(t, tx, "conflicting F1 definitions", "b2_extra.ad_report_id",
		"public.b2_extra field_id=-22 ref_column_id=NULL target=NULL => ad_report_id",
		"xhsky_meta_runtime.b2_alias field_id=-24 ref_column_id=-21 target=AD_REPORT => re_report_id")
	renameExec(t, tx, "update ad_column set ref_column_id=-21 where id=-22")
	renameSQLFile(t, tx, renameMigration)
	for _, schema := range []string{"public", "xhsky_meta_runtime"} {
		renameCheck(t, tx, `select exists(select from pg_attribute where attrelid=$1::regclass and attname='re_report_id')
			and not exists(select from pg_attribute where attrelid=$1::regclass and attname='ad_report_id')`, schema+".b2_extra")
		renameCheck(t, tx, "select dbname='RE_REPORT_ID' and ref_column_id=-21 from "+schema+".sys_column where id in (-22,-24)")
		renameCheck(t, tx, "select dbname='AD_REPORT_ID' and ref_column_id is null from "+schema+".sys_column where id=-23")
	}
	renameExec(t, tx, "select ad_report_id from b2_ordinary limit 0")
	renameCheck(t, tx, `select bool_and(snapshot->'b2_extra'='[{"id":1,"re_report_id":123}]'::jsonb
		and snapshot->'sys_column' @> '[{"id":-24,"dbname":"RE_REPORT_ID","ref_column_id":-21},{"id":-23,"dbname":"AD_REPORT_ID"}]') from xhsky_meta_published`)
}

// B1's inventory is independent of the SQL. Check every mapped location and
// scan its catalog of searchable properties, including saved publication JSON.
func TestRename1012Installed(t *testing.T) {
	ctx := context.Background()
	tx := renameTestTx(t)
	var old bool
	if err := tx.QueryRow(ctx, "select to_regclass('public.ad_table') is not null").Scan(&old); err != nil {
		t.Fatal(err)
	}
	if old { // Also usable on the real, seeded 1011 upgrade fixture.
		renameExec(t, tx, `create temp table b2_state_before as
			select (select max(version) from xhsky_meta_published) version, 'xhsky_meta_state.ad_sequence'::regclass::oid seq_oid`+
			`,'xhsky_meta_state.ad_processqueue'::regclass::oid queue_oid,
			(select jsonb_agg(to_jsonb(s) order by id) from xhsky_meta_state.ad_sequence s) sequences,
			(select jsonb_agg(to_jsonb(s) order by id) from xhsky_meta_state.ad_processqueue s) queues`)
		renameSQLFile(t, tx, renameMigration)
		renameCheck(t, tx, `select version<(select max(version) from xhsky_meta_published) and seq_oid='xhsky_meta_state.sys_sequence'::regclass::oid`+
			` and queue_oid='xhsky_meta_state.sys_processqueue'::regclass::oid
			and sequences is not distinct from (select jsonb_agg(to_jsonb(s) order by id) from xhsky_meta_state.sys_sequence s)
			and queues is not distinct from (select jsonb_agg(to_jsonb(s) order by id) from xhsky_meta_state.sys_processqueue s)
			from b2_state_before`)
	}
	var inventory struct {
		Tables    []struct{ Old, New string }
		Relations []struct{ Schema, Old, New string }
		Columns   []struct{ Schema, Relation, Old, New string }
		TextScan  map[string]map[string]struct{ Columns []string } `json:"text_scan"`
	}
	data, err := os.ReadFile("../testfixtures/testdata/rename_map.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &inventory); err != nil {
		t.Fatal(err)
	}
	rels := map[string]string{}
	words := map[string]bool{}
	for _, form := range inventory.Tables {
		if form.Old != form.New {
			words[strings.ToLower(form.Old)] = true
		}
	}
	for _, rel := range inventory.Relations {
		// The B1 inventory is written with the names that 1051 replaced. Its keys
		// keep those names to pair old and new; the relations are looked up by
		// their current names.
		before, after := rel.Schema+"."+rel.Old, testutil.CurrentSchemaSQL(rel.Schema+"."+rel.New)
		renameCheck(t, tx, "select to_regclass($1) is null and to_regclass($2) is not null", before, after)
		rels[before] = after
	}
	columns := map[string]string{}
	for _, col := range inventory.Columns {
		words[col.Old] = true
		before := col.Schema + "." + col.Relation
		columns[before+"."+col.Old] = col.New
		after := rels[before]
		if after == "" {
			after = testutil.CurrentSchemaSQL(before)
		}
		renameCheck(t, tx, `select count(*)=1 and bool_and(attname=$3) from pg_attribute
			where attrelid=$1::regclass and attname in ($2,$3) and attnum>0 and not attisdropped`, after, col.Old, col.New)
	}

	// Module/JSP routes and workflow's "users": [...] are independent names.
	var tokens []string
	for word := range words {
		if word != "users" && word != "groups" {
			tokens = append(tokens, word)
		}
	}
	sort.Strings(tokens)
	// "catalog.directory" is the form-role key added by 1036, not the old table name.
	pattern := `(?<!/b/)(?<!/b/security/)(?<!catalog\.)\m(` + strings.Join(tokens, "|") + `|users(?!"[[:space:]]*:[[:space:]]*\[)|groups(?!/permission_copy\.jsp))\M`
	checkText := func(name, query string) {
		t.Helper()
		var token string
		if err := tx.QueryRow(ctx, query, pattern).Scan(&token); err != pgx.ErrNoRows {
			t.Errorf("%s: old identifier %q (%v)", name, token, err)
		}
	}
	// xhsky_ui_compat (1037) and xhsky_report_print_compat (1041) post-date the rename and use
	// "directory" as an English word / PL/pgSQL variable; xhsky_form_role_contract (1036) is a
	// view over the "catalog.directory" role key.
	checkText("functions", `select (regexp_match(prosrc collate "C",$1,'i'))[1] from pg_proc
		where pronamespace in ('xhsky_legacy'::regnamespace,'xhsky_meta_state'::regnamespace,'public'::regnamespace)
		and proname not in ('xhsky_ui_compat','xhsky_report_print_compat') and prosrc collate "C" ~* $1 limit 1`)
	checkText("views", `select (regexp_match(definition collate "C",$1,'i'))[1] from pg_views
		where schemaname in ('public','xhsky_meta_runtime') and viewname<>'xhsky_form_role_contract' and definition collate "C" ~* $1 limit 1`)
	for _, schema := range []string{"public", "xhsky_meta_runtime"} {
		for _, table := range []string{"bc_report_file", "bc_ba_template_file"} {
			relation := pgx.Identifier{schema, table}.Sanitize()
			checkText(relation+".content", "select (regexp_match(body collate \"C\",$1,'i'))[1] from (select case when filename ~* '\\.(jrxml|xml"+
				"|sql|json|txt)$' then convert_from(content,'UTF8') end body from "+relation+") r where body collate \"C\" ~* $1 limit 1")
		}
	}
	for before, spec := range inventory.TextScan["installed"] {
		after := rels[before]
		if after == "" {
			after = testutil.CurrentSchemaSQL(before)
		}
		var exists bool // Later cards dropped some relations of the historical inventory.
		if err := tx.QueryRow(ctx, "select to_regclass($1) is not null", after).Scan(&exists); err != nil || !exists {
			continue
		}
		var attrs []string
		for _, attr := range spec.Columns {
			if mapped := columns[before+"."+attr]; mapped != "" {
				attr = mapped
			}
			// Product-prefixed columns (bos_source) were renamed by 1051 as well.
			attr = testutil.CurrentSchemaSQL(attr)
			// Grant constants may deliberately spell old identifiers. Scan only
			// scope identifiers and SQL outside quoted business literals.
			if before == "public.b_groupperm" && (attr == "sqlfilter" || attr == "fkfilters") {
				attrs = append(attrs, "jsonb_path_query_array("+attr+", '$.**.field')::text",
					"jsonb_path_query_array("+attr+", '$.**.context')::text",
					`(select string_agg(regexp_replace(regexp_replace(e#>>'{}',
						$q$'(\$[a-zA-Z_][a-zA-Z_0-9]*\$)'$q$, '\1', 'g'),
						$q$'(?:[^']|'')*'$q$, '', 'g'),' ') from jsonb_path_query(`+attr+`, '$.**.sql') e)`)
				continue
			}
			if after == "public.xhsky_meta_published" && attr == "snapshot" {
				// Tables created by 1037/1041 have a native directory_id column.
				attrs = append(attrs, "coalesce((snapshot-'sys_command_binding'-'sys_report_navigation')::text,'')")
				continue
			}
			attrs = append(attrs, "coalesce("+pgx.Identifier{attr}.Sanitize()+"::text,'')")
		}
		relation := pgx.Identifier(strings.Split(after, ".")).Sanitize()
		// One separator per column keeps identifiers on opposite sides distinct.
		checkText(after, "select (regexp_match(value collate \"C\",$1,'i'))[1] from (select concat_ws(' ', "+
			strings.Join(attrs, ", ")+") as value from "+relation+") s where value collate \"C\" ~* $1 limit 1")
	}
	for _, schema := range []string{"public", "xhsky_meta_runtime"} {
		table := pgx.Identifier{schema, "sys_column"}.Sanitize()
		renameCheck(t, tx, "select not exists(select from "+table+" c where ref_column_id is not null and not exists(select from "+table+
			" d where d.id=c.ref_column_id))")
		renameCheck(t, tx, "select ref_column_id=187913 from "+table+" where id=1305")
	}
	renameCheck(t, tx, `select count(*)=2 from sys_table t join sys_table d on d.id=t.realtable_id
		where (t.name,d.name) in (('SYS_SYSCOMMAND','SYS_DIRECTORY'),('SYS_V_PARAM','SYS_PARAM'))`)
	renameCheck(t, tx, `select xhsky_legacy.callback_name('SYS_TABLE','AC')='SYS_TABLE_AC'
		and exists(select from xhsky_legacy.callback where name='SYS_TABLE_AC' and fn='ad_table_ac')`)
	renameExec(t, tx, "insert into sys_org(id,sys_client_id,name,parent_org_id) values(90001012,1,'B2',1)")
	renameCheck(t, tx, `select not exists (select from xhsky_meta_published v,
		lateral jsonb_array_elements(v.snapshot->'sys_column') c
		where c->>'id' in ('62695','62730') and c->>'ref_column_id' is not null)`)
	// The base installation seeds no sequences any more; keep one row to exercise the update.
	renameExec(t, tx, `insert into xhsky_meta_state.sys_sequence(id,currentnext) select -10120,0 where not exists(select from xhsky_meta_state.sys_sequence)`)
	renameExec(t, tx, `update xhsky_meta_state.sys_sequence set currentnext=1012 where id=(select min(id) from xhsky_meta_state.sys_sequence)`)
	renameCheck(t, tx, `select currentnext=1012 from xhsky_meta_state.sys_sequence order by id limit 1`)
	renameExec(t, tx, `do $$ begin
		update sys_org set parent_org_id=90001012 where id=1;
		raise exception 'organization cycle accepted';
		exception when check_violation then
			if sqlerrm <> '上级组织不能是自身或下级' then raise; end if;
		end $$`)
	renameExec(t, tx, "select xhsky_legacy.run_callback('SYS_TABLE','AM',10010)")
	runRenameLegacyFunctions(t, tx)
}

// Execute the legacy routines with actual 1011 seed data and isolate each
// routine's writes. Trigger functions run via ordinary DML on their own tables.
func runRenameLegacyFunctions(t *testing.T, tx pgx.Tx) {
	t.Helper()
	const formID = -1012
	renameExec(t, tx, `insert into sys_table(id,name,description,mask) values(-1012,'B2_CALLBACK','B2','AMDQ');
		select xhsky_legacy.ad_table_ac(-1012);
		insert into sys_sequence(id,name) values (-1012,'B2_UNUSED')`)
	renameCheck(t, tx, `select count(*)=2 from sys_column where sys_table_id=$1 and dbname in ('SYS_CLIENT_ID','SYS_ORG_ID')`, formID)
	samples := []string{
		"ad_column_acm((select id from sys_column where sys_table_id=-1012 and dbname='OWNERID'),false)",
		"ad_column_bd((select id from sys_column where sys_table_id=-1012 and dbname='MODIFIERID'))",
		"ad_column_check_ondelete(20)", "ad_columnsgrade_ac((select min(id) from sys_columnsgrade))",
		"ad_columnsgrade_sync(20,1)", "ad_limitvalue_group_bd(-1012)",
		"ad_sequence_bd(-1012)", "ad_table_bd(-1012)",
		"users_ac(1)", "d_document_state('q4_test_document',1)",
	}
	for _, fn := range strings.Fields(`b_seed_demo_actions bc_metadata cx13_report_analysis cx14_report_fields
		cx14_report_navigation cx20_report_maintenance cx2_ad_table_relations cx2_legend_select
		cx3_refby_modes
		list_option_style_demo r_apply_legacy_display r_apply_legacy_metadata r_apply_menu_structure
		r_move_report_directory r_refby_legacy_inlinemode r_seed_legacy_actions r_sync_refbytable
		z_apply_decisions z_backfill_ad_table z_enable_callbacks`) {
		samples = append(samples, fn+"()")
	}
	for _, call := range samples {
		t.Run(strings.Split(call, "(")[0], func(t *testing.T) {
			sp, err := tx.Begin(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			defer sp.Rollback(context.Background())
			renameExec(t, sp, "select xhsky_legacy."+call)
		})
	}
	renameExec(t, tx, `update sys_table set name='B2_CHANGED',realtable_id=null where id=-1012;
		update xhsky_user set isactive=isactive where id=1`)
	renameCheck(t, tx, `select bool_and(name like 'B2_CHANGED.%') from sys_column where sys_table_id=-1012`)
}
