package app

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"xh-sky/server/internal/published"
	"xh-sky/server/internal/security"
)

func TestLiveIdentityPolicyWithoutReload(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	ctx := context.Background()
	before, err := published.Current(ctx, c.db)
	if err != nil {
		t.Fatal(err)
	}
	fingerprint, err := published.Fingerprint(ctx, c.db)
	if err != nil {
		t.Fatal(err)
	}
	call := func(client *apiTest, method, path string, body any, status int) *httptest.ResponseRecorder {
		t.Helper()
		r := client.send(method, path, body)
		if r.Code != status {
			t.Fatalf("%s %s: %d %s", method, path, r.Code, r.Body.String())
		}
		if r.Header().Get("X-XHSKY-Metadata-Draft") != "" {
			t.Fatalf("live mutation marked as draft: %s", path)
		}
		return r
	}
	stamp := strconv.FormatInt(time.Now().UnixNano()%100000000, 10)
	group := c.create("sys_groups", map[string]any{"name": "CX8_" + stamp})
	uid := c.create("sys_users", map[string]any{"name": "cx8_" + stamp, "truename": "即时用户", "email": "cx8@example.test"})
	t.Cleanup(func() {
		execSQL(t, c, "delete from xhsky_session where user_id=$1", uid)
		execSQL(t, c, "delete from xhsky_group_user where user_id=$1", uid)
		execSQL(t, c, "delete from b_groupperm where group_id=$1", group)
	})
	password := "CX8-live-password-2026"
	call(c, "POST", "/b/users/"+uid+"/password", map[string]any{"password": password, "confirm": password}, 200)
	user := &apiTest{t: t, app: c.app, db: c.db, manualPublication: true}
	login := func() {
		r := call(user, "POST", "/login", map[string]any{"username": "cx8_" + stamp, "password": password}, 200)
		var identity identity
		if err := json.Unmarshal(r.Body.Bytes(), &identity); err != nil {
			t.Fatal(err)
		}
		user.cookie, user.csrf = r.Result().Cookies()[0], identity.CSRF
	}
	login()
	call(user, "GET", "/b/context", nil, 200)
	call(user, "GET", "/data/crm_contact", nil, 403)
	v := call(user, "GET", "/b/versions", nil, 200).Header().Get("X-XHSKY-Policy-Version")
	call(c, "PUT", "/b/memberships", map[string]any{"user_id": number(uid), "group_id": number(group), "add": true}, 200)
	var matrix map[string]any
	c.json("GET", "/b/groups/"+group+"/permissions", nil, 200, &matrix)
	var directory int64
	if err := c.db.QueryRow(ctx, "select sys_directory_id from sys_table where lower(name)='crm_contact'").Scan(&directory); err != nil {
		t.Fatal(err)
	}
	grant := map[string]any{"directory_id": directory, "permission": 1, "scope": security.Scope{Kind: "true"}}
	call(c, "PUT", "/b/groups/"+group+"/permissions", map[string]any{"version": matrix["version"], "changes": []any{grant}}, 200)
	r := call(user, "GET", "/data/crm_contact", nil, 200)
	if r.Header().Get("X-XHSKY-Policy-Version") == v {
		t.Fatal("grant did not invalidate client policy cache")
	}
	call(c, "PUT", "/b/groups/"+group+"/grade", map[string]any{"grade": 222}, 200)
	subject, err := security.LoadSubject(ctx, c.db, number(uid))
	if err != nil || subject.Grade != 222 {
		t.Fatalf("live grade: %+v %v", subject, err)
	}
	call(c, "PUT", "/b/groups/"+group+"/active", map[string]any{"active": false}, 200)
	call(user, "GET", "/data/crm_contact", nil, 403)
	call(c, "PUT", "/b/groups/"+group+"/active", map[string]any{"active": true}, 200)
	call(user, "GET", "/data/crm_contact", nil, 200)
	call(c, "PUT", "/b/memberships", map[string]any{"user_id": number(uid), "group_id": number(group), "add": false}, 200)
	call(user, "GET", "/data/crm_contact", nil, 403)
	call(c, "PUT", "/b/users/"+uid+"/active", map[string]any{"active": false}, 200)
	call(user, "GET", "/me", nil, 401)
	call(c, "PUT", "/b/users/"+uid+"/active", map[string]any{"active": true}, 200)
	call(user, "GET", "/me", nil, 401)
	login()
	call(user, "GET", "/b/context", nil, 200)
	after, err := published.Current(ctx, c.db)
	if err != nil || after.Version != before.Version {
		t.Fatalf("live flow published structure: %+v %v", after, err)
	}
	currentFingerprint, err := published.Fingerprint(ctx, c.db)
	if err != nil || currentFingerprint != fingerprint {
		t.Fatalf("identity created structure drafts: %v", err)
	}
	for _, table := range []string{"sys_users", "sys_groups", "sys_columnsgrade", "sys_param", "sys_v_param", "sys_user_attr"} {
		var model Model
		c.json("GET", "/meta/"+table, nil, 200, &model)
		if model.Configuration {
			t.Fatalf("live editor prompts reload: %s", table)
		}
	}
	snapshot, err := published.Capture(ctx, c.db)
	if err != nil {
		t.Fatal(err)
	}
	var stored published.Snapshot
	var rawSnapshot []byte
	if err := c.db.QueryRow(ctx, "select snapshot from xhsky_meta_published order by version desc limit 1").Scan(&rawSnapshot); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(rawSnapshot, &stored); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{
		"xhsky_meta_subject", "xhsky_meta_shared_view", "sys_groups", "groupuser", "groupperm", "xhsky_group", "xhsky_group_user",
		"xhsky_group_permission", "b_groupperm", "b_security_admin", "sys_columnsgrade", "sys_param", "sys_v_param", "sys_user_attr",
	} {
		if _, exists := stored[table]; exists {
			t.Fatalf("runtime data in stored publication: %s", table)
		}
		if _, exists := snapshot[table]; exists {
			t.Fatalf("runtime data in snapshot: %s", table)
		}
		var exists bool
		if err := c.db.QueryRow(ctx, "select to_regclass($1) is not null", "xhsky_meta_runtime."+table).Scan(&exists); err != nil || exists {
			t.Fatalf("obsolete projection %s: %v", table, err)
		}
	}
}

