package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

func TestViews(t *testing.T) {
	c := newAPITest(t)
	var m Model
	c.json("GET", "/meta/sys_table", nil, 200, &m)
	v := m.Layouts[0]
	v.Name = "T-round2-view"
	var created map[string]any
	c.json("POST", "/views/sys_table", map[string]any{"view": v, "default": true}, 200, &created)
	id := fmt.Sprint(created["id"])
	t.Cleanup(func() {
		_, _ = c.db.Exec(context.Background(), "delete from xhsky_default_view where user_id=1 and table_name='sys_table' and view_id=$1", id)
		_, _ = c.db.Exec(context.Background(), "delete from xhsky_user_view where -id=$1", id)
	})
	c.json("GET", "/meta/sys_table", nil, 200, &m)
	var saved Layout
	for _, l := range m.Layouts {
		if fmt.Sprint(l.ID) == id {
			saved = l
		}
	}
	if saved.Revision == "" {
		t.Fatal("missing concurrency revision")
	}
	saved.Name = "T-round2-updated"
	body := map[string]any{"mode": "update", "view": saved, "expected": saved.Revision}
	c.json("POST", "/views/sys_table", body, 200, nil)
	c.json("POST", "/views/sys_table", body, 409, nil)
	c.json("GET", "/meta/sys_table", nil, 200, &m)
	for _, l := range m.Layouts {
		if fmt.Sprint(l.ID) == id {
			saved = l
		}
	}
	c.json("POST", "/views/sys_table", map[string]any{"mode": "delete", "view": saved, "expected": saved.Revision}, 200, nil)
	invalid := v
	invalid.Selections[0].C = "SYS_TABLE.INJECTED"
	c.json("POST", "/views/sys_table", map[string]any{"view": invalid}, 422, nil)
}
func TestFavorites(t *testing.T) {
	c := newAPITest(t)
	var menu []map[string]any
	c.json("GET", "/menu", nil, 200, &menu)
	for _, name := range []string{"mu_favorite", "u_favorite"} {
		found := false
		for _, item := range menu {
			if item["table"] == name {
				found = true
			}
		}
		if !found {
			t.Fatalf("missing maintenance %s", name)
		}
	}
	c.json("POST", "/favorites", map[string]any{"table": "sys_table"}, 200, nil)
	var entries []favoriteEntry
	c.json("GET", "/favorites/manage?kind=menu", nil, 200, &entries)
	var version int64
	for _, e := range entries {
		if e.Table == "sys_table" {
			version = e.Version
		}
	}
	body := map[string]any{"table": "sys_table", "name": "T收藏", "order": 1, "active": false, "version": version}
	c.json("POST", "/favorites/manage?kind=menu", body, 200, nil)
	c.json("POST", "/favorites/manage?kind=menu", body, 409, nil)
	var favorites []map[string]string
	c.json("GET", "/favorites", nil, 200, &favorites)
	for _, e := range favorites {
		if e["table"] == "sys_table" {
			t.Fatal("inactive favorite visible")
		}
	}
	t.Cleanup(func() {
		_, _ = c.db.Exec(context.Background(), "delete from ad_user_pref where sys_user_id=1 and module='t_menu_favorite' and name='sys_table'")
	})
	link := map[string]any{"name": "T书签", "link": "javascript:alert(1)", "target": "_blank", "active": true}
	c.json("POST", "/favorites/manage?kind=link", link, 422, nil)
	link["link"] = "file:///e/test.txt"
	var result map[string]any
	c.json("POST", "/favorites/manage?kind=link", link, 200, &result)
	id := fmt.Sprint(result["id"])
	t.Cleanup(func() { _, _ = c.db.Exec(context.Background(), "delete from ad_user_pref where id=$1", id) })
	c.json("GET", "/favorites/manage?kind=link", nil, 200, &entries)
	var entry favoriteEntry
	for _, e := range entries {
		if fmt.Sprint(e.ID) == id {
			entry = e
		}
	}
	if !entry.Writable || entry.Link != "file:///e/test.txt" {
		t.Fatal(entry)
	}
	link["id"] = entry.ID
	link["version"] = entry.Version
	link["delete"] = true
	c.json("POST", "/favorites/manage?kind=link", link, 200, nil)
	c.json("POST", "/favorites/manage?kind=link", link, 409, nil)
}
func TestMixedReferences(t *testing.T) {
	m := &Model{Fields: []Field{{Key: "ref", Expr: "t.ref", Reference: 1}}}
	where, args, err := compileFilter(m, url.Values{"filter": {`{"ref":{"ids":[1,2],"excluded_ids":[2]}}`}})
	if err != nil || len(args) != 3 || !strings.Contains(where, "IN ($1,$2)") || !strings.Contains(where, "NOT IN ($3)") {
		t.Fatal(where, args, err)
	}
	where, args, err = compileFilter(m, url.Values{"filter": {`{"ref":{"ids":[],"excluded_ids":[2]}}`}})
	if err != nil || len(args) != 1 || !strings.Contains(where, "IS NULL") {
		t.Fatal(where, args, err)
	}
	_, _, err = compileFilter(m, url.Values{"filter": {`{"ref":{"ids":[],"excluded_ids":["1);drop table x"]}}`}})
	if err == nil {
		t.Fatal("invalid id accepted")
	}
}
func TestOptions(t *testing.T) {
	c := newAPITest(t)
	var options struct {
		Values      map[string]string `json:"values"`
		Version     int64             `json:"version"`
		Definitions []map[string]any  `json:"definitions"`
		Groups      []map[string]any  `json:"groups"`
	}
	c.json("GET", "/c/me/options", nil, 200, &options)
	// H8: groups, units, hints, display types and choices come from SYS_OPTION.
	if len(options.Groups) == 0 || options.Groups[0]["key"] != "ui" {
		t.Fatal(options.Groups)
	}
	for _, d := range options.Definitions {
		var bad bool
		switch d["name"] {
		case "ALERT_SOUND":
			choices, _ := d["choices"].(map[string]any)
			bad = d["display_type"] != "sound" || len(choices) != 8 || choices["sound7"] != "声音7" || d["hint"] == nil || d["group_key"] != "alert"
		case "WARN_ON_SUBMIT", "ISTREE":
			choices, _ := d["choices"].(map[string]any)
			bad = d["display_type"] != "check" || choices["Y"] != "是" || choices["N"] != "否"
		case "REFTIME":
			bad = d["unit"] != "秒" || d["group_key"] != "message"
		case "LOCAL_CASHIER_SIGN":
			bad = d["legacy_name"] != "portal185" || d["group_key"] != "business"
		}
		if bad {
			t.Fatal(d)
		}
	}
	old := map[string]string{}
	for k, v := range options.Values {
		old[k] = v
	}
	defer func() {
		c.json("GET", "/c/me/options", nil, 200, &options)
		c.json("PATCH", "/c/me/options", map[string]any{"values": old, "version": options.Version}, 200, nil)
	}()
	c.json("PATCH", "/c/me/options",
		map[string]any{"values": map[string]string{"portal185": "否", "ALERT_SOUND": "/flash/sound/sound6.flv"},
			"version": options.Version}, 200, &options)
	if options.Values["portal185"] != "否" || options.Values["LOCAL_CASHIER_SIGN"] != "N" || options.Values["ALERT_SOUND"] != "sound7" {
		t.Fatal(options.Values)
	}
	c.json("PATCH", "/c/me/options", map[string]any{"values": map[string]string{"portal185": ""}, "version": options.Version}, 422, nil)
	canonical := map[string]string{}
	for k, v := range options.Values {
		canonical[k] = v
	}
	canonical["LOCAL_CASHIER_SIGN"] = "Y"
	c.json("PATCH", "/c/me/options", map[string]any{"values": canonical, "version": options.Version}, 200, &options)
	if options.Values["portal185"] != "是" || options.Values["LOCAL_CASHIER_SIGN"] != "Y" {
		t.Fatal("canonical edit lost to stale alias")
	}

}

