package app

import (
	"context"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"xh-sky/server/internal/listops"

	"xh-sky/server/internal/report"
)

func TestRuntimeTotalsFiltersAndExports(t *testing.T) {
	c, id, v := reportFixture(t)
	reportExportGrant(t, c)
	// Real metadata records provide an isolated, deterministic fact set.
	ids := []string{}
	for i := 1; i <= 4; i++ {
		ids = append(ids,
			c.create(reportCategory,
				map[string]any{"name": fmt.Sprintf("BA事实%d",
					i),
					"description": []string{"东",
						"东",
						"西",
						"西"}[i-1],
					"orderno": i}))
	}
	c.json("PATCH", "/data/"+reportTemplate+"/"+id, map[string]any{"sys_table_id": 170000}, 200, nil)
	path := "/e/config/templates/" + id
	c.json("GET", path+"/definition", nil, 200, &v)
	var amount int64
	for _, f := range v.Fields {
		if f.Key == "orderno" {
			amount = f.ID
		}
	}
	d := report.Definition{Revision: v.Revision, RowTotals: true, ColumnTotals: true, Dimensions: []report.Dimension{
		{ColumnLink: "RE_V_CXTAB_CATEGORY.DESCRIPTION", Description: "区域", Position: "V", HideHTML: "N", Active: "Y"},
		{ColumnLink: "RE_V_CXTAB_CATEGORY.NAME", Description: "条目", Position: "H", HideHTML: "N", Active: "Y"},
	},
		Facts: []report.Fact{},
		Filters: []report.Filter{{Field: "RE_V_CXTAB_CATEGORY.NAME",
			Op: "in",
			Values: []string{"BA事实1",
				"BA事实2",
				"BA事实3",
				"BA事实4"}}}}
	for _, fn := range []string{"SUM", "AVG", "COUNT", "VAR", "STDEV", "MEDIAN"} {
		d.Facts = append(d.Facts, report.Fact{ColumnID: amount, Description: fn, Function: fn, ValueName: fn, Active: "Y", Format: "#0.00"})
	}
	d.Facts = append(d.Facts, report.Fact{Description: "比率", ValueName: "RATIO", UserFact: "=SUM/COUNT", Active: "Y"})
	c.json("PUT", path+"/definition", d, 200, nil)
	c.json("GET", path+"/definition", nil, 200, &v)
	input := report.RunInput{Revision: v.Revision}
	var result report.Result
	c.json("POST", path+"/run", input, 200, &result)
	if result.SourceRows != 4 || len(result.Rows) != 11 {
		t.Fatalf("rows=%d cells=%d: %+v", result.SourceRows, len(result.Rows), result.Rows)
	}
	found := false
	for _, row := range result.Rows {
		if number(row["g_d0"]) == 1 && number(row["g_d1"]) == 1 {
			found = true
			for key, prefix := range map[string]string{"f0": "10", "f1": "2.5", "f2": "4", "f3": "1.6666", "f4": "1.2909", "f5": "2.5", "f6": "2.5"} {
				if !strings.HasPrefix(fmt.Sprint(row[key]), prefix) {
					t.Fatal(key, row)
				}
			}
		}
	}
	if !found {
		t.Fatal("grand total missing")
	}
	for _, format := range []string{"csv", "xlsx"} {
		input.Format = format
		w := c.send("POST", path+"/export", input)
		if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Disposition"), format) {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	input.Filters = []report.Filter{{Field: "RE_V_CXTAB_CATEGORY.DESCRIPTION", Op: "eq", Values: []string{"东"}}}
	c.json("POST", path+"/run", input, 200, &result)
	if result.SourceRows != 2 {
		t.Fatal(result)
	}
	input.Filters[0].Values = []string{"东' OR true --"}
	c.json("POST", path+"/run", input, 200, &result)
	if result.SourceRows != 0 {
		t.Fatal("injection", result)
	}
	input.Filters[0].Field = "re_v_cxtab_category.name);select pg_sleep(10)"
	c.json("POST", path+"/run", input, 422, nil)
	input.Filters = nil
	c.json("PATCH", "/data/"+reportTemplate+"/"+id, map[string]any{"maxrows": 2}, 200, nil)
	c.json("POST", path+"/run", input, 409, nil)
	c.json("GET", path+"/definition", nil, 200, &v)
	input.Revision = v.Revision
	c.json("POST", path+"/run", input, 422, nil)
	// Revoking export never disables permitted interactive queries; no download bypass.
	_, err := c.db.Exec(context.Background(), `insert into b_groupperm(group_id,sys_directory_id,permission,sqlfilter) values(1,170910,3,'{"kind":"true`+
		`"}') on conflict(group_id,sys_directory_id) do update set permission=3`)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = c.db.Exec(context.Background(), "delete from b_groupperm where group_id=1 and sys_directory_id=170910")
	})
	c.json("POST", path+"/export", input, 403, nil)
}

