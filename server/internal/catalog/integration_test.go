package catalog_test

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

	"golang.org/x/crypto/bcrypt"

	"xh-sky/server/internal/app"
	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/store"
	"xh-sky/server/internal/testutil"
)

func TestCatalogIntegration(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var name string
	if err = db.QueryRow(ctx, "select current_database()").Scan(&name); err != nil || !store.IsTestDatabase(name) {
		t.Fatal("B integration requires an isolated test database", err)
	}
	cwd, _ := os.Getwd()
	if err = os.Chdir("../.."); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(cwd)
	if err = store.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	server := app.New(db)
	var cookie *http.Cookie
	var csrf string
	call := func(method, path string, body any, want int) []byte {
		t.Helper()
		data, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "/api"+path, bytes.NewReader(data))
		r.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			r.AddCookie(cookie)
			r.Header.Set("X-XHSKY-CSRF", csrf)
		}
		w := httptest.NewRecorder()
		server.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: want %d got %d: %s", method, path, want, w.Code, w.Body.String())
		}
		if path == "/login" && want == 200 {
			var u struct{ CSRF string }
			if err := json.Unmarshal(w.Body.Bytes(), &u); err != nil {
				t.Fatal(err)
			}
			cookie, csrf = w.Result().Cookies()[0], u.CSRF
		}
		return w.Body.Bytes()
	}
	call("GET", "/b/catalog/sys_users", nil, 401)
	call("POST", "/login", map[string]string{"username": "admin", "password": os.Getenv("XHSKY_ADMIN_PASSWORD")}, 200)
	t.Run("retired_batch1_endpoints", func(t *testing.T) {
		for _, path := range []string{
			"/data/sys_process/120253", "/data/sys_process_para/120253", "/data/ad_sysmodel/110010",
			"/data/sys_param/110013", "/data/sys_sequence/110014",
		} {
			call("GET", path, nil, 404)
		}
		// Shared job routes hide missing/inaccessible programs through authorization.
		call("GET", "/c/jobs/processes/120253/parameters", nil, 403)
		call("POST", "/c/jobs/processes/120253/instances", map[string]any{"queue_id": 120250, "version": 1, "params": map[string]any{}}, 403)
	})
	t.Run("all_entries_fields_query_order_and_write_gate", func(t *testing.T) {
		for _, entry := range catalog.Entries() {
			var model app.Model
			if err := json.Unmarshal(call("GET", "/meta/"+entry.Table, nil, 200), &model); err != nil {
				t.Fatal(err)
			}
			if model.Mask != entry.SourceMask || len(model.Layouts) == 0 {
				t.Fatal("unsafe/incomplete catalog model", entry.Table)
			}
			if len(model.Layouts[0].Conditions) != len(entry.Conditions) {
				t.Fatalf("lost observed conditions for %s", entry.Table)
			}
			for i, condition := range model.Layouts[0].Conditions {
				if condition.D != entry.Conditions[i] {
					t.Fatalf("condition order %s: %v", entry.Table, model.Layouts[0].Conditions)
				}
			}
			call("GET", "/data/"+entry.Table, nil, 200)
			call("GET", fmt.Sprintf("/references/%d", entry.ID), nil, 200)
			call("GET", "/b/catalog/"+entry.Table, nil, 200)
			for _, action := range []struct{ method, suffix, letter string }{{"POST", "", "A"}, {"PATCH", "/1", "M"}, {"DELETE", "/1", "D"}} {
				if !strings.Contains(entry.SourceMask, action.letter) {
					call(action.method, "/data/"+entry.Table+action.suffix, map[string]any{"name": "must-not-write"}, 403)
				}
			}

		}
	})
	t.Run("release_gate_cannot_add_query_to_live_table_mask", func(t *testing.T) {
		if _, err := db.Exec(ctx, "update sys_table set mask='AM' where id=12729"); err != nil {
			t.Fatal(err)
		}
		defer func() {
			if _, err := db.Exec(ctx, "update sys_table set mask='AMQ' where id=12729"); err != nil {
				t.Fatal(err)
			}
			testutil.PublishMetadata(t, db)
		}()
		// MASK is structure: the old published rule remains active until reload.
		call("GET", "/meta/sys_param", nil, 200)
		call("GET", "/data/sys_param", nil, 200)
		testutil.PublishMetadata(t, db)
		call("GET", "/meta/sys_param", nil, 403)
		call("GET", "/data/sys_param", nil, 403)
		call("GET", "/b/catalog/sys_param", nil, 403)
		if got := strings.TrimSpace(string(call("GET", "/references/12729", nil, 200))); got != "[]" {
			t.Fatal("reference lookup bypassed the table MASK", got)
		}
	})
	t.Run("command_logical_filter_details_and_no_execution", func(t *testing.T) {
		var result struct {
			Rows  []map[string]any
			Total int
		}
		if err := json.Unmarshal(call("GET", "/data/sys_syscommand?page_size=100&filter="+url.QueryEscape(`{"sys_tablecategory_id":100}`), nil, 200), &result); err != nil {
			t.Fatal(err)
		}
		if result.Total != 4 || len(result.Rows) != 4 {
			t.Fatalf("expected exactly four core metadata commands, got %+v", result)
		}
		call("GET", "/data/sys_directory/1175", nil, 200)
		call("GET", "/data/sys_syscommand/1175", nil, 404)
		data := call("GET", "/b/catalog/sys_syscommand", nil, 200)
		if bytes.Contains(data, []byte("/html/")) || bytes.Contains(data, []byte("legacyURL")) {
			t.Fatal("raw command URL escaped")
		}
		call("POST", "/b/system-commands/WEBSQL/execute", map[string]string{"sql": "select 1"}, 404)
	})
	t.Run("one_identity_no_hash_or_plaintext_and_no_query_side_channel", func(t *testing.T) {
		for _, path := range []string{"/meta/sys_users", "/data/sys_users", "/data/sys_users/1", "/b/catalog/sys_users"} {
			data := strings.ToLower(string(call("GET", path, nil, 200)))
			for _, forbidden := range []string{"passwordhash", "password_hash", "\"password\"", "$2a$", "$2b$", "emailverify", "login_ip_rule"} {
				if strings.Contains(data, forbidden) {
					t.Fatal("credential disclosure", path, forbidden)
				}
			}
		}
		call("GET", "/data/sys_users?sort=passwordhash", nil, 400)
		call("GET", "/data/sys_users?filter=%7B%22passwordhash%22:%22x%22%7D", nil, 400)
		var userCount, coreCount int
		if err := db.QueryRow(ctx, "select (select count(*) from sys_users),(select count(*) from xhsky_user)").Scan(&userCount, &coreCount); err != nil {
			t.Fatal(err)
		}
		if userCount != coreCount {
			t.Fatal("second identity store detected")
		}
	})
	t.Run("view_adapters_and_virtual_fields_not_stored", func(t *testing.T) {
		for _, name := range []string{"sys_users", "sys_groups", "sys_syscommand"} {
			var kind string
			if err := db.QueryRow(ctx, "select relkind::text from pg_class where oid=$1::regclass", name).Scan(&kind); err != nil || kind != "v" {
				t.Fatal("expected a view adapter", name, kind, err)
			}
		}
		var count int
		if err := db.QueryRow(ctx, `select count(*) from information_schema.columns
			where table_schema='public' and column_name like 'virtual_%'`).Scan(&count); err != nil || count != 0 {
			t.Fatal("virtual expressions must not become physical columns", count, err)
		}
		var sequenceID int64
		if err := db.QueryRow(ctx, `insert into sys_sequence(name,vformat,currentnext)
values('B_READ_TEST','{next:6}',17) returning id`).Scan(&sequenceID); err != nil {
			t.Fatal(err)
		}
		defer func() {
			if _, err := db.Exec(ctx, "delete from sys_sequence where id=$1", sequenceID); err != nil {
				t.Error(err)
			}
			if _, err := db.Exec(ctx, "delete from xhsky_meta_state.sys_sequence where id=$1", sequenceID); err != nil {
				t.Error(err)
			}
		}()
		var before, after int
		if err := db.QueryRow(ctx, "select currentnext from sys_sequence where id=$1", sequenceID).Scan(&before); err != nil {
			t.Fatal(err)
		}
		for range 3 {
			call("GET", fmt.Sprintf("/data/sys_sequence/%d", sequenceID), nil, 200)
		}
		if err := db.QueryRow(ctx, "select currentnext from sys_sequence where id=$1", sequenceID).Scan(&after); err != nil || after != before {
			t.Fatal("reading a sequence consumed a number", err)
		}

	})
	t.Run("category_subsystem_references_remain_valid", func(t *testing.T) {
		var dangling int
		if err := db.QueryRow(ctx, `select count(*) from sys_tablecategory c
			where not exists(select 1 from sys_subsystem s where s.id=c.sys_subsystem_id)`).Scan(&dangling); err != nil {
			t.Fatal(err)
		}
		if dangling != 0 {
			t.Fatal("table category subsystem references became dangling")
		}
	})
	// Logical and backing relations both require grants; neither implies the other.
	password := "B-local-fixture-password"
	hash, _ := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	_, err = db.Exec(ctx, `INSERT INTO xhsky_user(id,username,password_hash,display_name) VALUES(110040,'b_catalog_fixture',$1,'B测试主体');
	`, string(hash))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Exec(ctx, `DELETE FROM xhsky_session WHERE user_id=110040;
		DELETE FROM xhsky_group_user WHERE user_id=110040;
		DELETE FROM xhsky_group_permission WHERE group_id=110040;
		DELETE FROM xhsky_group WHERE id=110040; DELETE FROM xhsky_user WHERE id=110040;`)
	_, err = db.Exec(ctx, `INSERT INTO xhsky_group(id,name) VALUES(110040,'B查询隔离测试');
		INSERT INTO xhsky_group_user(user_id,group_id) VALUES(110040,110040);
		INSERT INTO xhsky_group_permission(group_id,table_name,mask) VALUES(110040,'sys_table','Q'),(110040,'sys_syscommand','Q');`)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("logical_grants_menu_reference_and_revocation", func(t *testing.T) {
		call("POST", "/login", map[string]string{"username": "b_catalog_fixture", "password": password}, 200)
		call("GET", "/data/sys_syscommand", nil, 403)
		call("GET", "/data/sys_directory", nil, 403)
		call("GET", "/data/sys_users/1", nil, 403)
		call("GET", "/meta/sys_users", nil, 403)
		call("GET", "/b/catalog/sys_users", nil, 403)
		if got := strings.TrimSpace(string(call("GET", "/references/10085", nil, 200))); got != "[]" {
			t.Fatal("unauthorized identity reference disclosed", got)
		}
		var items []struct{ Table string }
		if err := json.Unmarshal(call("GET", "/menu", nil, 200), &items); err != nil || len(items) != 1 || items[0].Table != "sys_table" {
			t.Fatal("menu not filtered by exact grants", items, err)
		}
		if _, err := db.Exec(ctx, "insert into xhsky_group_permission(group_id,table_name,mask) values(110040,'sys_directory','Q')"); err != nil {
			t.Fatal(err)
		}
		call("GET", "/data/sys_syscommand", nil, 200)
		call("GET", "/data/sys_directory", nil, 200)
		if _, err := db.Exec(ctx, "delete from xhsky_group_permission where group_id=110040 and table_name='sys_syscommand'"); err != nil {
			t.Fatal(err)
		}
		call("GET", "/data/sys_syscommand", nil, 403)
	})
}
