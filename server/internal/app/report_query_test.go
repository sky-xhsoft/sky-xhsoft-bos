package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"xh-sky/server/internal/listops"
	"xh-sky/server/internal/report"
	"xh-sky/server/internal/system"
)

func TestReportConditionSources(t *testing.T) {
	field := func(id int64, key, kind string, indexed bool) Field {
		return Field{ID: id, Key: key, Label: key, Type: kind, Indexed: indexed, Mask: "0000100000", Expr: key, Physical: true}
	}
	account := field(5, "account_id", "number", true)
	account.Reference = 15
	hidden := field(6, "internal", "text", true)
	hidden.Mask = "0000000000"
	m := &Model{Fields: []Field{
		field(1, "created_on", "date", true), field(2, "annual_revenue", "number", false),
		field(3, "name", "text", false), field(4, "yearmonth", "number", true), account, hidden,
	}}
	configured := []report.Parameter{{ColumnID: 3, Description: "客户名称", Default: "夹具客户甲", Nullable: "N", Selection: "S"}}
	fields := reportConditionFields(m, configured, false, time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC))
	if len(fields) != 4 || fields[0].Field.Label != "客户名称" || !fields[0].Required || fields[1].Control != "date-range" ||
		fields[2].Control != "year-month" || fields[3].Single || fields[3].Field.Reference == 0 {
		t.Fatalf("unexpected query fields: %+v", fields)
	}
	if fields[0].Default.(map[string]any)["input"] != "夹具客户甲" || fields[1].Default.(map[string]any)["input"] != "20261111~20261118" {
		t.Fatalf("unexpected query defaults: %+v", fields)
	}
	if _, err := reportReference(map[string]any{"ids": []any{1, 2}}, true); err == nil {
		t.Fatal("single parameter accepted multiple IDs")
	}
	if _, err := reportReference(map[string]any{"ids": []any{1, 2}}, false); err != nil {
		t.Fatalf("multiple selection rejected: %v", err)
	}

	r := httptest.NewRequest(http.MethodPost, "/api/e/report-query/1", nil)
	nonReference := &Model{Fields: m.Fields[:4]}
	a := &App{}
	view := report.DefinitionView{Parameters: append(configured, report.Parameter{
		Name: "second", ColumnID: 3, Description: "第二个条件", Nullable: "Y", Selection: "S",
	})}
	params := reportConditionFields(nonReference, view.Parameters, true, time.Now())
	if len(params) != 2 || params[1].Key != "parameter:second" {
		t.Fatalf("PRE form must use JPARA and preserve aliases: %+v", params)
	}
	_, _, err := a.reportCompileConditions(r, nonReference, view, map[string]any{"name": nil})
	if err == nil || !strings.Contains(err.Error(), "请填写参数") {
		t.Fatalf("required configured parameter was accepted: %v", err)
	}
	condition := map[string]any{"created_on": nil, "yearmonth": map[string]any{"input": "2026-03~202611"}}
	sql, args, err := a.reportCompileConditions(r, nonReference, view, condition)
	if err != nil || !strings.Contains(sql, "yearmonth") || len(args) != 3 || fmt.Sprint(args[1]) != "202603" {
		t.Fatalf("incorrect YYYYMM or bound default: %s %+v %v", sql, args, err)
	}
	condition["yearmonth"] = map[string]any{"input": "202613"}
	if _, _, err = a.reportCompileConditions(r, nonReference, view, condition); err == nil {
		t.Fatal("invalid calendar month accepted")
	}
}

