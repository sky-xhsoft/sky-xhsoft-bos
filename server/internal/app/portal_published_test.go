package app

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"xh-sky/server/internal/listops"
)

func TestHomeWidgetPublishedPortal(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	ctx := context.Background()
	publish := func() { c.json("POST", "/b/publish", map[string]any{}, 200, nil) }
	t.Cleanup(publish)
	var schemaID string
	if err := c.db.QueryRow(ctx, "select id::text from sys_table where lower(name)='sys_listuiconf'").Scan(&schemaID); err != nil {
		t.Fatal(err)
	}
	source := c.create("sys_listuiconf", config("F508-source"))
	c.create("sys_listuiconf", config("F508-excluded"))
	data := c.create("sys_listdataconf", map[string]any{
		"name": "F508-data", "sys_table_id": schemaID, "mainurl": "/object?table=sys_listuiconf&id=@ID@",
		"maintarget": "_self", "columnmasks": "8", "filter": "SYS_LISTUICONF.NAME='F508-source'",
	})
	ui := c.create("sys_listuiconf", map[string]any{"name": "F508-ui", "showtitle": "Y", "liststyle": "UL",
		"columncount": 1, "pagesize": 10, "morestyle": "BAR", "searchbox": "BOTH", "columnlengths": "3"})
	obj := c.create("sys_objuiconf", map[string]any{"name": "F508-object", "tableparamname": "table",
		"pkparamname": "id", "cols": 2, "defaultaction": "VIEW"})
	id := c.create("sys_portal", map[string]any{"name": "F508-portal", "title": "门户测试", "dataconf_id": data,
		"listuiconf_id": ui, "objuiconf_id": obj})
	execSQL(t, c, `insert into sys_directory(id,name,description,sys_tablecategory_id,isactive,url)
 select 945083,'F508_BOUND_PORTAL','已绑定门户',sys_tablecategory_id,'Y','portal:'||$1::text from sys_table where id=150021`, id)
	execSQL(t, c, "insert into b_groupperm(group_id,sys_directory_id,permission) values(1,945083,1)")
	t.Cleanup(func() {
		execSQL(t, c, "delete from b_groupperm where sys_directory_id=945083")
		execSQL(t, c, "delete from sys_directory where id=945083")
	})
	path := "/a/portal/" + id
	c.json("GET", path, nil, 404, nil)
	publish()
	var screen listops.PortalResult
	c.json("GET", path, nil, 200, &screen)
	if screen.ID != id || screen.Total != 1 || screen.Rows[0].ID != source ||
		screen.UI["liststyle"] != "UL" || screen.UI["searchbox"] != "BOTH" || listops.CellText(screen.ObjectUI["cols"]) != "2" {
		t.Fatal(screen)
	}
	type entry struct {
		Table  string
		Target navigationTarget
	}
	var placements []entry
	c.json("GET", "/menu", nil, 200, &placements)
	if !slices.ContainsFunc(placements, func(item entry) bool { return item.Table == "managed:directory:945083" && item.Target.Portal == id }) {
		t.Fatal("published portal directory missing")
	}
	var choices struct {
		Rows []struct {
			ID    int64
			Title string
		}
	}
	checkChoice := func(want bool) {
		t.Helper()
		c.json("GET", "/a/portal", nil, 200, &choices)
		index := slices.IndexFunc(choices.Rows, func(entry struct {
			ID    int64
			Title string
		}) bool {
			return fmt.Sprint(entry.ID) == id
		})
		if (index >= 0) != want || index >= 0 && choices.Rows[index].Title != "门户测试" {
			t.Fatalf("portal %s want visible=%v: %v", id, want, choices)
		}
	}
	checkChoice(true)
	layout := []portalComponent{{Key: "cards", Width: 6, Visible: true}}
	c.json("PUT", path+"/layout", map[string]any{"components": layout, "previous": nil}, 200, nil)
	execSQL(t, c, "update sys_portal set isactive='N' where id=$1", id)
	execSQL(t, c, "update sys_directory set isactive='N' where id=945083")
	c.json("GET", path, nil, 200, nil)
	publish()
	c.json("GET", path, nil, 404, nil)
	checkChoice(false)
	execSQL(t, c, "update sys_portal set isactive='Y' where id=$1", id)
	publish()
	var saved struct{ Personal []portalComponent }
	c.json("GET", path+"/layout", nil, 200, &saved)
	if !slices.Equal(saved.Personal, layout) {
		t.Fatal(saved)
	}
}
