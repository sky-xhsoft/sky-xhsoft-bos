package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/listops"
)

func TestObjectRequestTransform(t *testing.T) {
	raw := `{"name":"甲","password":"plain1","nested":{"TOKEN":"plain2","custom":"plain3"},"json":"{\"secret\":\"plain4\"}",` +
		`"array":[{"api_key":"plain5"}],"id":9007199254740993}`
	value := transformRequest(requestJSON([]byte(raw)), func(string) bool { return true }, map[string]bool{"custom": true})
	out, _ := json.Marshal(value)
	if strings.Contains(string(out), "plain") || !strings.Contains(string(out), "9007199254740993") {
		t.Fatal(string(out))
	}
	query := url.Values{"filter": {`{"token":"plain"}`, `{"password":"plain"}`}}
	r := httptest.NewRequest("DELETE", "/api/data/demo/1?"+query.Encode(), nil)
	out, _ = json.Marshal(transformRequest(newObjectRequest(r).Query, func(string) bool { return true }, nil))
	if strings.Contains(string(out), "plain") {
		t.Fatal("repeated JSON query values leaked credentials", string(out))
	}
}

func TestObjectRequestFilter(t *testing.T) {
	allowed := Field{Key: "name", Original: "NAME", Expr: "name", Mask: "1111111111"}
	hidden := Field{Key: "value", Original: "VALUE"}
	visible := &Model{Fields: []Field{allowed}}
	all := &Model{Fields: []Field{allowed, hidden}}
	for _, path := range []string{"/api/data/demo/1", "/api/a/operations/1/execute"} {
		request := map[string]any{"method": "PATCH", "path": path, "body": map[string]any{
			"name": "ok", "value": "hidden", "unknown": "hidden",
			"changes": []any{map[string]any{"field": "value", "value": "hidden"}},
		}, "query": map[string]any{"filter": `{"name":"ok","value":"hidden"}`, "value": "hidden"}}
		raw, _ := json.Marshal(request)
		result, _ := json.Marshal(filterObjectRequest(raw, visible, all))
		if strings.Contains(string(result), "hidden") || !strings.Contains(string(result), "ok") {
			t.Fatal(string(result))
		}
	}
}

func TestObjectRequestJSONField(t *testing.T) {
	visible := &Model{Fields: []Field{{Key: "config_json", Original: "CONFIG_JSON", Expr: "config_json", Mask: "1111111111"}}}
	all := &Model{Fields: append(append([]Field{}, visible.Fields...), Field{Key: "summary", Original: "SUMMARY"})}
	request := map[string]any{"method": "PATCH", "path": "/api/data/test_record/1", "body": map[string]any{
		"config_json": `{"custom":{"arbitrary":1},"summary":"hidden","token":"secret"}`,
	}}
	raw, _ := json.Marshal(request)
	out, _ := json.Marshal(filterObjectRequest(raw, visible, all))
	if !strings.Contains(string(out), "arbitrary") || strings.Contains(string(out), "hidden") || strings.Contains(string(out), "secret") {
		t.Fatal(string(out))
	}
}