func TestReportQueryJobHistoryAndIsolation(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	reportExportGrant(t, c)
	id := c.crmReport("客户分布")
	reportPreserveStatistics(t, c, id)
	ctx := context.Background()
	path := "/e/report-query/" + str(id)
	// Count a numeric customer field so this report can also expose its
	// underlying measure members. The package normally counts the text account number.
	fact := c.fixtureID("select id from re_cxtab_fact where re_cxtab_id=$1 and description='客户编号计数'", id)
	originalColumn := c.fixtureID("select sys_column_id from re_cxtab_fact where id=$1", fact)
	t.Cleanup(func() {
		execSQL(t, c, "update re_cxtab_fact set sys_column_id=$1 where id=$2", originalColumn, fact)
		publishMetadata(t, c)
	})
	execSQL(t, c, "update re_cxtab_fact set sys_column_id=$1 where id=$2", c.crmItem("crm_account.employee_count"), fact)
	account := c.fixtureAccount("夹具客户甲")
	var employees *int
	if err := c.db.QueryRow(ctx, "select employee_count from crm_account where id=$1", account).Scan(&employees); err != nil {
		t.Fatal(err)
	}
	execSQL(t, c, "update crm_account set employee_count=17 where id=$1", account)
	t.Cleanup(func() { execSQL(t, c, "update crm_account set employee_count=$1 where id=$2", employees, account) })
	publishMetadata(t, c)
	var query struct {
		Revision   int64             `json:"revision"`
		Templates  []reportChoice    `json:"templates"`
		Conditions []reportCondition `json:"conditions"`
	}
	c.json("GET", path, nil, 200, &query)
	if len(query.Templates) != 1 || query.Templates[0].ID != id ||
		!reportHasCondition(query.Conditions, "name") || !reportHasCondition(query.Conditions, "team_id") ||
		reportHasCondition(query.Conditions, "annual_revenue") {
		t.Fatalf("incorrect selected template or query conditions: %+v", query)
	}
	c.json("GET", path+"?template="+str(c.crmReport("销售漏斗")), nil, 403, nil)
	team := c.fixtureID("select id from crm_team where code='FIXTURE'")
	input := reportQueryInput{Revision: query.Revision, Conditions: map[string]any{
		"name":    map[string]any{"input": "夹具客户甲"},
		"team_id": map[string]any{"ids": []int64{team, c.fixtureID("select id from crm_team where code='FIXTURE-B'")}},
	}}
	quick := c.send("POST", path+"/quick-export", input)
	if quick.Code != 200 || !strings.Contains(quick.Body.String(), "TECH,1") ||
		strings.Contains(quick.Body.String(), "A") {
		t.Fatalf("unexpected quick CSV: %d %s", quick.Code, quick.Body.String())
	}
	input.Conditions["annual_revenue"] = map[string]any{"input": "1"}
	c.json("POST", path+"/quick-export", input, 422, nil)
	delete(input.Conditions, "annual_revenue")

	// Both saved artifacts depend on a live relation witness, independently
	// of the unchanged export bits and template grant.
	dir := c.crmItem("dir.account")
	preserveBAAdminGrants(t, c, dir)
	var originalOwner *int64
	if err := c.db.QueryRow(ctx, "select ownerid from crm_team where id=$1", team).Scan(&originalOwner); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { execSQL(t, c, "update crm_team set ownerid=$1 where id=$2", originalOwner, team) })
	execSQL(t, c, "update crm_team set ownerid=1 where id=$1", team)
	execSQL(t, c, `update b_groupperm set relation_policy='{"enabled":true,"rules":[{
		"operations":["query"],"condition":{"kind":"true"},"path":[{
		"table":"crm_team","direction":"forward","field":"team_id",
		"condition":{"kind":"predicate","field":"ownerid","op":"eq","context":"userId"}}]}]}'
		where group_id=1 and sys_directory_id=$1`, dir)
	var exportFile listops.Artifact
	c.json("POST", "/a/lists/crm_account/exports", listops.ExportRequest{
		Query:  listops.Query{Filter: map[string]any{"name": "夹具客户甲"}},
		Format: "csv", Columns: []string{"name"}, Filename: listops.NewID(),
	}, 200, &exportFile)
	exportPath := "/a/files/" + exportFile.ID
	if data := c.send("GET", exportPath, nil); data.Code != 200 || !strings.Contains(data.Body.String(), "夹具客户甲") {
		t.Fatalf("export missing relation-scoped row: %d %s", data.Code, data.Body.String())
	}

	key := fmt.Sprintf("cx15-go-%d", time.Now().UnixNano())
	ref := reportEnqueue(t, c, path, key, input)
	reportCleanupRun(t, c, ref.RunID)
	same := reportEnqueue(t, c, path, key, input)
	if same.RunID != ref.RunID {
		t.Fatal("a repeated submission created another job")
	}
	different := reportQueryInput{Revision: query.Revision, Conditions: map[string]any{
		"name": map[string]any{"input": "夹具客户乙"},
	}}
	if conflict := reportJobRequest(t, c, path, key, different); conflict.Code != 409 {
		t.Fatalf("the same key accepted different conditions: %d %s", conflict.Code, conflict.Body.String())
	}
	runPath := path + "/history/" + ref.RunID
	c.json("GET", runPath, nil, 404, nil)
	for executed := false; !executed; {
		claim, err := c.app.System.Claim(ctx, "cx15-go")
		if err != nil || claim == nil {
			t.Fatalf("could not claim submitted report: %+v %v", claim, err)
		}
		if err = c.app.System.Execute(ctx, "cx15-go", *claim); err != nil {
			t.Fatal(err)
		}
		executed = fmt.Sprint(claim.ID) == ref.RunID
	}
	file := c.send("GET", runPath, nil)
	if file.Code != 200 || !bytes.HasPrefix(file.Body.Bytes(), []byte{'7', 'z', 0xbc, 0xaf, 0x27, 0x1c}) ||
		file.Header().Get("Content-Type") != "application/x-7z-compressed" ||
		!strings.Contains(file.Header().Get("Content-Disposition"), ".cus") {
		t.Fatalf("unexpected report file: %d %v", file.Code, file.Header())
	}
	industry := c.fixtureID("select id from re_cxtab_dimension where re_cxtab_id=$1 and description='行业'", id)
	grade := c.fixtureID("select id from re_cxtab_dimension where re_cxtab_id=$1 and description='客户级别'", id)
	layout := reportPivotLayout{Rows: []int64{industry}, Columns: []int64{grade}, Measures: []int64{fact}, RowTotals: true, ColumnTotals: true}
	c.json("GET", runPath+"/pivot", nil, 200, nil)
	var online report.Result
	c.json("POST", runPath+"/pivot", layout, 200, &online)
	if online.SourceRows != 1 || len(online.Rows) != 4 || online.Rows[0]["d0"] != "TECH" ||
		online.Rows[0]["d1"] != "A" || online.Rows[0]["f0"] != "1.0000" && online.Rows[0]["f0"] != "1" {
		t.Fatalf("unexpected online pivot: %+v", online)
	}
	layout.Pages, layout.Columns = layout.Columns, nil
	var members struct{ Items []string }
	c.json("GET", runPath+"/pivot/members/"+str(grade)+"?q=A", nil, 200, &members)
	if len(members.Items) != 1 || members.Items[0] != "A" {
		t.Fatalf("unexpected page choices: %+v", members)
	}
	w := c.send("POST", runPath+"/pivot/export", layout)
	if w.Code != 200 || !bytes.HasPrefix(w.Body.Bytes(), []byte("PK")) || !strings.Contains(w.Header().Get("Content-Disposition"), ".xlsx") {
		t.Fatalf("unexpected XLSX export: %d %v", w.Code, w.Header())
	}
	workspace := reportPivotLayout{
		Rows: []int64{industry}, Measures: []int64{-grade, fact},
		View: &reportPivotView{Page: &reportPivotPage{}},
	}
	var paginated reportPivotPageResult
	c.json("POST", runPath+"/pivot", workspace, 200, &paginated)
	if paginated.RowGroups != 1 || len(paginated.Columns) != 3 ||
		paginated.Columns[1].Label != "客户级别（计数）" || paginated.Rows[0]["f1"] != "1" {
		t.Fatalf("new UI should return a paged count in drag order: %+v", paginated)
	}
	folded := reportPivotLayout{
		Rows: []int64{industry, grade}, Measures: []int64{fact},
		View: &reportPivotView{Page: &reportPivotPage{Row: 99}, CollapseAll: true},
	}
	c.json("POST", runPath+"/pivot", folded, 200, &paginated)
	if paginated.RowPage != 0 || paginated.RowGroups != 1 || len(paginated.Rows) != 1 ||
		paginated.Rows[0]["pivot_row_collapsed"] != true || paginated.Rows[0]["d1"] != nil {
		t.Fatalf("collapsed workspace must return a paginated summary: %+v", paginated)
	}
	member := "TECH"
	folded.View.ExpandedRows = [][]*string{{&member}}
	c.json("POST", runPath+"/pivot", folded, 200, &paginated)
	if len(paginated.Rows) != 1 || paginated.Rows[0]["d1"] != "A" {
		t.Fatalf("expansion must restore the authorized detail: %+v", paginated)
	}
	folded.View.ExpandedColumns = [][]*string{{nil}}
	c.json("POST", runPath+"/pivot", folded, 422, nil)
	folded.View.ExpandedColumns = nil
	c.json("GET", runPath+"/pivot/members/"+str(-fact), nil, 200, &members)
	if len(members.Items) != 1 || members.Items[0] != "17" {
		t.Fatalf("unexpected raw measure choices: %+v", members)
	}
	workspace.Format = "csv"
	csv := c.send("POST", runPath+"/pivot/export", workspace)
	if csv.Code != 200 || !strings.HasPrefix(csv.Header().Get("Content-Type"), "text/csv") ||
		!strings.Contains(csv.Body.String(), "行业,客户级别（计数）,客户编号计数") || !strings.Contains(csv.Body.String(), "TECH,1,1") {
		t.Fatalf("CSV should follow the workspace columns: %d %s", csv.Code, csv.Body.String())
	}
	workspace.Format = ""
	if result := c.send("GET", runPath+"?download=1", nil); result.Code != 200 ||
		!strings.HasPrefix(result.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("unexpected download: %d %s", result.Code, result.Body.String())
	}
	if notifications := c.send("GET", "/me/notifications", nil); !strings.Contains(notifications.Body.String(), "已生成“客户分布”") {
		t.Fatalf("missing report job notification: %s", notifications.Body.String())
	}
	var hist struct {
		Items []reportHistoryItem `json:"items"`
		Stats reportStatistics    `json:"statistics"`
		Quota map[string]any      `json:"quota"`
	}
	c.json("GET", path+"/history", nil, 200, &hist)
	if len(hist.Items) == 0 || hist.Items[0].RunID != ref.RunID || hist.Items[0].Status != "succeeded" || !hist.Items[0].Pivot ||
		hist.Stats.LastRows != 1 || fmt.Sprint(hist.Quota["total_bytes"]) != fmt.Sprint(reportQuota) {
		t.Fatalf("unexpected report history: %+v", hist)
	}
	execSQL(t, c, "update crm_team set ownerid=null where id=$1", team)
	c.json("GET", exportPath, nil, 403, nil)
	c.json("GET", runPath, nil, 403, nil)
	c.json("GET", runPath+"/pivot", nil, 403, nil)
	c.json("POST", runPath+"/pivot", layout, 403, nil)
	c.json("POST", runPath+"/pivot/export", layout, 403, nil)
	c.json("GET", runPath+"/pivot/members/"+str(grade), nil, 403, nil)
	execSQL(t, c, "update crm_team set ownerid=1 where id=$1", team)
	c.json("GET", exportPath, nil, 200, nil)
	execSQL(t, c, "update a_list_artifact set source_query='{}' where id=$1", exportFile.ID)
	c.json("GET", exportPath, nil, 403, nil)
	c.json("POST", "/a/exports/delete", map[string]any{"ids": []string{exportFile.ID}}, 200, nil)
	// Even an administrator with template and export access is limited to their own tenant/actor rows.
	for _, column := range []string{"actor_id", "tenant_id"} {
		execSQL(t, c, "update xhsky_ba_report_result set "+column+"="+column+"+1 where run_id=$1", ref.RunID)
		c.json("GET", runPath, nil, 404, nil)
		c.json("DELETE", runPath, nil, 404, nil)
		c.json("GET", runPath+"/pivot", nil, 404, nil)
		c.json("POST", runPath+"/pivot/export", layout, 404, nil)
		c.json("POST", runPath+"/pivot", workspace, 404, nil)
		c.json("POST", runPath+"/pivot", folded, 404, nil)
		c.json("GET", runPath+"/pivot/members/"+str(-fact), nil, 404, nil)
		c.json("GET", path+"/history", nil, 200, &hist)
		for _, item := range hist.Items {
			if item.RunID == ref.RunID {
				t.Fatalf("history crossed %s", column)
			}
		}
		execSQL(t, c, "update xhsky_ba_report_result set "+column+"="+column+"-1 where run_id=$1", ref.RunID)
	}
	execSQL(t, c, "update b_groupperm set permission=1 where group_id=1 and sys_directory_id=170911")
	c.json("GET", runPath, nil, 403, nil)
	c.json("GET", runPath+"/pivot", nil, 200, nil)
	c.json("POST", runPath+"/pivot", layout, 200, nil)
	c.json("POST", runPath+"/pivot/export", layout, 403, nil)
	c.json("POST", runPath+"/pivot", workspace, 200, nil)
	workspace.Format = "csv"
	c.json("POST", runPath+"/pivot/export", workspace, 403, nil)
	workspace.Format = ""
	c.json("GET", runPath+"?download=1", nil, 403, nil)
	c.json("POST", path+"/quick-export", input, 403, nil)
	execSQL(t, c, "update b_groupperm set permission=0 where group_id=1 and sys_directory_id=170911")
	c.json("GET", runPath, nil, 403, nil)
	c.json("GET", runPath+"/pivot", nil, 403, nil)
	c.json("POST", runPath+"/pivot", workspace, 403, nil)
	c.json("POST", runPath+"/pivot", folded, 403, nil)
	c.json("GET", runPath+"/pivot/members/"+str(-fact), nil, 403, nil)
	execSQL(t, c, "update b_groupperm set permission=19 where group_id=1 and sys_directory_id=170911")

	c.json("DELETE", runPath, nil, 200, nil)
	c.json("GET", runPath+"/pivot", nil, 404, nil)
	c.json("GET", runPath, nil, 404, nil)
	c.json("GET", path+"/history", nil, 200, &hist)
	if hist.Stats.LastRows != 1 {
		t.Fatal("deleting a file removed run statistics")
	}
	var remaining int
	if err := c.db.QueryRow(ctx, "select size_bytes+coalesce(octet_length(pivot),0) from xhsky_ba_report_result where run_id=$1", ref.RunID).
		Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("deletion did not release bytes: %d %v", remaining, err)
	}
	execSQL(t, c, "update xhsky_ba_report_result set filename='historic.html',content=$2 where run_id=$1", ref.RunID, []byte("<p>旧交叉表</p>"))
	c.json("GET", runPath, nil, 403, nil)
	c.json("GET", runPath+"/pivot", nil, 404, nil)
}

