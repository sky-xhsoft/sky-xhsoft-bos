package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"xh-sky/server/internal/testfixtures"

	"xh-sky/server/internal/store"
)

func TestLegacyQueryThroughAPI(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		t.Fatal("DATABASE_URL required; run make test against xhsky_test")
	}
	ctx := context.Background()
	db, e := store.Open(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	var dbname string
	_ = db.QueryRow(ctx, "select current_database()").Scan(&dbname)
	if !store.IsTestDatabase(dbname) {
		t.Fatal("integration tests only run on xhsky_test or an isolated suffix")
	}
	cwd, _ := os.Getwd()
	if e = os.Chdir("../.."); e != nil {
		t.Fatal(e)
	}
	defer os.Chdir(cwd)
	if e = store.Migrate(ctx, db); e != nil {
		t.Fatal(e)
	}
	if e = testfixtures.Install(ctx, db); e != nil {
		t.Fatal(e)
	}
	a := New(db)
	var cookie *http.Cookie
	var csrf string
	call := func(method, path string, body any) (int, map[string]any) {
		t.Helper()
		var b []byte
		if body != nil {
			b, _ = json.Marshal(body)
		}
		req := httptest.NewRequest(method, "/api"+path, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			req.AddCookie(cookie)
			req.Header.Set("X-XHSKY-CSRF", csrf)
		}
		w := httptest.NewRecorder()
		a.ServeHTTP(w, req)
		var out map[string]any
		if w.Body.Len() > 0 && w.Body.Bytes()[0] == '{' {
			_ = json.Unmarshal(w.Body.Bytes(), &out)
		}
		if path == "/login" && w.Code == 200 {
			cookie = w.Result().Cookies()[0]
			csrf = out["csrf"].(string)
		}
		return w.Code, out
	}
	if code, out := call("POST", "/login", map[string]any{"username": "admin", "password": os.Getenv("XHSKY_ADMIN_PASSWORD")}); code != 200 {
		t.Fatal("login", code, out)
	}
	list := func(table string, filter map[string]any, extra string) (int, map[string]any) {
		raw, _ := json.Marshal(filter)
		return call("GET", "/data/"+table+"?page_size=100&filter="+url.QueryEscape(string(raw))+extra, nil)
	}
	rowsOf := func(out map[string]any) []map[string]any {
		rows := []map[string]any{}
		for _, r := range out["rows"].([]any) {
			rows = append(rows, r.(map[string]any))
		}
		return rows
	}
	// Reference input matches the referenced table's AK (SYS_TABLE.NAME), exact with "=".
	code, out := list("sys_column", map[string]any{"sys_table_id": map[string]any{"input": "=SYS_TABLE"}}, "")
	if code != 200 || len(rowsOf(out)) == 0 {
		t.Fatal("reference AK input", code, out)
	}
	for _, r := range rowsOf(out) {
		if fmt.Sprint(r["sys_table_id"]) != "10010" {
			t.Fatal("reference AK input returned another table", r["sys_table_id"])
		}
	}
	// Space-separated terms are OR'ed (an input starting with "=" stays one term).
	code, out = list("sys_table", map[string]any{"name": map[string]any{"input": "SYS_TABLECATEGORY SYS_COLUMNSGRADE"}}, "")
	if code != 200 {
		t.Fatal(code, out)
	}
	seen := map[string]bool{}
	for _, r := range rowsOf(out) {
		name := fmt.Sprint(r["name"])
		switch {
		case strings.Contains(name, "SYS_TABLECATEGORY"):
			seen["category"] = true
		case strings.Contains(name, "SYS_COLUMNSGRADE"):
			seen["grade"] = true
		default:
			t.Fatal("OR terms returned", name)
		}
	}
	if !seen["category"] || !seen["grade"] {
		t.Fatal("OR terms missing", seen)
	}
	code, out = list("sys_table", map[string]any{"name": map[string]any{"input": "=SYS_TABLE =SYS_COLUMN"}}, "")
	if code != 200 || len(rowsOf(out)) != 0 {
		t.Fatal("= input must stay one term", code, out)
	}
	// The end button: start=-1 returns the last page_size rows and the real start.
	_, all := list("sys_column", map[string]any{"sys_table_id": map[string]any{"input": "=SYS_TABLE"}}, "")
	total := int(all["total"].(float64))
	raw, _ := json.Marshal(map[string]any{"sys_table_id": map[string]any{"input": "=SYS_TABLE"}})
	code, out = call("GET", "/data/sys_column?page_size=3&start=-1&filter="+url.QueryEscape(string(raw)), nil)
	if code != 200 || int(out["start"].(float64)) != total-3 || len(rowsOf(out)) != 3 {
		t.Fatal("start=-1", total, out["start"], code)
	}
	// Invalid input is a 400 with the reason.
	code, out = list("sys_column", map[string]any{"orderno": map[string]any{"input": ">abc"}}, "")
	if code != 400 || !strings.Contains(fmt.Sprint(out["error"]), "数字格式错误") {
		t.Fatal("invalid number", code, out)
	}
}
