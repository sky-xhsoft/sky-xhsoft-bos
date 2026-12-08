package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/published"
)

// Worktrees may use isolated suffixes; legacy and other project databases stay excluded.
var databaseName = regexp.MustCompile(`^xhsky_(dev|test|e2e)(_[a-z][a-z0-9]{0,15})?$`)
var testDatabaseName = regexp.MustCompile(`^xhsky_test(_[a-z][a-z0-9]{0,15})?$`)

func AllowedDatabase(name string) bool { return databaseName.MatchString(name) }

func IsTestDatabase(name string) bool { return testDatabaseName.MatchString(name) }

// During deployment the isolated test cluster can still use its pre-1051 role.
func AllowedOwner(db, user string) bool {
	return user == "xhsky_owner" || (IsTestDatabase(db) && user == "bos_owner")
}

func Open(ctx context.Context) (*pgxpool.Pool, error) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return nil, fmt.Errorf("DATABASE_URL is required")
	}
	p, e := pgxpool.New(ctx, dsn)
	if e != nil {
		return nil, e
	}
	if e = p.Ping(ctx); e != nil {
		p.Close()
		return nil, e
	}
	var db, user string
	if e = p.QueryRow(ctx, "select current_database(), current_user").Scan(&db, &user); e != nil {
		p.Close()
		return nil, e
	}
	if !AllowedDatabase(db) || !AllowedOwner(db, user) {
		p.Close()
		return nil, fmt.Errorf("refusing database/user outside xhsky allowlist")
	}
	return p, nil
}

func Migrate(ctx context.Context, p *pgxpool.Pool) error {
	return migrate(ctx, p, false)
}

// Install publishes the initial catalog and bootstrap identity in the migration transaction.
func Install(ctx context.Context, p *pgxpool.Pool) error {
	return migrate(ctx, p, true)
}