func reportCleanupRun(t *testing.T, c *apiTest, runID string) {
	t.Helper()
	t.Cleanup(func() {
		for _, sql := range []string{
			"delete from sys_pinstance_log where run_id=$1",
			"delete from xhsky_c_job_log where run_id=$1",
			"delete from xhsky_c_job_attempt where run_id=$1",
			`with runs as (delete from xhsky_c_job_run where id=$1 returning instance_id)
			 delete from sys_pinstance where id in (select instance_id from runs)`,
		} {
			if _, err := c.db.Exec(context.Background(), sql, runID); err != nil {
				t.Error(err)
			}
		}
	})
}

func reportPreserveStatistics(t *testing.T, c *apiTest, id int64) {
	t.Helper()
	predicate := " where tenant_id=1 and actor_id=1 and template_id=" + str(id)
	ctx := context.Background()
	var saved []byte
	if err := c.db.QueryRow(ctx, `select coalesce(jsonb_agg(to_jsonb(s)), '[]') from xhsky_ba_report_statistics s`+predicate).Scan(&saved); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		execSQL(t, c, "delete from xhsky_ba_report_statistics"+predicate)
		execSQL(t, c, `insert into xhsky_ba_report_statistics select * from jsonb_populate_recordset(null::xhsky_ba_report_statistics,$1)`, saved)
	})
}