func TestFavoriteOwnership(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	adminCookie, adminCSRF := c.cookie, c.csrf
	var otherID int64
	username := fmt.Sprintf("t-favorite-%d", time.Now().UnixNano())
	err := c.db.QueryRow(ctx, `insert into xhsky_user(username,display_name,password_hash,sys_client_id,sys_org_id)
 select $1,$1,password_hash,sys_client_id,sys_org_id from xhsky_user where id=1 returning id`, username).Scan(&otherID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, "delete from xhsky_session where user_id=$1", otherID)
		_, _ = c.db.Exec(ctx, "delete from ad_user_pref where sys_user_id=$1", otherID)
		_, _ = c.db.Exec(ctx, "delete from xhsky_user where id=$1", otherID)
	})
	var result map[string]any
	bookmark := map[string]any{"name": "T共享收藏", "link": "https://example.test/local", "target": "_blank", "active": true, "public": true}
	c.json("POST", "/favorites/manage?kind=link", bookmark, 200, &result)
	id := fmt.Sprint(result["id"])
	t.Cleanup(func() { _, _ = c.db.Exec(ctx, "delete from ad_user_pref where id=$1", id) })
	login := c.send("POST", "/login", map[string]any{"username": username, "password": os.Getenv("XHSKY_ADMIN_PASSWORD")})
	if login.Code != 200 {
		t.Fatal(login.Body.String())
	}
	c.cookie = login.Result().Cookies()[0]
	var identity identity
	_ = json.Unmarshal(login.Body.Bytes(), &identity)
	c.csrf = identity.CSRF
	var entries []favoriteEntry
	c.json("GET", "/favorites/manage?kind=link", nil, 200, &entries)
	c.json("POST", "/favorites/manage?kind=link",
		map[string]any{"name": "禁止公开", "link": "https://example.test", "target": "_self", "active": true, "public": true}, 403, nil)
	found := false
	for _, e := range entries {
		if fmt.Sprint(e.ID) == id {
			found = true
			if e.Writable {
				t.Fatal("shared row writable by reader")
			}
		}
	}
	if !found {
		t.Fatal("same tenant public bookmark missing")
	}
	bookmark["id"] = result["id"]
	bookmark["version"] = 1
	bookmark["public"] = false
	c.json("POST", "/favorites/manage?kind=link", bookmark, 409, nil)
	bookmark["delete"] = true
	c.json("POST", "/favorites/manage?kind=link", bookmark, 409, nil)
	c.cookie, c.csrf = adminCookie, adminCSRF
	bookmark["delete"] = false
	bookmark["public"] = false
	c.json("POST", "/favorites/manage?kind=link", bookmark, 200, nil)
	c.cookie = login.Result().Cookies()[0]
	c.csrf = identity.CSRF
	c.json("GET", "/favorites/manage?kind=link", nil, 200, &entries)
	for _, e := range entries {
		if fmt.Sprint(e.ID) == id {
			t.Fatal("private bookmark leaked")
		}
	}
}

