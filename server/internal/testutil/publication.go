// Package testutil shares explicit structure publication for integration fixtures.
package testutil

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/published"
	"xh-sky/server/internal/security"
)

func PublishMetadata(t testing.TB, db security.DB) {
	t.Helper()
	ctx := context.Background()
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	// Metadata-editor fixtures register fake tables without physical migrations.
	// Publish them as inactive while retaining their active draft rows for editing.
	rows, err := tx.Query(ctx, `update sys_table set isactive='N'
		where isactive='Y' and to_regclass('public.'||quote_ident(lower(name))) is null
		and not coalesce((lower(name)='mu_favorite' and source_key=$1) or (lower(name)='u_favorite' and source_key=$2), false)
		returning id`, meta.MenuFavoriteSource, meta.LinkFavoriteSource)
	if err != nil {
		t.Fatal(err)
	}
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = published.Publish(ctx, tx, nil, "test fixture"); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, "update sys_table set isactive='Y' where id=any($1)", ids); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if _, nested := db.(pgx.Tx); !nested {
		meta.MarkStale()
	}
}
