package app

import (
	"context"
	"fmt"
	"testing"
)

func TestFavoriteReorderAtomicVersions(t *testing.T) {
	c := newAPITest(t)
	ids := []int64{}
	for i := 0; i < 2; i++ {
		var created struct {
			ID int64 `json:"id"`
		}
		c.json("POST", "/favorites/manage?kind=link", map[string]any{
			"name": fmt.Sprintf("W排序%d", i), "link": "file:///w.txt", "target": "_popup", "active": true, "order": i,
		}, 200, &created)
		ids = append(ids, created.ID)
	}
	t.Cleanup(func() {
		for _, id := range ids {
			_, _ = c.db.Exec(context.Background(), "delete from ad_user_pref where id=$1", id)
		}
	})
	items := []map[string]any{{"id": ids[0], "version": 1, "order": 1}, {"id": ids[1], "version": 99, "order": 0}}
	body := map[string]any{"kind": "link", "items": items}
	c.json("POST", "/w/favorites/reorder", body, 409, nil)
	var entries []favoriteEntry
	c.json("GET", "/favorites/manage?kind=link", nil, 200, &entries)
	for _, entry := range entries {
		if entry.ID == ids[0] && (entry.Order != 0 || entry.Version != 1) {
			t.Fatal("conflict partially committed", entry)
		}
	}
	items[1]["version"] = 1
	c.json("POST", "/w/favorites/reorder", body, 200, nil)
	c.json("POST", "/w/favorites/reorder", body, 409, nil)
	c.json("GET", "/favorites/manage?kind=link", nil, 200, &entries)
	for _, entry := range entries {
		for i, id := range ids {
			if entry.ID == id && (entry.Order != 1-i || entry.Version != 2 || entry.Target != "_popup" || !entry.Active) {
				t.Fatal("reorder changed favorite semantics", entry)
			}
		}
	}
	// Duplicate ids and a nonowned/missing record cannot alter the preceding row.
	items[0]["version"] = 2
	items[1]["version"] = 2
	items[1]["id"] = ids[0]
	c.json("POST", "/w/favorites/reorder", body, 422, nil)
	items[1]["id"] = -1
	c.json("POST", "/w/favorites/reorder", body, 409, nil)
	c.json("POST", "/w/favorites/reorder", map[string]any{"kind": "unknown", "items": items}, 422, nil)
}

func TestFavoriteReorderOwnershipAndMenu(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	// A different owner's link must not be writable even when its current version is known.
	var other int64
	err := c.db.QueryRow(ctx, `insert into xhsky_user(username,display_name,password_hash,sys_client_id,sys_org_id)
select 'w-order-'||gen_random_uuid(),'W排序隔离',password_hash,sys_client_id,sys_org_id from xhsky_user where id=1 returning id`).Scan(&other)
	if err != nil {
		t.Fatal(err)
	}
	var foreign int64
	err = c.db.QueryRow(ctx, `insert into ad_user_pref(sys_user_id,module,name,value) values($1,'t_link_favorite','w-order',
'{"name":"W其他用户","link":"https://example.test","target":"_blank","active":true,"public":true,"order":7}') returning id`, other).Scan(&foreign)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, "delete from ad_user_pref where sys_user_id=$1", other)
		_, _ = c.db.Exec(ctx, "delete from xhsky_user where id=$1", other)
	})
	c.json("POST", "/w/favorites/reorder", map[string]any{"kind": "link", "items": []map[string]any{
		{"id": foreign, "version": 1, "order": 0},
	}}, 409, nil)
	// Back up only this test's menu key; do not assume an empty shared test database.
	var existed bool
	var saved string
	var savedVersion int64
	_ = c.db.QueryRow(ctx, "select exists(select 1 from xhsky_favorite where user_id=1 and table_name='sys_table')").Scan(&existed)
	_ = c.db.QueryRow(ctx, `select value,version from ad_user_pref where sys_user_id=1
and module='t_menu_favorite' and name='sys_table'`).Scan(&saved, &savedVersion)
	t.Cleanup(func() {
		if !existed {
			_, _ = c.db.Exec(ctx, "delete from xhsky_favorite where user_id=1 and table_name='sys_table'")
		}
		if saved == "" {
			_, _ = c.db.Exec(ctx, "delete from ad_user_pref where sys_user_id=1 and module='t_menu_favorite' and name='sys_table'")
		} else {
			_, _ = c.db.Exec(ctx, "update ad_user_pref set value=$1,version=$2 where sys_user_id=1 and module='t_menu_favorite' and name='sys_table'",
				saved, savedVersion)
		}
	})
	c.json("POST", "/favorites", map[string]any{"table": "sys_table"}, 200, nil)
	c.json("POST", "/w/favorites/reorder", map[string]any{"kind": "menu", "items": []map[string]any{
		{"table": "sys_table", "version": savedVersion, "order": 42},
	}}, 200, nil)
	var entries []favoriteEntry
	c.json("GET", "/favorites/manage?kind=menu", nil, 200, &entries)
	found := false
	for _, entry := range entries {
		if entry.Table == "sys_table" {
			found = true
			if entry.Order != 42 || entry.Version != savedVersion+1 {
				t.Fatal(entry)
			}
		}
	}
	if !found {
		t.Fatal("menu favorite disappeared")
	}
}