func TestQueryConfigurationAndActions(t *testing.T) {
	c, id, v := reportFixture(t)
	reportExportGrant(t, c)
	path := "/e/config/templates/" + id
	c.json("PUT", path+"/definition", reportValidDefinition(v), 200, nil)
	c.json("GET", path+"/definition", nil, 200, &v)
	query := c.create("re_query", map[string]any{"name": "BA多维查询", "re_cxtab_id": id, "is_share": "N"})
	qpath := "/e/queries/" + query
	var q report.DefinitionView
	c.json("GET", qpath+"/definition", nil, 200, &q)
	q.Filters = []report.Filter{{Field: "SYS_TABLE.NAME", Op: "eq", Values: []string{"SYS_TABLE"}}}
	c.json("PUT", qpath+"/definition", q.Definition, 200, nil)
	c.json("GET", qpath+"/definition", nil, 200, &q)
	var result report.Result
	c.json("POST", qpath+"/run", report.RunInput{Revision: q.Revision}, 200, &result)
	if result.SourceRows != 1 {
		t.Fatal(result)
	}
	c.json("PATCH", "/data/re_query/"+query, map[string]any{"query": "select from cube"}, 200, nil)
	c.json("GET", qpath+"/definition", nil, 200, &q)
	c.json("POST", qpath+"/run", report.RunInput{Revision: q.Revision}, 422, nil)
	// Public definition package, copies and recognition never execute source text.
	var copy map[string]any
	c.json("POST", path+"/actions/copy", reportActionInput{Revision: v.Revision, Name: "BA私有副本", Private: true}, 200, &copy)
	copyID := number(copy["id"])
	t.Cleanup(func() {
		for _, table := range []string{"re_cxtab_dimension", "re_cxtab_fact", "re_cxtab_jpara", "re_cxtab_reftable"} {
			_, _ = c.db.Exec(context.Background(), "delete from "+table+" where re_cxtab_id=$1", copyID)
		}
		_, _ = c.db.Exec(context.Background(), "delete from re_v_cxtab where id=$1", copyID)
	})
	c.json("POST", path+"/actions/copy", reportActionInput{Revision: v.Revision, Name: "BA私有副本", Private: true}, 409, nil)
	c.json("POST", path+"/actions/package", reportActionInput{Revision: v.Revision}, 200, nil)
	xml := `<jasperReport><parameter name="TEST" class="java.lang.String"/></jasperReport>`
	c.json("POST", path+"/actions/recognize", reportActionInput{Revision: v.Revision, XML: xml}, 200, nil)
	c.json("POST", path+"/actions/recognize", reportActionInput{Revision: v.Revision, XML: xml, Apply: true}, 200, nil)
	t.Cleanup(func() { _, _ = c.db.Exec(context.Background(), "delete from re_cxtab_jpara where re_cxtab_id=$1", id) })
	c.json("GET", path+"/definition", nil, 200, &v)
	if len(v.Parameters) != 1 {
		t.Fatal(v.Parameters)
	}
	c.json("POST", path+"/actions/generate", reportActionInput{Revision: v.Revision}, 200, nil)
	t.Cleanup(func() {
		for _, table := range []string{"re_cxtab_sql", "re_cxtab_dexp"} {
			_, _ = c.db.Exec(context.Background(), "delete from "+table+" where re_cxtab_id=$1", id)
		}
	})
	c.json("GET", path+"/definition", nil, 200, &v)
	c.json("POST", path+"/actions/generate", reportActionInput{Revision: v.Revision}, 200, nil)
	var count int
	if err := c.db.QueryRow(context.Background(),
		"select count(*) from re_cxtab_sql where re_cxtab_id=$1",
		id).Scan(&count); err != nil || count != 1 {
		t.Fatal(count,
			err)
	}
	c.json("GET", path+"/definition", nil, 200, &v)
	c.json("POST", path+"/actions/clear", reportActionInput{Revision: v.Revision}, 200, nil)
	c.json("GET", path+"/definition", nil, 200, &v)
	c.json("POST", path+"/actions/assign", reportActionInput{Revision: v.Revision, OwnerID: 1}, 422, nil)
	var menu []map[string]any
	c.json("GET", "/menu", nil, 200, &menu)
	found := false
	for _, item := range menu {
		if item["table"] == "ba_report_"+id {
			found = true
		}
	}
	if !found {
		t.Fatal("configured report missing from menu")
	}
}