func TestObjectRequestCRUD(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	id := c.create("sys_listuiconf", config("CX2-request-original"))
	read := func() map[string]any {
		t.Helper()
		var raw []byte
		if err := c.db.QueryRow(ctx, `select request from w_object_log where table_id=(select id from sys_table where lower(name)='sys_listuiconf')
 and object_id=$1 order by id desc limit 1`, id).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		return requestJSON(raw).(map[string]any)
	}
	first := read()
	if first["method"] != "POST" || first["path"] != "/api/data/sys_listuiconf" {
		t.Fatal(first)
	}
	body := map[string]any{"name": "CX2-request-modified", "pagesize": 13}
	c.json("PATCH", "/data/sys_listuiconf/"+id, body, 200, nil)
	last := read()
	if last["method"] != "PATCH" || str(last["body"].(map[string]any)["pagesize"]) != "13" || len(last["body"].(map[string]any)) != 2 {
		t.Fatal(last)
	}
	// Changes in current read masks and sgrade apply to requests written earlier.
	var props, mask string
	if err := c.db.QueryRow(ctx, `select coalesce(props,''),mask from sys_column where sys_table_id=
 (select id from sys_table where lower(name)='sys_listuiconf') and dbname='NAME'`).Scan(&props, &mask); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, `update sys_column set props=$1,mask=$2 where sys_table_id=
 (select id from sys_table where lower(name)='sys_listuiconf') and dbname='NAME'`, props, mask)
	})
	for _, rule := range []string{`props='{"sgrade":999}'`, `mask='1100000000'`} {
		if _, err := c.db.Exec(ctx, `update sys_column set `+rule+` where sys_table_id=
 (select id from sys_table where lower(name)='sys_listuiconf') and dbname='NAME'`); err != nil {
			t.Fatal(err)
		}
		response := c.send("GET", "/data/sys_listuiconf/"+id+"/logs", nil)
		if response.Code != 200 || strings.Contains(response.Body.String(), "CX2-request-") {
			t.Fatal(response.Code, response.Body.String())
		}
		_, _ = c.db.Exec(ctx, `update sys_column set props=$1,mask=$2 where sys_table_id=
 (select id from sys_table where lower(name)='sys_listuiconf') and dbname='NAME'`, props, mask)
	}
	c.app.MutationHook = func(_ context.Context, _ pgx.Tx, event MutationEvent) error {
		if event.Stage == "AM" {
			return fmt.Errorf("injected")
		}
		return nil
	}
	c.json("PATCH", "/data/sys_listuiconf/"+id, map[string]any{"pagesize": 14}, 500, nil)
	c.app.MutationHook = nil
	if str(read()["body"].(map[string]any)["pagesize"]) != "13" {
		t.Fatal("rolled back request was logged")
	}
	c.json("DELETE", "/data/sys_listuiconf/"+id+"?token=plain&scope=selected", nil, 200, nil)
	last = read()
	if last["method"] != "DELETE" || last["query"].(map[string]any)["token"] != "******" {
		t.Fatal(last)
	}
}

func TestObjectRequestRedactionAndLimit(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	for _, rule := range []string{`props='{"ispassword":true}'`, `obtainmanner='password'`} {
		tx, err := c.db.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = tx.Exec(ctx, "update sys_column set "+rule+" where id=131"); err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("PATCH", "/api/data/sys_table/10010?token=plaintext", nil)
		source := newObjectRequest(r)
		// ID 131 is looked up below to avoid assuming its column name.
		var key string
		if err = tx.QueryRow(ctx, "select lower(dbname) from sys_column where id=131").Scan(&key); err != nil {
			t.Fatal(err)
		}
		source.Body, _ = json.Marshal(map[string]any{key: "plaintext", "password": "plaintext", "payload": map[string]any{"token": "plaintext"},
			"large": strings.Repeat("中<", 40000), "array": []any{map[string]any{"secret": "plaintext"}}})
		r = r.WithContext(context.WithValue(ctx, objectRequestKey{}, source))
		raw, err := c.app.objectRequestJSON(r, tx)
		if err != nil || len(raw) > objectRequestLimit || strings.Contains(string(raw), "plaintext") || !strings.Contains(string(raw), `"truncated":true`) {
			t.Fatal(err, len(raw), string(raw))
		}
		if !json.Valid(raw) {
			t.Fatal("truncated invalid JSON")
		}
		r = r.WithContext(context.WithValue(r.Context(), userKey, identity{ID: 1}))
		if err = c.app.recordObjectLog(r, tx, &Model{ID: 10010}, 10010, "M"); err != nil {
			t.Fatal(err)
		}
		if err = tx.QueryRow(ctx, "select request from w_object_log where table_id=10010 and object_id=10010 order by id desc limit 1").Scan(&raw); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), "plaintext") || len(raw) > objectRequestLimit {
			t.Fatal("unsafe stored request", string(raw))
		}
		_ = tx.Rollback(ctx)
	}
}

