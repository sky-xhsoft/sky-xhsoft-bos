package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"

	"github.com/jackc/pgx/v5"
)

// BaselineMigration replaces the historical migrations 0001–0901, which are archived in
// docs/history/migrations. It is the schema and data those migrations produced.
const BaselineMigration = "1000_baseline.sql"

// lastSquashedMigration is the newest historical migration folded into the baseline.
const lastSquashedMigration = "0901_cx20_report_maintenance.sql"

// adoptBaseline records the baseline as applied, without executing it, on a database
// that already ran every historical migration. A fresh database executes the baseline
// normally; a database that stopped part-way through the history must first be upgraded
// with a release that still ships those migrations.
func adoptBaseline(ctx context.Context, tx pgx.Tx, ledger string) error {
	var applied, total int
	var complete bool
	if err := tx.QueryRow(ctx, `select count(*) filter (where name=$1), count(*), coalesce(bool_or(name=$2),false)
 from `+ledger, BaselineMigration, lastSquashedMigration).Scan(&applied, &total, &complete); err != nil {
		return err
	}
	if applied > 0 || total == 0 {
		return nil
	}
	if !complete {
		return fmt.Errorf("database predates %s: upgrade to %s with a release that still ships the "+
			"historical migrations, then run migrate again", BaselineMigration, lastSquashedMigration)
	}
	raw, err := os.ReadFile(filepath.Join("migrations", BaselineMigration))
	if err != nil {
		return err
	}
	sum := sha256.Sum256(raw)
	_, err = tx.Exec(ctx, "insert into "+ledger+"(name,sha256) values($1,$2)", BaselineMigration, hex.EncodeToString(sum[:]))
	return err
}
