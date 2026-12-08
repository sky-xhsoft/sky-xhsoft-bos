package app

import (
	"context"
	"fmt"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"

	"xh-sky/server/internal/catalog"
	b "xh-sky/server/internal/packagebundle"
	"xh-sky/server/internal/published"
	"xh-sky/server/internal/security"
	"xh-sky/server/internal/testutil"
)

func TestFieldButtonActions(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	check := func(table string, action, row int64, effect string) {
		t.Helper()
		var actions []catalog.Action
		c.json("GET", fmt.Sprintf("/b/actions/%s?id=%d", table, row), nil, 200, &actions)
		if !slices.ContainsFunc(actions, func(a catalog.Action) bool { return a.ID == action && a.Enabled }) {
			t.Fatalf("missing %s: %+v", effect, actions)
		}
		url := fmt.Sprintf("/b/actions/%s/%d/execute", table, action)
		input := map[string]any{"ids": []int64{row}, "request_key": fmt.Sprintf("button-%d", action), "confirmed": true}
		for range 2 {
			var out catalog.Effect
			c.json("POST", url, input, 200, &out)
			if out.Code != 10 || out.UI != effect || out.Target != str(row) {
				t.Fatalf("wrong registered effect: %+v", out)
			}
		}
		for _, ids := range [][]int64{nil, {row, row + 1}} {
			c.json("POST", url, map[string]any{"ids": ids, "request_key": "invalid-selection"}, 422, nil)
		}
	}
	check("sys_users", 188003, 1, "identity.password")
	check("sys_process", 188007, c.fixtureID("select id from sys_process where isactive='Y' order by id limit 1"), "jobs.instance.create")
	report := c.fixtureID("select id from re_v_cxtab where isactive='Y' order by id limit 1")
	check("re_v_cxtab", 188012, report, "report.define")

	// A field grade change takes effect even on replay of a successful request.
	var oldProps *string
	if err := c.db.QueryRow(t.Context(), "select props from public.sys_column where id=5377").Scan(&oldProps); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { execSQL(t, c, "update public.sys_column set props=$1 where id=5377", oldProps) })
	execSQL(t, c, `update public.sys_column set props='{"sgrade":1000}' where id=5377`)
	c.json("POST", "/b/actions/sys_users/188003/execute", map[string]any{"ids": []int64{1}, "request_key": "button-188003", "confirmed": true}, 403, nil)
	execSQL(t, c, "update public.sys_column set props=$1 where id=5377", oldProps)
	for _, path := range []string{"/b/actions/sys_users/749/execute", "/b/actions/sys_groups/212/execute"} {
		c.json("POST", path, map[string]any{"ids": []int64{1}, "request_key": "hidden-historical-button"}, 403, nil)
	}
	var model Model
	c.json("GET", "/meta/re_v_cxtab", nil, 200, &model)
	if f := model.field("ba_define"); f == nil || f.ActionID != 188012 || f.Mask != "0010001001" {
		t.Fatalf("lost button field: %+v", f)
	}
	var columns Model
	c.json("GET", "/meta/sys_column", nil, 200, &columns)
	if f := columns.field("action_id"); f == nil || f.Label != "按钮动作" || !slices.Contains(f.ReferenceParents, "sys_table_id") {
		t.Fatalf("missing configured action picker: %+v", f)
	}
	var choices []Ref
	c.json("GET", "/references/15310?source_table=sys_column&source_field=action_id&record="+url.QueryEscape(`{"sys_table_id":170100}`), nil, 200, &choices)
	if !slices.ContainsFunc(choices, func(r Ref) bool { return r.ID == 188012 }) || slices.ContainsFunc(choices, func(r Ref) bool { return r.ID == 188003 }) {
		t.Fatal("wrong field action choices", choices)
	}

	var pending []catalog.Action
	c.json("GET", "/b/actions/sys_table?id=10010", nil, 200, &pending)
	if !slices.ContainsFunc(pending, func(a catalog.Action) bool { return a.ID == 188010 && !a.Enabled && a.Reason != "" }) {
		t.Fatal("missing disabled historical button", pending)
	}
	c.json("POST", "/b/actions/sys_table/188010/execute", map[string]any{"ids": []int64{10010}, "request_key": "pending-action"}, 422, nil)
	for _, tc := range []struct {
		table       string
		action, row int64
	}{{"sys_users", 188003, 1}, {"sys_process", 188007, 1}, {"re_v_cxtab", 188012, report}} {
		dir := c.fixtureID("select sys_directory_id from sys_table where lower(name)=$1", tc.table)
		preserveBAAdminGrants(t, c, dir)
		execSQL(t, c, `insert into b_groupperm(group_id,sys_directory_id,permission,sqlfilter) values(1,$1,0,'{"kind":"true"}') on conflict(group_id,sys_directory_id) do update set permission=0`, dir)
		c.json("POST", fmt.Sprintf("/b/actions/%s/%d/execute", tc.table, tc.action), map[string]any{"ids": []int64{tc.row}, "request_key": fmt.Sprintf("button-%d", tc.action), "confirmed": true}, 403, nil)
	}
}

