package app

import (
	"context"
	"testing"
	"xh-sky/server/internal/security"
)

func TestModuleFieldsActuallyDriveNavigation(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	ctx := context.Background()
	var name string
	var display, icon, link *string
	if err := c.db.QueryRow(ctx, "select name,mdisp,pico,mlink from sys_subsystem where id=1").
		Scan(&name, &display, &icon, &link); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		execSQL(t, c, "update sys_subsystem set name=$1,mdisp=$2,pico=$3,mlink=$4 where id=1", name, display, icon, link)
		publishMetadata(t, c)
	})
	c.json("PATCH", "/data/sys_subsystem/1", map[string]any{"mdisp": "F显示标题", "pico": "/assets/f-download.svg", "mlink": "table:sys_dw_tools"}, 200, nil)
	var nav struct{ Modules []map[string]any }
	c.json("GET", "/b/navigation", nil, 200, &nav)
	check := func(caption, pico, mlink string) {
		t.Helper()
		for _, m := range nav.Modules {
			if number(m["id"]) == 1 {
				if m["name"] != caption || m["icon"] != pico || m["link"] != mlink {
					t.Fatal(m)
				}
				return
			}
		}
		t.Fatal("module missing")
	}
	check(name, "", "")
	var login struct{ Modules []string }
	c.json("GET", "/login/modules", nil, 200, &login)
	if login.Modules[0] != name {
		t.Fatal("login exposed draft caption", login.Modules)
	}
	publishMetadata(t, c)
	c.json("GET", "/b/navigation", nil, 200, &nav)
	check("F显示标题", "/assets/f-download.svg", "table:sys_dw_tools")
	c.json("GET", "/login/modules", nil, 200, &login)
	if login.Modules[0] != "F显示标题" {
		t.Fatal("login missed published caption", login.Modules)
	}
	// A link to another module's table (打印模板 is under 报表分析) is not this module's entry.
	c.json("PATCH", "/data/sys_subsystem/1", map[string]any{"mdisp": "", "pico": "/assets/%2e%2e/api/me", "mlink": "table:ad_cxtab"}, 200, nil)
	publishMetadata(t, c)
	c.json("GET", "/b/navigation", nil, 200, &nav)
	check(name, "", "")
}
func TestMixedActionsCategoryAndEmptyAccordion(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	group := c.create("sys_accordion", map[string]any{"name": "F020-group", "sys_tablecategory_id": 100, "orderno": "25"})
	source := c.create("sys_subsystem", map[string]any{"name": "F020-subsystem"})
	category := c.create("sys_tablecategory", map[string]any{"name": "F020-empty-category", "sys_subsystem_id": source})
	empty := c.create("sys_accordion", map[string]any{"name": "F020-empty", "sys_tablecategory_id": category, "orderno": "1"})
	action := c.create("sys_action", map[string]any{"name": "F020-action", "description": "F020动作", "displaytype": "accord", "actiontype": "url",
		"sys_table_id": 10010, "sys_accordion_id": group, "priority": 5, "saveobj": "none", "scripts": "table:sys_dw_tools"})
	var oldGroup *int64
	var oldOrder *int64
	if err := c.db.QueryRow(ctx, "select sys_accordion_id,orderno from sys_table where id=10010").Scan(&oldGroup, &oldOrder); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		execSQL(t, c, "update sys_table set sys_accordion_id=$1,orderno=$2 where id=10010", oldGroup, oldOrder)
	})
	c.json("PATCH", "/data/sys_table/10010", map[string]any{"sys_accordion_id": group, "orderno": 20}, 200, nil)
	var items []map[string]any
	c.json("GET", "/menu", nil, 200, &items)
	found := false
	for _, item := range items {
		if item["table"] == "f_action_"+action {
			found = true
			if number(item["order"]) != 5 || str(item["accordion_id"]) != group || item["action_table"] != "sys_table" {
				t.Fatal(item)
			}
		}
	}
	if !found {
		t.Fatal("accordion action missing")
	}
	var nav struct{ Accordions []map[string]any }
	c.json("GET", "/b/navigation", nil, 200, &nav)
	found = false
	for _, ac := range nav.Accordions {
		if str(ac["id"]) == empty {
			found = true
			if ac["category"] != "F020-empty-category" || ac["subsystem"] != "F020-subsystem" {
				t.Fatal(ac)
			}
		}
	}
	if !found {
		t.Fatal("empty category disappeared")
	}
	c.json("PATCH", "/data/sys_action/"+action, map[string]any{"filter": "{\"kind\":\"false\"}"}, 200, nil)
	c.json("GET", "/menu", nil, 200, &items)
	for _, item := range items {
		if item["table"] == "f_action_"+action {
			t.Fatal("row-filtered action exposed without context")
		}
	}
}
func TestCertificateOriginalWriteGateAndNoExecution(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	t.Setenv("XHSKY_CUSTOMER_CERT_FILE", "")
	var info map[string]any
	c.json("GET", "/f/certificate", nil, 200, &info)
	if info["status"] != "not_connected" || info["customer"] != "" || info["serial"] != "" {
		t.Fatal(info)
	}
	var items []map[string]any
	c.json("GET", "/menu", nil, 200, &items)
	found := false
	for _, item := range items {
		if item["table"] == "f_action_160048" {
			found = true
			if item["category"] != "系统设置" {
				t.Fatal(item)
			}
		}
	}
	if !found {
		t.Fatal("certificate not at original action placement")
	}
	var oldFilter *string
	if err := c.db.QueryRow(ctx, "select filter from sys_action where id=160048").Scan(&oldFilter); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { execSQL(t, c, "update sys_action set filter=$1 where id=160048", oldFilter) })
	c.json("PATCH", "/data/sys_action/160048", map[string]any{"filter": "{\"kind\":\"false\"}"}, 200, nil)
	c.json("GET", "/f/certificate", nil, 403, nil)
	execSQL(t, c, "update sys_action set filter=$1 where id=160048", oldFilter)
	decision, err := (security.Service{DB: c.db}).Authorize(ctx, security.Subject{UserID: 1}, security.Resource{Table: "sys_v_param"}, security.Modify)
	if err != nil {
		t.Fatal(err)
	}
	var permission *int64
	if err = c.db.QueryRow(ctx, "select (select permission from b_groupperm where group_id=1 and sys_directory_id=$1)", decision.DirectoryID).
		Scan(&permission); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if permission == nil {
			execSQL(t, c, "delete from b_groupperm where group_id=1 and sys_directory_id=$1", decision.DirectoryID)
		} else {
			execSQL(t, c, "update b_groupperm set permission=$1 where group_id=1 and sys_directory_id=$2", *permission, decision.DirectoryID)
		}
	})
	execSQL(t, c, `insert into b_groupperm(group_id,sys_directory_id,permission) values(1,$1,1)
 on conflict(group_id,sys_directory_id) do update set permission=1`, decision.DirectoryID)
	c.json("GET", "/f/certificate", nil, 403, nil)
	c.json("GET", "/menu", nil, 200, &items)
	for _, item := range items {
		if item["table"] == "f_action_160048" {
			t.Fatal("read grant exposed WRITE-gated certificate")
		}
	}
	c.json("POST", "/f/certificate", map[string]any{}, 405, nil)
}

