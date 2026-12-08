package app

import (
	"context"
	"strings"
	"testing"

	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/published"
)

// I4a: the bundled portal page is bound to the portal form's page slot (1045
// cleared the form's url for it). The binding opens the page as long as the url
// names no navigation target; a url target wins and a disabled binding leaves a
// web link as the row link.
func TestNativePageBindingOpensPage(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	t.Cleanup(func() {
		execSQL(t, c, "update sys_table set url=null where id=150021")
		execSQL(t, c, "update sys_form_ui_binding set isactive='Y' where sys_table_id=150021 and slot='page'")
		publishMetadata(t, c)
	})
	var m Model
	c.json("GET", "/meta/sys_portal", nil, 200, &m)
	if m.Page != meta.PortalPage || m.PageTarget == nil || m.PageTarget.PageKey != meta.PortalPage ||
		m.PageTarget.Table != meta.PortalPage || m.RowURL != "" {
		t.Fatalf("the bound portal page is not opened: %q %+v %q", m.Page, m.PageTarget, m.RowURL)
	}
	var screen struct {
		Model Model `json:"model"`
		Rows  []any `json:"rows"`
	}
	c.json("GET", "/data/sys_portal?screen=1&custom_page=1", nil, 200, &screen)
	if screen.Model.Page != meta.PortalPage || len(screen.Rows) != 0 {
		t.Fatalf("the portal form still opens the generic list: %q %v", screen.Model.Page, screen.Rows)
	}

	execSQL(t, c, "update sys_table set url='crm:home' where id=150021")
	publishMetadata(t, c)
	c.json("GET", "/meta/sys_portal", nil, 200, &m)
	if m.Page != "crm:home" || m.PageTarget == nil || m.PageTarget.PageKey != "crm:home" {
		t.Fatalf("a url target did not win over the binding: %q %+v", m.Page, m.PageTarget)
	}

	execSQL(t, c, "update sys_table set url='/?fixture=link:_blank' where id=150021")
	execSQL(t, c, "update sys_form_ui_binding set isactive='N' where sys_table_id=150021 and slot='page'")
	publishMetadata(t, c)
	// An empty page is omitted from the response, so decode into a fresh model.
	var plain Model
	c.json("GET", "/meta/sys_portal", nil, 200, &plain)
	if plain.Page != "" || plain.PageTarget != nil || plain.RowURL != "/?fixture=link" || plain.RowTarget != "_blank" {
		t.Fatalf("a disabled binding changed the row link: %q %q %q", plain.Page, plain.RowURL, plain.RowTarget)
	}
}

// I1: a form url is checked for its format only; the client reports page keys
// it does not know. Malformed page urls and missing targets are rejected.
func TestMetadataPublicationValidatesTablePageURLs(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	ctx := context.Background()
	drafts := map[int64]struct {
		table  string
		page   string
		reason string
	}{
		10009:  {"sys_syscommand", "page:system-commands?onClick=x", "页面参数名无效"},
		150021: {"sys_portal", "page:../portal", "页面标识"},
		150004: {"sys_dw_tools", "report:99999999", "目标必须是启用的统计报表"},
	}
	original := map[int64]*string{}
	t.Cleanup(func() {
		for id, url := range original {
			execSQL(t, c, "update sys_table set url=$1 where id=$2", url, id)
		}
		publishMetadata(t, c)
	})
	execSQL(t, c, "update sys_table set url='/?fixture=link:_blank' where id=974000")
	original[974000] = nil
	publishMetadata(t, c)
	before, err := published.Current(ctx, c.db)
	if err != nil {
		t.Fatal(err)
	}
	for id, draft := range drafts {
		var url *string
		if err := c.db.QueryRow(ctx, "select url from sys_table where id=$1", id).Scan(&url); err != nil {
			t.Fatal(err)
		}
		original[id] = url
		execSQL(t, c, "update sys_table set url=$1 where id=$2", draft.page, id)
	}

	var result struct {
		Errors []published.Issue `json:"errors"`
	}
	c.json("POST", "/b/commands/RELOAD_SCHEMA", map[string]any{"confirmed": true}, 422, &result)
	if len(result.Errors) != len(drafts) {
		t.Fatalf("expected one error per table: %+v", result.Errors)
	}
	for _, issue := range result.Errors {
		draft, ok := drafts[issue.RecordID]
		if !ok || issue.RecordTable != "sys_table" || issue.Field != "url" || issue.Table != draft.table ||
			!strings.Contains(issue.Reason, draft.reason) {
			t.Fatalf("unexpected issue: %+v", issue)
		}
		delete(drafts, issue.RecordID)
	}
	after, err := published.Current(ctx, c.db)
	if err != nil || before.Version != after.Version {
		t.Fatalf("invalid publication replaced the runtime version: %v %v", after, err)
	}

	var screen struct {
		Model Model `json:"model"`
		Rows  []any `json:"rows"`
	}
	c.json("GET", "/data/sys_syscommand?screen=1&custom_page=1", nil, 200, &screen)
	if screen.Model.Page != meta.SystemCommandsPage || screen.Model.PageTarget == nil || screen.Model.PageTarget.PageKey != meta.SystemCommandsPage || screen.Model.RowURL != "" || len(screen.Rows) != 0 {
		t.Fatalf("unexpected custom page screen: %q, %q, %v", screen.Model.Page, screen.Model.RowURL, screen.Rows)
	}
	c.json("GET", "/data/sys_syscommand?screen=1", nil, 200, &screen)
	if len(screen.Rows) == 0 {
		t.Fatal("ordinary list request did not return rows")
	}

	var model Model
	c.json("GET", "/meta/q4_test_fields", nil, 200, &model)
	if model.Page != "" || model.RowURL != "/?fixture=link" || model.RowTarget != "_blank" {
		t.Fatalf("row link changed: %q, %q, %q", model.Page, model.RowURL, model.RowTarget)
	}
}
