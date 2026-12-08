package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"xh-sky/server/internal/report"
)

func TestReportDimensionChoice(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	id := c.fixtureID("select id from re_v_cxtab where name='成交分析'")
	path := "/e/report-query/" + str(id)
	ctx := context.Background()
	var initial int
	if err := c.db.QueryRow(ctx, "select user_dims from re_v_cxtab where id=$1", id).Scan(&initial); err != nil {
		t.Fatal(err)
	}
	var saved []byte
	where := fmt.Sprintf(" where sys_user_id=1 and module='cxtabdim' and name='1:%d'", id)
	if err := c.db.QueryRow(ctx, "select coalesce(jsonb_agg(to_jsonb(p)),'[]') from ad_user_pref p"+where).Scan(&saved); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		execSQL(t, c, "update re_v_cxtab set user_dims=$1 where id=$2", initial, id)
		execSQL(t, c, "delete from ad_user_pref"+where)
		execSQL(t, c, "insert into ad_user_pref select * from jsonb_populate_recordset(null::ad_user_pref,$1)", saved)
		publishMetadata(t, c)
	})
	execSQL(t, c, "update re_v_cxtab set user_dims=1 where id=$1", id)
	publishMetadata(t, c)
	var query struct {
		Revision   int64
		Limit      int     `json:"dimension_limit"`
		Preferred  []int64 `json:"preferred_dimensions"`
		Dimensions []report.Dimension
	}
	c.json("GET", path, nil, 200, &query)
	if query.Limit != 1 || len(query.Dimensions) != 2 || len(query.Preferred) != 1 {
		t.Fatalf("unexpected dimension picker: %+v", query)
	}
	input := reportQueryInput{Revision: query.Revision}
	key := fmt.Sprintf("cx16-dims-%d", time.Now().UnixNano())
	for _, bad := range [][]int64{nil, {query.Dimensions[0].ID, query.Dimensions[1].ID}, {999999}} {
		input.Dimensions = bad
		if w := reportJobRequest(t, c, path, key, input); w.Code != 422 {
			t.Fatalf("accepted invalid dimension selection %v: %d %s", bad, w.Code, w.Body)
		}
	}
	input.Dimensions = []int64{query.Dimensions[1].ID}
	ref := reportEnqueue(t, c, path, key, input)
	reportCleanupRun(t, c, ref.RunID)
	c.json("GET", path, nil, 200, &query)
	if len(query.Preferred) != 1 || query.Preferred[0] != query.Dimensions[1].ID {
		t.Fatalf("selection preference not persisted: %+v", query.Preferred)
	}
	dimensions := reportActiveDimensions(query.Dimensions)
	if _, err := reportSelectDimensions(dimensions, 2, []int64{query.Dimensions[0].ID, query.Dimensions[0].ID}); err == nil {
		t.Fatal("duplicate dimension accepted")
	}
}

func TestPivotReaggregatesFilteredSnapshot(t *testing.T) {
	c := newAPITest(t)
	dim := func(id int64, label string) report.Dimension {
		return report.Dimension{ID: id, Description: label, Active: "Y"}
	}
	cube := report.Cube{
		Name:       "客户授课",
		Dimensions: []report.Dimension{dim(1, "客户"), dim(2, "班级"), dim(3, "学科"), dim(4, "学期")},
		Facts: []report.Fact{
			{ID: 10, ColumnID: 90, Function: "SUM", ValueName: "TOTAL"},
			{ID: 11, ColumnID: 90, Function: "AVG", ValueName: "MEAN"},
			{ID: 12, ValueName: "DOUBLE", UserFact: "=MEAN*2"},
			{ID: 13, ColumnID: 90, Function: "COUNT", ValueName: "CNT"},
		},
		Rows: json.RawMessage(`[
			["张","1","M","2026","5"],["张","2","M","2026","7"],["李","2","A","2026","3"],
			["李","2","M","2025","90"],["张","1","A","2026",null],["刘","1","M",null,"9"]
		]`),
		SourceRows: 6, ValueColumns: []int64{90},
	}
	term := "2026"
	layout := reportPivotLayout{Rows: []int64{2, 1}, Columns: []int64{3}, Pages: []int64{4},
		Measures: []int64{11, 12, 13}, Filters: []reportPivotFilter{{ID: 4, Value: &term}},
		RowTotals: true, ColumnTotals: true, RowsDesc: true, ColumnsDesc: true}
	prepared, keep, err := reportPlanPivot(cube, layout)
	if err != nil || keep["f0"] || !keep["f2"] {
		t.Fatalf("invalid compiled pivot: %v %v", keep, err)
	}
	req := httptest.NewRequest("POST", "/pivot", nil)
	out, err := c.app.reportReadAggregate(req, cube.Name, 0, prepared, false)
	if err != nil || out.SourceRows != 4 {
		t.Fatalf("incorrect filtered pivot: %+v %v", out, err)
	}
	found := false
	for _, row := range out.Rows {
		if row["d0"] == "2" && row["g_d1"] == float64(1) && row["g_d2"] == float64(1) {
			found = true
			for key, prefix := range map[string]string{"f0": "10", "f1": "5", "f2": "10", "f3": "2"} {
				if !strings.HasPrefix(fmt.Sprint(row[key]), prefix) {
					t.Fatalf("subtotal %s: %+v", key, row)
				}
			}
		}
	}
	if !found {
		t.Fatal("missing row subtotal")
	}
	records := report.CubeRecords(out)
	if len(records) < 2 || records[1][0] != "2" || !strings.HasPrefix(records[0][2], "M /") {
		t.Fatalf("rows and columns should sort independently in descending order: %v", records)
	}
	layout.Filters[0].Value = nil
	prepared, _, err = reportPlanPivot(cube, layout)
	if err != nil {
		t.Fatal(err)
	}
	out, err = c.app.reportReadAggregate(req, cube.Name, 0, prepared, false)
	if err != nil || out.SourceRows != 1 || out.Rows[0]["d1"] != "刘" {
		t.Fatalf("wrong NULL page filter: %+v %v", out, err)
	}
	layout.Filters[0].ID = 1
	if _, _, err = reportPlanPivot(cube, layout); err == nil {
		t.Fatal("non-page filter accepted")
	}
}

