package store_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"xh-sky/server/internal/store"
)

func TestMigrateAcceptsKnownHistoricalChecksums(t *testing.T) {
	const rename = "1012_rename_forms_and_fields.sql"
	const retire = "1018_retire_report_catalog_references.sql"
	const oldRename = "f135b47a6a1abd3aecee5ecf7b3bf9ce2be57ccaa554744711235866ee347fa4"
	const oldRetire = "cdc40aa978526fba4680f22ddf6f47b42f23fe0e0f552f55a22384ee732b2c05"
	const tenantRoots = "1019_tenant_root_organizations.sql"
	const formPolicy = "1020_form_publication_policy.sql"

	ctx := context.Background()
	upgrade := newMigrationDB(t, installedTestPool(t), "checksums")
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
		base := filepath.Base(file)
		if base <= retire && base != rename {
			if err := os.Symlink(file, filepath.Join(staged, base)); err != nil {
				t.Fatal(err)
			}
		}
	}
	renameSQL, err := os.ReadFile(filepath.Join(source, rename))
	if err != nil {
		t.Fatal(err)
	}
	renameFile := filepath.Join(staged, rename)
	if err := os.WriteFile(renameFile, renameSQL, 0600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(work)
	historicalInstall(t, upgrade, source)

	// Model the two historical receipts on a database installed through 1018.
	setChecksum := func(t *testing.T, file, checksum string) {
		t.Helper()
		tag, err := upgrade.Exec(ctx, "update bos_migration set sha256=$2 where name=$1", file, checksum)
		if err != nil || tag.RowsAffected() != 1 {
			t.Fatalf("set migration checksum for %s: %v (%v)", file, tag, err)
		}
	}
	setChecksum(t, rename, oldRename)
	setChecksum(t, retire, oldRetire)
	for _, file := range []string{tenantRoots, formPolicy, productMigration} {
		if err := os.Symlink(filepath.Join(source, file), filepath.Join(staged, file)); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("rejects unrecognized file changes", func(t *testing.T) {
		if err := os.WriteFile(renameFile, append([]byte("-- unexpected file change\n"), renameSQL...), 0600); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := os.WriteFile(renameFile, renameSQL, 0600); err != nil {
				t.Error(err)
			}
		})
		err := store.Migrate(ctx, upgrade)
		if err == nil || !strings.Contains(err.Error(), "migration changed: migrations/"+rename) {
			t.Fatalf("expected a checksum error for the edited 1012 file, got %v", err)
		}
	})
	t.Run("rejects unrecognized ledger checksums", func(t *testing.T) {
		setChecksum(t, retire, strings.Repeat("0", 64))
		t.Cleanup(func() { setChecksum(t, retire, oldRetire) })
		err := store.Migrate(ctx, upgrade)
		if err == nil || !strings.Contains(err.Error(), "migration changed: migrations/"+retire) {
			t.Fatalf("expected a checksum error for the 1018 ledger row, got %v", err)
		}
	})

	if err := store.Migrate(ctx, upgrade); err != nil {
		t.Fatal(err)
	}
	var upgraded bool
	err = upgrade.QueryRow(ctx, `select exists(select from xhsky_migration where name=$1 and sha256=$2)
		and exists(select from xhsky_migration where name=$3 and sha256=$4)
		and (select count(*)=2 from xhsky_migration where name in ($5,$6))`,
		rename, oldRename, retire, oldRetire, tenantRoots, formPolicy).Scan(&upgraded)
	if err != nil || !upgraded {
		t.Fatalf("1019/1020 applied with historical receipts retained: %v (%v)", upgraded, err)
	}
}