func reportExportGrant(t *testing.T, c *apiTest) {
	t.Helper()
	preserveBAAdminGrants(t, c, 170910, 170911, 170912)
	_, err := c.db.Exec(context.Background(), `insert into b_groupperm(group_id,sys_directory_id,permission,sqlfilter) values(1,170910,19,'{"kind":"tru`+
		`e"}'),(1,170911,19,'{"kind":"true"}'),(1,170912,19,'{"kind":"true"}') on conflict(group_id,sys_directory_id) do update set permission=19`)
	if err != nil {
		t.Fatal(err)
	}
}

func preserveBAAdminGrants(t *testing.T, c *apiTest, directories ...int64) {
	t.Helper()
	ctx := context.Background()
	var original []byte
	err := c.db.QueryRow(ctx, "select coalesce(jsonb_agg(to_jsonb(p)),'[]') from b_groupperm p"+
		" where group_id=1 and sys_directory_id=any($1)", directories).Scan(&original)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := c.db.Exec(ctx, "delete from b_groupperm where group_id=1 and sys_directory_id=any($1)", directories); err != nil {
			t.Error(err)
		}
		restore := "insert into b_groupperm select * from jsonb_populate_recordset(null::b_groupperm,$1::jsonb)"
		if _, err := c.db.Exec(ctx, restore, original); err != nil {
			t.Error(err)
		}
	})
}