func TestPivotWorkspaceHierarchy(t *testing.T) {
	c := newAPITest(t)
	cube := report.Cube{
		Name: "授课",
		Dimensions: []report.Dimension{
			{ID: 1, Description: "客户", Active: "Y"},
			{ID: 2, Description: "班级", Active: "Y"},
			{ID: 3, Description: "学科", Active: "Y"},
			{ID: 4, Description: "学期", Active: "Y"},
		},
		Facts: []report.Fact{
			{ID: 1, ColumnID: 90, Function: "AVG", Description: "平均", ValueName: "MEAN"},
			{ID: 2, UserFact: "=MEAN*2", Description: "双倍", ValueName: "DOUBLE"},
		},
		ValueColumns:   []int64{90},
		NumericMembers: map[int64]bool{90: true},
		SourceRows:     6,
		Rows: json.RawMessage(`[
   ["A","a","Arts",null,"4"],["A","b","Math","","8"],["A","b","Math","","6"],
   ["B","b","Arts","","9"],["B","a","Math","秋","10"],["C","a","Arts","秋","99"]
  ]`),
	}
	empty := ""
	layout := reportPivotLayout{
		Rows: []int64{1, 2}, Columns: []int64{3}, Measures: []int64{-4, 2, 1}, RowTotals: true, ColumnTotals: true,
		View: &reportPivotView{
			Footers: []int64{1},
			Members: []reportPivotMemberSelection{{ID: 3, Exclude: true, Values: []*string{}}},
			Sorts:   []reportPivotSort{{ID: 1, Measure: 2, Desc: true}, {ID: 2, Desc: true}, {ID: 3, Measure: 1, Desc: true}},
		},
	}
	aggregate := func(layout reportPivotLayout) report.Result {
		t.Helper()
		prepared, _, err := reportPlanPivot(cube, layout)
		if err != nil {
			t.Fatal(err)
		}
		out, err := c.app.reportReadAggregate(httptest.NewRequest("POST", "/pivot", nil), cube.Name, 0, prepared, false)
		if err != nil {
			t.Fatal(err)
		}
		reportPivotVisible(&out, layout)
		return out
	}
	out := aggregate(layout)
	records := report.CubeViewRecords(out)
	if len(records) != 10 || records[0][2] != "Arts / 平均" || records[1][0] != "C" ||
		records[3][0] != "B" || records[3][1] != "b" || records[5][1] != "合计" || records[9][0] != "合计" {
		t.Fatalf("incorrect hierarchical ranking and footers: %v", records)
	}
	b := "B"
	layout.View.CollapsedRows = [][]*string{{&b}}
	layout.RowTotals, layout.ColumnTotals = false, false
	out = aggregate(layout)
	records = report.CubeViewRecords(out)
	if len(records) != 5 || records[2][0] != "B" || records[2][1] != "" || !strings.HasPrefix(records[2][2], "9") {
		t.Fatalf("collapsed values must be reaggregated and survive disabled footers: %v", records)
	}
	layout.View.Members = []reportPivotMemberSelection{{ID: 4, Values: []*string{nil, &empty}}}
	layout.Pages, layout.Measures = []int64{4}, []int64{2, 1}
	out = aggregate(layout)
	if out.SourceRows != 4 {
		t.Fatalf("positive membership must include NULL and empty strings: %d", out.SourceRows)
	}
	layout.View.Members[0].Exclude = true
	if got := aggregate(layout).SourceRows; got != 2 {
		t.Fatalf("complement across NULL and empty strings: %d", got)
	}
	layout.View.Members = nil
	layout.View.Sorts = nil
	layout.View.CollapsedRows = nil
	layout.Rows, layout.Measures = []int64{-1}, []int64{2, -2}
	if got := aggregate(layout).SourceRows; got != 6 {
		t.Fatalf("raw measure should be allowed as a dimension: %d", got)
	}
	delete(cube.NumericMembers, 90)
	if _, _, err := reportPlanPivot(cube, layout); err == nil {
		t.Fatal("allowed a nongroupable projection to be a dimension")
	}
	cube.NumericMembers[90] = true
	layout.Rows = []int64{-2}
	if _, _, err := reportPlanPivot(cube, layout); err == nil {
		t.Fatal("allowed calculated measure to be a dimension")
	}
}

