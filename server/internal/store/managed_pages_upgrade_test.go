package store_test

import (
	"os"
	"path/filepath"
	"testing"

	"xh-sky/server/internal/store"
)

func TestManagedPageMigration(t *testing.T) {
	base := installedTestPool(t)
	source, err := filepath.Abs("migrations")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"fresh", "upgrade"} {
		t.Run(path, func(t *testing.T) {
			db := newMigrationDB(t, base, path+"52")
			stage := filepath.Join(t.TempDir(), "migrations")
			if err := os.Mkdir(stage, 0700); err != nil {
				t.Fatal(err)
			}
			files, err := filepath.Glob(filepath.Join(source, "*.sql"))
			if err != nil {
				t.Fatal(err)
			}
			const migration = "1052_managed_pages.sql"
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
				if _, err = db.Exec(t.Context(), `update public.sys_subsystem set mlink='table:sys_directory' where id=1`); err != nil {
					t.Fatal(err)
				}
				if err = os.Symlink(filepath.Join(source, migration), filepath.Join(stage, migration)); err != nil {
					t.Fatal(err)
				}
				if err = store.Migrate(t.Context(), db); err != nil {
					t.Fatal(err)
				}
				var link string
				if err = db.QueryRow(t.Context(), "select mlink from sys_subsystem where id=1").Scan(&link); err != nil || link != "table:sys_directory" {
					t.Fatal(link, err)
				}
			}
			var ok bool
			// The kernel registers only its own page components (no module pages or menus).
			err = db.QueryRow(t.Context(), `select (select count(*)=3 and bool_and(component_key like 'page:%') from public.sys_page where isactive='Y')
 and not exists(select from information_schema.columns where table_schema='public' and table_name='sys_page' and column_name like 'menu\_%')
 and not exists(select from xhsky_meta_runtime.sys_column where sys_table_id=189100 and dbname like 'MENU\_%')
 and not exists(select from pg_indexes where indexname='sys_page_one_menu_home')
 and exists(select from xhsky_meta_runtime.sys_subsystem where sidebar_style='report')
 and exists(select from xhsky_meta_runtime.sys_column where id=189120 and ref_column_id=189101)
 and exists(select from xhsky_migration where name=$1)`, migration).Scan(&ok)
			if err != nil || !ok {
				t.Fatal(ok, err)
			}
		})
	}
}