func TestSharedViewLifecycle(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	var old *int64
	var bindingExists bool
	_ = c.db.QueryRow(ctx, "select exists(select 1 from b_display_binding where table_name='sys_limitvalue_group')").Scan(&bindingExists)
	if bindingExists {
		if err := c.db.QueryRow(ctx, "select default_layout from b_display_binding where table_name='sys_limitvalue_group'").Scan(&old); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		if bindingExists {
			_, _ = c.db.Exec(ctx, "update b_display_binding set default_layout=$1 where table_name='sys_limitvalue_group'", old)
		} else {
			_, _ = c.db.Exec(ctx, "delete from b_display_binding where table_name='sys_limitvalue_group'")
		}
	})
	var m Model
	c.json("GET", "/meta/sys_limitvalue_group", nil, 200, &m)
	v := m.Layouts[0]
	v.Shared = true
	v.Name = "T共享模板"
	var created map[string]any
	c.json("POST", "/views/sys_limitvalue_group", map[string]any{"view": v, "system_default": true}, 200, &created)
	c.json("POST", "/views/sys_limitvalue_group", map[string]any{"view": v, "mode": "create"}, 409, nil)
	id := fmt.Sprint(created["id"])
	t.Cleanup(func() { _, _ = c.db.Exec(ctx, "delete from xhsky_user_view where -id=$1", id) })
	c.json("GET", "/meta/sys_limitvalue_group", nil, 200, &m)
	if m.DefaultSource != "system" || fmt.Sprint(m.DefaultLayout) != id {
		t.Fatal(m.DefaultSource, m.DefaultLayout, id)
	}
	var saved Layout
	for _, l := range m.Layouts {
		if fmt.Sprint(l.ID) == id {
			saved = l
		}
	}
	if !saved.Shared || saved.Revision == "" {
		t.Fatal("shared template lost marker/revision")
	}
	var binding map[string]any
	c.json("GET", "/b/layouts/sys_limitvalue_group", nil, 200, &binding)
	c.json("PUT", "/b/layouts/sys_limitvalue_group", binding, 200, nil)

	// The shared template query itself enforces tenant scope before metadata pruning.
	var other int64
	username := fmt.Sprintf("t-shared-%d", time.Now().UnixNano())
	if err := c.db.QueryRow(ctx, `insert into xhsky_user(username,display_name,password_hash,sys_client_id,sys_org_id)
 select $1,$1,password_hash,sys_client_id,sys_org_id from xhsky_user where id=1 returning id`, username).Scan(&other); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, "delete from xhsky_session where user_id=$1", other)
		_, _ = c.db.Exec(ctx, "delete from xhsky_default_view where user_id=$1", other)
		_, _ = c.db.Exec(ctx, "delete from xhsky_group_user where user_id=$1", other)
		_, _ = c.db.Exec(ctx, "delete from xhsky_user where id=$1", other)
	})
	request := httptest.NewRequest("GET", "/api/meta/sys_limitvalue_group", nil)
	request = request.WithContext(context.WithValue(request.Context(), userKey, identity{ID: other}))
	visible := &Model{Name: "sys_limitvalue_group"}
	publishFixtureChanges(t, c)
	if err := c.app.personalViews(request, visible); err != nil {
		t.Fatal(err)
	}
	hasShared := false
	for _, layout := range visible.Layouts {
		if fmt.Sprint(layout.ID) == id {
			hasShared = true
		}
	}
	if !hasShared {
		t.Fatal("same tenant shared template missing")
	}
	if _, err := c.db.Exec(ctx, `insert into xhsky_group_user(user_id,group_id)
 select $1,group_id from xhsky_group_user where user_id=1`, other); err != nil {
		t.Fatal(err)
	}
	adminCookie, adminCSRF := c.cookie, c.csrf
	login := c.send("POST", "/login", map[string]any{"username": username, "password": os.Getenv("XHSKY_ADMIN_PASSWORD")})
	if login.Code != 200 {
		t.Fatal(login.Body.String())
	}
	c.cookie = login.Result().Cookies()[0]
	var peer identity
	_ = json.Unmarshal(login.Body.Bytes(), &peer)
	c.csrf = peer.CSRF
	c.json("POST", "/views/sys_limitvalue_group", map[string]any{"default_id": saved.ID}, 200, nil)
	var peerModel Model
	c.json("GET", "/meta/sys_limitvalue_group", nil, 200, &peerModel)
	if peerModel.DefaultLayout != saved.ID || peerModel.DefaultSource != "personal" {
		t.Fatal("peer could not choose shared default")
	}
	for _, layout := range peerModel.Layouts {
		if layout.ID == saved.ID {
			c.json("POST", "/views/sys_limitvalue_group", map[string]any{"mode": "update", "view": layout, "expected": layout.Revision}, 403, nil)
		}
	}
	c.cookie, c.csrf = adminCookie, adminCSRF

	if _, err := c.db.Exec(ctx, "update xhsky_user set sys_client_id=2 where id=$1", other); err != nil {
		t.Fatal(err)
	}
	visible = &Model{Name: "sys_limitvalue_group"}
	publishFixtureChanges(t, c)
	if err := c.app.personalViews(request, visible); err != nil {
		t.Fatal(err)
	}
	for _, layout := range visible.Layouts {
		if fmt.Sprint(layout.ID) == id {
			t.Fatal("shared template crossed tenant")
		}
	}

	saved.Name = "T共享模板修改"
	c.json("POST", "/views/sys_limitvalue_group", map[string]any{"mode": "update", "view": saved, "expected": saved.Revision}, 200, nil)
	c.json("POST", "/views/sys_limitvalue_group", map[string]any{"mode": "update", "view": saved, "expected": saved.Revision}, 409, nil)
	c.json("GET", "/meta/sys_limitvalue_group", nil, 200, &m)
	for _, l := range m.Layouts {
		if fmt.Sprint(l.ID) == id {
			saved = l
		}
	}
	c.json("POST", "/views/sys_limitvalue_group", map[string]any{"mode": "delete", "view": saved, "expected": saved.Revision}, 200, nil)
	c.json("GET", "/meta/sys_limitvalue_group", nil, 200, &m)
	if fmt.Sprint(m.DefaultLayout) == id {
		t.Fatal("deleted shared default retained")
	}
}

