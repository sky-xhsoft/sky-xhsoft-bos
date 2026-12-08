package published_test

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/published"
	"xh-sky/server/internal/store"
)

// Publish announces its version inside the transaction; listeners in other
// processes receive it only after commit.
func TestPublishNotifiesListenersAfterCommit(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var database string
	if err = db.QueryRow(ctx, "select current_database()").Scan(&database); err != nil || !store.IsTestDatabase(database) {
		t.Fatal("isolated test database required", err)
	}
	listener, err := pgx.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close(ctx)
	if _, err = listener.Exec(ctx, "listen "+meta.Quote(meta.NotifyChannel)); err != nil {
		t.Fatal(err)
	}
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	version, err := published.Publish(ctx, tx, nil, "notify test")
	if err != nil {
		t.Fatal(err)
	}
	wait, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	_, err = listener.WaitForNotification(wait)
	cancel()
	if err == nil {
		t.Fatal("notification delivered before the publication committed")
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	wait, cancel = context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	n, err := listener.WaitForNotification(wait)
	if err != nil {
		t.Fatal(err)
	}
	if n.Channel != meta.NotifyChannel || n.Payload != strconv.FormatInt(version.Version, 10) {
		t.Fatalf("notification %s %q, published version %d", n.Channel, n.Payload, version.Version)
	}
}
