package testutil

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/published"
	"xh-sky/server/internal/store"
)

func InstalledDB(t testing.TB) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	db, err := store.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	var name string
	if err = db.QueryRow(ctx, "select current_database()").Scan(&name); err != nil || !store.IsTestDatabase(name) {
		t.Fatal("installed fixtures require an isolated test database", err)
	}
	return db
}

// InstalledMetadata reads the latest published definitions and their whitelist
// from one database snapshot.
func InstalledMetadata(t testing.TB) (published.Snapshot, *meta.Registry) {
	t.Helper()
	ctx := context.Background()
	db := InstalledDB(t)
	tx, err := db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	var raw []byte
	if err = tx.QueryRow(ctx, "select snapshot from xhsky_meta_published order by version desc limit 1").Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var snapshot published.Snapshot
	if err = json.Unmarshal(raw, &snapshot); err != nil {
		t.Fatal(err)
	}
	registry := meta.NewRegistryStore()
	if err = registry.Load(ctx, tx); err != nil {
		t.Fatal(err)
	}
	return snapshot, registry.Current()
}
