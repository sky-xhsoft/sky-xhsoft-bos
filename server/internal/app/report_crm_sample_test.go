package app

import (
	"context"
	"strings"
	"testing"

	"xh-sky/server/internal/report"
	"xh-sky/server/internal/security"
	"xh-sky/server/internal/store"
)

func TestCRMReportRuntime(t *testing.T) {
	c := newAPITest(t)
	reportExportGrant(t, c)
	c.manualPublication = true
	menu := c.send("GET", "/menu", nil).Body.String()
	for _, name := range []string{"销售漏斗", "客户分布"} {
		id := c.crmReport(name)
		if !strings.Contains(menu, "ba_report_"+str(id)) {
			t.Fatal("missing report menu", name)
		}
		path := "/e/config/templates/" + str(id)
		var view report.DefinitionView
		c.json("GET", path+"/definition?published=1", nil, 200, &view)
		input := report.RunInput{Revision: view.Revision}
		var result report.Result
		c.json("POST", path+"/run", input, 200, &result)
		source := "crm_opportunity"
		if name == "客户分布" {
			source = "crm_account"
		}
		var count int64
		if err := c.db.QueryRow(t.Context(), "select count(*) from "+source+" where isactive='Y'").Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count < 1 || result.SourceRows != count || len(result.Rows) == 0 {
			t.Fatalf("report %s got %+v, expected %d source rows", name, result, count)
		}
		input.Format = "csv"
		export := c.send("POST", path+"/export", input)
		if export.Code != 200 || !strings.Contains(export.Body.String(), result.Columns[0].Label) {
			t.Fatalf("export %s: HTTP %d %s", name, export.Code, export.Body.String())
		}
	}
}

func TestReportMenuKeepsDirectoryGrants(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	preserveBAAdminGrants(t, c, 170910, 170911)
	var old *string
	if err := c.db.QueryRow(ctx, "select subsystems from xhsky_user where id=1").Scan(&old); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { execSQL(t, c, "update xhsky_user set subsystems=$1 where id=1", old) })
	execSQL(t, c, "update xhsky_user set subsystems='系统管理' where id=1")
	execSQL(t, c, `insert into b_groupperm(group_id,sys_directory_id,permission,sqlfilter) values
 (1,170910,1,'{"kind":"predicate","field":"name","op":"eq","values":["客户关系分析"]}'),
 (1,170911,0,'{"kind":"true"}')
 on conflict(group_id,sys_directory_id) do update set permission=excluded.permission,sqlfilter=excluded.sqlfilter`)
	var menu []struct {
		Category int    `json:"category_id"`
		Table    string `json:"table"`
	}
	c.json("GET", "/menu", nil, 200, &menu)
	var forms []string
	for _, item := range menu {
		if item.Category == 159 {
			forms = append(forms, item.Table)
		}
		if strings.HasPrefix(item.Table, "ba_report_") {
			t.Fatal("system-only scope gained access to report runtime", item)
		}
	}
	if strings.Join(forms, "/") != reportCategory {
		t.Fatalf("former directory grants should show one category entry under 159: %v", forms)
	}
	c.json("GET", "/data/re_v_cxtab_category/"+str(c.fixtureID("select id from re_v_cxtab_category where name='客户关系分析'")), nil, 200, nil)
	c.json("PATCH", "/data/re_v_cxtab_category/"+str(c.fixtureID("select id from re_v_cxtab_category where name='客户关系分析'")), map[string]any{"description": "forbidden"}, 403, nil)
	c.json("GET", "/data/re_v_cxtab/"+str(c.crmReport("销售漏斗")), nil, 403, nil)
}

