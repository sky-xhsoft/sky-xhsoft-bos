package store_test

import (
	"os"
	"path/filepath"
	"testing"

	"xh-sky/server/internal/store"
)

// H10: the factory keeps no CRM pages; directories can be subsystem homes and
// kanban layouts may leave the period zone to the business time zone.
func TestCRMPagesToPackageMigration(t *testing.T) {
	base := installedTestPool(t)
	source, err := filepath.Abs("migrations")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"fresh", "upgrade"} {
		t.Run(path, func(t *testing.T) {
			db := newMigrationDB(t, base, path+"60")
			stage := filepath.Join(t.TempDir(), "migrations")
			if err := os.Mkdir(stage, 0700); err != nil {
				t.Fatal(err)
			}
			files, err := filepath.Glob(filepath.Join(source, "*.sql"))
			if err != nil {
				t.Fatal(err)
			}
			const migration = "1060_crm_pages_to_package.sql"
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
				var before bool
				if err = db.QueryRow(t.Context(), "select not exists(select from information_schema.columns where table_schema='public' and table_name='sys_directory' and column_name='nav_home')").Scan(&before); err != nil || !before {
					t.Fatal("upgrade source already has 1060", before, err)
				}
				if err = os.Symlink(filepath.Join(source, migration), filepath.Join(stage, migration)); err != nil {
					t.Fatal(err)
				}
				if err = store.Migrate(t.Context(), db); err != nil {
					t.Fatal(err)
				}
			}
			var ok bool
			err = db.QueryRow(t.Context(), `select not exists(select from sys_page where component_key like 'crm:%' or page_key like 'crm:%')
 and not exists(select from public.sys_page where component_key like 'crm:%')
 and not exists(select from xhsky_form_upgrade_property where relation_name='sys_page' and record_id in (189133,189134))
 and (select count(*)=5 from public.sys_page where isactive='Y')
 and exists(select from xhsky_meta_runtime.sys_column where id=189900 and sys_table_id=10054 and dbname='NAV_HOME')
 and exists(select from information_schema.columns where table_schema='xhsky_meta_runtime' and table_name='sys_directory' and column_name='nav_home')
 and exists(select from information_schema.columns where table_schema='public' and table_name='sys_view_layout' and column_name='period_zone' and is_nullable='YES' and column_default is null)
 and exists(select from xhsky_migration where name=$1)`, migration).Scan(&ok)
			if err != nil || !ok {
				t.Fatal(ok, err)
			}
			tx, err := db.Begin(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(t.Context())
			if _, err = tx.Exec(t.Context(), "insert into sys_page(page_key,component_key) values('t:dashboard','page:dashboard'),('t:board','page:board'),('t:portal','page:portal')"); err != nil {
				t.Fatal(err)
			}
			if _, err = tx.Exec(t.Context(), "insert into sys_page(page_key,component_key) values('t:crm','crm:home')"); err == nil {
				t.Fatal("module component accepted by the kernel registry")
			}
		})
	}
}
