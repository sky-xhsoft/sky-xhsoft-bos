package app

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestFormPrintDraftAndExecution(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	const host = 10010
	const path = "/forms/10010/print-bindings"
	const list = "/a/lists/sys_table/templates"
	tpl := c.create("re_report", map[string]any{"name": "F506 对象", "sys_table_id": host, "reporttype": "O"})
	second := c.create("re_report", map[string]any{"name": "F506 另一对象", "sys_table_id": host, "reporttype": "O"})
	grid := c.create("re_print_template", map[string]any{"name": "F506 输出", "sys_table_id": host, "reporttype": "L", "auto_update": "Y"})
	style := c.create("re_print_template", map[string]any{"name": "F506 横向", "sys_table_id": host, "reporttype": "L", "auto_update": "N", "columns": "name", "orientation": "landscape", "layout_title": "自定义表头"})
	t.Cleanup(func() {
		execSQL(t, c, "delete from sys_form_print_binding where sys_table_id=$1 and template_id=any($2)", host, []int64{number(tpl), number(second), number(grid)})
		publishFixtureChanges(t, c)
	})
	publishMetadata(t, c)
	bind := func(use, family, ref string, priority int, def bool, active string) map[string]any {
		return map[string]any{"use_kind": use, "template_kind": family, "template_id": number(ref), "column_source": "published", "priority": priority, "is_default": def, "isactive": active}
	}
	first := bind("object", "report", tpl, 7, true, "Y")
	c.json("PUT", path, first, 200, nil)
	c.json("PUT", path, bind("object", "report", second, 4, false, "Y"), 200, nil)
	c.json("PUT", path, bind("list", "grid", grid, 1, true, "N"), 200, nil)
	c.json("PUT", path, bind("generate", "grid", grid, 1, false, "N"), 200, nil)
	c.json("PUT", path, bind("child", "report", tpl, 1, false, "Y"), 422, nil)
	get := func() (string, []printTemplateChoice) {
		var out struct {
			Default   string
			Templates []printTemplateChoice
		}
		c.json("GET", "/bc/print/sys_table/templates", nil, 200, &out)
		return out.Default, out.Templates
	}
	publishMetadata(t, c)
	if selected, _ := get(); selected != "t"+tpl {
		t.Fatalf("configured default %s", selected)
	}
	c.json("PUT", "/bc/print/sys_table/preference", map[string]string{"template": "t" + second, "format": "htm"}, 200, nil)
	t.Cleanup(func() {
		execSQL(t, c, "delete from ad_user_pref where sys_user_id=1 and module='sys_table.print' and name in ('template','format')")
	})
	if selected, _ := get(); selected != "t"+second {
		t.Fatal("personal preference", selected)
	}
	var draft struct{ Bindings []map[string]any }
	c.json("GET", path, nil, 200, &draft)
	var disabled map[string]any
	for _, b := range draft.Bindings {
		if number(b["template_id"]) == number(tpl) && b["use_kind"] == "object" {
			disabled = b
		}
	}
	if disabled == nil {
		t.Fatal(draft)
	}
	disabled["isactive"] = "N"
	c.json("PUT", path, disabled, 200, nil)
	c.json("PUT", path, disabled, 409, nil)
	if _, choices := get(); !strings.Contains(fmt.Sprint(choices), "t"+tpl) {
		t.Fatal("draft changed published choices")
	}
	publishMetadata(t, c)
	c.json("POST", "/bc/print/sys_table/preview", map[string]any{"mode": "O", "ids": []string{"10010"}, "template": "t" + tpl}, 422, nil)
	c.json("POST", list, map[string]any{}, 403, nil)
	c.json("POST", "/a/lists/sys_table/print", map[string]any{"query": map[string]any{"scope": "selected", "ids": []string{"10010"}}, "template_id": grid}, 422, nil)
	for _, b := range draft.Bindings {
		if b["use_kind"] == "generate" {
			b["isactive"] = "Y"
			b["style_ref"] = number(style)
			b["column_source"] = "template"
			c.json("PUT", path, b, 200, nil)
		}
	}
	publishMetadata(t, c)
	var out struct{ ID string }
	c.json("POST", list, map[string]any{}, 201, &out)
	if out.ID != grid {
		t.Fatal("expected configured output", out)
	}
	var applied bool
	err := c.db.QueryRow(t.Context(), "select orientation='landscape' and columns='name' and auto_update='N' and layout_title='自定义表头' from re_print_template where id=$1", grid).Scan(&applied)
	if err != nil || !applied {
		t.Fatal("generator did not apply bound style/columns", applied, err)
	}
}