func reportJobRequest(t *testing.T, c *apiTest, path, key string, input reportQueryInput) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/api"+path+"/jobs", bytes.NewReader(raw))
	req.AddCookie(c.cookie)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-XHSKY-CSRF", c.csrf)
	req.Header.Set("Idempotency-Key", key)
	w := httptest.NewRecorder()
	c.app.ServeHTTP(w, req)
	return w
}

func reportEnqueue(t *testing.T, c *apiTest, path, key string, input reportQueryInput) system.RunRef {
	t.Helper()
	w := reportJobRequest(t, c, path, key, input)
	var ref system.RunRef
	if w.Code != 202 || json.Unmarshal(w.Body.Bytes(), &ref) != nil || ref.RunID == "" {
		t.Fatalf("submit failed: %d %s", w.Code, w.Body.String())
	}
	return ref
}

func TestReportQuotaIncludesPivot(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	tx, err := c.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	sub, err := taskSubject(ctx, tx, 1)
	if err != nil {
		t.Fatal(err)
	}
	used, err := reportBytes(ctx, tx, sub)
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("one byte over")
	rc := system.RunContext{RunID: "0", Subject: sub}
	pivot := []byte("snapshot")
	err = reportStoreReportResult(ctx, tx, rc, c.crmReport("客户分布"), "file.cus", data, pivot, time.Now(), 1, 1, used+int64(len(data)+len(pivot))-1, nil)
	if err == nil || !strings.Contains(err.Error(), "空间不足") {
		t.Fatalf("report exceeding the remaining quota was not rejected: %v", err)
	}
}

