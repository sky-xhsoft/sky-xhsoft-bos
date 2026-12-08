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
	"strconv"
	"strings"
	"testing"
	"xh-sky/server/internal/testfixtures"

	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/store"
)

func TestMaintenanceIntegration(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	var database string
	if err = db.QueryRow(ctx, "select current_database()").Scan(&database); err != nil || !store.IsTestDatabase(database) {
		t.Fatal("A integration tests require isolated xhsky_test database", err)
	}
	cwd, _ := os.Getwd()
	if err = os.Chdir("../.."); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(cwd)
	if err = store.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err = testfixtures.Install(ctx, db); err != nil {
		t.Fatal(err)
	}
	a := New(db)
	var cookie *http.Cookie
	var csrf string
	publicationFixture := &apiTest{t: t, app: a, db: db}
	request := func(t *testing.T, method, path string, body any, status int) map[string]any {
		t.Helper()
		publishFixtureChanges(t, publicationFixture)
		var raw []byte
		if body != nil {
			raw, _ = json.Marshal(body)
		}
		req := httptest.NewRequest(method, "/api"+path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			req.AddCookie(cookie)
			req.Header.Set("X-XHSKY-CSRF", csrf)
		}
		w := httptest.NewRecorder()
		a.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s %s: want %d got %d: %s", method, path, status, w.Code, w.Body.String())
		}
		out := map[string]any{}
		if w.Body.Len() > 0 && w.Body.Bytes()[0] == '{' {
			if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
				t.Fatal(err)
			}
		}
		if path == "/login" && status == 200 {
			cookie = w.Result().Cookies()[0]
			csrf = out["csrf"].(string)
		}
		return out
	}
	request(t, "GET", "/a/lists/sys_dw_tools/scope?scope=result", nil, 401)
	request(t, "POST", "/login", map[string]any{"username": "admin", "password": os.Getenv("XHSKY_ADMIN_PASSWORD")}, 200)
	ids := []string{}
	create := func(t *testing.T, table string, body map[string]any) string {
		t.Helper()
		id := strconv.FormatInt(int64(request(t, "POST", "/data/"+table, body, 201)["id"].(float64)), 10)
		t.Cleanup(func() {
			_, _ = db.Exec(context.Background(), "delete from "+meta.Quote(table)+" where id=$1", id)
		})
		return id
	}
	for i := 0; i < 23; i++ {
		ids = append(ids, create(t, "sys_dw_tools", map[string]any{"name": fmt.Sprintf("A范围-%02d", i), "sys_dw_link": "file:///archived-tool"}))
	}
	filter := url.QueryEscape(`{"name":"A范围-"}`)
	t.Run("Scope_PageSelectedResultDistinct", func(t *testing.T) {
		for _, tc := range []struct {
			scope string
			ids   []string
			count int
		}{{"page", ids[:10], 10}, {"selected", ids[1:3], 2}, {"result", nil, 23}} {
			path := "/a/lists/sys_dw_tools/scope?scope=" + tc.scope + "&filter=" + filter
			if len(tc.ids) > 0 {
				path += "&ids=" + strings.Join(tc.ids, ",")
			}
			got := request(t, "GET", path, nil, 200)
			if got["count"] != float64(tc.count) {
				t.Fatal(got)
			}
		}
		request(t, "GET", "/a/lists/sys_dw_tools/scope?scope=selected&ids="+ids[0]+"&filter="+url.QueryEscape(`{"name":"missing"}`), nil, 422)
		request(t, "GET", "/a/lists/sys_dw_tools/scope?scope=result&sort=name%3Bdrop", nil, 400)
		request(t, "GET", "/a/lists/sys_dw_tools/scope?scope=result&filter="+url.QueryEscape(`{"private_sql":"1=1"}`), nil, 400)
	})
	t.Run("Scope_ReferenceExcludeAndParentCannotBeOverridden", func(t *testing.T) {
		left := create(t, "sys_listdataconf", map[string]any{
			"name": "A过滤-左", "sys_table_id": 10010, "mainurl": "old:@ID@", "maintarget": "_self", "columnmasks": "8",
		})
		create(t, "sys_listdataconf", map[string]any{
			"name": "A过滤-右", "sys_table_id": 10003, "mainurl": "old:@ID@", "maintarget": "_self",
		})
		query := url.QueryEscape(`{"name":"A过滤-","sys_table_id":{"ids":[10003],"exclude":true}}`)
		for _, scope := range []string{"result", "page", "selected"} {
			path := "/a/lists/sys_listdataconf/scope?scope=" + scope + "&filter=" + query
			if scope != "result" {
				path += "&ids=" + left
			}
			got := request(t, "GET", path, nil, 200)
			if got["count"] != float64(1) {
				t.Fatal(got)
			}
		}
		request(t, "GET", "/a/lists/sys_column/scope?scope=selected&parent_table=sys_table&parent_id=10010&ids=20", nil, 422)
		request(t, "GET", "/a/lists/sys_dw_tools/scope?scope=result&parent_table=sys_table&parent_id=10010", nil, 400)
		got := request(t, "GET", "/a/lists/sys_column/scope?scope=result&parent_table=sys_table&parent_id=10010", nil, 200)
		list := request(t, "GET", "/data/sys_column?parent_table=sys_table&parent_id=10010", nil, 200)
		if got["count"] != list["total"] {
			t.Fatal("scope and list parent constraints diverged", got, list["total"])
		}
	})
	t.Run("ConfigValidationAndServerAudit", func(t *testing.T) {
		body := map[string]any{"name": "A界面", "liststyle": "TABLE", "morestyle": "NONE", "columncount": 2, "pagesize": 10, "columnlengths": "100"}
		id := create(t, "sys_listuiconf", body)
		request(t, "PATCH", "/data/sys_listuiconf/"+id, map[string]any{"pagesize": 0}, 422)
		request(t, "PATCH", "/data/sys_listuiconf/"+id, map[string]any{"columnlengths": "1,2,3"}, 422)
		row := request(t, "GET", "/data/sys_listuiconf/"+id, nil, 200)
		if row["pagesize"] != float64(10) || row["columnlengths"] != "100" || row["ownerid"] != float64(1) {
			t.Fatal("failed patch persisted or audit was not server-owned", row)
		}
		request(t, "PATCH", "/data/sys_listuiconf/"+id, map[string]any{"pagesize": 20}, 200)
		request(t, "POST", "/data/sys_dw_tools", map[string]any{"name": "伪造", "sys_dw_link": "x", "ownerid": 9}, 422)
		request(t, "POST", "/data/sys_objuiconf", map[string]any{
			"name": "A非法", "tableparamname": "table", "pkparamname": "id", "cols": 0, "defaultaction": "VIEW",
		}, 422)
		request(t, "POST", "/data/sys_listdataconf", map[string]any{
			"name": "A错误排序", "sys_table_id": 10010, "mainurl": "x", "maintarget": "_self", "orderbycolumn_id": 20,
		}, 422)
	})
	t.Run("PermissionAndCSRFRechecked", func(t *testing.T) {
		originalCSRF := csrf
		csrf = ""
		request(t, "POST", "/data/sys_dw_tools", map[string]any{"name": "x", "sys_dw_link": "x"}, 403)
		csrf = originalCSRF
		request(t, "GET", "/a/lists/unknown/scope?scope=result", nil, 404)
		_, err := db.Exec(ctx, "update b_groupperm set permission=0 where group_id=1 and sys_directory_id=150203")
		if err != nil {
			t.Fatal(err)
		}
		defer db.Exec(ctx, "update b_groupperm set permission=19 where group_id=1 and sys_directory_id=150203")
		request(t, "GET", "/a/lists/sys_dw_tools/scope?scope=result", nil, 403)
		request(t, "POST", "/data/sys_dw_tools", map[string]any{"name": "x", "sys_dw_link": "x"}, 403)
	})
	t.Run("ReadOnlyRoleCannotWrite", func(t *testing.T) {
		var readerID int64
		const readerSQL = `insert into xhsky_user(username,password_hash,display_name)
         values ('a-test-reader','disabled-test-login','A只读夹具') returning id`
		err := db.QueryRow(ctx, readerSQL).Scan(&readerID)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_, _ = db.Exec(ctx, "delete from xhsky_session where user_id=$1", readerID)
			_, _ = db.Exec(ctx, "delete from xhsky_group_user where user_id=$1", readerID)
			_, _ = db.Exec(ctx, "delete from xhsky_user where id=$1", readerID)
		})
		if _, err = db.Exec(ctx, "insert into xhsky_group_user(user_id,group_id) values ($1,2)", readerID); err != nil {
			t.Fatal(err)
		}
		token := random()
		if _, err = db.Exec(ctx, createSessionSQL, hash(token), readerID, "a-readonly-csrf", nil, ""); err != nil {
			t.Fatal(err)
		}
		savedCookie, savedCSRF := cookie, csrf
		cookie, csrf = &http.Cookie{Name: "xhsky_session", Value: token}, "a-readonly-csrf"
		defer func() { cookie, csrf = savedCookie, savedCSRF }()
		request(t, "GET", "/a/lists/sys_dw_tools/scope?scope=result", nil, 200)
		model := request(t, "GET", "/meta/sys_listuiconf", nil, 200)
		if model["mask"] != "Q" {
			t.Fatal("read-only mask leaked", model["mask"])
		}
		request(t, "POST", "/data/sys_dw_tools", map[string]any{"name": "x", "sys_dw_link": "x"}, 403)
		request(t, "PATCH", "/data/sys_dw_tools/"+ids[0], map[string]any{"name": "x"}, 403)
	})

}
