package app

import (
	"context"
	"testing"
)

func TestMenuSubsystemAndActionIcons(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	var alias, tableIcon, subsystemIcon *string
	if err := c.db.QueryRow(ctx, `select aliasname,sys_accordion_img from sys_table where lower(name)='sys_table'`).
		Scan(&alias, &tableIcon); err != nil {
		t.Fatal(err)
	}
	if err := c.db.QueryRow(ctx, "select iconurl from sys_subsystem where id=1").Scan(&subsystemIcon); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		execSQL(t, c, `update sys_table set aliasname=$1,sys_accordion_img=$2 where lower(name)='sys_table'`, alias, tableIcon)
		execSQL(t, c, "update sys_subsystem set iconurl=$1 where id=1", subsystemIcon)
	})
	id := c.create("sys_action", map[string]any{"name": "CFG_A_ICON", "description": "配置图标",
		"displaytype": "listbutton", "actiontype": "url", "scripts": "table:sys_table", "saveobj": "none",
		"sys_table_id": 10010, "priority": 999})
	t.Cleanup(func() { c.json("DELETE", "/data/sys_action/"+id, nil, 200, nil) })
	for _, tc := range []struct {
		name  string
		value any
		want  string
	}{
		{"https", "https://example.com/icon.png", "https://example.com/icon.png"},
		{"http", "http://example.com/icon.png", "http://example.com/icon.png"},
		{"relative", "/images/cfg-a.svg", "/images/cfg-a.svg"},
		{"empty", "", ""}, {"null", nil, ""},
		{"script", "javascript:alert(1)", ""}, {"data", "data:image/png;base64,AAAA", ""},
		{"protocol-relative", "//example.com/icon.png", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			execSQL(t, c, `update sys_table set aliasname='CfgQuick',sys_accordion_img=$1 where lower(name)='sys_table'`, tc.value)
			execSQL(t, c, "update sys_subsystem set iconurl=$1 where id=1", tc.value)
			execSQL(t, c, "update sys_action set iconurl=$1 where id=$2", tc.value, id)
			var menu []struct{ Table, Aliasname, Icon string }
			c.json("GET", "/menu", nil, 200, &menu)
			found := false
			for _, item := range menu {
				if item.Table == "sys_table" {
					found = true
					if item.Aliasname != "CfgQuick" || item.Icon != tc.want {
						t.Fatalf("menu: %+v", item)
					}
				}
			}
			if !found {
				t.Fatal("configured table missing")
			}
			var navigation struct {
				Subsystems []struct {
					ID   int64
					Icon string
				}
			}
			c.json("GET", "/b/navigation", nil, 200, &navigation)
			found = false
			for _, sub := range navigation.Subsystems {
				if sub.ID == 1 {
					found = true
					if sub.Icon != tc.want {
						t.Fatalf("subsystem: %+v", sub)
					}
				}
			}
			if !found {
				t.Fatal("visible subsystem missing")
			}
			var actions []struct{ Name, Icon string }
			c.json("GET", "/b/actions/sys_table", nil, 200, &actions)
			found = false
			for _, action := range actions {
				if action.Name == "CFG_A_ICON" {
					found = true
					if action.Icon != tc.want {
						t.Fatalf("action: %+v", action)
					}
				}
			}
			if !found {
				t.Fatal("configured action missing")
			}
		})
	}
}