func migrate(ctx context.Context, p *pgxpool.Pool, install bool) error {
	files, e := filepath.Glob("migrations/[0-9][0-9][0-9][0-9]_*.sql")
	if e != nil {
		return e
	}
	sort.Strings(files)
	if len(files) == 0 {
		return fmt.Errorf("run from server: no migrations found")
	}
	tx, e := p.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, "select pg_advisory_xact_lock(80900001)"); e != nil {
		return e
	}
	// Serialize deployment inserts with UI deletes.
	var policyReady bool
	if e = tx.QueryRow(ctx, "select to_regclass('public.b_policy_state') is not null").Scan(&policyReady); e != nil {
		return e
	}
	if policyReady {
		if _, e = tx.Exec(ctx, "select id from b_policy_state where id=1 for update"); e != nil {
			return e
		}
	}
	// Historical SQL and its checksums are immutable. Start empty installations
	// with the historical ledger; 1051 renames the same relation in place.
	var renamed bool
	if e = tx.QueryRow(ctx, "select to_regclass('public.xhsky_migration') is not null").Scan(&renamed); e != nil {
		return e
	}
	ledger := "public.bos_migration"
	if renamed {
		ledger = "public.xhsky_migration"
	}
	if _, e = tx.Exec(ctx, fmt.Sprintf(createMigrationTableSQL, ledger)); e != nil {
		return e
	}
	// An existing install must not reset its administrator or publish unrelated
	// draft edits just because its physical schema is being renamed.
	publish := true
	if install {
		done, err := installationComplete(ctx, tx, ledger)
		if err != nil || (done && renamed) {
			return err
		}
		if done {
			install = false
			publish = false
		}
	}
	var installed published.InstallationDefinitions
	if !renamed {
		if _, e = tx.Exec(ctx, "select set_config('bos.installing_seed','on',true)"); e != nil {
			return e
		}
	}
	if _, e = tx.Exec(ctx, "select set_config('xhsky.installing_seed','on',true)"); e != nil {
		return e
	}
	if e = adoptBaseline(ctx, tx, ledger); e != nil {
		return e
	}
	for _, f := range files {
		b, e := os.ReadFile(f)
		if e != nil {
			return e
		}
		h := sha256.Sum256(b)
		sum := hex.EncodeToString(h[:])
		var old string
		if err := tx.QueryRow(ctx, "select sha256 from "+ledger+" where name=$1", filepath.Base(f)).Scan(&old); err != nil && err != pgx.ErrNoRows {
			return err
		}
		if old != "" {
			if !matchesMigrationChecksum(filepath.Base(f), old, sum) {
				return fmt.Errorf("migration changed: %s", f)
			}
			continue
		}
		const productRename = "1051_rename_product_xhsky.sql"
		if filepath.Base(f) != productRename {
			publish = true
		}
		sql := string(b)
		if filepath.Base(f) == BaselineMigration {
			sql, e = systemBaseline(sql, sum)
			if e != nil {
				return e
			}
		}
		const baseForms = "1013_base_forms.sql"
		// Deployed 1063 updates both package manifest copies. On a fresh
		// installation the first publication has not created its copy yet.
		if filepath.Base(f) == "1063_crm_custom_pages.sql" {
			if _, e = tx.Exec(ctx, "create table if not exists xhsky_meta_runtime.sys_package_manifest as table public.sys_package_manifest with no data"); e != nil {
				return e
			}
		}
		var existing map[int64]bool
		if filepath.Base(f) == baseForms {
			if sum != "cfde7976d67039a1152e71cf035bb7ca77de2a773235d627190eefb0f724683b" {
				return fmt.Errorf("%s: unrecognized base form installation source", f)
			}
			existing, e = published.DeploymentCatalog(ctx, tx)
			if e != nil {
				return e
			}
		}
		if _, e = tx.Exec(ctx, sql); e != nil {
			return fmt.Errorf("%s: %w", f, e)
		}
		if _, e = tx.Exec(ctx, "SET CONSTRAINTS ALL IMMEDIATE"); e != nil {
			return fmt.Errorf("%s constraints: %w", f, e)
		}
		if filepath.Base(f) == baseForms {
			installed, e = published.CaptureInstalledDefinitions(ctx, tx, existing)
			if e != nil {
				return e
			}
		}
		if filepath.Base(f) == productRename {
			ledger = "public.xhsky_migration"
		}
		if _, e = tx.Exec(ctx, "insert into "+ledger+"(name,sha256) values($1,$2)", filepath.Base(f), sum); e != nil {
			return e
		}
	}
	if install {
		if e = installAdmin(ctx, tx); e != nil {
			return e
		}
	}
	if publish {
		if _, e = published.PublishDeployment(ctx, tx, installed); e != nil {
			return e
		}
	}
	if install {
		// The application step is part of this deployment transaction, just
		// like the SQL steps. Its receipt survives account edits/deletion and
		// pruning of old publications.
		sum := sha256.Sum256([]byte(seedAdminSQL + installAdminAccessSQL))
		if _, e = tx.Exec(ctx, "insert into xhsky_migration(name,sha256) values($1,$2)", installAdminStep, hex.EncodeToString(sum[:])); e != nil {
			return e
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	meta.MarkStale()
	return nil
}

// F5 revised these two migrations after they ran in development and test
// databases. Only the exact historical and revised file pairs are recognized.
// Keep the ledger's recorded digest so it still describes the SQL that ran.
func matchesMigrationChecksum(name, recorded, current string) bool {
	if recorded == current {
		return true
	}
	switch name {
	case "1012_rename_forms_and_fields.sql":
		return recorded == "f135b47a6a1abd3aecee5ecf7b3bf9ce2be57ccaa554744711235866ee347fa4" &&
			current == "236cff87735ffdd7174134728352a9cc31fab94fb50658c7e7781503b0ef45fe"
	case "1018_retire_report_catalog_references.sql":
		return recorded == "cdc40aa978526fba4680f22ddf6f47b42f23fe0e0f552f55a22384ee732b2c05" &&
			current == "3a60fb3375fcc6765a04413de3d240dcd29b9c3f84b89aad8b7b17804882b5ac"
	case "1051_rename_product_xhsky.sql":
		// The original 1051 (G2) was lost to disk corruption on 2026-11-30 and
		// rebuilt from the G2 report; databases that applied the original keep it.
		return recorded == "eb88c2388814dfe2b7fdf92cf988088a2974bca5c461cd26593607205b5a4ab6" &&
			current == "1d88b3e5dd404cf7c097c9af93ea76338a4282e970c555a88159d95531768604"
	}
	return false
}

// A separate ledger key distinguishes install from an explicit migrate on an
// empty database. It sorts before numbered SQL migrations.
const installAdminStep = "0000_install_administrator"

func installationComplete(ctx context.Context, tx pgx.Tx, ledger string) (bool, error) {
	var recorded, legacy bool
	prefix := strings.TrimSuffix(ledger, "migration")
	err := tx.QueryRow(ctx, `select exists(select from `+ledger+` where name=$1),
        to_regclass($2) is not null and to_regclass($3) is not null`, installAdminStep, prefix+"meta_published", prefix+"user").Scan(&recorded, &legacy)
	if err != nil || recorded || !legacy {
		return recorded, err
	}
	// Older seed-based installations have a published catalog and bootstrap
	// account, but predate the application step in the deployment ledger.
	var done bool
	err = tx.QueryRow(ctx, `select exists(select from `+prefix+`meta_published)
        and exists(select from `+prefix+`user where id=1 and username='admin')`).Scan(&done)
	return done, err
}

func adminPasswordHash() ([]byte, error) {
	password := os.Getenv("XHSKY_ADMIN_PASSWORD")
	if len(password) < 12 {
		return nil, fmt.Errorf("XHSKY_ADMIN_PASSWORD must contain at least 12 characters")
	}
	return bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
}

func installAdmin(ctx context.Context, tx pgx.Tx) error {
	// A retry must not reset a password or re-grant revoked memberships.
	var exists bool
	if err := tx.QueryRow(ctx, "select exists(select from xhsky_user where id=1 and username='admin')").Scan(&exists); err != nil || exists {
		return err
	}
	hash, err := adminPasswordHash()
	if err != nil {
		return err
	}
	result, err := tx.Exec(ctx, seedAdminSQL, string(hash))
	if err != nil {
		return err
	}
	if result.RowsAffected() != 1 {
		return fmt.Errorf("bootstrap administrator ID or username already in use")
	}
	_, err = tx.Exec(ctx, installAdminAccessSQL)
	return err
}
