package store_test

import (
	"os"
	"path/filepath"
	"testing"

	"xh-sky/server/internal/store"
)

// H11: personal-option ranges and legacy values, and the announcement status
// copy reset, on a fresh install and on an upgrade of an installed database.
func TestOptionRangesCopyResetMigration(t *testing.T) {
	base := installedTestPool(t)
	source, err := filepath.Abs("migrations")
	if err != nil {
		t.Fatal(err)
	}
	const migration = "1061_option_ranges_copy_reset.sql"
	for _, path := range []string{"fresh", "upgrade"} {
		t.Run(path, func(t *testing.T) {
			db := newMigrationDB(t, base, path+"61")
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
				// A renamed factory option keeps its definition unchanged.
				if _, err = db.Exec(t.Context(), `update public.sys_option set name='SITE_RELOAD' where id=120206`); err != nil {
					t.Fatal(err)
				}
				if err = os.Symlink(filepath.Join(source, migration), filepath.Join(stage, migration)); err != nil {
					t.Fatal(err)
				}
				if err = store.Migrate(t.Context(), db); err != nil {
					t.Fatal(err)
				}
				var ok bool
				if err = db.QueryRow(t.Context(), `select value_min is null and value_max is null
 from xhsky_meta_runtime.sys_option where id=120206`).Scan(&ok); err != nil || !ok {
					t.Fatal("site-renamed option rewritten", ok, err)
				}
			} else {
				var ok bool
				if err = db.QueryRow(t.Context(), `select value_min=0 and value_max=86400
 from xhsky_meta_runtime.sys_option where id=120206`).Scan(&ok); err != nil || !ok {
					t.Fatal(ok, err)
				}
			}
			var ok bool
			err = db.QueryRow(t.Context(), `select
 (select value_min=1 and value_max=86400 and legacy_values is null from xhsky_meta_runtime.sys_option where id=120207) and
 (select value_min is null and (legacy_values::jsonb)->>'/flash/sound/ringin.flv'='sound1'
    and (legacy_values::jsonb)->>'/flash/sound/sound6.flv'='sound7' from xhsky_meta_runtime.sys_option where id=120202) and
 (select count(*)=3 from xhsky_meta_runtime.sys_column where id between 190000 and 190002 and sys_table_id=14423) and
 (select (props::jsonb)->>'copy_reset'='true' from xhsky_meta_runtime.sys_column where id=187811) and
 (select defaultvalue='standard' from xhsky_meta_runtime.sys_column where id=189126) and
 not exists(select from public.xhsky_form_upgrade where migration=$1 and reason is not null) and
 exists(select from xhsky_migration where name=$1)`, migration).Scan(&ok)
			if err != nil || !ok {
				t.Fatal(ok, err)
			}
		})
	}
}
