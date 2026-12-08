package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"xh-sky/server/internal/report"
)

func TestReportTemplatesRetired(t *testing.T) {
	c := newAPITest(t)
	var templates, categories, dims int
	var installer bool
	if err := c.db.QueryRow(context.Background(), `select (select count(*) from re_v_cxtab where re_cxtab_category_id not in(select id from re_v_cxtab_category where name='客户关系分析')),
  (select count(*) from re_v_cxtab_category where name<>'客户关系分析'),
  (select count(*) from re_cxtab_dimension where re_cxtab_id not in(select id from re_v_cxtab where re_cxtab_category_id=(select id from re_v_cxtab_category where name='客户关系分析'))),
  to_regprocedure('xhsky_legacy.cx2_report_analysis()') is not null`).Scan(&templates, &categories, &dims, &installer); err != nil {
		t.Fatal(err)
	}
	if templates != 0 || categories != 0 || dims != 0 || installer {
		t.Fatalf("report templates must stay retired: %d %d %d %t", templates, categories, dims, installer)
	}
}

func TestReportNavigationAfterMaintenanceCategoryMoves(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	category := c.fixtureID("select id from re_v_cxtab_category where name='客户关系分析'")
	rows, err := c.db.Query(t.Context(), "select id from re_v_cxtab where re_cxtab_category_id=$1 and isactive='Y' and reporttype='S' order by orderno nulls last,id", category)
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	var keys []string
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		ids = append(ids, id)
		keys = append(keys, "ba_report_"+str(id))
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(ids) != 5 {
		t.Fatal("CRM report fixtures", keys)
	}
	t.Cleanup(func() {
		execSQL(t, c, "update sys_tablecategory set sys_subsystem_id=3 where id=159")
		execSQL(t, c, "update re_v_cxtab set isactive='Y' where id=any($1)", ids)
		execSQL(t, c, "update sys_directory d set url='report:'||t.id||'?template=1' from re_v_cxtab t where t.id=any($1) and d.name='CRM '||t.name", ids)
		publishMetadata(t, c)
	})
	execSQL(t, c, "update sys_tablecategory set sys_subsystem_id=1 where id=159")
	publishMetadata(t, c)
	var categoryCount int
	if err := c.db.QueryRow(context.Background(), `select count(*) from xhsky_meta_runtime.sys_tablecategory
 where sys_subsystem_id=3`).Scan(&categoryCount); err != nil || categoryCount != 0 {
		t.Fatalf("report subsystem must have no table categories after the move: %d, %v", categoryCount, err)
	}

	checkMenu := func(wantReports bool) {
		t.Helper()
		var menu []struct {
			ID       int    `json:"subsystem_id"`
			Module   int    `json:"module"`
			Name     string `json:"subsystem"`
			Category int    `json:"category_id"`
			Group    string `json:"category"`
			Table    string `json:"table"`
		}
		c.json("GET", "/menu", nil, 200, &menu)
		forms, runs := []string{}, []string{}
		for _, item := range menu {
			if isBAReportMenuForm(item.Table) {
				if item.ID != 1 || item.Module != 1 || item.Name != "系统管理" ||
					item.Category != 159 || item.Group != "报表分析" {
					t.Errorf("maintenance menu did not follow its table category: %+v", item)
				}
				forms = append(forms, item.Table)
			}
			if item.ID == 3 || strings.HasPrefix(item.Table, "ba_report_") {
				if item.ID != 3 || item.Module != 3 || item.Name != "报表分析" ||
					int64(item.Category) != 1700000000+category || item.Group != "客户关系分析" {
					t.Errorf("wrong report subsystem or report category: %+v", item)
				}
				runs = append(runs, item.Table)
			}
		}
		if !slices.Equal(forms, []string{reportCategory, reportTemplate, "re_cxtab_dimension", "re_cxtab_fact"}) {
			t.Errorf("wrong maintenance menu: %v", forms)
		}
		var want []string
		if wantReports {
			want = keys
		}
		if !slices.Equal(runs, want) {
			t.Errorf("report menu got %v, want %v", runs, want)
		}
	}
	checkNavigation := func(wantReports bool) {
		t.Helper()
		type entry struct {
			ID   int
			Name string
		}
		var navigation struct {
			Modules, Subsystems []entry
		}
		c.json("GET", "/b/navigation", nil, 200, &navigation)
		for _, entries := range [][]entry{navigation.Modules, navigation.Subsystems} {
			if !slices.Contains(entries, entry{1, "系统管理"}) ||
				slices.Contains(entries, entry{3, "报表分析"}) != wantReports {
				t.Errorf("wrong navigation: %+v, want report subsystem %t", entries, wantReports)
			}
		}
	}
	checkMenu(true)
	checkNavigation(true)
	execSQL(t, c, "update sys_directory set url=null where url in (select 'report:'||id||'?template=1' from unnest($1::bigint[]) id)", ids)
	execSQL(t, c, "update re_v_cxtab set isactive='N' where id=any($1)", ids)
	publishMetadata(t, c)
	checkMenu(false)
	checkNavigation(false)
}

