package store

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestDatabaseIsolation(t *testing.T) {
	for _, name := range []string{"xhsky_dev", "xhsky_test_b", "xhsky_e2e_x"} {
		if !AllowedDatabase(name) {
			t.Errorf("rejected isolated database %q", name)
		}
	}
	for _, name := range []string{"sky_test", "xhsky_test_", "xhsky_test_X", "xhsky_test_x_extra"} {
		if AllowedDatabase(name) {
			t.Errorf("accepted database outside allowlist %q", name)
		}
	}
	if !IsTestDatabase("xhsky_test_x") || IsTestDatabase("xhsky_dev_x") || IsTestDatabase("xhsky_e2e_x") {
		t.Fatal("integration test database guard must remain test-only")
	}
}

// The rebuilt 1051 accepts only the original G2 checksum besides its own.
func TestMatchesRebuiltProductMigrationChecksum(t *testing.T) {
	const name = "1051_rename_product_xhsky.sql"
	const original = "eb88c2388814dfe2b7fdf92cf988088a2974bca5c461cd26593607205b5a4ab6"
	const rebuilt = "1d88b3e5dd404cf7c097c9af93ea76338a4282e970c555a88159d95531768604"
	b, err := os.ReadFile(filepath.Join("..", "..", "migrations", name))
	if err != nil {
		t.Fatal(err)
	}
	if sum := fmt.Sprintf("%x", sha256.Sum256(b)); sum != rebuilt {
		t.Fatalf("1051 changed after its checksum was registered: %s", sum)
	}
	if !matchesMigrationChecksum(name, original, rebuilt) || !matchesMigrationChecksum(name, rebuilt, rebuilt) {
		t.Fatal("original or rebuilt 1051 checksum rejected")
	}
	if matchesMigrationChecksum(name, "0000000000000000000000000000000000000000000000000000000000000000", rebuilt) ||
		matchesMigrationChecksum(name, original, "0000000000000000000000000000000000000000000000000000000000000000") {
		t.Fatal("unknown 1051 checksum accepted")
	}
}
