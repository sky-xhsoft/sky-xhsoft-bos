package store_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
	"xh-sky/server/internal/published"
	"xh-sky/server/internal/store"
)

const productMigration = "1051_rename_product_xhsky.sql"

// Build the actual last pre-rename release offline. Its test driver selects
// the new disposable database namespace; installation and publication use the
// unmodified historical Go packages and the staged immutable SQL files.
func historicalInstall(t *testing.T, db *pgxpool.Pool, source string) {
	t.Helper()
	name := db.Config().ConnConfig.Database
	if !store.IsTestDatabase(name) {
		t.Fatal("historical installation requires a test database")
	}
	src := t.TempDir()
	cmd := exec.Command("bash", "-o", "pipefail", "-c", `git -C "$1" archive 9f1aeafd6cf641c2b258c960da5a25d0fac76358:server | tar -x -C "$2"`, "archive", filepath.Dir(filepath.Dir(source)), src)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("extract 1050 source: %v: %s", err, out)
	}
	const driver = `package main
import (
 "context"
 "log"
 "os"

 "github.com/jackc/pgx/v5/pgxpool"
 "sky-bos-next/server/internal/store"
)

func main() {
 ctx := context.Background()
 cfg, err := pgxpool.ParseConfig(os.Getenv("DATABASE_URL"))
 if err != nil { log.Fatal("invalid test connection") }
 cfg.ConnConfig.Database = os.Args[1]
 db, err := pgxpool.NewWithConfig(ctx,cfg)
 if err != nil { log.Fatal("test connection failed") }
 defer db.Close()
 if err := store.Install(ctx,db); err != nil { log.Fatal(err) }
}`
	if err := os.WriteFile(filepath.Join(src, "historical_install.go"), []byte(driver), 0600); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(src, "historical-install")
	cmd = exec.Command("go", "build", "-o", bin, "historical_install.go")
	cmd.Dir = src
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build 1050 installer: %v: %s", err, out)
	}
	cmd = exec.Command(bin, name)
	cmd.Env = append(os.Environ(), "BOS_ADMIN_PASSWORD="+os.Getenv("XHSKY_ADMIN_PASSWORD"))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("historical installation: %v: %s", err, out)
	}
}

// Called from the server directory with the isolated pool configuration.
func newMigrationDB(t *testing.T, base *pgxpool.Pool, suffix string) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	adminURL, tag := os.Getenv("XHSKY_TEST_ADMIN_URL"), os.Getenv("GO_TEST_DB_TAG")
	if adminURL == "" || tag == "" {
		t.Skip("requires a tagged scripts/go-test.sh run")
	}
	name := "xhsky_test_" + tag + suffix
	if !store.IsTestDatabase(name) {
		t.Fatal("invalid isolated database name", name)
	}
	admin, err := pgxpool.New(ctx, adminURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	// The name carries this run's GO_TEST_DB_TAG; a previous interrupted run may
	// have left it behind.
	if _, err = admin.Exec(ctx, "drop database if exists "+name+" with (force)"); err != nil {
		t.Fatal(err)
	}
	if _, err = admin.Exec(ctx, "create database "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(ctx, "drop database "+name); err != nil {
			t.Error(err)
		}
	})
	cfg := base.Config()
	cfg.ConnConfig.Database = name
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	return db
}