func TestPrintScopesAndPublication(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	const base = "/bc/print/q4_test_fields"
	table := 974000
	category := c.fixtureID("select id from re_v_cxtab_category where name='客户关系分析'")
	template := func(name, kind string) string {
		id := c.create(reportTemplate, map[string]any{"name": name, "sys_table_id": table, "reporttype": kind, "re_cxtab_category_id": category, "sys_processqueue_id": 120250})
		printUpload(c, "templates", id, printTestXML)
		return "ba" + id
	}
	object := template("边界对象打印", "P")
	list := template("边界列表打印", "L")
	publishMetadata(t, c)
	var model Model
	c.json("GET", "/meta/q4_test_fields", nil, 200, &model)
	if !model.ListPrint {
		t.Fatal("missing authorized list print capability")
	}
	var choices struct {
		Default   string
		Templates []printTemplateChoice
	}
	c.json("GET", base+"/templates?mode=L", nil, 200, &choices)
	if choices.Default != list || len(choices.Templates) != 1 {
		t.Fatal(choices)
	}
	var preview struct {
		HTML, Template string
		Rows           int
	}
	input := map[string]any{"mode": "O", "template": object, "ids": []string{"974201"}}
	c.json("POST", base+"/preview", input, 200, &preview)
	for _, content := range []string{"字段甲"} {
		if !strings.Contains(preview.HTML, content) {
			t.Fatalf("对象打印缺少 %q", content)
		}
	}
	input = map[string]any{"mode": "L", "template": list, "ids": []string{"974202"}}
	c.json("POST", base+"/preview", input, 200, &preview)
	if preview.Rows != 1 || !strings.Contains(preview.HTML, "字段乙") || strings.Contains(preview.HTML, "字段甲") {
		t.Fatal("选中打印应只包含字段乙")
	}
	delete(input, "ids")
	input["query"] = map[string]any{"filter": map[string]any{"name": "字段甲"}, "sort": "id", "direction": "desc"}
	c.json("POST", base+"/preview", input, 200, &preview)
	if preview.Rows != 1 || !strings.Contains(preview.HTML, "字段甲") {
		t.Fatal("当前查询未应用名称条件")
	}
	input["query"] = map[string]any{"sort": "id", "direction": "desc"}
	c.json("POST", base+"/preview", input, 200, &preview)
	if preview.Rows < 2 || strings.Index(preview.HTML, "字段乙") >= strings.Index(preview.HTML, "字段甲") {
		t.Fatal("当前查询未应用降序")
	}
	input["template"] = object
	c.json("POST", base+"/preview", input, 422, nil)
	input["template"] = list
	ctx := context.Background()
	if _, err := c.db.Exec(ctx, "update b_groupperm set permission=3 where group_id=1 and sys_directory_id=974020"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, "update b_groupperm set permission=31 where group_id=1 and sys_directory_id=974020")
	})
	c.json("GET", base+"/templates?mode=L", nil, 403, nil)
	model = Model{}
	c.json("GET", "/meta/q4_test_fields", nil, 200, &model)
	if model.ListPrint {
		t.Fatal("list print capability survived export revocation")
	}
	c.json("POST", base+"/preview", input, 403, nil)
	c.json("POST", base+"/preview", map[string]any{"mode": "O", "template": object, "ids": []string{"974201"}}, 200, nil)
	c.json("PUT", "/bc/templates/"+str(c.crmReport("销售漏斗"))+"/file", map[string]any{"filename": "stats.jrxml", "content": printTestXML}, 422, nil)

	id := c.create(reportTemplate, map[string]any{"name": "CX14 草稿打印", "sys_table_id": table, "reporttype": "P",
		"re_cxtab_category_id": category, "sys_processqueue_id": 120250})
	printUpload(c, "templates", id, printTestXML)
	input = map[string]any{"mode": "O", "template": "ba" + id, "ids": []string{"974201"}}
	c.json("POST", base+"/preview", input, 422, nil)
	c.json("POST", "/b/commands/RELOAD_SCHEMA", map[string]any{"confirmed": true}, 200, nil)
	c.json("POST", base+"/preview", input, 200, nil)
}

func TestDeletedSeedsStayDeleted(t *testing.T) {
	c := newAPITest(t)
	t.Chdir("../..")
	c.manualPublication = true
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := c.db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	reportID := c.crmReport("销售漏斗")
	var oldDescription *string
	if err := c.db.QueryRow(ctx, "select description from re_v_cxtab where id=$1", reportID).Scan(&oldDescription); err != nil {
		t.Fatal(err)
	}
	// System options now belong to 1013. Save the rows removed by this test
	// so cleanup can restore them without relying on the transitional seed.
	var group, values []byte
	if err := c.db.QueryRow(ctx, `select to_jsonb(g),
        (select jsonb_agg(v) from sys_limitvalue v where v.sys_limitvalue_group_id=g.id or v.id=170805001)
        from sys_limitvalue_group g where id=172901`).Scan(&group, &values); err != nil {
		t.Fatal(err)
	}
	const deleted = "(relation_name,record_id) IN (('sys_limitvalue_group',172901),('sys_limitvalue',172901001))"
	t.Cleanup(func() {
		tx, err := security.BeginPublication(ctx, c.db)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		exec := func(sql string, args ...any) {
			t.Helper()
			if _, err := tx.Exec(ctx, sql, args...); err != nil {
				t.Fatal(err)
			}
		}
		exec("delete from xhsky_legacy.seed_tombstone where " + deleted)
		exec("insert into sys_limitvalue_group select * from jsonb_populate_record(null::sys_limitvalue_group,$1) on conflict do nothing", group)
		exec("insert into sys_limitvalue select * from jsonb_populate_recordset(null::sys_limitvalue,$1) on conflict do nothing", values)
		exec("update re_v_cxtab set description=$1 where id=$2", oldDescription, reportID)
		publishTestMetadata(t, tx)
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	})
	c.json("DELETE", "/data/sys_limitvalue_group/172901", nil, 200, nil)
	c.json("PATCH", "/data/re_v_cxtab/"+str(reportID), map[string]any{"description": "用户已编辑漏斗"}, 200, nil)
	// The migrated system option stays absent even without a UI tombstone.
	exec("delete from sys_limitvalue where id=170805001")
	c.json("POST", "/b/commands/RELOAD_SCHEMA", map[string]any{"confirmed": true}, 200, nil)
	if err := store.Migrate(ctx, c.db); err != nil {
		t.Fatal(err)
	}
	for round := 1; round <= 2; round++ {
		if err := store.Install(ctx, c.db); err != nil {
			t.Fatal(err)
		}
		var absent, editKept bool
		if err := c.db.QueryRow(ctx, `select
 not exists(select 1 from sys_limitvalue_group where id=172901)
 and not exists(select 1 from sys_limitvalue where sys_limitvalue_group_id=172901 or id=170805001)
 and not exists(select 1 from xhsky_meta_runtime.sys_limitvalue_group where id=172901),
 exists(select 1 from xhsky_meta_runtime.re_v_cxtab where id=$1 and description='用户已编辑漏斗')`, reportID).
			Scan(&absent, &editKept); err != nil || !absent || !editKept {
			t.Fatalf("seed 第 %d 次: 删除保持=%t 修改保留=%t 错误=%v", round, absent, editKept, err)
		}
	}
}
