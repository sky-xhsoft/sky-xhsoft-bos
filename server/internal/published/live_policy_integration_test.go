package published_test

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"xh-sky/server/internal/published"
	"xh-sky/server/internal/security"
	"xh-sky/server/internal/store"
)

func TestFieldPolicyExcludedFromPublication(t *testing.T) {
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
	tx, err := security.BeginPolicy(ctx, db, true)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	var id int64
	if err = tx.QueryRow(ctx, "select id from sys_column where sys_table_id=10005 and dbname='COMMENTS'").Scan(&id); err != nil {
		t.Fatal(err)
	}
	set := func(raw string) {
		t.Helper()
		if _, err := tx.Exec(ctx, "update sys_column set props=$1 where id=$2", raw, id); err != nil {
			t.Fatal(err)
		}
	}
	set(`{"sgrade":100,"ispassword":true}`)
	before, err := published.Capture(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	fingerprint, err := published.Fingerprint(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	set(`{"sgrade":200,"ispassword":true}`)
	after, err := published.Capture(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	if changes := published.Diff(before, after); len(changes) != 0 {
		t.Fatalf("field grade became a draft: %+v", changes)
	}
	next, err := published.Fingerprint(ctx, tx)
	if err != nil || fingerprint != next {
		t.Fatalf("grade changed structure fingerprint: %v", err)
	}
	for _, row := range after["sys_column"] {
		if row["id"] == json.Number(strconv.FormatInt(id, 10)) && strings.Contains(row["props"].(string), "sgrade") {
			t.Fatal("snapshot contains live field grade")
		}
	}
	// Valid JSON scalars are preserved for the normal property validator, not fed
	// to PostgreSQL's object-key deletion operator (which would fail prematurely).
	for _, raw := range []string{`null`, `42`, `[]`, `not json`} {
		set(raw)
		if _, err := published.Capture(ctx, tx); err != nil {
			t.Fatalf("capture %q: %v", raw, err)
		}
	}
	set(`{"sgrade":200}`)
	if _, err = tx.Exec(ctx, "delete from sys_column where id=$1", id); err != nil {
		t.Fatal(err)
	}
	service := security.Service{DB: tx}
	subject, err := security.LoadSubject(ctx, tx, 1)
	if err != nil {
		t.Fatal(err)
	}
	check := func(ctx context.Context) {
		t.Helper()
		fields, err := service.Fields(ctx, subject, "sys_limitvalue_group")
		if err != nil {
			t.Fatal(err)
		}
		if _, found := fields["comments"]; !found {
			t.Fatal("published comments field missing")
		}
		if fields["comments"].Allowed || fields["comments"].Visible {
			t.Fatal("missing live policy lowered field grade to public")
		}
	}
	check(ctx)
	cached, err := security.WithReadSnapshot(ctx, tx, 1)
	if err != nil {
		t.Fatal(err)
	}
	check(cached)
}