func TestObjectRequestBulkAndImport(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	id := c.create("sys_listuiconf", config("CX2-bulk"))
	other := c.create("sys_listuiconf", config("CX2-bulk-other"))
	plan := c.plan("sys_listuiconf", "selected", listops.PrepareRequest{Query: listops.Query{IDs: []string{id, other}, Scope: "selected"},
		Assignments: map[string]listops.Assignment{"pagesize": {Mode: "value", Value: 17}}})
	c.execute(plan, listops.ExecuteRequest{Key: "cx2-bulk-request-01"})
	var raw []byte
	if err := c.db.QueryRow(ctx, `select request from w_object_log where object_id=$1 and request->>'path'=$2 order by id desc limit 1`,
		id, "/api/a/operations/"+plan.ID+"/execute").Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "cx2-bulk-request-01") || !strings.Contains(string(raw), `"POST"`) {
		t.Fatal(string(raw))
	}
	var count, distinct int
	if err := c.db.QueryRow(ctx, `select count(*),count(distinct request) from w_object_log where request->>'path'=$1`,
		"/api/a/operations/"+plan.ID+"/execute").Scan(&count, &distinct); err != nil || count != 2 || distinct != 1 {
		t.Fatal("batch rows must share the original request", count, distinct, err)
	}
	resultPlan := c.plan("sys_listuiconf", "result", listops.PrepareRequest{Query: listops.Query{Filter: map[string]any{"name": "CX2-bulk"}},
		Assignments: map[string]listops.Assignment{"pagesize": {Mode: "value", Value: 19}}})
	c.execute(resultPlan, listops.ExecuteRequest{Key: "cx2-result-request-01"})
	if err := c.db.QueryRow(ctx, `select request from w_object_log where object_id=$1 and request->>'path'=$2 order by id desc limit 1`,
		id, "/api/a/operations/"+resultPlan.ID+"/execute").Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "cx2-result-request-01") {
		t.Fatal(string(raw))
	}
	// Use the actual asynchronous import worker, proving the original execute survives restart/context reconstruction.
	request := httptest.NewRequest("POST", "/api/a/import-test", nil).WithContext(context.WithValue(ctx, userKey, identity{ID: 1}))
	engine := c.app.listopsEngine(request)
	syncPlan, err := engine.PrepareImport(ctx, "sys_listuiconf", listops.Sheet{Name: "test", Rows: [][]string{
		{"name", "liststyle", "morestyle", "columncount", "pagesize"}, {"CX2-sync-import", "TABLE", "NONE", "2", "10"},
	}}, listops.ImportOptions{Mode: "create"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = c.db.Exec(ctx, "delete from a_list_operation where id=$1", syncPlan.ID) })
	c.execute(syncPlan, listops.ExecuteRequest{Key: "cx2-sync-import-01"})
	if err = c.db.QueryRow(ctx, `select request from w_object_log where request->>'path'=$1 limit 1`,
		"/api/a/operations/"+syncPlan.ID+"/execute").Scan(&raw); err != nil || !strings.Contains(string(raw), "cx2-sync-import-01") {
		t.Fatal(err, string(raw))
	}
	rows := [][]string{{"name", "liststyle", "morestyle", "columncount", "pagesize"}}
	for i := 0; i < 101; i++ {
		rows = append(rows, []string{fmt.Sprintf("CX2-import-request-%03d", i), "TABLE", "NONE", "2", "10"})
	}
	p, err := engine.PrepareImport(ctx, "sys_listuiconf", listops.Sheet{Name: "test", Rows: rows}, listops.ImportOptions{Mode: "create"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, "delete from sys_listuiconf where name like 'CX2-import-request-%'")
		_, _ = c.db.Exec(ctx, "delete from a_list_operation where id=$1", p.ID)
	})
	c.execute(p, listops.ExecuteRequest{Key: "cx2-import-request-01", Background: true})
	claim, err := c.app.System.ClaimOperation(ctx, "CX2-test", p.ID)
	if err != nil || claim == nil {
		t.Fatal(err, claim)
	}
	if err = c.app.System.Execute(ctx, "CX2-test", *claim); err != nil {
		t.Fatal(err)
	}
	if err = c.db.QueryRow(ctx, `select request from w_object_log where request->>'path'=$1 order by id desc limit 1`,
		"/api/a/operations/"+p.ID+"/execute").Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "cx2-import-request-01") || strings.Contains(string(raw), "worker") {
		t.Fatal(string(raw))
	}
}
