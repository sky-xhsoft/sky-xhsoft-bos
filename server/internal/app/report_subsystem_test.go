package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"xh-sky/server/internal/report"
)

func TestReportCatalogSessionAndPermissionIntegration(t *testing.T) {
	c, id, v := reportFixture(t)
	ctx := context.Background()
	path := "/e/config/templates/" + id
	c.json("PUT", path+"/definition", reportValidDefinition(v), 200, nil)
	c.json("GET", path+"/definition", nil, 200, &v)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := c.db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("update re_v_cxtab set ispublic='Y' where id=$1", id)
	c.json("GET", path+"/definition", nil, 200, &v)
	exec(`INSERT INTO xhsky_user(id,username,password_hash,display_name) VALUES(140001,'e_catalog_test','unused','BA授权测试')`)
	exec("INSERT INTO xhsky_group(id,name) VALUES(140001,'BA授权测试')")
	exec("INSERT INTO xhsky_group_user(user_id,group_id) VALUES(140001,140001)")
	// Real BA/source permissions are independent of the retained catalog grant.
	exec(`INSERT INTO xhsky_group_permission(group_id,table_name,mask)
 SELECT 140001,table_name,'Q' FROM xhsky_group_permission WHERE group_id=1 AND table_name<>'e_report_catalog'`)
	token := random()
	exec("INSERT INTO xhsky_session(token_hash,user_id,csrf,expires_at) VALUES($1,140001,'e-test',now()+interval '1 hour')", hash(token))
	t.Cleanup(func() {
		for _, sql := range []string{
			"DELETE FROM xhsky_session WHERE user_id=140001",
			"DELETE FROM b_groupperm WHERE group_id=140001",
			"DELETE FROM ad_user_pref WHERE sys_user_id=140001",
			"DELETE FROM xhsky_favorite WHERE user_id=140001",
			"DELETE FROM xhsky_group_permission WHERE group_id=140001",
			"DELETE FROM xhsky_group_user WHERE user_id=140001",
			"DELETE FROM xhsky_user WHERE id=140001",
			"DELETE FROM xhsky_group WHERE id=140001",
		} {
			_, _ = c.db.Exec(ctx, sql)
		}
	})
	a := New(c.db)
	request := func(method, path string, session bool, status int, body ...string) string {
		t.Helper()
		publishFixtureChanges(t, c)
		payload := ""
		if len(body) > 0 {
			payload = body[0]
		}
		r := httptest.NewRequest(method, "/api"+path, strings.NewReader(payload))
		r.Header.Set("Content-Type", "application/json")
		if session {
			r.AddCookie(&http.Cookie{Name: "xhsky_session", Value: token})
			r.Header.Set("X-XHSKY-CSRF", "e-test")
		}
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, w.Code, status, w.Body.String())
		}
		return w.Body.String()
	}
	// Retired routes are gone even without a session and after granting BA access.
	for _, session := range []bool{false, true} {
		for _, p := range []string{"/reports/demo", "/e/reports/catalog", "/e/reports/2541/manifest"} {
			request("GET", p, session, 404)
		}
	}
	request("GET", path+"/definition", false, 401)
	request("GET", path+"/definition", true, 200)
	table := "ba_report_" + id
	input, _ := json.Marshal(report.RunInput{Revision: v.Revision})
	exportInput, _ := json.Marshal(report.RunInput{Revision: v.Revision, Format: "csv"})
	menu := func(visible bool) {
		t.Helper()
		body := request("GET", "/menu", true, 200)
		if strings.Contains(body, table) != visible || strings.Contains(body, "e_report_") {
			t.Fatal("wrong report menu", body)
		}
	}
	menu(false)
	exec("INSERT INTO xhsky_group_permission(group_id,table_name,mask) VALUES(140001,'e_report_catalog','Q')")
	menu(true)
	request("GET", path+"/definition", true, 200)
	request("POST", path+"/run", true, 200, string(input))
	request("POST", "/favorites", true, 200, `{"table":"`+table+`"}`)
	if !strings.Contains(request("GET", "/favorites", true, 200), table) {
		t.Fatal("BA favorite missing")
	}
	if !strings.Contains(request("GET", "/favorites/manage?kind=menu", true, 200), `"is_report":true`) {
		t.Fatal("BA favorite lost report type")
	}
	deny := func() {
		t.Helper()
		menu(false)
		request("POST", path+"/run", true, 200, string(input))
		if strings.Contains(request("GET", "/favorites", true, 200), table) {
			t.Fatal("revoked favorite leaked")
		}
	}
	// Explicit catalog zero hides menu/favorite; execution retains its independent template/source checks.
	exec("INSERT INTO b_groupperm(group_id,sys_directory_id,permission) VALUES(140001,140007,0)")
	deny()
	exec("UPDATE b_groupperm SET permission=1 WHERE group_id=140001")
	request("POST", path+"/run", true, 200, string(input))
	menu(true)
	for _, scope := range []string{`{"kind":"false"}`, `{"kind":"predicate","field":"id","op":"eq","values":[2541]}`} {
		exec("UPDATE b_groupperm SET sqlfilter=$1 WHERE group_id=140001", scope)
		deny()
	}
	exec(`UPDATE b_groupperm SET sqlfilter='{"kind":"true"}' WHERE group_id=140001`)
	exec("UPDATE xhsky_group SET sys_client_id=2 WHERE id=140001")
	menu(false)
	request("POST", path+"/run", true, 403, string(input))
	exec("UPDATE xhsky_group SET sys_client_id=1 WHERE id=140001")
	exec("UPDATE xhsky_group SET isactive='N' WHERE id=140001")
	menu(false)
	request("POST", path+"/run", true, 403, string(input))
	exec("UPDATE xhsky_group SET isactive='Y' WHERE id=140001")
	exec("UPDATE sys_tablecategory SET sys_subsystem_id=1 WHERE id=159")
	t.Cleanup(func() {
		exec("UPDATE sys_tablecategory SET sys_subsystem_id=3 WHERE id=159")
		publishFixtureChanges(t, c)
	})
	exec("UPDATE xhsky_user SET subsystems='系统管理' WHERE id=140001")
	deny()
	exec("UPDATE xhsky_user SET subsystems='报表分析' WHERE id=140001")
	menu(true)
	request("POST", path+"/run", true, 200, string(input))
	request("POST", path+"/export", true, 403, string(exportInput))
	exec("UPDATE xhsky_user SET subsystems='报表中心' WHERE id=140001")
	// A new membership using the retired import alias cannot grant navigation.
	menu(false)
	request("POST", path+"/run", true, 200, string(input))
	// The membership imported during 1041 is stable across a published rename.
	exec("UPDATE xhsky_user SET subsystems='@subsystem/3' WHERE id=140001")
	menu(true)
	exec("UPDATE sys_subsystem SET name='报表发布回归' WHERE id=3")
	t.Cleanup(func() {
		exec("UPDATE sys_subsystem SET name='报表分析' WHERE id=3")
		publishFixtureChanges(t, c)
	})
	menu(true)
	exec("UPDATE xhsky_user SET subsystems='报表发布回归' WHERE id=140001")
	if body := request("GET", "/menu", true, 200); !strings.Contains(body, `"subsystem":"报表发布回归"`) {
		t.Fatal("configured report did not use the published subsystem", body)
	}
	request("POST", path+"/run", true, 200, string(input))

	exec("UPDATE xhsky_user SET isactive='N' WHERE id=140001")
	request("GET", path+"/definition", true, 401)
	exec("UPDATE xhsky_user SET isactive='Y' WHERE id=140001")
	// Catalog inspection never grants execution. Source-table Q is checked independently.
	exec(`INSERT INTO b_groupperm(group_id,sys_directory_id,permission)
 SELECT 140001,sys_directory_id,0 FROM sys_table WHERE id=10010`)
	request("POST", path+"/run", true, 403, string(input))
	exec("DELETE FROM b_groupperm WHERE group_id=140001 AND sys_directory_id=(SELECT sys_directory_id FROM sys_table WHERE id=10010)")
	request("POST", path+"/run", true, 200, string(input))
	request("DELETE", "/favorites/"+table, true, 200)
	request("POST", "/favorites", true, 403, `{"table":"e_report_2541"}`)
	// The old pseudo tables remain outside the metadata/CRUD/view whitelist.
	request("GET", "/data/e_report_2541", true, 404)
	request("GET", "/references/e_report_2541", true, 400)
	request("POST", "/views/e_report_2541", true, 404, `{}`)
	exec("DELETE FROM b_groupperm WHERE group_id=140001")
	exec("DELETE FROM xhsky_group_permission WHERE group_id=140001 AND table_name='e_report_catalog'")
	deny()
}