func TestFavoriteTargetsAndCreate(t *testing.T) {
	c := newAPITest(t)
	c.json("DELETE", "/favorites/sys_subsystem", nil, 200, nil)
	t.Cleanup(func() { c.json("DELETE", "/favorites/sys_subsystem", nil, 200, nil) })
	menu := map[string]any{"table": "sys_subsystem", "name": "T入口新增", "active": true, "version": 0}
	c.json("POST", "/favorites/manage?kind=menu", menu, 200, nil)
	var entries []favoriteEntry
	c.json("GET", "/favorites/manage?kind=menu", nil, 200, &entries)
	found := false
	for _, e := range entries {
		if e.Table == "sys_subsystem" {
			found = true
			if e.Name != "T入口新增" || e.Created == "" {
				t.Fatal(e)
			}
		}
	}
	if !found {
		t.Fatal("025 create missing")
	}
	for _, target := range []string{"_self", "_blank", "_parent", "_top", "_popup"} {
		body := map[string]any{"name": "T窗口", "link": "https://example.test/local", "target": target, "active": true}
		var result map[string]any
		c.json("POST", "/favorites/manage?kind=link", body, 200, &result)
		c.json("POST", "/favorites/manage?kind=link", map[string]any{"id": result["id"], "version": 1, "delete": true}, 200, nil)
	}
	c.json("POST", "/favorites/manage?kind=link", map[string]any{"name": strings.Repeat("字", 31), "link": "https://example.test", "target": "_self"}, 422, nil)
}

