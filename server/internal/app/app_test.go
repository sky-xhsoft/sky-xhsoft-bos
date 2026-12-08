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
	"sync"
	"testing"
	"xh-sky/server/internal/testfixtures"

	"golang.org/x/crypto/bcrypt"

	"github.com/jackc/pgx/v5/pgxpool"
	"xh-sky/server/internal/store"
)

func TestFilterCompiler(t *testing.T) {
	m := &Model{
		Fields: []Field{
			{
				Key:  "name",
				Expr: `"name"`,
				Type: "text",
			},
			{
				Key:  "qty",
				Expr: `"qty"`,
				Type: "number",
			},
			{
				Key:       "ref",
				Expr:      `"ref"`,
				Type:      "number",
				Reference: 1,
			},
			{
				Key:  "date",
				Expr: `"date"`,
				Type: "date",
			},
		},
	}
	cases := []struct {
		filter string
		ok     bool
		n      int
	}{
		{
			`{"name":"x%' OR 1=1 --"}`,
			true,
			1,
		},
		{
			`{"qty":{"min":1,"max":10}}`,
			true,
			2,
		},
		{
			`{"date":{"max":"2026-01-31"}}`,
			true,
			1,
		},
		{
			`{"ref":{"ids":[1,2],"exclude":true}}`,
			true,
			2,
		},
		{
			`{"ref":{"ids":["1);drop table x;--"]}}`,
			false,
			0,
		},
		{
			`{"name;drop":1}`,
			false,
			0,
		},
		{
			`{"qty":{"sql":"true"}}`,
			false,
			0,
		},
		{
			`{"qty":"x"}`,
			false,
			0,
		},
	}
	for _, c := range cases {
		q := url.Values{"filter": {c.filter}}
		sql, args, e := compileFilter(m, q)
		if (e == nil) != c.ok {
			t.Fatalf("%s: %v", c.filter, e)
		}
		if c.ok {
			if len(args) != c.n {
				t.Fatalf("wrong parameters: %v", args)
			}
			if strings.Contains(sql, "OR 1=1") {
				t.Fatal("user input embedded in SQL")
			}
		}
	}
}

func TestValidation(t *testing.T) {
	for _, c := range []struct {
		f  Field
		v  any
		ok bool
	}{
		{
			Field{
				Label:     "名称",
				Type:      "text",
				MaxLength: 2,
			},
			"三个字",
			false,
		},
		{
			Field{
				Type:  "text",
				Regex: `^[A-Z]+$`,
			},
			"abc",
			false,
		},
		{
			Field{
				Type:      "number",
				Reference: 1,
			},
			1.5,
			false,
		},
		{
			Field{
				Type: "date",
			},
			"2026-02-30",
			false,
		},
		{
			Field{
				Type: "date",
			},
			"2026-02-28",
			true,
		},
	} {

		_, e := validateType(c.f, c.v)
		if (e == nil) != c.ok {
			t.Fatalf("%v: %v", c, e)
		}
	}
}

