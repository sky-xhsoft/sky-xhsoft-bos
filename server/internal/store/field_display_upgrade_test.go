package store_test

import (
	"os"
	"path/filepath"
	"testing"

	"xh-sky/server/internal/store"
)

// H6: SYS_COLUMN display parameters, display conditions and the field configurations
// that replace the client's per-table controls, on a fresh install and on an upgrade.
func TestFieldDisplayMigration(t *testing.T) {
	base := installedTestPool(t)
	source, err := filepath.Abs("migrations")
	if err != nil {
		t.Fatal(err)
	}
	const migration = "1054_field_display_props.sql"
	for _, path := range []string{"fresh", "upgrade"} {
		t.Run(path, func(t *testing.T) {
			db := newMigrationDB(t, base, path+"54")
			stage := filepath.Join(t.TempDir(), "migrations")
			if err := os.Mkdir(stage, 0700); err != nil {
				t.Fatal(err)
			}
			files, err := filepath.Glob(filepath.Join(source, "*.sql"))
			if err != nil {
				t.Fatal(err)
			}
			for _, file := range files {
				name := filepath.Base(file)
				if name > migration || path == "upgrade" && name == migration {
					continue
				}
				if err = os.Symlink(file, filepath.Join(stage, name)); err != nil {
					t.Fatal(err)
				}
			}
			t.Chdir(filepath.Dir(stage))
			if err = store.Install(t.Context(), db); err != nil {
				t.Fatal(err)
			}
			if path == "upgrade" {
				// A site-customized factory field keeps its value; a site form gets the
				// same blank / log-section configuration.
				if _, err = db.Exec(t.Context(), `update public.sys_column set displaytype='select' where id=131070;
 insert into public.sys_table(id,name,description,mask,isactive,sys_tablecategory_id)
   select 1999001,'H6_SITE','H6',mask,'N',sys_tablecategory_id from public.sys_table where id=12729;
 insert into public.sys_column(id,sys_table_id,name,dbname,description,coltype,mask,displaytype,isactive,xhsky_source) values
   (1999002,1999001,'H6_SITE.SEP','(H6_SITE.ID+111)','分隔','VARCHAR2(30)','0010001001','text','Y','{"physical":false}'),
   (1999003,1999001,'H6_SITE.LOG','(H6_SITE.ID+100)','日志','VARCHAR2(30)','0010001001','hr','Y','{"physical":false,"key":"ba_logs"}')`); err != nil {
					t.Fatal(err)
				}
				if err = os.Symlink(filepath.Join(source, migration), filepath.Join(stage, migration)); err != nil {
					t.Fatal(err)
				}
				if err = store.Migrate(t.Context(), db); err != nil {
					t.Fatal(err)
				}
				for _, check := range []string{
					`select displaytype='select' from public.sys_column where id=131070`,
					`select exists(select from public.xhsky_form_upgrade where migration='` + migration + `' and record_id=131070 and reason='customized')`,
					`select displaytype='blank' from public.sys_column where id=1999002`,
					`select display_props='{"group_key":"logs"}' from public.sys_column where id=1999003`,
					// Site rewrites are traceable in the upgrade ledger (applied receipts).
					`select count(*)=2 from public.xhsky_form_upgrade where migration='` + migration + `' and relation_name='sys_column'
 and record_id in (1999002,1999003) and reason is null`,
				} {
					var ok bool
					if err = db.QueryRow(t.Context(), check).Scan(&ok); err != nil || !ok {
						t.Fatal(check, ok, err)
					}
				}
			}
			var ok bool
			err = db.QueryRow(t.Context(), `select
 (select count(*)=3 from xhsky_meta_runtime.sys_column where id between 189300 and 189302 and sys_table_id=10003) and
 (select count(*)=7 from xhsky_meta_runtime.sys_limitvalue where id between 189303 and 189309 and sys_limitvalue_group_id=144) and
 (select displaytype='legend-select' and display_props='{"multiple":true}' from xhsky_meta_runtime.sys_column where id=187800) and
 (select visible_when::jsonb='[{"field":"displaytype","op":"in","values":["button","obj_button"]}]' and clear_when_hidden='Y'
    from xhsky_meta_runtime.sys_column where id=187936) and
 (select displaytype='condition' and display_props::jsonb->'target_table_path'='["au_process_id","sys_table_id"]'
    from xhsky_meta_runtime.sys_column where id=131110) and
 (select displaytype='target-field' and display_props::jsonb->>'value'='key'
    and display_props::jsonb->'target_table_path'='["au_phase_id","au_process_id","sys_table_id"]'
    from xhsky_meta_runtime.sys_column where id=131087) and
 (select displaytype='multi-ref-json' from xhsky_meta_runtime.sys_column where id=131111) and
 (select count(*)=2 from xhsky_meta_runtime.sys_column where id in (18947,109674) and displaytype='typed-value'
    and display_props::jsonb->>'type_field'='valuetype' and show_comments='Y') and
 (select displaytype='line-list' and display_props::jsonb->>'item_key'='addresses' from xhsky_meta_runtime.sys_column where id=63275) and
 not exists(select from xhsky_meta_runtime.sys_column where description='分隔' and coalesce(displaytype,'') in ('','text')) and
 (select count(*)=7 from xhsky_meta_runtime.sys_column where id<1000000 and xhsky_source->>'key'='ba_logs' and display_props='{"group_key":"logs"}') and
 not exists(select from xhsky_meta_runtime.sys_column where displaytype='workflow-rule' and isactive='Y') and
 exists(select from xhsky_migration where name=$1)`, migration).Scan(&ok)
			if err != nil || !ok {
				t.Fatal(ok, err)
			}
		})
	}
}