func TestReportPublicationAndMenu(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	ctx := context.Background()
	fact := c.create(reportCategory, map[string]any{"name": "CX2事实行", "orderno": 7})
	category := c.create(reportCategory, map[string]any{"name": "CX2发布类别"})
	id := c.create(reportTemplate, map[string]any{
		"name": "CX2发布隔离", "re_cxtab_category_id": category, "sys_table_id": 170000,
		"sys_processqueue_id": 120250,
	})
	t.Cleanup(func() {
		for _, table := range []string{"re_cxtab_dimension", "re_cxtab_fact"} {
			if _, err := c.db.Exec(ctx, "delete from "+table+" where re_cxtab_id=$1", id); err != nil {
				t.Error(err)
			}
		}
	})
	menuKey := "ba_report_" + id
	path := "/e/config/templates/" + id
	menuHasReport := func(want bool) {
		t.Helper()
		body := c.send("GET", "/menu", nil)
		if body.Code != 200 || strings.Contains(body.Body.String(), menuKey) != want {
			t.Fatalf("expected menu visibility %t: %d %s", want, body.Code, body.Body.String())
		}
	}
	var draft report.DefinitionView
	c.json("GET", path+"/definition", nil, 200, &draft)
	c.json("PUT", path+"/definition", report.Definition{
		Revision: draft.Revision, RowTotals: true,
		Dimensions: []report.Dimension{
			{ColumnLink: "RE_V_CXTAB_CATEGORY.NAME", Description: "名称", Position: "V", HideHTML: "N", Active: "Y"},
		},
		Facts: []report.Fact{
			{ColumnID: 170005, Description: "序号合计", Function: "SUM", ValueName: "TOTAL", Active: "Y"},
		},
		Filters: []report.Filter{
			{Field: "RE_V_CXTAB_CATEGORY.NAME", Op: "eq", Values: []string{"CX2事实行"}},
		},
	}, 200, nil)
	menuHasReport(false)
	c.json("GET", path+"/definition?published=1", nil, 403, nil)
	publishMetadata(t, c)
	menuHasReport(true)
	c.json("POST", "/favorites", map[string]any{"table": menuKey}, 200, nil)
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, "delete from xhsky_favorite where user_id=1 and table_name=$1", menuKey)
	})
	var view report.DefinitionView
	c.json("GET", path+"/definition?published=1", nil, 200, &view)
	run := func(want string) {
		t.Helper()
		var result report.Result
		c.json("POST", path+"/run", report.RunInput{Revision: view.Revision}, 200, &result)
		if result.SourceRows != 1 || len(result.Rows) != 2 || result.Rows[1]["f0"] != want {
			t.Fatalf("published total is not %s: %+v", want, result)
		}
	}
	run("7")
	c.json("PATCH", "/data/"+reportCategory+"/"+fact, map[string]any{"orderno": 9}, 200, nil)
	run("7")
	publishMetadata(t, c)
	run("9")
	for _, change := range []map[string]any{{"isactive": "N"}, {"isactive": "Y", "reporttype": "P"}} {
		c.json("PATCH", "/data/"+reportTemplate+"/"+id, change, 200, nil)
		publishMetadata(t, c)
		menuHasReport(false)
		if body := c.send("GET", "/favorites", nil); body.Code != 200 || strings.Contains(body.Body.String(), menuKey) {
			t.Fatal("ineligible template in favorites", body.Code, body.Body.String())
		}
		c.json("POST", "/favorites", map[string]any{"table": menuKey}, 403, nil)
		c.json("GET", path+"/definition?published=1", nil, 200, &view)
		c.json("POST", path+"/run", report.RunInput{Revision: view.Revision}, 422, nil)
	}
}