func TestFieldGradeInvalidatesPolicyWithoutPublishingProperties(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	ctx := context.Background()
	var id int64
	var original *string
	if err := c.db.QueryRow(ctx, "select id,props from sys_column where sys_table_id=10005 and dbname='COMMENTS'").Scan(&id, &original); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { execSQL(t, c, "update sys_column set props=$1 where id=$2", original, id) })
	properties := map[string]any{}
	if original != nil && *original != "" {
		if err := json.Unmarshal([]byte(*original), &properties); err != nil {
			t.Fatal(err)
		}
	}
	publication, err := published.Current(ctx, c.db)
	if err != nil {
		t.Fatal(err)
	}
	before, err := security.Version(ctx, c.db)
	if err != nil {
		t.Fatal(err)
	}
	properties["sgrade"] = 987
	patch := func() *httptest.ResponseRecorder {
		t.Helper()
		raw, _ := json.Marshal(properties)
		r := c.send("PATCH", "/data/sys_column/"+str(id), map[string]any{"props": string(raw)})
		if r.Code != 200 {
			t.Fatalf("field props: %d %s", r.Code, r.Body.String())
		}
		return r
	}
	r := patch()
	version, err := strconv.ParseInt(r.Header().Get("X-XHSKY-Policy-Version"), 10, 64)
	if err != nil || version <= before.Policy {
		t.Fatal("direct grade edit did not invalidate policy", r.Header(), err)
	}
	properties["ispassword"] = properties["ispassword"] != true
	r = patch()
	if r.Header().Get("X-XHSKY-Policy-Version") != str(version) {
		t.Fatal("ordinary property draft changed live policy")
	}
	after, err := published.Current(ctx, c.db)
	if err != nil || after.Version != publication.Version {
		t.Fatal("field policy edit published structure", err)
	}
	fields, err := (security.Service{DB: c.db}).Fields(ctx, security.Subject{UserID: 1, Grade: 0}, "sys_limitvalue_group")
	if _, found := fields["comments"]; !found {
		t.Fatal("published comments field missing")
	}
	if err != nil || fields["comments"].Allowed || fields["comments"].Visible {
		t.Fatal("live field grade not enforced", fields["comments"], err)
	}
}
