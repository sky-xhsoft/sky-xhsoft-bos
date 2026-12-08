package app

import (
	"bytes"
	"context"
	"encoding/json"
	"net/url"
	"os"
	"testing"

	"xh-sky/server/internal/listops"
	"xh-sky/server/internal/store"
	"xh-sky/server/internal/workflow"
)

func TestScopedOperationsAndReauthorization(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	left := c.create("sys_dw_tools", map[string]any{"name": "M2-left", "sys_dw_link": "left-link"})
	right := c.create("sys_dw_tools", map[string]any{"name": "M2-right", "sys_dw_link": "right-link"})
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := c.db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	// Group 2 reads both rows. Group 1 writes/exports only the left row.
	exec("insert into xhsky_group_user(user_id,group_id) values(1,2) on conflict do nothing")
	scope := `{"kind":"predicate","field":"name","op":"eq","values":["M2-left"]}`
	exec("update b_groupperm set permission=19,sqlfilter=$1 where group_id=1 and sys_directory_id=150203", scope)
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, "delete from xhsky_group_user where user_id=1 and group_id=2")
		_, _ = c.db.Exec(ctx, `update b_groupperm set permission=19,sqlfilter='{"kind":"true"}' where group_id=1 and sys_directory_id=150203`)
	})
	var list struct {
		Rows []map[string]any `json:"rows"`
	}
	filter := url.QueryEscape(`{"name":"M2-"}`)
	c.json("GET", "/data/sys_dw_tools?filter="+filter, nil, 200, &list)
	if len(list.Rows) != 2 {
		t.Fatalf("read scope lost rows: %#v", list.Rows)
	}
	for _, row := range list.Rows {
		if row["_writable"] != (str(row["id"]) == left) {
			t.Fatalf("wrong row permission: %#v", row)
		}
	}
	p := c.plan("sys_dw_tools", "selected", listops.PrepareRequest{Query: listops.Query{IDs: []string{left, right}}})
	out := c.execute(p, listops.ExecuteRequest{Key: "m2-atomic-scope", Rows: []map[string]any{{"sys_dw_link": "changed"}, {"sys_dw_link": "forbidden"}}})
	if !out.RolledBack || out.Succeeded != 0 || out.Failed == 0 {
		t.Fatalf("atomic write escaped scope: %+v", out)
	}
	var sample listops.ExportSample
	preview := func(status int) {
		c.json("POST", "/a/lists/sys_dw_tools/exports/preview", map[string]any{"query": listops.Query{
			Filter: map[string]any{"name": "M2-"}, Scope: "selected", IDs: []string{right},
		}}, status, &sample)
	}
	preview(200)
	if sample.Total != 1 || len(sample.Rows) != 1 || sample.Rows[0]["name"] != "M2-left" {
		t.Fatalf("preview did not use export scope: %+v", sample)
	}
	if _, ok := sample.Rows[0]["id"]; ok {
		t.Fatal("preview exposed primary key")
	}

	var link string
	if err := c.db.QueryRow(ctx, "select sys_dw_link from sys_dw_tools where id=$1", left).Scan(&link); err != nil || link != "left-link" {
		t.Fatal(link, err)
	}
	// The proposed value must still satisfy the write scope, and denial rolls back.
	c.json("PATCH", "/data/sys_dw_tools/"+left, map[string]any{"name": "M2-outside"}, 403, nil)
	var artifact listops.Artifact
	c.json("POST", "/a/lists/sys_dw_tools/exports", listops.ExportRequest{Query: listops.Query{Scope: "result", Filter: map[string]any{"name": "M2-"}},
		Format: "csv", Columns: []string{"name", "sys_dw_link"}, Filename: "M2_SCOPE_" + listops.NewID()[:8]}, 200, &artifact)
	if artifact.Rows != 1 {
		t.Fatalf("export borrowed read scope: %+v", artifact)
	}
	download := c.send("GET", "/a/files/"+artifact.ID, nil)
	if download.Code != 200 || !bytes.Contains(download.Body.Bytes(), []byte("M2-left")) || bytes.Contains(download.Body.Bytes(), []byte("M2-right")) {
		t.Fatalf("bad export: %d %s", download.Code, download.Body.String())
	}
	var props *string
	if err := c.db.QueryRow(ctx, "select props from sys_column where sys_table_id=150004 and dbname='SYS_DW_LINK'").Scan(&props); err != nil {
		t.Fatal(err)
	}
	exec(`update sys_column set props=jsonb_set(coalesce(nullif(props,'')::jsonb,'{}'),'{sgrade}','999')::text
 where sys_table_id=150004 and dbname='SYS_DW_LINK'`)
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, "update sys_column set props=$1 where sys_table_id=150004 and dbname='SYS_DW_LINK'", props)
	})
	c.json("GET", "/a/files/"+artifact.ID, nil, 403, nil)
	c.json("POST", "/a/lists/sys_dw_tools/exports", listops.ExportRequest{Query: listops.Query{Scope: "result"},
		Format: "csv", Columns: []string{"name", "sys_dw_link"}, Filename: "M2_GRADE_" + listops.NewID()[:8]}, 422, nil)
	sample = listops.ExportSample{}
	preview(200)
	if len(sample.Rows) != 1 {
		t.Fatalf("missing preview row: %+v", sample)
	}
	if _, ok := sample.Rows[0]["sys_dw_link"]; ok {
		t.Fatal("preview exposed a blocked field")
	}

	c.json("PATCH", "/data/sys_dw_tools/"+left, map[string]any{"sys_dw_link": "secret"}, 403, nil)
	// Metadata and stored drafts are rechecked after field access changes.
	c.json("GET", "/a/operations/"+p.ID, nil, 409, nil)
	exec("update sys_column set props=$1 where sys_table_id=150004 and dbname='SYS_DW_LINK'", props)
	exec("update b_groupperm set permission=3 where group_id=1 and sys_directory_id=150203")
	c.json("POST", "/a/lists/sys_dw_tools/exports", listops.ExportRequest{Query: listops.Query{Scope: "selected", IDs: []string{left}},
		Format: "csv", Columns: []string{"name"}, Filename: "M2_REVOKED_" + listops.NewID()[:8]}, 403, nil)
	preview(403)
	// Reapplying the system deployment preserves the revoked export bit.
	t.Chdir("../..")
	if err := store.Migrate(ctx, c.db); err != nil {
		t.Fatal(err)
	}
	var caps map[string]json.RawMessage
	c.json("GET", "/a/lists/sys_dw_tools/capabilities", nil, 200, &caps)
	if string(caps["export"]) != "false" {
		t.Fatal("revoked export still advertised", caps)
	}
}

