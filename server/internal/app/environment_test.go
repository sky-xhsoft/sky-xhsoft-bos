package app

import "testing"

// APP-02: the environment badge comes from sys_param on the public login page,
// POST /login and GET /me; a blank value hides it.
func TestEnvironmentParameter(t *testing.T) {
	c := newAPITest(t)
	anonymous := &apiTest{t: t, app: c.app, db: c.db}
	var login struct {
		Environment environment `json:"environment"`
	}
	anonymous.json("GET", "/login/modules", nil, 200, &login)
	if login.Environment != (environment{Name: "开发环境", Short: "R0"}) {
		t.Fatal("installed environment", login.Environment)
	}
	t.Cleanup(func() {
		execSQL(t, c, "update public.sys_param set value=case name when 'portal.environment_name' then '开发环境' else 'R0' end where id in (189600,189601)")
	})
	execSQL(t, c, "update public.sys_param set value=case name when 'portal.environment_name' then ' 测试环境 ' else '' end where id in (189600,189601)")
	var me struct {
		Username    string      `json:"username"`
		Environment environment `json:"environment"`
	}
	c.json("GET", "/me", nil, 200, &me)
	if me.Username != "admin" || me.Environment != (environment{Name: "测试环境"}) {
		t.Fatal("me environment", me)
	}
	anonymous.json("GET", "/login/modules", nil, 200, &login)
	if login.Environment != (environment{Name: "测试环境"}) {
		t.Fatal("login environment", login.Environment)
	}
}

// LST-02: a copy resets the columns bound to the G3 status / au_state roles and
// the state model field, never a column only because it is named status.
func TestCopyResetFieldsFollowDeclaredRoles(t *testing.T) {
	bound := &Model{WorkflowRoles: map[string]string{"status": "doc_status", "au_state": "doc_au", "version": "status"}, StateField: "stage"}
	got := copyResetFields(bound)
	if len(got) != 3 || !got["doc_status"] || !got["doc_au"] || !got["stage"] || got["status"] {
		t.Fatal(got)
	}
	if got := copyResetFields(&Model{Fields: []Field{{Key: "status"}}}); len(got) != 0 {
		t.Fatal("unbound form reset", got)
	}
	// SYS_COLUMN.PROPS copy_reset declares the reset on a form without workflow roles.
	var declared Field
	declared.Key = "status"
	declared.applyColumnProps(`{"copy_reset":true}`)
	if got := copyResetFields(&Model{Fields: []Field{declared, {Key: "title"}}}); len(got) != 1 || !got["status"] {
		t.Fatal("declared copy reset ignored", got)
	}
}
