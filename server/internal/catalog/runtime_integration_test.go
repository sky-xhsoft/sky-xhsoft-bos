package catalog_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"xh-sky/server/internal/app"
	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/published"
	"xh-sky/server/internal/security"
	"xh-sky/server/internal/store"
	_ "xh-sky/server/internal/testfixtures"
	"xh-sky/server/internal/testutil"
)

type apiClient struct {
	t      *testing.T
	server http.Handler
	cookie *http.Cookie
	csrf   string
}

func (c *apiClient) call(method, path string, body any, status int) map[string]any {
	c.t.Helper()
	raw, _ := json.Marshal(body)
	r := httptest.NewRequest(method, "/api"+path, bytes.NewReader(raw))
	r.Header.Set("Content-Type", "application/json")
	if c.cookie != nil {
		r.AddCookie(c.cookie)
		r.Header.Set("X-XHSKY-CSRF", c.csrf)
	}
	w := httptest.NewRecorder()
	c.server.ServeHTTP(w, r)
	if w.Code != status {
		c.t.Fatalf("%s %s: want %d got %d: %s", method, path, status, w.Code, w.Body.String())
	}
	var result map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		var list []any
		if json.Unmarshal(w.Body.Bytes(), &list) != nil {
			c.t.Fatal(err)
		}
		result = map[string]any{"items": list}
	}
	if path == "/login" && status == 200 {
		c.cookie = w.Result().Cookies()[0]
		c.csrf = result["csrf"].(string)
	}
	return result
}
func TestRuntimeIntegration(t *testing.T) {
	ctx := context.Background()
	db, e := store.Open(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	var database string
	if e = db.QueryRow(ctx, "select current_database()").Scan(&database); e != nil || !store.IsTestDatabase(database) {
		t.Fatal("isolated test database required", e)
	}
	cwd, _ := os.Getwd()
	if e = os.Chdir("../.."); e != nil {
		t.Fatal(e)
	}
	defer os.Chdir(cwd)
	if e = store.Migrate(ctx, db); e != nil {
		t.Fatal(e)
	}
	server := app.New(db)
	admin := &apiClient{t: t, server: server}
	user := &apiClient{t: t, server: server}
	admin.call("POST", "/login", map[string]any{"username": "admin", "password": os.Getenv("XHSKY_ADMIN_PASSWORD")}, 200)
	stamp := fmt.Sprint(time.Now().UnixNano() % 100000000)
	create := func(table string, body map[string]any) int64 {
		id := int64(admin.call("POST", "/data/"+table, body, 201)["id"].(float64))
		// Only structure fixtures publish. Users, memberships and grants never reload.
		if meta.IsConfiguration(table) {
			testutil.PublishMetadata(t, db)
		}
		return id
	}
	group := create("sys_groups", map[string]any{"name": "B_RUNTIME_" + stamp, "description": "权限事务测试"})
	uid := create("sys_users", map[string]any{"name": "b_runtime_" + stamp, "truename": "测试用户", "email": "b-runtime@example.test"})
	first := create("sys_limitvalue_group", map[string]any{"name": "B_FIRST_" + stamp, "comments": "可写记录"})
	second := create("sys_limitvalue_group", map[string]any{"name": "B_SECOND_" + stamp, "comments": "只读记录"})
	defer func() {
		for _, uid := range []int64{uid} {
			db.Exec(ctx, "delete from xhsky_session where user_id=$1", uid)
			db.Exec(ctx, "delete from xhsky_group_user where user_id=$1", uid)
			db.Exec(ctx, "delete from xhsky_user_view where user_id=$1", uid)
			db.Exec(ctx, "delete from xhsky_user where id=$1", uid)
		}
		db.Exec(ctx, "delete from b_groupperm where group_id=$1", group)
		db.Exec(ctx, "delete from xhsky_group where id=$1", group)
		db.Exec(ctx, "delete from sys_limitvalue_group where id=any($1)", []int64{first, second})
		testutil.PublishMetadata(t, db)
	}()
	path := func(table string, id int64) string { return fmt.Sprintf("/data/%s/%d", table, id) }
	password := "Local-runtime-password-2026"
	admin.call("POST", fmt.Sprintf("/b/users/%d/password", uid),
		map[string]any{"password": password, "confirm": "other-password"}, 422)
	admin.call("POST", fmt.Sprintf("/b/users/%d/password", uid),
		map[string]any{"password": password, "confirm": password}, 200)
	user.call("POST", "/login", map[string]any{"username": "b_runtime_" + stamp, "password": password}, 200)
	user.call("GET", "/data/sys_limitvalue_group", nil, 403)
	membership := func(g int64, add bool) {
		admin.call("PUT", "/b/memberships", map[string]any{"user_id": uid, "group_id": g, "add": add}, 200)
	}
	membership(group, true)
	membership(2, true)
	admin.call("PUT", fmt.Sprintf("/b/groups/%d/grade", group), map[string]any{"grade": 200}, 200)
	var grade int
	db.QueryRow(ctx, "select sgrade from xhsky_user where id=$1", uid).Scan(&grade)
	if grade != 200 {
		t.Fatal("group grade did not raise member", grade)
	}
	admin.call("PUT", fmt.Sprintf("/b/groups/%d/grade", group), map[string]any{"grade": 100}, 200)
	db.QueryRow(ctx, "select sgrade from xhsky_user where id=$1", uid).Scan(&grade)
	if grade != 200 {
		t.Fatal("lowering group unexpectedly lowered user")
	}
	matrixPath := fmt.Sprintf("/b/groups/%d/permissions", group)
	matrix := admin.call("GET", matrixPath, nil, 200)
	predicate := security.Scope{Kind: "predicate", Field: "id", Op: "eq", Values: []any{first}}
	grant := map[string]any{"directory_id": 110202, "permission": 3, "scope": predicate}
	admin.call("PUT", matrixPath, map[string]any{"version": matrix["version"], "changes": []any{grant}}, 200)
	admin.call("PUT", matrixPath, map[string]any{"version": matrix["version"], "changes": []any{grant}}, 409)

	t.Run("organization_subtree_permission", func(t *testing.T) {
		save := func(scope security.Scope, status int) {
			t.Helper()
			v := admin.call("GET", matrixPath, nil, 200)["version"]
			admin.call("PUT", matrixPath, map[string]any{"version": v, "changes": []any{
				map[string]any{"directory_id": 110202, "permission": 3, "scope": scope},
			}}, status)
		}
		save(security.OrganizationScope("id"), 200)
		save(security.OrganizationScope("comments"), 422)
		save(predicate, 200)
	})

	t.Run("metadata_registration_boundaries", func(t *testing.T) {
		for _, tc := range []struct {
			table  string
			id     int64
			values map[string]any
			reason string
		}{
			{"sys_table", 0, map[string]any{"name": "XhSkY_SeSsIoN"}, "禁止登记"},
			{"sys_column", 0, map[string]any{"dbname": "PASSWORD_HASH", "sys_table_id": 10085}, "禁止登记敏感字段"},
			{"ad_v_column", 1311, map[string]any{"dbname": "password", "sys_table_id": 10010}, "禁止登记敏感字段"},
		} {
			if err := catalog.ValidateSave(ctx, db, 1, tc.table, tc.id, tc.values); err == nil || !strings.Contains(err.Error(), tc.reason) {
				t.Fatalf("%s: %v", tc.table, err)
			}
		}
		if err := catalog.ValidateSave(ctx, db, 1, "sys_column", 1311, map[string]any{"dbname": "PASSWORD", "sys_table_id": 10085}); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("user_validation_and_credential_boundary", func(t *testing.T) {
		for _, v := range []struct {
			field   string
			value   any
			message string
		}{
			{"name", "bad@name", "用户名中含非法字符"}, {"email", "bad-email", "用户邮箱格式不正确"},
		} {
			input := map[string]any{"name": "b_invalid_" + stamp, "truename": "校验", "email": "valid@example.test"}
			input[v.field] = v.value
			result := admin.call("POST", "/data/sys_users", input, 422)
			if !strings.Contains(result["error"].(string), v.message) {
				t.Fatal("source validation message drift", result)
			}
		}
		admin.call("PATCH", path("sys_users", uid), map[string]any{"password": "plaintext"}, 403)
		admin.call("PATCH", path("sys_users", uid), map[string]any{"discountlimit": -1}, 403)
		e := catalog.ValidateSave(ctx, db, 1, "sys_users", uid, map[string]any{"discountlimit": -1})
		if e == nil || !strings.Contains(e.Error(), "用户零售最低折扣不允许为负") {
			t.Fatal("inactive source field validator", e)
		}
		admin.call("PATCH", path("sys_users", uid), map[string]any{"isactive": "N"}, 422)
		admin.call("PUT", fmt.Sprintf("/b/groups/%d/active", group), map[string]any{"active": false}, 200)
		user.call("PATCH", path("sys_limitvalue_group", first), map[string]any{"comments": "组作废不能写"}, 403)
		admin.call("PUT", fmt.Sprintf("/b/groups/%d/active", group), map[string]any{"active": true}, 200)
	})
	t.Run("operation_scope_reference_and_new_value", func(t *testing.T) {
		user.call("GET", path("sys_limitvalue_group", second), nil, 200)
		user.call("PATCH", path("sys_limitvalue_group", first), map[string]any{"comments": "已修改"}, 200)
		user.call("PATCH", path("sys_limitvalue_group", second), map[string]any{"comments": "不能修改"}, 403)
		user.call("DELETE", path("sys_limitvalue_group", second), nil, 403)
		user.call("POST", "/data/sys_limitvalue_group", map[string]any{"name": "B_DENIED_" + stamp, "comments": "越界新增"}, 403)
		var exists bool
		db.QueryRow(ctx, "select exists(select 1 from sys_limitvalue_group where name=$1)", "B_DENIED_"+stamp).Scan(&exists)
		if exists {
			t.Fatal("scope failure left inserted record")
		}
		var contactAction int64
		if err := db.QueryRow(ctx, "select id from sys_action where name='Q4_CONTACT_LISTBUTTON'").Scan(&contactAction); err != nil {
			t.Fatal(err)
		}
		user.call("POST", fmt.Sprintf("/b/actions/sys_limitvalue_group/%d/execute", contactAction), map[string]any{"request_key": "unregistered-key"}, 403)
		result := user.call("GET", "/b/permissions/sys_limitvalue_group?operation=export", nil, 200)
		if result["allowed"] != false {
			t.Fatal("legacy WRITE granted export")
		}
		user.call("PUT", matrixPath, map[string]any{"version": 1, "changes": []any{}}, 403)
	})

	t.Run("scope_update_recheck_and_matrix_atomic_failure", func(t *testing.T) {
		restricted := security.Scope{Kind: "and", Terms: []security.Scope{predicate, {Kind: "predicate", Field: "comments", Op: "eq", Values: []any{"已修改"}}}}
		v := admin.call("GET", matrixPath, nil, 200)["version"]
		admin.call("PUT", matrixPath, map[string]any{"version": v, "changes": []any{
			map[string]any{"directory_id": 110202, "permission": 3, "scope": restricted},
		}}, 200)
		user.call("PATCH", path("sys_limitvalue_group", first), map[string]any{"comments": "离开授权范围"}, 403)
		var persisted string
		db.QueryRow(ctx, "select comments from sys_limitvalue_group where id=$1", first).Scan(&persisted)
		if persisted != "已修改" {
			t.Fatal("post-update denial did not roll back", persisted)
		}
		v = admin.call("GET", matrixPath, nil, 200)["version"]
		admin.call("PUT", matrixPath, map[string]any{"version": v, "changes": []any{
			map[string]any{"directory_id": 110203, "permission": 31},
			map[string]any{"directory_id": 110202, "permission": 3, "scope": security.Scope{Kind: "predicate", Field: "id", Op: "eq", Values: []any{"bad-number"}}},
		}}, 422)
		if after := admin.call("GET", matrixPath, nil, 200)["version"]; after != v {
			t.Fatal("failed matrix changed policy version")
		}
		var partial bool
		db.QueryRow(ctx, "select exists(select 1 from b_groupperm where group_id=$1 and sys_directory_id=110203)", group).Scan(&partial)
		if partial {
			t.Fatal("failed matrix partially committed")
		}
		admin.call("PUT", matrixPath, map[string]any{"version": v, "changes": []any{grant}}, 200)
	})
	t.Run("directory_own_parent_cycle_scope_parent_and_sibling", func(t *testing.T) {
		tx, e := security.BeginPolicy(ctx, db, true)
		if e != nil {
			t.Fatal(e)
		}
		defer tx.Rollback(ctx)
		p := security.Service{DB: tx}
		dir, e := p.ResolveDirectory(ctx, "sys_param")
		if e != nil || dir != 2072 {
			t.Fatal(dir, e)
		}
		tx.Exec(ctx, "update sys_table set sys_directory_id=null,parent_table_id=10008 where id=12729")
		if _, err := published.Publish(ctx, tx, nil, "unrelated sys_directory master"); err == nil || !strings.Contains(err.Error(), "共享关联路径") {
			t.Fatalf("expected shared path rejection, got %v", err)
		}
		// This fixture tests directory inheritance and cycles. SYS_SEQUENCE and
		// SYS_PARAM have no master/detail relation, so use a directory without a master.
		if _, err := tx.Exec(ctx, "update public.sys_directory set sys_table_id=null where id=1174"); err != nil {
			t.Fatal(err)
		}
		testutil.PublishMetadata(t, tx)
		dir, e = p.ResolveDirectory(ctx, "sys_param")
		if e != nil || dir != 1174 {
			t.Fatal("parent directory", dir, e)
		}
		tx.Exec(ctx, "savepoint valid_directory")
		tx.Exec(ctx, "update sys_table set sys_directory_id=null,parent_table_id=12729 where id=10008")
		if _, e = published.Publish(ctx, tx, nil, "cycle fixture"); e == nil {
			t.Fatal("directory cycle publication accepted")
		}
		if dir, e = p.ResolveDirectory(ctx, "sys_param"); e != nil || dir != 1174 {
			t.Fatal("rejected cycle changed runtime directory", dir, e)
		}
		tx.Exec(ctx, "rollback to savepoint valid_directory")
		tx.Exec(ctx, "update sys_table set parent_table_id=null where id=12729")
		testutil.PublishMetadata(t, tx)
		if _, e = p.ResolveDirectory(ctx, "sys_param"); e == nil {
			t.Fatal("missing directory accepted")
		}
		tx.Exec(ctx, "delete from xhsky_group_user where user_id=$1 and group_id=2", uid)
		tx.Exec(ctx, "update sys_table set sys_directory_id=null,parent_table_id=10005 where id=10004")
		var child int64
		e = tx.QueryRow(ctx, "insert into sys_limitvalue(sys_limitvalue_group_id,value,description,isactive) values($1,'B','scope','Y') returning id",
			first).Scan(&child)
		if e != nil {
			t.Fatal(e)
		}
		testutil.PublishMetadata(t, tx)
		d, e := p.Authorize(ctx, security.Subject{UserID: uid}, security.Resource{Table: "sys_limitvalue", ObjectID: &child}, security.Query)
		if e != nil || !d.Allowed {
			t.Fatal("parent EXISTS denied owned child", d, e)
		}
		tx.Exec(ctx, "update sys_limitvalue set sys_limitvalue_group_id=$1 where id=$2", second, child)
		testutil.PublishMetadata(t, tx)
		d, e = p.Authorize(ctx, security.Subject{UserID: uid}, security.Resource{Table: "sys_limitvalue", ObjectID: &child}, security.Query)
		if e != nil || d.Allowed {
			t.Fatal("parent EXISTS leaked sibling child", d, e)
		}
		command := catalog.Commands()[0].ID
		_, e = tx.Exec(ctx, `insert into b_groupperm(group_id,sys_directory_id,permission,sqlfilter)
   values($1,1175,1,'{"kind":"predicate","field":"sys_table_id","op":"isNull"}')`, group)
		if e != nil {
			t.Fatal(e)
		}
		d, e = p.Authorize(ctx, security.Subject{UserID: uid}, security.Resource{Table: "sys_syscommand", ObjectID: &command}, security.Query)
		if e != nil || !d.Allowed {
			t.Fatal("same-storage logical view filter lost", d, e)
		}
	})
	t.Run("grade_projection_filter_sort_and_revocation", func(t *testing.T) {
		var cid int64
		db.QueryRow(ctx, "select id from sys_column where sys_table_id=10005 and dbname='COMMENTS'").Scan(&cid)
		user.call("POST", "/views/sys_limitvalue_group", map[string]any{"view": map[string]any{
			"name": "B范围视图", "conditions": []any{}, "selections": []any{map[string]any{"key": "comments", "c": "SYS_LIMITVALUE_GROUP.COMMENTS", "d": "说明"}},
			"orders": []any{},
		}}, 200)
		defer db.Exec(ctx, "delete from xhsky_user_view where user_id=$1", uid)
		var gradeID int64
		if err := db.QueryRow(ctx, "insert into sys_columnsgrade(sys_table_id,sys_column_id,isactive) values(10005,$1,'Y') returning id",
			cid).Scan(&gradeID); err != nil {
			t.Fatal(err)
		}
		defer db.Exec(ctx, "delete from sys_columnsgrade where id=$1", gradeID)
		defer db.Exec(ctx, "update sys_column set props=null where id=$1", cid)
		admin.call("PATCH", path("sys_columnsgrade", gradeID), map[string]any{"sgrade": 201}, 200)
		if _, e := db.Exec(ctx, `insert into xhsky_group_permission(group_id,table_name,mask) values($1,'sys_column','AMDQ')`, group); e != nil {
			t.Fatal(e)
		}
		defer db.Exec(ctx, "delete from xhsky_group_permission where group_id=$1 and table_name='sys_column'", group)
		for _, props := range []any{"{}", "", nil, `{"label":"changed"}`} {
			user.call("PATCH", path("sys_column", cid), map[string]any{"props": props}, 403)
		}
		row := user.call("GET", path("sys_limitvalue_group", first), nil, 200)
		if _, ok := row["comments"]; ok {
			t.Fatal("high grade field leaked")
		}
		meta := user.call("GET", "/meta/sys_limitvalue_group", nil, 200)
		for _, layout := range meta["layouts"].([]any) {
			for _, selection := range layout.(map[string]any)["selections"].([]any) {
				if selection.(map[string]any)["key"] == "comments" {
					t.Fatal("personal view retained revoked field")
				}
			}
		}
		user.call("GET", "/data/sys_limitvalue_group?sort=comments", nil, 400)
		user.call("GET", "/data/sys_limitvalue_group?filter=%7B%22comments%22:%22x%22%7D", nil, 400)
		user.call("PATCH", path("sys_limitvalue_group", first), map[string]any{"comments": "forbidden"}, 403)
		admin.call("PATCH", path("sys_columnsgrade", gradeID), map[string]any{"sgrade": 200}, 200)
		row = user.call("GET", path("sys_limitvalue_group", first), nil, 200)
		if row["comments"] != "已修改" {
			t.Fatal("equal grade should see field", row)
		}
		membership(group, false)
		db.QueryRow(ctx, "select sgrade from xhsky_user where id=$1", uid).Scan(&grade)
		if grade != 0 {
			t.Fatal("remove must reset to remaining group maximum", grade)
		}
		row = user.call("GET", path("sys_limitvalue_group", first), nil, 200)
		if _, ok := row["comments"]; ok {
			t.Fatal("existing session retained removed grade")
		}
		membership(group, true)
	})
	t.Run("password_void_restore_and_last_admin", func(t *testing.T) {
		admin.call("PUT", "/b/users/1/active", map[string]any{"active": false}, 409)
		admin.call("PUT", fmt.Sprintf("/b/users/%d/active", uid), map[string]any{"active": false}, 200)
		user.call("GET", "/me", nil, 401)
		admin.call("PUT", fmt.Sprintf("/b/users/%d/active", uid), map[string]any{"active": true}, 200)
		user.call("GET", "/me", nil, 401)
		user.call("POST", "/login", map[string]any{"username": "b_runtime_" + stamp, "password": password}, 200)
		user.call("POST", fmt.Sprintf("/b/users/%d/password", uid),
			map[string]any{"current_password": "wrong", "password": password + "2", "confirm": password + "2"}, 403)
		user.call("POST", fmt.Sprintf("/b/users/%d/password", uid),
			map[string]any{"current_password": password, "password": password + "2", "confirm": password + "2"}, 200)
		user.call("GET", "/me", nil, 401)
	})
	t.Run("action_idempotence_cancel_validation_and_effects", func(t *testing.T) {
		for i, placement := range []string{"listbutton", "listmenuitem", "objbutton", "objmenuitem", "tabbutton", "treenode", "accord"} {
			types := []string{"url", "js", "adproc", "sp", "bsh", "py", "shell"}
			codes := []int{0, 1, 2, 3, 4, 99, 0}
			aid := create("sys_action", map[string]any{"name": "B_ACTION_" + stamp + fmt.Sprint(i), "description": placement, "displaytype": placement,
				"priority": i + 10, "actiontype": types[i], "sys_table_id": 15310, "saveobj": "none", "scripts": fmt.Sprintf("go:test.effect.%d", codes[i]),
				"comments": "确认后执行"})
			defer db.Exec(ctx, "delete from sys_action where id=$1", aid)
			var priorCalls int
			db.QueryRow(ctx, "select count(*) from b_audit where operation='action' and target_id=$1", aid).Scan(&priorCalls)
			url := fmt.Sprintf("/b/actions/sys_action/%d/execute", aid)
			input := map[string]any{"request_key": fmt.Sprintf("test-%s-%d", stamp, i), "ids": []int64{aid}}
			admin.call("POST", url, input, 422)
			input["confirmed"] = true
			result := admin.call("POST", url, input, 200)
			if int(result["code"].(float64)) != codes[i] {
				t.Fatal("wrong effect", result)
			}
			admin.call("POST", url, input, 200)
			input["ids"] = []int64{}
			admin.call("POST", url, input, 409)
			var calls int
			db.QueryRow(ctx, "select count(*) from b_audit where operation='action' and target_id=$1", aid).Scan(&calls)
			if calls != priorCalls+1 {
				t.Fatal("duplicate action executed", calls)
			}
			db.Exec(ctx, "delete from b_action_request where request_key=$1", input["request_key"])
		}
	})
	t.Run("configured_url_adproc_sp_and_scripts", func(t *testing.T) {
		// R1: SYS_ACTION rows without a Go handler run by ACTIONTYPE (nds.web.action).
		if _, e := db.Exec(ctx, `create or replace function public.b_test_action_sp(p_user bigint, p_query jsonb)
 returns table(code int, message text) language sql as $f$
 select case when p_query->>'id' is null then 1 else 0 end,
        case when p_query->>'id' is null then '请选择记录' else 'SP完成:'||(p_query->>'table')||':'||(p_query->>'id')||':'||p_user end $f$`); e != nil {
			t.Fatal(e)
		}
		defer db.Exec(ctx, "drop function if exists public.b_test_action_sp(bigint,jsonb)")
		rows := map[string]map[string]any{
			"url":    {"actiontype": "url", "displaytype": "objbutton", "scripts": "https://example.com/r?id=$OBJECTID$&t=$MAINTABLE$", "urltarget": "_blank"},
			"badurl": {"actiontype": "url", "displaytype": "listbutton", "scripts": "javascript:alert(1)"},
			"adproc": {"actiontype": "adproc", "displaytype": "objbutton", "scripts": "本地演示程序"},
			"noproc": {"actiontype": "adproc", "displaytype": "objbutton", "scripts": "不存在的程序"},
			"sp":     {"actiontype": "sp", "displaytype": "objbutton", "scripts": "b_test_action_sp"},
			"nosp":   {"actiontype": "sp", "displaytype": "objbutton", "scripts": "b_missing_sp"},
			"js":     {"actiontype": "js", "displaytype": "listbutton", "scripts": "alert(1)"},
			"shell":  {"actiontype": "shell", "displaytype": "listbutton", "scripts": "rm -rf /"},
		}
		ids := map[string]int64{}
		for key, row := range rows {
			row["name"], row["description"] = "B_CFG_"+key+"_"+stamp, "配置动作"+key
			row["sys_table_id"], row["saveobj"], row["priority"] = 15310, "none", 900
			ids[key] = create("sys_action", row)
			defer db.Exec(ctx, "delete from sys_action where id=$1", ids[key])
		}
		available, err := catalog.AvailableActions(ctx, db, 1, "sys_action")
		if err != nil {
			t.Fatal(err)
		}
		state := map[int64]catalog.Action{}
		for _, a := range available {
			state[a.ID] = a
		}
		for _, key := range []string{"url", "adproc", "noproc", "sp", "nosp", "js"} {
			if !state[ids[key]].Enabled {
				t.Fatal("configured action disabled", key, state[ids[key]])
			}
		}
		for key, reason := range map[string]string{"badurl": "URL 仅支持", "shell": "须移植为服务端程序"} {
			if a := state[ids[key]]; a.Enabled || !strings.Contains(a.Reason, reason) {
				t.Fatal("unsupported action", key, a)
			}
		}
		run := func(key string, ids2 []int64, want int) map[string]any {
			return admin.call("POST", fmt.Sprintf("/b/actions/sys_action/%d/execute", ids[key]),
				map[string]any{"request_key": fmt.Sprintf("cfg-%s-%s-%d", key, stamp, len(ids2)), "ids": ids2, "confirmed": true}, want)
		}
		object := ids["url"]
		if r := run("url", []int64{object}, 200); r["code"].(float64) != catalog.EffectOpenURL ||
			r["target"] != fmt.Sprintf("https://example.com/r?id=%d&t=SYS_ACTION", object) || r["ui"] != "_blank" {
			t.Fatal("url effect", r)
		}
		if r := run("adproc", []int64{object}, 200); r["code"].(float64) != catalog.EffectOpenProcess || r["target"] != "120252" {
			t.Fatal("adproc effect", r)
		}
		run("noproc", []int64{object}, 422)
		// _onExecuteWebAction: code 0 shows the message; 1 shows it and refreshes the list.
		if r := run("sp", []int64{object}, 200); r["code"].(float64) != 0 || r["message"] != fmt.Sprintf("SP完成:SYS_ACTION:%d:1", object) {
			t.Fatal("sp effect", r)
		}
		if r := run("sp", []int64{}, 200); r["code"].(float64) != 1 || r["message"] != "请选择记录" {
			t.Fatal("sp code 1", r)
		}
		run("nosp", []int64{object}, 422)
		// js runs as parsed page steps, never as script text.
		if r := run("js", []int64{object}, 200); r["code"].(float64) != catalog.EffectScript ||
			r["target"] != `[{"kind":"message","text":"1"}]` {
			t.Fatal("js effect", r)
		}
	})
	t.Run("metadata_parameter_context_and_publish", func(t *testing.T) {
		name := "B_PARAM_" + stamp
		param := create("sys_param", map[string]any{"name": name, "description": "运行参数", "valuetype": "S",
			"parmtype": "B_RUNTIME", "valuelist": "live,changed", "description_dis": "运行参数说明", "value": "live", "defaultvalue": "unused"})
		defer db.Exec(ctx, "delete from sys_param where id=$1", param)
		if v := admin.call("GET", "/b/parameters/"+name+"?fallback=fallback", nil, 200); v["value"] != "live" {
			t.Fatal("explicit parameter lost", v)
		}
		admin.call("PATCH", path("sys_param", param), map[string]any{"version": 1, "value": "changed"}, 200)
		admin.call("PATCH", path("sys_param", param), map[string]any{"version": 2, "value": nil}, 422)
		// Legacy NULL rows remain readable even though the published form requires VALUE.
		if _, e := db.Exec(ctx, "update sys_param set value=null where id=$1", param); e != nil {
			t.Fatal(e)
		}
		if v := admin.call("GET", "/b/parameters/"+name+"?fallback=fallback", nil, 200); v["value"] != "fallback" {
			t.Fatal("NULL must use caller fallback, not DEFAULTVALUE", v)
		}
		admin.call("GET", "/b/parameters/"+name+"_MISSING?fallback=fallback", nil, 404)
		attrName := "B_ATTR_" + stamp
		attrID := create("sys_user_attr", map[string]any{"name": strings.ToLower(attrName), "description": "上下文变量", "value": "SYS_USERS.TRUENAME"})
		defer db.Exec(ctx, "delete from sys_user_attr where id=$1", attrID)
		if v := admin.call("GET", "/b/context", nil, 200); v[attrName] == nil {
			t.Fatal("uppercase variable not resolved", v)
		}
		invalid := admin.call("POST", "/data/sys_user_attr",
			map[string]any{"name": "USER_ID", "description": "禁止覆盖", "value": "SYS_USERS.TRUENAME"}, 422)
		if invalid["error"] != "不能覆盖系统用户变量" {
			t.Fatal("reserved context name was not checked", invalid)
		}
		before := admin.call("GET", "/b/versions", nil, 200)
		after := admin.call("POST", "/b/publish", map[string]any{}, 200)
		for _, key := range []string{"policy_version", "schema_version", "context_version"} {
			if after[key].(float64) != before[key].(float64)+1 {
				t.Fatal("publish versions were not atomic", before, after)
			}
		}
		tx, e := security.BeginPolicy(ctx, db, true)
		if e != nil {
			t.Fatal(e)
		}
		defer tx.Rollback(ctx)
		if _, e = tx.Exec(ctx, "update xhsky_user set sys_org_id=7 where id=$1", uid); e != nil {
			t.Fatal(e)
		}
		if _, e = tx.Exec(ctx, `insert into sys_user_attr(name,value,sys_org_id,isactive) values($1,'SYS_USERS.NAME',7,'Y')`, attrName); e != nil {
			t.Fatal(e)
		}
		values, e := catalog.UserContext(ctx, tx, uid)
		if e != nil || values[attrName] != "b_runtime_"+stamp {
			t.Fatal("organization variable must override global definition", values, e)
		}
	})
	t.Run("concurrent_matrix_version_and_membership_removal", func(t *testing.T) {
		concurrent := func(path string, inputs []map[string]any) []int {
			start := make(chan struct{})
			statuses := make(chan int, len(inputs))
			for _, input := range inputs {
				raw, _ := json.Marshal(input)
				go func() {
					<-start
					r := httptest.NewRequest("PUT", "/api"+path, bytes.NewReader(raw))
					r.Header.Set("Content-Type", "application/json")
					r.Header.Set("X-XHSKY-CSRF", admin.csrf)
					r.AddCookie(admin.cookie)
					w := httptest.NewRecorder()
					server.ServeHTTP(w, r)
					statuses <- w.Code
				}()
			}
			close(start)
			result := []int{}
			for range inputs {
				result = append(result, <-statuses)
			}
			return result
		}
		matrix := admin.call("GET", matrixPath, nil, 200)
		results := concurrent(matrixPath, []map[string]any{
			{"version": matrix["version"], "changes": []any{map[string]any{"directory_id": 110202, "permission": 1}}},
			{"version": matrix["version"], "changes": []any{map[string]any{"directory_id": 110202, "permission": 3}}},
		})
		if !((results[0] == 200 && results[1] == 409) || (results[0] == 409 && results[1] == 200)) {
			t.Fatal("concurrent policy writes must have exactly one winner", results)
		}
		highGroup := create("sys_groups", map[string]any{"name": "B_HIGH_" + stamp, "description": "并发移组"})
		defer db.Exec(ctx, "delete from xhsky_group where id=$1", highGroup)
		admin.call("PUT", fmt.Sprintf("/b/groups/%d/grade", highGroup), map[string]any{"grade": 300}, 200)
		membership(highGroup, true)
		results = concurrent("/b/memberships", []map[string]any{
			{"user_id": uid, "group_id": highGroup, "add": false},
			{"user_id": uid, "group_id": group, "add": false},
		})
		if results[0] != 200 || results[1] != 200 {
			t.Fatal("concurrent removals failed", results)
		}
		if e := db.QueryRow(ctx, "select sgrade from xhsky_user where id=$1", uid).Scan(&grade); e != nil || grade != 0 {
			t.Fatal("concurrent removals retained a removed group's grade", grade, e)
		}
	})
	t.Run("sequence_atomic_idempotent_and_preview", func(t *testing.T) {
		seq := create("sys_sequence", map[string]any{"name": "B_SEQ_" + stamp, "description": "并发测试",
			"incrementno": 5, "startno": 40, "currentnext": 0, "cycletype": "N", "vformat": "B-{next:4}"})
		defer db.Exec(ctx, "delete from b_sequence_request where sequence_id=$1", seq)
		defer func() {
			db.Exec(ctx, "delete from b_sequence_request where sequence_id=$1", seq)
			db.Exec(ctx, "delete from sys_sequence where id=$1", seq)
		}()
		first := admin.call("GET", fmt.Sprintf("/b/sequences/%d/preview", seq), nil, 200)
		if first["value"] != "B-0001" {
			t.Fatal("preview ignores legacy step/start", first)
		}
		const total = 1000
		results := make(chan string, total)
		errors := make(chan error, total)
		var wg sync.WaitGroup
		for i := range total {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				v, e := catalog.AllocateNumber(ctx, db, seq, fmt.Sprintf("sequence-key-%d", i), time.Now())
				results <- v
				errors <- e
			}(i)
		}
		wg.Wait()
		close(results)
		close(errors)
		seen := map[string]bool{}
		for e := range errors {
			if e != nil {
				t.Fatal(e)
			}
		}
		for v := range results {
			if seen[v] {
				t.Fatal("duplicate number", v)
			}
			seen[v] = true
		}
		if len(seen) != total {
			t.Fatal("lost allocation")
		}
		before, _ := catalog.AllocateNumber(ctx, db, seq, "sequence-key-0", time.Now())
		after, _ := catalog.AllocateNumber(ctx, db, seq, "sequence-key-0", time.Now())
		if before != after || !strings.HasPrefix(before, "B-") {
			t.Fatal("idempotency failed")
		}
	})
}