func TestRuntimeScopeRevocationAndPrivateRecords(t *testing.T) {
	c, id, v := reportFixture(t)
	path := "/e/config/templates/" + id
	reportExportGrant(t, c)
	c.json("PUT", path+"/definition", reportValidDefinition(v), 200, nil)
	c.json("GET", path+"/definition", nil, 200, &v)
	input := report.RunInput{Revision: v.Revision}
	var directory int64
	if err := c.db.QueryRow(context.Background(), "select sys_directory_id from sys_table where id=10010").Scan(&directory); err != nil {
		t.Fatal(err)
	}
	var original []byte
	if err := c.db.QueryRow(context.Background(),
		"select coalesce(jsonb_agg(to_jsonb(p)),'[]') from b_groupperm p where group_id=1 and sys_directory_id=$1",
		directory).Scan(&original); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = c.db.Exec(context.Background(), "delete from b_groupperm where group_id=1 and sys_directory_id=$1", directory)
		_, _ = c.db.Exec(context.Background(), "insert into b_groupperm select * from jsonb_populate_recordset(null::b_groupperm,$1::jsonb)", original)
	})
	_, err := c.db.Exec(context.Background(), `insert into b_groupperm(group_id,sys_directory_id,permission,sqlfilter) values(1,$1,19,'{"kind":"false"}`+
		`') on conflict(group_id,sys_directory_id) do update set permission=19,sqlfilter='{"kind":"false"}'`, directory)
	if err != nil {
		t.Fatal(err)
	}
	var result report.Result
	c.json("POST", path+"/run", input, 200, &result)
	if result.SourceRows != 0 || len(result.Rows) != 0 {
		t.Fatal("source scope bypass", result)
	}
	input.Format = "csv"
	w := c.send("POST", path+"/export", input)
	if w.Code != 200 || strings.Contains(w.Body.String(), "SYS_TABLE") {
		t.Fatal("export scope bypass", w.Code, w.Body.String())
	}
	var oldProps *string
	_ = c.db.QueryRow(context.Background(), "select props from sys_column where id=131").Scan(&oldProps)
	t.Cleanup(func() {
		_, _ = c.db.Exec(context.Background(), "update sys_column set props=$1 where id=131", oldProps)
	})
	_, _ = c.db.Exec(context.Background(), `update sys_column set props='{"sgrade":999}' where id=131`)
	c.json("POST", path+"/run", input, 403, nil)
	c.json("POST", path+"/export", input, 403, nil)
	_, _ = c.db.Exec(context.Background(), "update sys_column set props=$1 where id=131", oldProps)
	query := c.create("re_query", map[string]any{"name": "BA私有查询", "re_cxtab_id": id, "is_share": "N"})
	_, _ = c.db.Exec(context.Background(), "update re_query set ownerid=999999 where id=$1", query)
	c.json("GET", "/data/re_query/"+query, nil, 404, nil)
	c.json("GET", "/e/queries/"+query+"/definition", nil, 403, nil)
	_, _ = c.db.Exec(context.Background(), "update re_v_cxtab set ownerid=999999 where id=$1", id)
	c.json("GET", path+"/definition", nil, 403, nil)
	c.json("POST", path+"/run", input, 403, nil)
	c.json("GET", "/data/"+reportTemplate+"/"+id, nil, 404, nil)
}