func TestConcurrentReportQuota(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	id := c.crmReport("客户分布")
	reportPreserveStatistics(t, c, id)
	path := "/e/report-query/" + str(id)
	var v struct{ Revision int64 }
	c.json("GET", path, nil, 200, &v)
	input := reportQueryInput{Revision: v.Revision}
	key := fmt.Sprintf("cx15-quota-%d", time.Now().UnixNano())
	first := reportEnqueue(t, c, path, key+"-1", input)
	reportCleanupRun(t, c, first.RunID)
	second := reportEnqueue(t, c, path, key+"-2", input)
	reportCleanupRun(t, c, second.RunID)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	firstTx, err := c.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer firstTx.Rollback(ctx)
	sub, err := taskSubject(ctx, firstTx, 1)
	if err != nil {
		t.Fatal(err)
	}
	used, err := reportBytes(ctx, firstTx, sub)
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("exact remaining bytes")
	store := func(run system.RunRef, tx pgx.Tx) error {
		return reportStoreReportResult(ctx, tx, system.RunContext{RunID: run.RunID, Subject: sub},
			id, "file.cus", data, nil, time.Now(), 10, 1, used+int64(len(data)), nil)
	}
	if err = store(first, firstTx); err != nil {
		t.Fatal(err)
	}
	secondTx, err := c.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer secondTx.Rollback(ctx)
	done := make(chan error, 1)
	go func() { done <- store(second, secondTx) }()
	if err = firstTx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err = <-done; err == nil || !strings.Contains(err.Error(), "空间不足") {
		t.Fatalf("concurrent quota writer exceeded the shared limit: %v", err)
	}
}