func TestCheckSavedTriggerDraftFieldButton(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	const expression = "59 59 09 * * ?"
	var result struct{ ID int64 }
	c.json("POST", "/data/sys_trigger", map[string]any{
		"name": "E2EA draft", "cron": expression, "timezone": "UTC",
	}, 201, &result)
	t.Cleanup(func() { execSQL(t, c, "delete from public.sys_trigger where id=$1", result.ID) })
	var published bool
	if err := c.db.QueryRow(t.Context(), "select exists(select from xhsky_meta_runtime.sys_trigger where id=$1)", result.ID).Scan(&published); err != nil || published {
		t.Fatalf("expected an unpublished trigger, published=%v, err=%v", published, err)
	}
	var actions []catalog.Action
	c.json("GET", fmt.Sprintf("/b/actions/sys_trigger?id=%d", result.ID), nil, 200, &actions)
	if !slices.ContainsFunc(actions, func(a catalog.Action) bool {
		return a.ID == 188005 && a.Enabled && a.Save == "none"
	}) {
		t.Fatalf("saved trigger check must be available without saving pending edits: %+v", actions)
	}
	var effect catalog.Effect
	const actionPath = "/b/actions/sys_trigger/188005/execute"
	input := map[string]any{
		"ids": []int64{result.ID}, "request_key": "e2ea-trigger-button", "confirmed": true,
	}
	c.json("POST", actionPath, input, 200, &effect)
	if effect.UI != "jobs.trigger.check" || effect.Target != str(result.ID) {
		t.Fatalf("wrong registered effect: %+v", effect)
	}
	var check struct{ Summary string }
	c.json("POST", fmt.Sprintf("/c/jobs/triggers/%d/check", result.ID), nil, 200, &check)
	if check.Summary != expression {
		t.Fatalf("checked cron = %q, want %q", check.Summary, expression)
	}
	c.json("DELETE", fmt.Sprintf("/data/sys_trigger/%d?version=1", result.ID), nil, 200, nil)
	c.json("POST", actionPath, input, 403, nil)
}

func TestFieldButtonPackage(t *testing.T) {
	ctx := t.Context()
	db := testutil.InstalledDB(t)
	tx, err := security.BeginPolicy(ctx, db, true)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err = published.Publish(ctx, tx, nil, "button package fixture"); err != nil {
		t.Fatal(err)
	}
	sub, err := security.LoadSubject(ctx, tx, 1)
	if err != nil {
		t.Fatal(err)
	}
	rctx := context.WithValue(context.WithValue(ctx, transactionKey{}, security.DB(tx)), userKey, identity{ID: sub.UserID})
	req := httptest.NewRequestWithContext(rctx, "GET", "/api/b/packages", nil)
	m := b.Manifest{Key: "f505.buttons", Version: 1, Items: []b.Item{{Key: "define", Type: "button-binding", Phase: "define", Policy: "preserve", Source: 1}}}
	if err = (&App{}).capturePackage(req, &m, map[string]int64{"define": 178921}, sub); err != nil {
		t.Fatal(err)
	}
	var target *b.Item
	for i := range m.Items {
		it := &m.Items[i]
		if it.Type == "base-action" {
			target = it
		}
	}
	if target == nil || target.Values["form"] != "re_v_cxtab" || target.Values["name"] != "ui.report.define" {
		t.Fatal("missing stable action key", m)
	}
	target.Values["name"] = "ui.report.assign"
	p := packageInstall{ctx: ctx, tx: tx, subject: sub, manifest: m}
	if changed, err := p.install(); err != nil || !changed {
		t.Fatal(changed, err)
	}
	var bound int64
	if err = tx.QueryRow(ctx, "select action_id from xhsky_meta_runtime.sys_column where id=178921").Scan(&bound); err != nil || bound != 188011 {
		t.Fatal("binding not installed", bound, err)
	}
	if _, err = tx.Exec(ctx, "update public.sys_column set action_id=188015 where id=178921"); err != nil {
		t.Fatal(err)
	}
	if _, err = published.Publish(ctx, tx, nil, "local button customization"); err != nil {
		t.Fatal(err)
	}
	p.manifest.Version++
	target.Values["name"] = "ui.report.recognize"
	if changed, err := p.install(); err != nil || !changed {
		t.Fatal(changed, err)
	}
	if err = tx.QueryRow(ctx, "select action_id from xhsky_meta_runtime.sys_column where id=178921").Scan(&bound); err != nil || bound != 188015 {
		t.Fatal("local binding overwritten", bound, err)
	}

}