func TestReportNavigationDraftAndTarget(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	host := c.fixtureID("select sys_table_id from sys_form_role where role_key='report.definition'")
	path := fmt.Sprintf("/forms/%d/print-bindings", host)
	var settings struct{ Navigation map[string]any }
	c.json("GET", path, nil, 200, &settings)
	n := settings.Navigation
	if n == nil {
		t.Fatal("missing report navigation")
	}
	original := number(n["subsystem_id"])
	subsystem := c.fixtureID("select id from sys_subsystem where isactive='Y' and id<>$1 order by id limit 1", original)
	t.Cleanup(func() {
		execSQL(t, c, "update sys_report_navigation set subsystem_id=$1,category_mode='template',sort_key='orderno',isactive='Y' where report_form_id=$2", original, host)
		publishMetadata(t, c)
	})
	n["subsystem_id"] = subsystem
	n["category_mode"] = "directory"
	n["sort_key"] = "name"
	c.json("PATCH", path, n, 200, nil)
	c.json("PATCH", path, n, 409, nil)
	template := c.fixtureID("select x.id from re_v_cxtab x join sys_directory d on d.url='report:'||x.id||'?template=1' where x.reporttype='S' and x.isactive='Y' and d.isactive='Y' order by x.id limit 1")
	key := fmt.Sprint("ba_report_", template)
	module := func() int64 {
		var items []map[string]any
		c.json("GET", "/menu", nil, 200, &items)
		for _, item := range items {
			if item["table"] == key {
				return number(item["module"])
			}
		}
		return 0
	}
	if got := module(); got != original {
		t.Fatal("draft affected menu", got)
	}
	publishMetadata(t, c)
	if got := module(); got != subsystem {
		t.Fatal("published module", got)
	}
	c.json("GET", path, nil, 200, &settings)
	settings.Navigation["isactive"] = "N"
	c.json("PATCH", path, settings.Navigation, 200, nil)
	publishMetadata(t, c)
	if got := module(); got != 0 {
		t.Fatal("disabled report visible", got)
	}
	// A separate G8n directory can still grant this individual template.
	deep := fmt.Sprintf("/e/report-query/%d?template=%d", template, template)
	c.json("GET", deep, nil, 200, nil)
	var directories []int64
	if err := c.db.QueryRow(t.Context(), "select array(select id from sys_directory where url='report:'||$1::bigint||'?template=1')", template).Scan(&directories); err != nil {
		t.Fatal(err)
	}
	execSQL(t, c, "update sys_directory set url=null where id=any($1)", directories)
	t.Cleanup(func() {
		execSQL(t, c, "update sys_directory set url='report:'||$1::bigint||'?template=1' where id=any($2)", template, directories)
	})
	publishMetadata(t, c)
	c.json("GET", deep, nil, 403, nil)
}

func TestPublishedPrintStyleAndManualFile(t *testing.T) {
	c := newAPITest(t)
	raw, err := os.ReadFile("../../../docs/examples/jrxml/list-master.jrxml")
	if err != nil {
		t.Fatal(err)
	}
	master := c.create("re_report", map[string]any{"name": "F506 绑定主样式", "reporttype": "O", "ismaster": "Y"})
	printUpload(c, "reports", master, strings.Replace(string(raw), "@TableDescription", "本卡绑定的样式", 1))
	native := c.create("re_report", map[string]any{"name": "F506 原主模板", "reporttype": "O", "ismaster": "Y"})
	printUpload(c, "reports", native, string(raw))
	template := c.create("re_report", map[string]any{"name": "F506 绑定的对象", "sys_table_id": 10010, "reporttype": "O", "master_template_id": native, "auto_update": "Y"})
	t.Cleanup(func() {
		execSQL(t, c, "delete from sys_form_print_binding where sys_table_id=10010 and template_id=$1", template)
		publishFixtureChanges(t, c)
	})
	c.json("PUT", "/forms/10010/print-bindings", map[string]any{
		"use_kind": "object", "template_kind": "report", "template_id": number(template), "style_ref": number(master),
		"column_source": "published", "priority": 1, "isactive": "Y",
	}, 200, nil)
	publishMetadata(t, c)
	input := map[string]any{"ids": []string{"10010"}, "mode": "O", "template": "t" + template, "format": "htm"}
	preview := func(wantStyle bool) {
		t.Helper()
		var result struct{ HTML string }
		c.json("POST", "/bc/print/sys_table/preview", input, 200, &result)
		if strings.Contains(result.HTML, "本卡绑定的样式") != wantStyle {
			t.Fatal("unexpected style in preview", result.HTML)
		}
	}
	preview(true)
	printUpload(c, "reports", template, printTestXML)
	preview(false)
	c.json("POST", "/bc/reports/"+template+"/sync", map[string]any{}, 200, nil)
	preview(true)
}