func TestReportMenuAndDictionary(t *testing.T) {
	c := newAPITest(t)
	var menu []struct {
		Category int    `json:"category_id"`
		Table    string `json:"table"`
		Label    string `json:"label"`
		Order    int    `json:"order"`
	}
	c.json("GET", "/menu", nil, 200, &menu)
	var main []string
	var order []int
	counts := map[string]int{}
	for _, item := range menu {
		if isBAReportMenuForm(item.Table) {
			counts[item.Table]++
		}
		switch item.Category {
		case 159:
			main = append(main, item.Label)
			order = append(order, item.Order)
		case 170900, 178900:
			t.Fatal("旧报表入口仍存在", item)
		}
	}
	if strings.Join(main, "/") != "报表类别/报表模板/维度定义/度量定义/多维查询/表格套打模板/自动打印模板" ||
		!slices.Equal(order, []int{60, 70, 120, 130, 140, 150, 160}) {
		t.Fatalf("report menu order: %v %v", main, order)
	}
	for _, name := range []string{reportCategory, reportTemplate, "re_cxtab_dimension", "re_cxtab_fact"} {
		if counts[name] != 1 {
			t.Fatalf("%s appears %d times", name, counts[name])
		}
	}
	for _, entry := range []struct {
		name   string
		fields int
		keys   []string
	}{
		{reportCategory, 14, []string{"ba_separator"}},
		{reportTemplate, 36, []string{"ba_assign_owner", "ba_define", "ba_recognize", "ba_plan", "ba_copy", "ba_preprocess", "ba_separator", "ba_logs"}},
		{"re_cxtab_dimension", 17, []string{"ba_separator", "ba_logs"}},
		{"re_cxtab_fact", 19, []string{"ba_separator", "ba_logs"}},
		{"re_cxtab_jpara", 18, []string{"ba_logs"}},
		{"re_cxtab_reftable", 11, []string{"ba_logs"}},
		{"re_cxtab_dexp", 11, []string{"ba_logs"}},
		{"re_cxtab_sql", 11, []string{"ba_logs"}},
	} {
		var model Model
		c.json("GET", "/meta/"+entry.name, nil, 200, &model)
		count := 0
		for _, f := range model.Fields {
			if f.ID != 0 {
				count++
			}
		}
		if count != entry.fields {
			t.Errorf("%s enabled columns: got %d, expected %d", entry.name, count, entry.fields)
		}
		for _, key := range entry.keys {
			if f := model.field(key); f == nil || f.Physical || f.Modifiable || f.Expr != "" {
				t.Errorf("%s.%s expected presentation-only field, got %+v", entry.name, key, f)
			}
		}
		if entry.name == reportCategory || entry.name == reportTemplate || reportDesignerChild(entry.name) {
			if len(model.Layouts) == 0 || model.Layouts[0].Defaults["isactive"] != "Y" {
				t.Errorf("%s: expected available rows in the default view", entry.name)
			}
		}
		if entry.name == reportCategory && len(model.Tabs) != 0 {
			t.Errorf("category tabs: %+v", model.Tabs)
		}
		if entry.name == reportTemplate {
			var tabs []string
			for _, tab := range model.Tabs {
				tabs = append(tabs, tab.Table)
				if (tab.Table == "re_cxtab_sql" || tab.Table == "re_cxtab_dexp") && (tab.Assoc != "1" || tab.Inline != "N") {
					t.Errorf("generated package relation: %+v", tab)
				}
			}
			if !slices.Equal(tabs, []string{"re_cxtab_jpara", "re_cxtab_reftable", "re_cxtab_sql", "re_cxtab_dexp"}) {
				t.Errorf("template tabs: %v", tabs)
			}
			if f := model.field("pre_procedure"); f == nil || f.Modifiable || bit(f.Mask, 1) || !f.ShowComments {
				t.Errorf("preprocessing archive: %+v", f)
			}
		}
	}
}