func TestParametersReferencesAndDateBuckets(t *testing.T) {
	c, id, v := reportFixture(t)
	path := "/e/config/templates/" + id
	d := reportValidDefinition(v)
	d.Dimensions[0].ColumnLink = "SYS_TABLE.SYS_DIRECTORY_ID;NAME"
	d.Dimensions = append(d.Dimensions,
		report.Dimension{ColumnLink: "SYS_TABLE.CREATIONDATE",
			Description: "月份",
			Position:    "H",
			HideHTML:    "N",
			Active:      "Y",
			Bucket:      "month"})
	d.Filters = []report.Filter{{Field: "SYS_TABLE.NAME", Op: "eq", Values: []string{"SYS_TABLE"}}}
	c.json("PUT", path+"/definition", d, 200, nil)
	c.json("GET", path+"/definition", nil, 200, &v)
	c.json("POST", path+"/run", report.RunInput{Revision: v.Revision}, 200, nil)
	param := reportCreateChild(t,
		c,
		id,
		"re_cxtab_jpara",
		map[string]any{"name": "表名",
			"description":   "表名",
			"paratype":      "S",
			"sys_column_id": 121,
			"nullable":      "N",
			"selectiontype": "S"})
	c.json("GET", path+"/definition", nil, 200, &v)
	c.json("POST", path+"/run", report.RunInput{Revision: v.Revision}, 422, nil)
	c.json("POST", path+"/run", report.RunInput{Revision: v.Revision, Parameters: map[string][]string{"表名": {"SYS_TABLE"}}}, 200, nil)
	c.json("PATCH", "/data/re_cxtab_jpara/"+param, map[string]any{"re_cxtab_id": 0}, 422, nil)
	c.json("POST",
		"/data/re_cxtab_jpara?parent_table=re_v_cxtab&parent_id="+id,
		map[string]any{"name": "表名",
			"description": "重复",
			"paratype":    "S"},
		422,
		nil)
	c.json("POST",
		"/data/re_cxtab_jpara?parent_table=re_v_cxtab&parent_id="+id,
		map[string]any{"name": "foreign",
			"description":   "越界",
			"paratype":      "S",
			"sys_column_id": 170004},
		422,
		nil)
	ref := reportCreateChild(t, c, id, "re_cxtab_reftable", map[string]any{"sys_table_id": 10010})
	c.json("PATCH", "/data/re_cxtab_reftable/"+ref, map[string]any{"sys_table_id": 999999}, 422, nil)
	// A real date parameter continues through definition, field mapping, validation and SQL execution.
	var dateColumn int64
	for _, field := range v.Fields {
		if strings.EqualFold(field.Key, "creationdate") {
			dateColumn = field.ID
		}
	}
	if dateColumn == 0 {
		t.Fatal("creation date field unavailable")
	}
	reportCreateChild(t, c, id, "re_cxtab_jpara", map[string]any{"name": "创建日期", "description": "创建日期",
		"paratype": "D", "sys_column_id": dateColumn, "nullable": "N", "selectiontype": "S"})
	c.json("GET", path+"/definition", nil, 200, &v)
	c.json("POST", path+"/run", report.RunInput{Revision: v.Revision, Parameters: map[string][]string{
		"表名": {"SYS_TABLE"}, "创建日期": {"2024-02-29"}}}, 200, nil)
	c.json("POST", path+"/run", report.RunInput{Revision: v.Revision, Parameters: map[string][]string{
		"表名": {"SYS_TABLE"}, "创建日期": {"2023-02-29"}}}, 422, nil)

}

func reportCreateChild(t *testing.T, c *apiTest, parent, table string, values map[string]any) string {
	t.Helper()
	var row map[string]any
	c.json("POST", "/data/"+table+"?parent_table=re_v_cxtab&parent_id="+parent, values, 201, &row)
	id := fmt.Sprint(row["id"])
	c.cleanup(table, id)
	return id
}

func TestExportPrecisionAndSparsePivotLimit(t *testing.T) {
	result := report.Result{Columns: []report.ResultColumn{{Key: "d0",
		Label: "名称",
		Axis:  "V"},
		{Key: "f0",
			Label: "金额",
			Axis:  "F"}},
		Rows: []map[string]any{{"d0": "=1+1",
			"g_d0": 0,
			"f0":   "9007199254740993.015"}}}
	for _, format := range []string{"csv", "xlsx"} {
		w := httptest.NewRecorder()
		if err := reportWriteExport(w, format, result, false); err != nil {
			t.Fatal(err)
		}
		sheet, err := listops.ParseFile("report."+format, w.Body.Bytes(), ',')
		if err != nil {
			t.Fatal(err)
		}
		if sheet.Rows[1][1] != "9007199254740993.015" {
			t.Fatal(sheet.Rows)
		}
		if format == "csv" && sheet.Rows[1][0] != "'=1+1" {
			t.Fatal("formula injection", sheet.Rows)
		}
	}
	result.Columns = append(result.Columns, report.ResultColumn{Key: "d1", Label: "列", Axis: "H"})
	result.Rows = nil
	for i := 0; i < 101; i++ {
		result.Rows = append(result.Rows, map[string]any{"d0": i, "d1": i, "g_d0": 0, "g_d1": 0, "f0": "1"})
	}
	if reportCheckPivotSize(result) == nil {
		t.Fatal("sparse pivot can allocate unbounded cells")
	}
}