func TestProductMigration1051(t *testing.T) {
	ctx := context.Background()
	base := installedTestPool(t)
	source, err := filepath.Abs("migrations")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"fresh", "upgrade", "reinstall"} {
		t.Run(path, func(t *testing.T) {
			db := newMigrationDB(t, base, path+"51")
			if path != "fresh" {
				work := t.TempDir()
				stage := filepath.Join(work, "migrations")
				if err := os.Mkdir(stage, 0700); err != nil {
					t.Fatal(err)
				}
				files, err := filepath.Glob(filepath.Join(source, "[0-9][0-9][0-9][0-9]_*.sql"))
				if err != nil {
					t.Fatal(err)
				}
				for _, file := range files {
					if filepath.Base(file) >= productMigration {
						break
					}
					if err := os.Symlink(file, filepath.Join(stage, filepath.Base(file))); err != nil {
						t.Fatal(err)
					}
				}
				t.Chdir(work)
				historicalInstall(t, db, source)
				// Exercise string definitions as well as catalog-bound dependencies and
				// data that must survive without being rewritten.
				_, err = db.Exec(ctx, `create type bos_example as enum ('ok');
    create table bos_example_row(bos_col bos_example constraint bos_example_pk primary key);
    create function bos_example_fn() returns text language plpgsql as $$begin return 'bos_example_row'; end$$;
    create function bos_example_trigger() returns trigger language plpgsql as $$begin
      if tg_argv[0]<>'bos_col' or new.bos_col is null then raise exception 'invalid trigger argument'; end if; return new; end$$;
    create trigger bos_example_write before insert on bos_example_row for each row execute function bos_example_trigger('bos_col');
    create view bos_example_view as select bos_col,'bos_example_row'::text as rel from bos_example_row;
    insert into bos_example_row values('ok');
    insert into w_object_log(id,table_id,object_id,actor_id,action,request) overriding system value values(-1051,1,1,1,'M','{"sql":"from bos_user"}');
    insert into sys_tablesql(id,sys_table_id,sql_create) overriding system value values(-1051,10003,'select * from bos_user');
    insert into a_list_operation(id,actor_id,table_name,kind,metadata_revision,payload,expires_at)
      values('g2',1,'bos_user','modify','r','{"rows":[{"draft":{"bos_col":"bos_user"}}]}',now());
    insert into bos_meta_published(version,publisher,snapshot) overriding system value values
      (-1051,'g2','{"bos_fixture":[{"bos_col":"bos_legacy.callback"}],"bc_report_file":[{"filename":"test.sql","content":"\\x626f735f75736572"}]}');
    create table g2_receipt as select 'bos_migration'::regclass::oid ledger,sha256 from bos_migration where name like '1050\_%';
    update b_groupperm set fkfilters='[{"kind":"sql","field":"bos_user","sql":"bos_col = ''bos_literal''"}]', sqlfilter='{"kind":"predicate","field":"bos_col","values":["bos_col"]}' where group_id=1 and sys_directory_id=187927;`)
				if err != nil {
					t.Fatal(err)
				}
				// R1: records stay as written; report text attachments, workflow round
				// tables and saved view identifiers are renamed, their business values kept.
				_, err = db.Exec(ctx, `insert into b_audit(actor_id,operation,details) values(1,'g2.bos_op','{"sql":"from bos_user"}');
    with r as (insert into re_report(sys_client_id,name) values(1,'g2 report') returning id)
      insert into bc_report_file(report_id,filename,content) select id,'g2-1051.jrxml',
        convert_to('<jasperReport name="g2"><queryString>select * from bos_user where x=''bos_v''</queryString></jasperReport>','UTF8') from r;
    insert into d_workflow_round(document_table,document_id,round_no,snapshot,state,initiator_id) values('bos_user',1,1051,'{"bos_col":"bos_value"}','W',1);
    insert into bos_user_view(user_id,table_name,config) values(1,'bos_user','{"filter":{"kind":"predicate","field":"bos_col","values":["bos_v"]},"columns":["bos_col"],"title":"bos_t"}');
    update b_groupperm set filterdesc='bos_desc' where group_id=1 and sys_directory_id=187927;
    update a_list_operation set results='{"bos_k":"bos_v"}' where id='g2';`)
				if err != nil {
					t.Fatal(err)
				}
				if path == "reinstall" {
					// Reinstalling an existing installation where only the rename is
					// pending must not publish unrelated draft edits. Later migrations
					// do publish, so stage the files through 1051 for this step and
					// apply the rest as an ordinary upgrade afterwards.
					if err := os.Symlink(filepath.Join(source, productMigration), filepath.Join(stage, productMigration)); err != nil {
						t.Fatal(err)
					}
					if err := store.Install(ctx, db); err != nil {
						t.Fatal(err)
					}
					var leaked bool
					if err := db.QueryRow(ctx, `select exists(select from xhsky_meta_runtime.sys_tablesql where id=-1051)`).Scan(&leaked); err != nil || leaked {
						t.Fatalf("reinstall published a draft edit: %v (%v)", leaked, err)
					}
				}
				t.Chdir(filepath.Dir(source))
				if path == "reinstall" {
					err = store.Migrate(ctx, db)
				} else {
					err = store.Migrate(ctx, db)
				}
				if err != nil {
					t.Fatal(err)
				}
			} else if err := store.Install(ctx, db); err != nil {
				t.Fatal(err)
			}
			tx, err := db.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(ctx)
			var leftover string
			if err := tx.QueryRow(ctx, `select coalesce(string_agg(k||':'||n,', ' order by k,n),'') from (
    select 'schema' k,nspname::text n from pg_namespace union all select 'relation',relname from pg_class
    union all select 'column',c.relname||'.'||attname from pg_attribute a join pg_class c on c.oid=a.attrelid
      where attname ~* '^bos_' and attnum>0 and not attisdropped
    union all select 'function',proname from pg_proc union all select 'constraint',conname from pg_constraint
    union all select 'trigger',tgname from pg_trigger union all select 'type',typname from pg_type
    union all select 'function body',proname from pg_proc where prosrc ~* '\mbos[_.]'
    union all select 'view',relname from pg_class where relkind='v' and pg_get_viewdef(oid) ~* '\mbos[_.]'
    union all select 'function config',proname from pg_proc where array_to_string(proconfig,',') ~* '\mbos[_.]'
    union all select 'constraint def',conname from pg_constraint where pg_get_constraintdef(oid) ~* '\mbos[_.]'
    union all select 'default',adrelid::regclass||'.'||adnum from pg_attrdef where pg_get_expr(adbin,adrelid) ~* '\mbos[_.]'
    union all select 'index def',indexrelid::regclass::text from pg_index where pg_get_indexdef(indexrelid) ~* '\mbos[_.]'
    union all select 'trigger def',tgname from pg_trigger where not tgisinternal and pg_get_triggerdef(oid) ~* '\mbos[_.]'
    ) obj where n ~* '^bos_' or k in ('column','function body','view','function config','constraint def','default','index def','trigger def')`).Scan(&leftover); err != nil || leftover != "" {
				t.Fatalf("pre-rename objects remain: %s (%v)", leftover, err)
			}
			renameCheck(t, tx, `select exists(select from xhsky_migration where name=$1) and
    exists(select from xhsky_meta_runtime.sys_table where name='SYS_USERS') and
    xhsky_legacy.callback_name('SYS_TABLE','AC')='SYS_TABLE_AC'`, productMigration)
			renameExec(t, tx, `select xhsky_legacy.run_callback('SYS_TABLE','AM',10010)`)
			if _, err := published.Current(ctx, tx); err != nil {
				t.Fatal(err)
			}
			var hash string
			if err := tx.QueryRow(ctx, "select password_hash from xhsky_user where username=lower($1) and isactive", "Admin").Scan(&hash); err != nil {
				t.Fatal(err)
			}
			if bcrypt.CompareHashAndPassword([]byte(hash), []byte(os.Getenv("XHSKY_ADMIN_PASSWORD"))) != nil {
				t.Fatal("bootstrap login hash mismatch")
			}
			if path != "fresh" {
				renameExec(t, tx, `delete from xhsky_example_row; insert into xhsky_example_row values('ok')`)
				renameCheck(t, tx, `select xhsky_example_fn()='xhsky_example_row' and
    (select xhsky_col='ok' and rel='xhsky_example_row' from xhsky_example_view) and
    (select ledger='xhsky_migration'::regclass::oid and r.sha256=m.sha256 from g2_receipt r cross join xhsky_migration m where m.name like '1050\_%') and
    (select snapshot#>>'{xhsky_fixture,0,xhsky_col}'='xhsky_legacy.callback' and
        convert_from((snapshot#>>'{bc_report_file,0,content}')::bytea,'UTF8')='xhsky_user' from xhsky_meta_published where version=-1051) and
    (select fkfilters#>>'{0,sql}'='xhsky_col = ''bos_literal''' from b_groupperm where group_id=1 and sys_directory_id=187927) and
    (select request='{"sql":"from bos_user"}' from w_object_log where id=-1051) and
    (select sql_create='select * from xhsky_user' from sys_tablesql where id=-1051) and
    (select table_name='xhsky_user' and payload#>>'{rows,0,draft,xhsky_col}'='bos_user' from a_list_operation where id='g2') and
    (select sqlfilter->>'field'='xhsky_col' and sqlfilter#>>'{values,0}'='bos_col' and filterdesc='bos_desc' from b_groupperm where group_id=1 and sys_directory_id=187927) and
    (select operation='g2.bos_op' and details->>'sql'='from bos_user' from b_audit where operation='g2.bos_op') and
    (select convert_from(content,'UTF8')='<jasperReport name="g2"><queryString>select * from xhsky_user where x=''bos_v''</queryString></jasperReport>'
        from bc_report_file where filename='g2-1051.jrxml') and
    (select document_table='xhsky_user' and snapshot->>'xhsky_col'='bos_value' from d_workflow_round where round_no=1051) and
    (select table_name='xhsky_user' and config#>>'{filter,field}'='xhsky_col' and config#>>'{filter,values,0}'='bos_v' and
        config#>>'{columns,0}'='xhsky_col' and config->>'title'='bos_t' from xhsky_user_view where table_name='xhsky_user') and
    (select results->>'xhsky_k'='bos_v' from a_list_operation where id='g2')`)
			}
			// A publication after the rename captures, diffs and projects through
			// the renamed schemas and the xhsky.* settings.
			if _, err := published.Publish(ctx, tx, nil, "g2"); err != nil {
				t.Fatal(err)
			}
		})
	}
}