func TestStandaloneDefinitionSaves(t *testing.T) {
	c, id, _ := reportFixture(t)
	dimTable, factTable := "re_cxtab_dimension", "re_cxtab_fact"
	c.json("POST", "/data/"+dimTable, map[string]any{"re_cxtab_id": id, "columnlink": "SYS_USERS.ID"}, 422, nil)
	dim := c.create(dimTable, map[string]any{"re_cxtab_id": id, "columnlink": "name", "description": "来源名称"})
	c.json("POST", "/data/"+dimTable, map[string]any{"re_cxtab_id": id, "columnlink": "SYS_TABLE.NAME"}, 422, nil)
	c.json("PATCH", "/data/"+dimTable+"/"+dim, map[string]any{"position_": "H"}, 422, nil)

	values := map[string]any{"re_cxtab_id": id, "description": "来源序号", "function_": "SUM"}
	values["sys_column_id"] = 121 // SYS_TABLE.NAME is text.
	c.json("POST", "/data/"+factTable, values, 422, nil)
	var sourceColumn int64
	if err := c.db.QueryRow(context.Background(), `select id from sys_column
 where sys_table_id=10010 and dbname='ORDERNO'`).Scan(&sourceColumn); err != nil {
		t.Fatal(err)
	}
	values["sys_column_id"] = sourceColumn
	values["userfact"] = "unsupported sql"
	c.json("POST", "/data/"+factTable, values, 422, nil)
	delete(values, "userfact")
	c.create(factTable, values)

	var definition report.DefinitionView
	c.json("GET", "/e/config/templates/"+id+"/definition", nil, 200, &definition)
	if len(definition.Dimensions) != 1 || definition.Dimensions[0].ColumnLink != "SYS_TABLE.NAME" ||
		definition.Dimensions[0].Position != "V" || definition.Dimensions[0].Order != 10 ||
		len(definition.Facts) != 1 || definition.Facts[0].ValueName != "MEASURE_1" || definition.Facts[0].Order != 10 {
		t.Fatalf("standalone definition: %+v", definition)
	}
	var copy struct {
		ID   int64
		Name string
	}
	c.json("POST", "/e/config/templates/"+id+"/actions/copy",
		map[string]any{"revision": definition.Revision}, 200, &copy)
	t.Cleanup(func() {
		for _, table := range []string{dimTable, factTable} {
			if _, err := c.db.Exec(context.Background(), "delete from "+table+" where re_cxtab_id=$1", copy.ID); err != nil {
				t.Error(err)
			}
		}
		if _, err := c.db.Exec(context.Background(), "delete from re_v_cxtab where id=$1", copy.ID); err != nil {
			t.Error(err)
		}
	})
	if copy.Name != definition.Name+"#1" || copy.ID <= 0 {
		t.Fatalf("automatic copy name: %+v", copy)
	}
	var copied report.DefinitionView
	c.json("GET", fmt.Sprintf("/e/config/templates/%d/definition", copy.ID), nil, 200, &copied)
	if !slices.Equal(copied.Dimensions, definition.Dimensions) || !slices.Equal(copied.Facts, definition.Facts) {
		t.Fatal("quick copy lost definition fields")
	}
}

func isBAReportMenuForm(table string) bool {
	switch table {
	case reportCategory, reportTemplate, "re_cxtab_dimension", "re_cxtab_fact":
		return true
	}
	return false
}