func TestSubsystemNavigationAndCategoryPermissions(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	var modules struct {
		Modules []struct {
			ID   int64
			Name string
		}
	}
	c.json("GET", "/b/navigation", nil, 200, &modules)
	crm := c.crmItem("crm")
	wantIDs := []int64{1, 3, crm}
	if len(modules.Modules) != len(wantIDs) {
		t.Fatal(modules)
	}
	for i, m := range modules.Modules {
		if m.ID != wantIDs[i] {
			t.Fatal(modules)
		}
	}
	c.json("GET", "/meta/ad_sysmodel", nil, 404, nil)
	c.json("GET", "/data/sys_tablecategory/120002", nil, 404, nil)
	c.json("GET", "/data/sys_tablecategory/170901", nil, 404, nil)
	c.json("GET", "/data/sys_tablecategory/170900", nil, 404, nil)
	for _, target := range []struct {
		table     string
		directory int64
		category  int64
	}{
		{"sys_option", 120409, 150099},
		{"re_query", 170912, 159},
		{"re_print_template", 150219, 159},
		{"re_report", 172001, 159},
	} {
		var category int64
		if err := c.db.QueryRow(ctx, "select sys_tablecategory_id from sys_directory where id=$1", target.directory).Scan(&category); err != nil ||
			category != target.category {
			t.Fatal(target, category, err)
		}
		decision, err := (security.Service{DB: c.db}).Authorize(ctx, security.Subject{UserID: 1},
			security.Resource{Table: target.table}, security.Query)
		if err != nil || decision.DirectoryID != target.directory {
			t.Fatal(target, decision, err)
		}
		c.json("GET", "/data/"+target.table, nil, 200, nil)
	}

	// The stored subsystem restriction applies even when the report shell would otherwise be visible.
	var old *string
	if err := c.db.QueryRow(ctx, "select subsystems from xhsky_user where id=1").Scan(&old); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { execSQL(t, c, "update xhsky_user set subsystems=$1 where id=1", old) })
	execSQL(t, c, "update xhsky_user set subsystems='客户关系' where id=1")
	c.json("GET", "/b/navigation", nil, 200, &modules)
	if len(modules.Modules) != 1 || modules.Modules[0].ID != crm {
		t.Fatal("restricted subject sees another subsystem", modules)
	}
}