func TestLegacySharedRevision(t *testing.T) {
	c := newAPITest(t)
	var archive []byte
	ctx := context.Background()
	if err := c.db.QueryRow(ctx, "select xhsky_layouts from sys_table where id=10010").Scan(&archive); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = c.db.Exec(ctx, "update sys_table set xhsky_layouts=$1 where id=10010", archive) })
	var m Model
	c.json("GET", "/meta/sys_table", nil, 200, &m)
	var selected Layout
	for _, layout := range m.Layouts {
		if layout.ID > 0 {
			selected = layout
			break
		}
	}
	selected.Name = "T归档共享修改"
	c.json("POST", "/views/sys_table", map[string]any{"mode": "update", "view": selected, "expected": selected.Revision}, 200, nil)
	c.json("POST", "/views/sys_table", map[string]any{"mode": "update", "view": selected, "expected": selected.Revision}, 409, nil)
	var updated []byte
	if err := c.db.QueryRow(ctx, "select xhsky_layouts from sys_table where id=10010").Scan(&updated); err != nil {
		t.Fatal(err)
	}
	var before, after []map[string]json.RawMessage
	_ = json.Unmarshal(archive, &before)
	_ = json.Unmarshal(updated, &after)
	for i, entry := range before {
		if string(entry["id"]) == fmt.Sprint(selected.ID) {
			if !bytes.Equal(entry["source"], after[i]["source"]) {
				t.Fatal("archived source changed")
			}
		}
	}
}
