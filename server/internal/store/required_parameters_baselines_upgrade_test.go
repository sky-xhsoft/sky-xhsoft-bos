package store_test

import (
	"os"
	"path/filepath"
	"testing"

	"xh-sky/server/internal/store"
)

// H11b: required parameter definitions (business.timezone) and the factory
// baselines of the H forms, on a fresh install and on an installed upgrade.
func TestRequiredParametersBaselinesMigration(t *testing.T) {
	base := installedTestPool(t)
	source, err := filepath.Abs("migrations")
	if err != nil {
		t.Fatal(err)
	}
	const migration = "1062_required_parameters_baselines.sql"
	for _, path := range []string{"fresh", "upgrade"} {
		t.Run(path, func(t *testing.T) {
			db := newMigrationDB(t, base, path+"62")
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
				// An already recorded customization is kept, not reset to a baseline.
				if _, err = db.Exec(t.Context(), `insert into public.xhsky_form_upgrade_property
 (relation_name,record_id,property,applied_value,product_value,customized) values('sys_column',189701,'description','"x"','"x"',true)`); err != nil {
					t.Fatal(err)
				}
				if err = os.Symlink(filepath.Join(source, migration), filepath.Join(stage, migration)); err != nil {
					t.Fatal(err)
				}
				if err = store.Migrate(t.Context(), db); err != nil {
					t.Fatal(err)
				}
				var ok bool
				if err = db.QueryRow(t.Context(), `select customized and product_value='"x"' from public.xhsky_form_upgrade_property
 where relation_name='sys_column' and record_id=189701 and property='description'`).Scan(&ok); err != nil || !ok {
					t.Fatal("recorded customization replaced", ok, err)
				}
			}
			var ok bool
			err = db.QueryRow(t.Context(), `select
 (select count(*)>0 and bool_and(value_required='Y') from public.sys_param where name='business.timezone') and
 (select value_required='N' from public.sys_param where name='portal.environment_name' and sys_client_id=1) and
 exists(select from xhsky_meta_runtime.sys_column where id=190100 and sys_table_id=12729 and dbname='VALUE_REQUIRED') and
 (select count(distinct record_id)=5 from public.xhsky_form_upgrade_property where relation_name='sys_table'
    and record_id in (189100,189500,189700,189750,189800) and property='name' and not customized) and
 (select count(distinct record_id)=5 from public.xhsky_form_upgrade_property where relation_name='sys_directory'
    and record_id in (189114,189501,189770,189771,189826)) and
 (select count(distinct record_id)=93 from public.xhsky_form_upgrade_property where relation_name='sys_column'
    and (record_id between 189101 and 189105 or record_id between 189120 and 189126 or record_id between 189502 and 189507
      or record_id between 189701 and 189740 or record_id between 189751 and 189761 or record_id=189775
      or record_id between 189801 and 189822 or record_id=189900)) and
 (select product_value='"standard"' from public.xhsky_form_upgrade_property
    where relation_name='sys_column' and record_id=189126 and property='defaultvalue') and
 not exists(select from public.xhsky_form_upgrade where migration=$1 and reason is not null) and
 exists(select from xhsky_migration where name=$1)`, migration).Scan(&ok)
			if err != nil || !ok {
				t.Fatal(ok, err)
			}
		})
	}
}