func TestPivotSparsePagesKeepHeadings(t *testing.T) {
	out := report.Result{Columns: []report.ResultColumn{
		{Key: "d0", Axis: "V"}, {Key: "d1", Axis: "H"}, {Key: "f0", Axis: "F"},
	}}
	for i := 1; i <= 60; i++ {
		label := fmt.Sprint(i)
		out.Rows = append(out.Rows, map[string]any{
			"d0": label, "d1": label, "f0": label,
			"pivot_row_order": float64(i), "pivot_column_order": float64(i),
		})
	}
	page := reportPagePivot(out, reportPivotPage{Row: 99, Column: 0})
	if page.RowPage != 1 || page.RowPages != 2 || page.ColumnPages != 5 || page.RowGroups != 60 || page.ColumnGroups != 60 {
		t.Fatalf("unexpected pagination: %+v", page)
	}
	seenRows, seenColumns := map[any]bool{}, map[any]bool{}
	for _, row := range page.Rows {
		seenRows[row["d0"]], seenColumns[row["d1"]] = true, true
		if row["f0"] != nil {
			t.Fatalf("sparse cross-page labelled with a fact: %+v", row)
		}
	}
	if len(seenRows) != 10 || len(seenColumns) != 12 {
		t.Fatalf("lost sparse headings: rows %v columns %v", seenRows, seenColumns)
	}
}

func TestPivotCollapseAllPages(t *testing.T) {
	out := report.Result{SourceRows: 601, Columns: []report.ResultColumn{
		{Key: "d0", Axis: "V"}, {Key: "d1", Axis: "V"}, {Key: "d2", Axis: "V"},
		{Key: "d3", Axis: "H"}, {Key: "d4", Axis: "H"}, {Key: "f0", Axis: "F"},
	}}
	for i := 1; i <= int(out.SourceRows); i++ {
		label := strconv.Itoa(i)
		for level := 0; level < 3; level++ {
			for col := 0; col < 2; col++ {
				row := map[string]any{
					"d0": label, "d1": "", "d2": "leaf", "d3": nil, "d4": "detail", "f0": "4",
					"pivot_row_order": float64(i*3 + level), "pivot_column_order": float64(col),
				}
				if level > 0 {
					row["d2"], row["g_d2"] = nil, float64(1)
				}
				if level == 2 {
					row["d1"], row["g_d1"] = nil, float64(1)
				}
				if col == 1 {
					row["d4"], row["g_d4"] = nil, float64(1)
				}
				out.Rows = append(out.Rows, row)
			}
		}
	}
	one, two, empty := "1", "2", ""
	layout := reportPivotLayout{
		Rows: []int64{1, 2, 3}, Columns: []int64{4, 5},
		View: &reportPivotView{
			CollapseAll: true, ExpandedRows: [][]*string{{&one}, {&two}, {&two, &empty}},
			ExpandedColumns: [][]*string{{nil}},
		},
	}
	reportPivotVisible(&out, layout)
	firstInput := out
	firstInput.Rows = slices.Clone(out.Rows)
	first := reportPagePivot(firstInput, reportPivotPage{})
	if first.RowGroups != 601 || first.RowPages != 13 || first.ColumnGroups != 1 || len(first.Rows) != 50 {
		t.Fatalf("unexpected first page: %d rows, %d groups, %d pages", len(first.Rows), first.RowGroups, first.RowPages)
	}
	if one, two := first.Rows[0], first.Rows[1]; one["d1"] != "" || one["d2"] != nil ||
		one["pivot_row_collapsed"] != true || two["d2"] != "leaf" ||
		two["pivot_row_collapsed"] == true || two["d4"] != "detail" {
		t.Fatalf("bad expanded ancestor handling: %+v %+v", one, two)
	}
	last := reportPagePivot(out, reportPivotPage{Row: 12})
	if len(last.Rows) != 1 || last.Rows[0]["d0"] != "601" || last.Rows[0]["d1"] != nil ||
		last.Rows[0]["pivot_row_collapsed"] != true || last.Rows[0]["f0"] != "4" {
		t.Fatalf("collapse must reach every page: %+v", last)
	}
}
