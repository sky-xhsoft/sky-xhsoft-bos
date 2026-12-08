package system

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"xh-sky/server/internal/store"
)

// publishedDB is the installed test database whose runtime options the planner reads.
func publishedDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	db, err := store.Open(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	var name string
	if err = db.QueryRow(context.Background(), "select current_database()").Scan(&name); err != nil || !store.IsTestDatabase(name) {
		t.Fatal("import planning test requires isolated xhsky_test database", err)
	}
	return db
}

func TestImportReportQuarantinesUnknownAndPreservesEvidence(t *testing.T) {
	ctx, db := context.Background(), publishedDB(t)
	rows := []ImportRow{
		{Table: "sys_trigger", ID: "44", Values: map[string]string{"name": "每日10:00", "cron": "59 59 09 * * ?"}},
		{Table: "sys_trigger", ID: "45", Values: map[string]string{"name": "每日10:00", "cron": "bad cron"}},
		{Table: "sys_processqueue", ID: "46", Values: map[string]string{"name": "legacy", "enabled": "true"}},
		{Table: "sys_process", ID: "47", Values: map[string]string{"classname": "legacy.JavaClass"}},
		{Table: "sys_pinstance", ID: "48", Values: map[string]string{"isactive": "maybe", "creationdate": "2026-02-30 12:00:00"}},
	}
	r, err := PlanImport(ctx, db, rows, "")
	if err != nil || r.Ready || r.RequireReady() == nil {
		t.Fatal("unreviewed import cannot be ready", err)
	}
	encoded, _ := json.Marshal(r)
	for _, code := range []string{
		"duplicate_name", "quartz_validation_required", "source_timezone_required", "import_must_disable_queue",
		"reviewed_handler_mapping_required", "unknown_enum", "invalid_source_date", "59 59 09 * * ?", "legacy.JavaClass",
	} {
		if !strings.Contains(string(encoded), code) {
			t.Errorf("report omitted %s", code)
		}
	}
	rows[0].Values["cron"] = "changed"
	if r.Rows[0].Values["cron"] != "59 59 09 * * ?" {
		t.Fatal("report must be immutable with respect to input changes")
	}
}

func TestImportReportDeterministicAndNoSilentTruncation(t *testing.T) {
	rows := []ImportRow{{Table: "sys_trigger", ID: "1", Values: map[string]string{
		"name": strings.Repeat("中", 21), "cron": "0 0 0 * * ?", "z": "unknown", "a": "unknown",
	}}}
	ctx, db := context.Background(), publishedDB(t)
	first, _ := PlanImport(ctx, db, rows, "Asia/Shanghai")
	for range 20 {
		next, _ := PlanImport(ctx, db, rows, "Asia/Shanghai")
		a, _ := json.Marshal(first)
		b, _ := json.Marshal(next)
		if string(a) != string(b) {
			t.Fatal("report order changed")
		}
	}
	if first.Rows[0].Values["name"] != strings.Repeat("中", 21) {
		t.Fatal("must preserve overlong original text")
	}
	found := false
	for _, issue := range first.Issues {
		found = found || issue.Code == "character_length_overflow"
	}
	if !found {
		t.Fatal("overlong field not reported")
	}
}
