package store_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"xh-sky/server/internal/store"
	"xh-sky/server/migrations"
)

func TestInitializationMarkerMigration(t *testing.T) {
	const migration = "1016_drop_initialization_markers.sql"
	ctx := context.Background()
	fresh := installedTestPool(t)
	upgrade := newMigrationDB(t, fresh, "upgrade")
	source, err := filepath.Abs("migrations")
	if err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	staged := filepath.Join(work, "migrations")
	if err := os.Mkdir(staged, 0700); err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(source, "[0-9][0-9][0-9][0-9]_*.sql"))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if filepath.Base(file) < migration {
			if err := os.Symlink(file, filepath.Join(staged, filepath.Base(file))); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Chdir(work)
	historicalInstall(t, upgrade, source)
	var markers []string
	// Discover the original marker relations in the pre-1016 schema.
	if err := upgrade.QueryRow(ctx, `select array(select tablename::text from pg_tables
		where schemaname='public' and tablename ~ '^[abcd]_(security|feature)_bootstrap$'
		order by tablename)`).Scan(&markers); err != nil {
		t.Fatal(err)
	}
	if len(markers) != 4 {
		t.Fatalf("pre-1016 marker count = %d, want 4", len(markers))
	}
	edit, err := upgrade.Exec(ctx, "delete from bos_group_permission where group_id=1 and table_name='sys_table'")
	if err != nil {
		t.Fatal(err)
	}
	if edit.RowsAffected() != 1 {
		t.Fatalf("expected one permission to revoke, got %d", edit.RowsAffected())
	}

	t.Chdir(filepath.Dir(source))
	if err := store.Migrate(ctx, upgrade); err != nil {
		t.Fatal(err)
	}

	for _, target := range []struct {
		label string
		db    *pgxpool.Pool
	}{{"fresh installation", fresh}, {"upgrade", upgrade}} {
		var applied bool
		var remaining []string
		if err := target.db.QueryRow(ctx, `select exists(select from xhsky_migration where name=$1),
			array(select relname::text from pg_class where relname::text = any($2::text[]))`,
			migration, markers).Scan(&applied, &remaining); err != nil {
			t.Fatal(err)
		}
		if !applied || len(remaining) != 0 {
			t.Fatalf("%s: migration recorded = %v, remaining relations = %v", target.label, applied, remaining)
		}
	}
	var restored bool
	if err := upgrade.QueryRow(ctx, `select exists(select from xhsky_group_permission
		where group_id=1 and table_name='sys_table')`).Scan(&restored); err != nil || restored {
		t.Fatalf("upgrade restored revoked permission: %v, query error: %v", restored, err)
	}

	raw, err := os.ReadFile(filepath.Join(source, "metadata_policy.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct{ Tables []string }
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	for _, name := range markers {
		if slices.Contains(manifest.Tables, name) || migrations.ForbiddenTable(name) {
			t.Errorf("retired marker still forbidden: %s", name)
		}
	}
	for _, name := range []string{"xhsky_form_upgrade", "xhsky_form_upgrade_property"} {
		if !slices.Contains(manifest.Tables, name) || !migrations.ForbiddenTable(name) {
			t.Errorf("internal upgrade table missing from policy: %s", name)
		}
	}
	seen := make(map[string]struct{}, len(manifest.Tables))
	for _, name := range manifest.Tables {
		if migrations.ForbiddenTable(name) {
			seen[name] = struct{}{}
		}
	}
	if len(seen) != len(manifest.Tables) {
		t.Errorf("unique forbidden manifest entries recognized = %d, JSON table count = %d", len(seen), len(manifest.Tables))
	}
	t.Logf("verified %d forbidden-table entries against metadata_policy.json", len(seen))
}