func TestIntegration(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		t.Fatal("DATABASE_URL required; run make test against xhsky_test")
	}
	ctx := context.Background()
	db, e := store.Open(ctx)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(db.Close)
	var name string
	_ = db.QueryRow(ctx, "select current_database()").Scan(&name)
	if !store.IsTestDatabase(name) {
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
	if e = testfixtures.Install(ctx, db); e != nil {
		t.Fatal("seed not idempotent", e)
	}
	a := New(db)
	var cookie *http.Cookie
	var csrf string
	request := func(method, path string, body any, status int) map[string]any {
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
		if w.Code != status {
			t.Fatalf("%s %s: want %d got %d: %s", method, path, status, w.Code, w.Body.String())
		}
		var out map[string]any
		if w.Body.Len() > 0 && w.Body.Bytes()[0] == '{' {
			_ = json.Unmarshal(w.Body.Bytes(), &out)
		}
		if path == "/login" && status == 200 {
			cookie = w.Result().Cookies()[0]
			csrf = out["csrf"].(string)
		}
		return out
	}
	request("GET", "/data/sys_table", nil, 401)
	request("POST", "/login", map[string]any{"username": "admin", "password": "wrong"}, 401)
	request("POST", "/login", map[string]any{"username": "admin", "password": os.Getenv("XHSKY_ADMIN_PASSWORD")}, 200)
	// Regression: parallel metadata readers must not deadlock a bounded pool.
	var wg sync.WaitGroup
	statuses := make(chan int, 24)
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest("GET", "/api/meta/sys_table", nil)
			req.AddCookie(cookie)
			w := httptest.NewRecorder()
			a.ServeHTTP(w, req)
			statuses <- w.Code
		}()
	}
	wg.Wait()
	close(statuses)
	for status := range statuses {
		if status != 200 {
			t.Fatalf("parallel metadata: %d", status)
		}
	}
	for table := range map[string]bool{
		"sys_subsystem":        true,
		"sys_tablecategory":    true,
		"sys_table":            true,
		"sys_column":           true,
		"sys_limitvalue_group": true,
		"sys_limitvalue":       true,
	} {

		request("GET", "/meta/"+table, nil, 200)
		request("GET", "/data/"+table+"?page_size=1&sort=id&direction=desc", nil, 200)
	}
	request("GET", "/data/sys_table?sort=name%3Bdrop%20table%20xhsky_user", nil, 400)
	request("GET", "/data/sys_table?page_size=10000", nil, 400)
	request("POST", "/data/sys_subsystem", map[string]any{"name": ""}, 422)
	create := func(table string, data map[string]any) int64 {
		return number(request("POST", "/data/"+table, data, 201)["id"])
	}
	sub := create("sys_subsystem", map[string]any{"name": "R0测试子系统", "orderno": 900})
	cat := create("sys_tablecategory", map[string]any{"name": "R0测试类别", "sys_subsystem_id": sub})
	table := create("sys_table", map[string]any{"name": "r0_test_table", "description": "R0测试表", "sys_tablecategory_id": cat})
	fixturePhysicalForm(t, db, "r0_test_table", "test_field")
	column := create("sys_column", map[string]any{
		"description":   "测试字段",
		"dbname":        "TEST_FIELD",
		"coltype":       "VARCHAR2(40)",
		"sys_table_id":  table,
		"show_comments": "N",
	})
	group := create("sys_limitvalue_group", map[string]any{"name": "R0测试组选项"})
	option := create("sys_limitvalue", map[string]any{"sys_limitvalue_group_id": group, "value": "TEST", "description": "测试选项"})
	request("PATCH", fmt.Sprintf("/data/sys_limitvalue/%d?parent_table=sys_limitvalue_group&parent_id=%d", option, group), map[string]any{
		"sys_limitvalue_group_id": 238,
	},
		422)
	pairs := []struct {
		table string
		id    int64
	}{{"sys_column", column}, {"sys_table", table}, {"sys_tablecategory", cat}, {"sys_subsystem", sub}, {"sys_limitvalue", option},
		{"sys_limitvalue_group", group}}
	t.Cleanup(func() {
		// AD_TABLE_AC (Z, migration 0801) also registers system fields and a directory.
		_, _ = db.Exec(ctx, "update sys_table set pk_column_id=null,ak_column_id=null,dk_column_id=null,sys_directory_id=null where id=$1", table)
		_, _ = db.Exec(ctx, "delete from sys_column where sys_table_id=$1 and xhsky_source->>'z_callback'='AD_TABLE_AC'", table)
		_, _ = db.Exec(ctx, "delete from b_groupperm where sys_directory_id in(select id from sys_directory where sys_table_id=$1)", table)
		_, _ = db.Exec(ctx, "delete from sys_directory where sys_table_id=$1", table)
		for _, p := range pairs {
			_, _ = db.Exec(ctx, "delete from "+p.table+" where id=$1", p.id)
		}
	})
	for _, p := range pairs {
		path := fmt.Sprintf("/data/%s/%d", p.table, p.id)
		request("GET", path, nil, 200)
		request("PATCH", path, map[string]any{"comments": "R0已修改"}, 200)
	}
	request("PATCH", fmt.Sprintf("/data/sys_table/%d", table), map[string]any{"name": "CHANGED"}, 422)
	request("POST", "/data/sys_limitvalue", map[string]any{"sys_limitvalue_group_id": 99999999, "value": "X", "description": "X"}, 422)
	filtered := request("GET", fmt.Sprintf("/data/sys_column?parent_table=sys_table&parent_id=%d", table), nil, 200)
	// 1 manual field + 9 AD_TABLE_AC standard fields.
	if number(filtered["total"]) != 10 {
		t.Fatal("parent scope mismatch")
	}
	for _, exclude := range []bool{false, true} {
		filter, _ := json.Marshal(map[string]any{"sys_table_id": map[string]any{"ids": []int64{table}, "exclude": exclude}})
		data := request("GET", "/data/sys_column?filter="+url.QueryEscape(string(filter)), nil, 200)
		if !exclude && number(data["total"]) != 10 {
			t.Fatal("include filter")
		}
		if exclude && number(data["total"]) < 2 {
			t.Fatal("exclude filter")
		}
	}
	// AD_TABLE_BD (Z batch 2): deleting a table removes its fields as in the original system
	// (user decision 2026-11-10; previously 409 while fields existed). Checked at the end.
	request("POST", "/favorites", map[string]any{"table": "sys_column"}, 200)
	request("GET", "/favorites", nil, 200)
	request("DELETE", "/favorites/sys_column", nil, 200)
	v := request("POST", "/views/sys_table", map[string]any{
		"view": map[string]any{
			"name": "测试视图",
			"selections": []map[string]string{
				{
					"c":   "SYS_TABLE.DESCRIPTION",
					"d":   "显示名称",
					"key": "description",
				},
			},
			"conditions": []any{},
			"orders":     []any{},
		},
		"default": true,
	},
		200)
	id := number(v["id"])
	m := request("GET", "/meta/sys_table", nil, 200)
	if number(m["default_layout"]) != id {
		t.Fatal("default view not persisted")
	}
	request("POST", "/views/sys_table", map[string]any{"default_id": 21956}, 200)
	_, _ = db.Exec(ctx, "delete from xhsky_user_view where id=$1", -id)
	request("GET", "/reports/demo", nil, 404)
	// Read-only group: endpoint authorization, not only menu hiding.
	hash, _ := bcrypt.GenerateFromPassword([]byte("ReadOnly-test-password"), bcrypt.MinCost)
	const statement = `insert into xhsky_user(id,username,password_hash,display_name)
	values(900001,'r0_reader',$1,'只读测试')
	ON CONFLICT(id) DO UPDATE
	SET password_hash=excluded.password_hash`
	_, e = db.Exec(ctx, statement, string(hash))
	if e != nil {
		t.Fatal(e)
	}
	_, _ = db.Exec(ctx, "insert into xhsky_group_user(user_id,group_id) values(900001,2) ON CONFLICT DO NOTHING")
	t.Cleanup(func() {
		_, _ = db.Exec(ctx, "delete from xhsky_session where user_id=900001")
		_, _ = db.Exec(ctx, "delete from xhsky_group_user where user_id=900001")
		_, _ = db.Exec(ctx, "delete from xhsky_user where id=900001")
	})
	_, _ = db.Exec(ctx, "update sys_table set isactive='N' where id=$1", table)
	publishTestMetadata(t, db)
	request("POST", "/login", map[string]any{"username": "r0_reader", "password": "ReadOnly-test-password"}, 200)
	request("POST", "/data/sys_subsystem", map[string]any{"name": "forbidden"}, 403)
	readMeta := request("GET", "/meta/sys_table", nil, 200)
	if readMeta["mask"] != "Q" {
		t.Fatal("read-only metadata leaked write actions")
	}
	request("POST", "/login", map[string]any{"username": "admin", "password": os.Getenv("XHSKY_ADMIN_PASSWORD")}, 200)
	saved := csrf
	csrf = "bad"
	request("DELETE", fmt.Sprintf("/data/sys_limitvalue/%d", option), nil, 403)
	csrf = saved
	request("DELETE", fmt.Sprintf("/data/sys_table/%d", table), nil, 200)
	for _, q := range []string{"select count(*) from sys_column where sys_table_id=$1", "select count(*) from sys_directory where sys_table_id=$1"} {
		var left int
		if e = db.QueryRow(ctx, q, table).Scan(&left); e != nil || left != 0 {
			t.Fatal("AD_TABLE_BD must remove fields and the table's own directory", q, left, e)
		}
	}
	for _, p := range pairs {
		if p.table == "sys_column" || p.table == "sys_table" {
			// Already removed by AD_TABLE_BD; a missing record is reported as out of scope.
			request("DELETE", fmt.Sprintf("/data/%s/%d", p.table, p.id), nil, 403)
			continue
		}
		request("DELETE", fmt.Sprintf("/data/%s/%d", p.table, p.id), nil, 200)
	}
	request("POST", "/logout", map[string]any{}, 200)
	request("GET", "/me", nil, 401)
}

// Metadata-editor fixtures which publish a form need its real standard columns.
func fixturePhysicalForm(t *testing.T, db *pgxpool.Pool, name string, fields ...string) {
	t.Helper()
	cols := []string{"id bigint primary key", "sys_client_id bigint", "sys_org_id bigint", "ownerid bigint", "modifierid bigint",
		"creationdate timestamptz", "modifieddate timestamptz", "isactive char(1)"}
	for _, key := range fields {
		cols = append(cols, sqlIdentifier(key)+" text")
	}
	ctx := context.Background()
	if _, err := db.Exec(ctx, "create table "+sqlTableName(name)+" ("+strings.Join(cols, ",")+")"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec(ctx, "drop table "+sqlTableName(name)); err != nil {
			t.Error(err)
		}
	})
}
