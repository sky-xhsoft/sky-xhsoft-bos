package store_test

import (
	"os"
	"path/filepath"
	"testing"

	"xh-sky/server/internal/store"
)

// I5 migration 1067 installs the two generic display types and points the
// existing action fields at them on both a fresh installation and an upgrade.
func TestActionDisplayControlsMigration(t *testing.T) {
	base := installedTestPool(t)
	source, err := filepath.Abs("migrations")
	if err != nil {
		t.Fatal(err)
	}
	const migration = "1067_action_display_controls.sql"
	for _, path := range []string{"fresh", "upgrade", "textarea"} {
		t.Run(path, func(t *testing.T) {
			ctx := t.Context()
			db := newMigrationDB(t, base, path+"67")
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
				if name > migration || path != "fresh" && name == migration {
					continue
				}
				if err = os.Symlink(file, filepath.Join(stage, name)); err != nil {
					t.Fatal(err)
				}
			}
			t.Chdir(filepath.Dir(stage))
			if err = store.Install(ctx, db); err != nil {
				t.Fatal(err)
			}
			if path != "fresh" {
				var old bool
				if err = db.QueryRow(ctx, `select
 (select displaytype='json' from public.sys_column where id=190400)
 and (select displaytype='textarea' from public.sys_column where id=33625)`).Scan(&old); err != nil || !old {
					t.Fatal("pre-1067 fields", old, err)
				}
				if path == "textarea" {
					if _, err = db.Exec(ctx, "update public.sys_column set displaytype='textarea' where id=190400"); err != nil {
						t.Fatal(err)
					}
				}
				if err = os.Symlink(filepath.Join(source, migration), filepath.Join(stage, migration)); err != nil {
					t.Fatal(err)
				}
				if err = store.Migrate(ctx, db); err != nil {
					t.Fatal(err)
				}
			}
			for _, schema := range []string{"public", "xhsky_meta_runtime"} {
				var optionsOK, managedOK, filterOK bool
				err = db.QueryRow(ctx, `select
 (select count(*)=2 from `+schema+`.sys_limitvalue where id in (190600,190601) and sys_limitvalue_group_id=144 and isactive='Y'),
 (select displaytype='json-form'
      and display_props::jsonb->'schema'->'parameters'->>'type'='list'
      and display_props::jsonb->'schema'->'parameters'->'fields' ? 'key'
      and display_props::jsonb->'schema'->'events'->'item'->>'type'='select'
      from `+schema+`.sys_column where id=190400),
 (select displaytype='scope-condition'
      and display_props::jsonb->'target_table_path'='["sys_table_id"]'::jsonb
      from `+schema+`.sys_column where id=33625)
 and (select count(*)=2 from `+schema+`.sys_column where id in (125,160108) and displaytype='scope-condition' and (display_props::jsonb->>'legacy_filter')::boolean)`).Scan(&optionsOK, &managedOK, &filterOK)
				if err != nil || !optionsOK || !managedOK || !filterOK {
					t.Fatal(schema, optionsOK, managedOK, filterOK, err)
				}
			}
			var ok bool
			if err = db.QueryRow(ctx, `select exists(select from xhsky_migration where name=$1)
 and exists(select from xhsky_form_upgrade_property where relation_name='sys_column' and record_id=190400)
 and exists(select from xhsky_form_upgrade_property where relation_name='sys_column' and record_id=33625)`, migration).Scan(&ok); err != nil || !ok {
				t.Fatal("migration ledger", ok, err)
			}
		})
	}
}
