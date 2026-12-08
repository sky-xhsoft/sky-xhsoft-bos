// Package testfixtures installs explicit, isolated regression data. Production
// commands must not import this package; the E2E entry point uses a build tag.
package testfixtures

import (
	"context"
	_ "embed"
	"fmt"
	"regexp"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/published"
	"xh-sky/server/internal/security"
	"xh-sky/server/internal/store"
	"xh-sky/server/internal/workflow"
)

const Document = "q4_test_document"
const DocumentID int64 = 973000

//go:embed metadata.sql
var metadata string

//go:embed schema.sql
var schema string

//go:embed fields.sql
var fieldFixtures string

var databaseName = regexp.MustCompile(`^xhsky_(test|e2e)(_[a-z][a-z0-9]{0,15})?$`)

// CheckDatabase also guards tagged migrate/publish/worker commands, before writes.
func CheckDatabase(ctx context.Context, db *pgxpool.Pool) error {
	var name, owner string
	if err := db.QueryRow(ctx, "select current_database(),current_user").Scan(&name, &owner); err != nil {
		return err
	}
	if !databaseName.MatchString(name) || !store.AllowedOwner(name, owner) {
		return fmt.Errorf("test fixtures require an isolated xhsky_test/e2e database and xhsky_owner")
	}
	return nil
}

// Install publishes the isolated regression fixtures atomically.
func Install(ctx context.Context, db *pgxpool.Pool) error {
	if err := CheckDatabase(ctx, db); err != nil {
		return err
	}
	tx, err := security.BeginPublication(ctx, db)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, schema+jobSchema+metadata+fieldFixtures); err != nil {
		return err
	}
	if _, err = published.Publish(ctx, tx, nil, "deployment"); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	return meta.Load(ctx, db)
}

func Attach(runtime *workflow.Runtime) {
	runtime.Submitters[Document] = Submitter{}
}

// Submitter writes before returning. Failure wrappers exercise actual savepoint
// rollback, and the execution primary key proves concurrent exactly-once posting.
type Submitter struct{}

func integer(value any) int64 {
	n, err := strconv.ParseInt(fmt.Sprint(value), 10, 64)
	if err != nil {
		panic(err)
	}
	return n
}

func (Submitter) Execute(ctx context.Context, tx pgx.Tx, doc map[string]any, execution, actor int64) (string, error) {
	_, err := tx.Exec(ctx, `insert into q4_test_posting(execution_id,document_id,amount_cents) values($1,$2,$3)
 on conflict(execution_id) do nothing`, execution, integer(doc["id"]), integer(doc["amount_cents"]))
	if err != nil {
		return "", err
	}
	_, err = tx.Exec(ctx, "update q4_test_document set status=2,modifierid=$2,modifieddate=now() where id=$1", integer(doc["id"]), actor)
	return "测试单据已提交", err
}

func (Submitter) Reverse(ctx context.Context, tx pgx.Tx, doc map[string]any, actor int64) error {
	if _, err := tx.Exec(ctx, "update q4_test_posting set reversed=true where execution_id=$1", integer(doc["execution_id"])); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, "update q4_test_document set status=1,au_state=null,modifierid=$2,modifieddate=now() where id=$1", integer(doc["id"]), actor)
	return err
}
