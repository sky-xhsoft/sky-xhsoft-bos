package app

import (
	"context"
	"testing"

	b "xh-sky/server/internal/packagebundle"
)

func TestFavoritePublishedModelAndAdapter(t *testing.T) {
	c := newAPITest(t)
	for _, table := range []string{"mu_favorite", "u_favorite"} {
		var m Model
		c.json("GET", "/meta/"+table, nil, 200, &m)
		if m.SourceKey == "" || m.UI["list-body"] != "t-favorite-list" ||
			m.UI["object-fields"] != "t-favorite-fields" || len(m.Layouts) == 0 ||
			len(m.Layouts[0].Selections) == 0 || len(m.SourceOptions["type"]) != 4 {
			t.Fatalf("favorite form not published: %+v", m)
		}
		var opts []ViewColumn
		c.json("GET", "/views/"+table+"/columns", nil, 200, &opts)
		if len(opts) == 0 {
			t.Fatal("no favorite layout columns")
		}
		// A first screen from any entry point returns the model with its source
		// key; the client adapter reads the rows (VW-03).
		for _, path := range []string{"/data/" + table + "?screen=1", "/data/" + table + "/1?screen=1"} {
			var screen struct {
				Model      Model `json:"model"`
				Controlled bool  `json:"controlled"`
			}
			c.json("GET", path, nil, 200, &screen)
			if !screen.Controlled || screen.Model.SourceKey != m.SourceKey {
				t.Fatalf("%s: %+v", path, screen)
			}
		}
	}
	const menu = "/favorites/manage?kind=menu&form=mu_favorite"
	const link = "/favorites/manage?kind=link&form=u_favorite"
	c.json("GET", "/favorites/manage?kind=link&form=mu_favorite", nil, 422, nil)
	c.json("DELETE", "/favorites/sys_subsystem", nil, 200, nil)
	t.Cleanup(func() { c.json("DELETE", "/favorites/sys_subsystem", nil, 200, nil) })
	c.json("POST", menu, map[string]any{"create": true, "values": map[string]any{
		"table": "sys_subsystem", "name": "表单菜单收藏",
	}}, 200, nil)
	c.json("POST", menu, map[string]any{"table": "sys_subsystem", "version": 1, "values": map[string]any{
		"link": "table:sys_table",
	}}, 422, nil)
	var id struct{ ID int64 }
	c.json("POST", link, map[string]any{"create": true, "values": map[string]any{
		"name": "表单链接收藏", "link": "https://example.test/local",
	}}, 200, &id)
	t.Cleanup(func() {
		_, _ = c.db.Exec(context.Background(), "delete from ad_user_pref where id=$1 and module='t_link_favorite'", id.ID)
	})
	var entries []favoriteEntry
	c.json("GET", link, nil, 200, &entries)
	var found bool
	for _, entry := range entries {
		if entry.ID == id.ID {
			found = true
			if !entry.Active || entry.Public || entry.Target != "_self" {
				t.Fatalf("published defaults were ignored: %+v", entry)
			}
		}
	}
	if !found {
		t.Fatal("new favorite missing")
	}
	patch := map[string]any{"id": id.ID, "version": 1, "values": map[string]any{"name": "改名"}}
	c.json("POST", link, patch, 200, nil)
	c.json("POST", link, patch, 409, nil)
	c.json("POST", link, map[string]any{"id": id.ID, "version": 2, "delete": true}, 200, nil)
}

func TestFavoritePersonalViewCompatibility(t *testing.T) {
	c := newAPITest(t)
	ctx := t.Context()
	var id int64
	err := c.db.QueryRow(ctx, `insert into xhsky_user_view(user_id,table_name,config)
 values(1,'u_favorite','{"name":"旧个人视图","selections":[{"c":"U_FAVORITE.NAME","d":"名称"}],"conditions":[],"orders":[]}')
 returning id`).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = c.db.Exec(context.Background(), "delete from xhsky_default_view where user_id=1 and table_name='u_favorite' and view_id=$1", -id)
		_, _ = c.db.Exec(context.Background(), "delete from xhsky_user_view where id=$1", id)
	})
	c.json("POST", "/views/u_favorite", map[string]any{"default_id": -id}, 200, nil)
	var m Model
	c.json("GET", "/meta/u_favorite", nil, 200, &m)
	for _, layout := range m.Layouts {
		if layout.ID == -id && m.DefaultLayout == -id && layout.Revision != "" &&
			len(layout.Selections) == 1 && layout.Selections[0].Key == "name" {
			return
		}
	}
	t.Fatal("old favorite layout or default key not recovered")
}

func TestFavoriteSourceDraft(t *testing.T) {
	c := newAPITest(t)
	const path = "/forms/188028/data-source"
	var get struct {
		Draft  formSourceDraft `json:"draft"`
		Choice *favoriteOption `json:"registered_source"`
	}
	c.json("GET", path, nil, 200, &get)
	if get.Draft.Key != "favorites.menu" || get.Choice == nil || get.Choice.Value != get.Draft.Key {
		t.Fatalf("wrong draft choice: %+v", get)
	}
	changed := get.Draft
	changed.Key = "favorites.link"
	c.json("PUT", path, changed, 422, nil)
	c.json("PUT", path, get.Draft, 200, nil)
	c.json("PUT", path, get.Draft, 409, nil)
}

func TestFavoritePackageBindingRefs(t *testing.T) {
	c := newAPITest(t)
	request := map[string]any{"manifest": b.Manifest{Key: "f507.favorite", Version: 1, Items: []b.Item{
		{Key: "favorite-list", Type: "ui-binding", Phase: "define", Source: 1, Policy: "preserve"},
	}}, "sources": map[string]int64{"favorite-list": 188100}}
	var manifest b.Manifest
	c.json("POST", "/b/packages/capture", request, 200, &manifest)
	var formKey string
	for _, item := range manifest.Items {
		if item.Type == "base-form" && item.Values["name"] == "u_favorite" {
			formKey = item.Key
		}
	}
	if formKey == "" {
		t.Fatal("missing stable favorite base form")
	}
	for _, item := range manifest.Items {
		if item.Key == "favorite-list" && item.Refs["sys_table_id"] == formKey &&
			item.Values["component_key"] == "t-favorite-list" && item.Values["slot"] == "list-body" {
			return
		}
	}
	t.Fatal("favorite UI binding did not use a portable form reference")
}