func TestWorkflowBatchUsesDocumentStateAndVersions(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	id := c.create("q4_test_document", map[string]any{"name": "M2-workflow", "amount_cents": 100, "description": "draft"})
	query := listops.Query{Scope: "selected", IDs: []string{id}}
	// A draft can be edited through A while D's explicit revision advances.
	p := c.plan("q4_test_document", "selected", listops.PrepareRequest{Query: query})
	out := c.execute(p, listops.ExecuteRequest{Key: "m2-draft-update", Rows: []map[string]any{{"description": "edited"}}})
	if out.Succeeded != 1 {
		t.Fatalf("draft write failed: %+v", out)
	}
	var version int
	if err := c.db.QueryRow(ctx, "select version from q4_test_document where id=$1", id).Scan(&version); err != nil || version != 2 {
		t.Fatal(version, err)
	}
	stale := c.plan("q4_test_document", "selected", listops.PrepareRequest{Query: query})
	c.json("PATCH", "/data/q4_test_document/"+id, map[string]any{"_version": version, "description": "newer"}, 200, nil)
	out = c.execute(stale, listops.ExecuteRequest{Key: "m2-stale-version", Rows: []map[string]any{{"description": "stale"}}})
	if !out.RolledBack || out.Succeeded != 0 {
		t.Fatalf("stale batch accepted: %+v", out)
	}
	// Prepare against a submitted row, so denial is D's state check, not xmin.
	result, err := c.app.Workflow.Execute(ctx, 1, workflow.Command{Table: "q4_test_document", ID: number(id), Action: "submit", Version: int64(version + 1)}, "m2-submit-"+id)
	if err != nil || result.Status != 2 {
		t.Fatal(result, err)
	}
	submitted := c.plan("q4_test_document", "selected", listops.PrepareRequest{Query: query})
	out = c.execute(submitted, listops.ExecuteRequest{Key: "m2-submitted-state", Rows: []map[string]any{{"description": "forbidden"}}})
	if !out.RolledBack || out.Succeeded != 0 || len(out.Rows) != 1 || !bytes.Contains([]byte(out.Rows[0].Error), []byte("不能修改")) {
		t.Fatalf("submitted document bypassed D: %+v", out)
	}
}

func TestLoginFailureLimitSurvivesSuccessfulLogins(t *testing.T) {
	c := newAPITest(t)
	invalid := map[string]any{"username": "admin", "password": "incorrect-M2-password"}
	for i := 0; i < 29; i++ {
		c.json("POST", "/login", invalid, 401, nil)
	}
	c.json("POST", "/login", map[string]any{"username": "admin", "password": os.Getenv("XHSKY_ADMIN_PASSWORD")}, 200, nil)
	// A valid login must not erase the preceding 29 failed guesses.
	c.json("POST", "/login", invalid, 401, nil)
	c.json("POST", "/login", invalid, 429, nil)
}
