package app

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/published"
)

func TestCommandPermissionsAndAudit(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	for _, command := range catalog.SystemCommands() {
		t.Run(command.Name, func(t *testing.T) {
			var permission int
			const q = "select permission from b_groupperm where group_id=1 and sys_directory_id=$1"
			if err := c.db.QueryRow(context.Background(), q, command.ID).Scan(&permission); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				execSQL(t, c, "update b_groupperm set permission=$1 where group_id=1 and sys_directory_id=$2", permission, command.ID)
			})
			method := http.MethodPost
			if command.Name == "EXPORT_SCHEMA" {
				method = http.MethodGet
			}
			path := "/b/commands/" + command.Name
			execSQL(t, c, "update b_groupperm set permission=0 where group_id=1 and sys_directory_id=$1", command.ID)
			var page struct{ Commands []catalog.SystemCommand }
			c.json("GET", "/b/catalog/sys_syscommand", nil, 200, &page)
			for _, listed := range page.Commands {
				if listed.ID == command.ID {
					t.Fatal("ungranted command was listed")
				}
			}
			c.json(method, path, map[string]any{}, 403, nil)
			c.json("GET", path+"/audit", nil, 403, nil)
			execSQL(t, c, "update b_groupperm set permission=$1 where group_id=1 and sys_directory_id=$2", permission, command.ID)
			status := 422
			switch command.Name {
			case "EXPORT_SCHEMA", "WIKI", catalog.SessionCommand:
				status = 200
			}
			if command.Name == "EXPORT_SCHEMA" {
				path += "?table=sys_table"
			}
			c.json(method, path, map[string]any{}, status, nil)
			var events []commandAudit
			c.json("GET", "/b/commands/"+command.Name+"/audit", nil, 200, &events)
			if len(events) < 2 || events[0].HTTPStatus != status || events[1].HTTPStatus != 403 ||
				events[0].Actor == "" || events[0].At.IsZero() || len(events[0].Parameters) == 0 {
				t.Fatalf("audit missing attempts: %+v", events)
			}
		})
	}
}

func TestOnlineUsersRevokeActualSession(t *testing.T) {
	admin := newAPITest(t)
	admin.manualPublication = true
	ctx := context.Background()
	var id int64
	var username string
	err := admin.db.QueryRow(ctx, `insert into xhsky_user(username,display_name,password_hash,sys_client_id,sys_org_id)
 select 'cx9-'||gen_random_uuid(),'CX9 会话目标','unused',sys_client_id,sys_org_id from xhsky_user where id=1 returning id,username`).Scan(&id, &username)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		execSQL(t, admin, "delete from xhsky_session where user_id=$1", id)
		execSQL(t, admin, "delete from xhsky_user where id=$1", id)
	})
	token := random()
	execSQL(t, admin, createSessionSQL, hash(token), id, "cx9-test-csrf", "192.0.2.10", "CX9 test browser")
	execSQL(t, admin, "update xhsky_session set last_active_at=now()-interval '2 minutes' where user_id=$1", id)
	target := &apiTest{t: t, app: admin.app, db: admin.db, cookie: &http.Cookie{Name: "xhsky_session", Value: token}, csrf: "cx9-test-csrf", manualPublication: true}
	target.json("GET", "/me", nil, 200, nil)
	var online struct{ Rows []onlineUser }
	path := "/b/commands/" + catalog.SessionCommand
	admin.json("POST", path, map[string]any{"query": "CX9 会话目标"}, 200, &online)
	if len(online.Rows) != 1 || online.Rows[0].ID != id || online.Rows[0].Sessions != 1 || !online.Rows[0].CanRevoke ||
		online.Rows[0].LastActive == nil || online.Rows[0].IP == nil || *online.Rows[0].IP != "192.0.2.10" || online.Rows[0].Terminal == nil {
		t.Fatalf("online user details: %+v", online.Rows)
	}
	admin.json("POST", path, map[string]any{"user_id": id}, 422, nil)
	target.json("GET", "/me", nil, 200, nil)
	admin.json("POST", path, map[string]any{"user_id": 1, "confirmed": true}, 422, nil)
	admin.json("POST", path, map[string]any{"user_id": id, "confirmed": true}, 200, nil)
	target.json("GET", "/me", nil, 401, nil)
	admin.json("GET", "/me", nil, 200, nil)
	var events []commandAudit
	admin.json("GET", path+"/audit", nil, 200, &events)
	var parameters struct {
		Revoked int
		UserID  int64 `json:"user_id"`
	}
	if len(events) == 0 || json.Unmarshal(events[0].Parameters, &parameters) != nil ||
		parameters.Revoked != 1 || parameters.UserID != id || strings.Contains(string(events[0].Parameters), username) {
		t.Fatalf("missing or excessive revocation audit: %+v", events)
	}
	var active bool
	if err = admin.db.QueryRow(ctx, "select isactive from xhsky_user where id=$1", id).Scan(&active); err != nil || !active {
		t.Fatal("session revocation changed the user account", err)
	}
}

func TestScopedExportAndStructuredReloadFailure(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	ctx := context.Background()
	const name = "sys_accordion"
	var snapshot schemaSnapshot
	c.json("GET", "/b/commands/EXPORT_SCHEMA?table="+name, nil, 200, &snapshot)
	if len(snapshot.Tables) != 1 || snapshot.Tables[0].Name != name || len(snapshot.Tables[0].Layouts) == 0 {
		t.Fatalf("scoped export: %+v", snapshot)
	}
	var before []byte
	var tableID int64
	if err := c.db.QueryRow(ctx, "select id,xhsky_layouts from public.sys_table where lower(name)=$1", name).Scan(&tableID, &before); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		execSQL(t, c, "update public.sys_table set xhsky_layouts=$1 where id=$2", before, tableID)
		publishMetadata(t, c)
	})
	execSQL(t, c, "update sys_table set xhsky_layouts=jsonb_set(xhsky_layouts,'{0,name}',to_jsonb($1::text)) where id=$2",
		"CX10 布局草稿", tableID)
	var publishedSnapshot schemaSnapshot
	c.json("GET", "/b/commands/EXPORT_SCHEMA?table="+name, nil, 200, &publishedSnapshot)
	if publishedSnapshot.Tables[0].Layouts[0].Name != snapshot.Tables[0].Layouts[0].Name {
		t.Fatal("export disclosed an unpublished layout")
	}
	reload := "/b/commands/RELOAD_SCHEMA"
	var status published.Status
	c.json("GET", reload, nil, 200, &status)
	if status.Summary["sys_table"].Changed == 0 || status.Count == 0 {
		t.Fatalf("missing draft summary: %+v", status)
	}
	var original *string
	if err := c.db.QueryRow(ctx, "select props from sys_table where id=$1", tableID).Scan(&original); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { execSQL(t, c, "update sys_table set props=$1 where id=$2", original, tableID) })
	execSQL(t, c, "update sys_table set props='unexpected-invalid-json' where id=$1", tableID)
	var rejected struct {
		Error  string
		Errors []published.Issue
	}
	c.json("POST", reload, map[string]any{"confirmed": true}, 422, &rejected)
	if !strings.Contains(rejected.Error, "已发布版本保持不变") || len(rejected.Errors) == 0 {
		t.Fatalf("missing rollback error: %+v", rejected)
	}
	for _, issue := range rejected.Errors {
		if issue.RecordTable == "sys_table" && issue.RecordID == tableID {
			return
		}
	}
	raw, _ := json.Marshal(rejected)
	t.Fatalf("validation did not locate the metadata record: %s", raw)
}
