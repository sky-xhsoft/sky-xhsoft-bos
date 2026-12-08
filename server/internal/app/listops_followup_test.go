package app

import (
	"context"
	"fmt"

	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/listops"
)

// 开发计划 E（E1）：修改结果集后台执行完成的消息与失败记录重试、下载完整预览、同时复制明细。

func TestListopsResultBackgroundMessageAndRetryFailed(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	request := httptest.NewRequest("GET", "/api/a", nil).WithContext(context.WithValue(ctx, userKey, identity{ID: 1}))
	engine := c.app.listopsEngine(request)
	prefix := fmt.Sprintf("E1-result-%d-", time.Now().UnixNano())
	_, err := c.db.Exec(ctx, `insert into sys_dw_tools(name,sys_dw_link,sys_client_id,sys_org_id)
select $1 || i::text, case when i<=3 then 'new' else 'old' end,0,0 from generate_series(1,105) i`, prefix)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, "delete from sys_dw_tools where name like $1", prefix+"%")
	})
	p := c.plan("sys_dw_tools", "result", listops.PrepareRequest{Query: listops.Query{Filter: map[string]any{"name": prefix}},
		Assignments: map[string]listops.Assignment{"sys_dw_link": {Mode: "value", Value: "new"}}})
	if len(p.Rows) != 105 || p.Unchanged != 3 {
		t.Fatal("preview rows / unchanged", len(p.Rows), p.Unchanged)
	}
	failing := map[int64]bool{}
	for _, row := range p.Rows[50:52] {
		id, _ := strconv.ParseInt(row.Record.ID, 10, 64)
		failing[id] = true
	}
	written := map[int64]int{}
	c.app.MutationHook = func(_ context.Context, _ pgx.Tx, event MutationEvent) error {
		if event.Table != "sys_dw_tools" {
			return nil
		}
		written[event.ID]++
		if failing[event.ID] {
			return fail(422, "E1 test failure")
		}
		return nil
	}
	defer func() { c.app.MutationHook = nil }()
	var queued listops.Outcome
	c.json("POST", "/a/operations/"+p.ID+"/execute", listops.ExecuteRequest{Key: "e1-background-01", Background: true}, 200, &queued)
	if queued.State != "queued" {
		t.Fatal(queued)
	}
	// Queued rows have not failed. A retry cannot start them before the worker.
	c.json("POST", "/a/operations/"+p.ID+"/execute", listops.ExecuteRequest{Key: "e1-unattempted-01", RetryFailed: true, Indexes: []int{51}}, 422, nil)
	claim, err := c.app.System.ClaimOperation(ctx, "E1-test", p.ID)
	if err != nil || claim == nil {
		t.Fatal("result operation not claimed", err)
	}
	if err = c.app.System.Execute(ctx, "E1-test", *claim); err != nil {
		t.Fatal(err)
	}
	out, err := engine.Status(ctx, p.ID)
	if err != nil || out.State != "partial" || out.Succeeded != 100 || out.Failed != 2 || out.Skipped != 3 || out.Unchanged != 3 {
		t.Fatal("background outcome", out, err)
	}
	for _, row := range p.Rows {
		if !row.Unchanged {
			continue
		}
		id, _ := strconv.ParseInt(row.Record.ID, 10, 64)
		if written[id] != 0 {
			t.Fatal("unchanged row was written", id)
		}
	}
	// The operator's message: 消息 → 后台任务 shows the counts and where to retry.
	var message string
	if err = c.db.QueryRow(ctx, `select coalesce(message,'') from xhsky_c_job_run where handler_key='list.import'
 and params->>'operation_id'=$1 order by id desc limit 1`, p.ID).Scan(&message); err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"修改结果集", "成功 100 条", "失败 2 条", "跳过 3 条", "更多 → 修改结果集", "重试"} {
		if !strings.Contains(message, part) {
			t.Fatal("completion message", message)
		}
	}
	var feed struct {
		Job []notificationItem `json:"job"`
	}
	c.json("GET", "/me/notifications", nil, 200, &feed)
	found := false
	for _, item := range feed.Job {
		if strings.Contains(item.Summary, message) {
			found = true
			if want := "修改结果集 #" + queued.RunID; item.Title != want {
				t.Errorf("completion title = %q, want %q", item.Title, want)
			}
		}
	}
	if !found {
		t.Fatal("completion message not in the operator's notifications", feed.Job)
	}
	// The entry: the table's recent result-set operations.
	var recent struct {
		Operations []listops.OperationSummary `json:"operations"`
	}
	c.json("GET", "/a/lists/sys_dw_tools/operations?kind=result", nil, 200, &recent)
	if len(recent.Operations) == 0 || recent.Operations[0].OperationID != p.ID || recent.Operations[0].Failed != 2 {
		t.Fatal("recent operations", recent.Operations)
	}
	// Retry rules.
	c.json("POST", "/a/operations/"+p.ID+"/execute", listops.ExecuteRequest{Key: "e1-retry-bad-01", RetryFailed: true, Indexes: []int{1}}, 422, nil)
	c.json("POST", "/a/operations/"+p.ID+"/execute", listops.ExecuteRequest{Key: "e1-retry-bad-02", Indexes: []int{51}}, 422, nil)
	// Retry one failed row only, while it still fails.
	before := map[int64]int{}
	for id, n := range written {
		before[id] = n
	}
	single := c.execute(p, listops.ExecuteRequest{Key: "e1-retry-one-01", RetryFailed: true, Indexes: []int{p.Rows[50].Index}})
	if single.Failed != 2 || single.Succeeded != 100 {
		t.Fatal("single retry", single)
	}
	for id, n := range written {
		first, _ := strconv.ParseInt(p.Rows[50].Record.ID, 10, 64)
		if id != first && n != before[id] {
			t.Fatal("retry of one row touched another row", id)
		}
	}
	// Retry all failed rows after the cause is gone: only those rows are written.
	failing = map[int64]bool{}
	written = map[int64]int{}
	retried := c.execute(p, listops.ExecuteRequest{Key: "e1-retry-all-01", RetryFailed: true})
	if retried.State != "succeeded" || retried.Succeeded != 102 || retried.Failed != 0 || retried.Unchanged != 3 {
		t.Fatal("retry outcome", retried)
	}
	if len(written) != 2 {
		t.Fatal("retry wrote rows other than the failed ones", written)
	}
	written = map[int64]int{}
	replay := c.execute(p, listops.ExecuteRequest{Key: "e1-retry-all-01", RetryFailed: true})
	if len(written) != 0 || replay.Failed != 0 || replay.Succeeded != retried.Succeeded {
		t.Fatal("retry receipt replay", replay, written)
	}
	c.json("POST", "/a/operations/"+p.ID+"/execute", listops.ExecuteRequest{Key: "e1-retry-all-01", RetryFailed: true, Indexes: []int{51}}, 409, nil)
	original := c.execute(p, listops.ExecuteRequest{Key: "e1-background-01", Background: true})
	if original.State != "partial" || original.Failed != 2 || len(written) != 0 {
		t.Fatal("completed background receipt", original)
	}
	var links int
	_ = c.db.QueryRow(ctx, "select count(*) from sys_dw_tools where name like $1 and sys_dw_link='new'", prefix+"%").Scan(&links)
	if links != 105 {
		t.Fatal("rows after retry", links)
	}
	c.json("POST", "/a/operations/"+p.ID+"/execute", listops.ExecuteRequest{Key: "e1-retry-none-01", RetryFailed: true}, 422, nil)
	// A failed run keeps the plan beyond the preview hour so the message can lead to a retry.
	var expires time.Time
	_ = c.db.QueryRow(ctx, "select expires_at from a_list_operation where id=$1", p.ID).Scan(&expires)
	if time.Until(expires) < 2*time.Hour {
		t.Fatal("failed result plan not kept for retry", expires)
	}
	var automatic listops.Outcome
	c.json("POST", "/a/operations/"+p.ID+"/execute", map[string]any{"key": "e1-automatic-large"}, 200, &automatic)
	if automatic.State != "queued" || automatic.RunID == "" {
		t.Fatal("automatic threshold", automatic)
	}
	execSQL(t, c, "update xhsky_c_job_run set status='cancelled',finished_at=now() where id=$1", automatic.RunID)

}

func TestListopsResultPreviewExport(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	prefix := fmt.Sprintf("E1-preview-%d-", time.Now().UnixNano())
	same := c.create("sys_dw_tools", map[string]any{"name": prefix + "a", "sys_dw_link": "keep"})
	other := c.create("sys_dw_tools", map[string]any{"name": prefix + "b", "sys_dw_link": "before"})
	if _, err := c.db.Exec(ctx, `insert into sys_dw_tools(name,sys_dw_link,sys_client_id,sys_org_id)
select $1 || i::text, 'before', 0, 0 from generate_series(1,21) i`, prefix); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = c.db.Exec(ctx, "delete from sys_dw_tools where name like $1", prefix+"%") })
	p := c.plan("sys_dw_tools", "result", listops.PrepareRequest{Query: listops.Query{Filter: map[string]any{"name": prefix}},
		Assignments: map[string]listops.Assignment{"sys_dw_link": {Mode: "value", Value: "keep"}}})
	if len(p.Rows) != 23 || p.Unchanged != 1 {
		t.Fatal(p.Rows, p.Unchanged)
	}
	var artifact listops.Artifact
	for _, format := range []string{"xlsx", "xls", "csv"} {
		c.json("POST", "/a/operations/"+p.ID+"/preview-export", map[string]any{"format": format}, 200, &artifact)
		if artifact.Rows != len(p.Rows) || !strings.HasSuffix(artifact.Filename, "."+format) {
			t.Fatal(artifact)
		}
		download := c.send("GET", "/a/files/"+artifact.ID, nil)
		if download.Code != 200 {
			t.Fatal(download.Body.String())
		}
		sheet, err := listops.ParseFile(artifact.Filename, download.Body.Bytes(), ',')
		if err != nil || len(sheet.Rows) != len(p.Rows)+1 {
			t.Fatal("full preview row count", len(sheet.Rows), err)
		}
		oldCol := slices.IndexFunc(sheet.Rows[0], func(label string) bool { return strings.HasSuffix(label, "（原值）") })
		if oldCol < 0 || !strings.HasSuffix(sheet.Rows[0][oldCol+1], "（新值）") {
			t.Fatal(sheet.Rows[0])
		}
		for i, row := range sheet.Rows[1:] {
			want := "待修改"
			if p.Rows[i].Unchanged {
				want = listops.UnchangedMessage
			}
			if row[oldCol] != p.Rows[i].Record.Values["sys_dw_link"] || row[oldCol+1] != "keep" || row[len(row)-1] != want {
				t.Fatal("unexpected preview row", i+1, row)
			}
		}
	}
	c.json("POST", "/a/operations/"+p.ID+"/preview-export", map[string]any{"format": "pdf"}, 422, nil)
	selected := c.plan("sys_dw_tools", "selected", listops.PrepareRequest{Query: listops.Query{IDs: []string{same, other}}})
	c.json("POST", "/a/operations/"+selected.ID+"/preview-export", map[string]any{}, 422, nil)

	// Export right (directory permission bit E) is required, as for 导出.
	var userID, groupID, dir int64
	if err := c.db.QueryRow(ctx, `insert into xhsky_user(username,display_name,password_hash,isactive)
 values('e1_preview_user','E1','x',true) on conflict(username) do update set isactive=true returning id`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if err := c.db.QueryRow(ctx, "insert into xhsky_group(name,isactive) values('E1预览组',true) returning id").Scan(&groupID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, "delete from b_groupperm where group_id=$1", groupID)
		_, _ = c.db.Exec(ctx, "delete from xhsky_group_user where group_id=$1", groupID)
		_, _ = c.db.Exec(ctx, "delete from xhsky_group where id=$1", groupID)
		_, _ = c.db.Exec(ctx, "delete from a_list_operation where actor_id=$1", userID)
		_, _ = c.db.Exec(ctx, "delete from xhsky_user where id=$1", userID)
	})
	if err := c.db.QueryRow(ctx, "select sys_directory_id from sys_table where name='SYS_DW_TOOLS'").Scan(&dir); err != nil {
		t.Fatal(err)
	}
	if _, err := c.db.Exec(ctx, "insert into xhsky_group_user(user_id,group_id) values($1,$2)", userID, groupID); err != nil {
		t.Fatal(err)
	}
	if _, err := c.db.Exec(ctx, `insert into b_groupperm(group_id,sys_directory_id,permission,sqlfilter,fkfilters)
 values($1,$2,3,'{"kind":"true"}','[]')`, groupID, dir); err != nil {
		t.Fatal(err)
	}
	publishFixtureChanges(t, c)
	userRequest := httptest.NewRequest("GET", "/api/a", nil).WithContext(context.WithValue(ctx, userKey, identity{ID: userID}))
	engine := c.app.listopsEngine(userRequest)
	own, err := engine.Prepare(ctx, "sys_dw_tools", "result", listops.PrepareRequest{Query: listops.Query{Filter: map[string]any{"name": prefix}},
		Assignments: map[string]listops.Assignment{"sys_dw_link": {Mode: "value", Value: "keep"}}})
	if err != nil {
		t.Fatal("restricted user cannot preview", err)
	}
	if _, err = engine.PreviewExport(ctx, own.ID, listops.PreviewExportRequest{Format: "xlsx"}); err == nil {
		t.Fatal("preview export ignored the export right")
	}
	// Another user cannot export someone else's preview.
	if _, err = engine.PreviewExport(ctx, p.ID, listops.PreviewExportRequest{Format: "xlsx"}); err == nil {
		t.Fatal("preview export crossed the owner boundary")
	}
	// The generated preview cannot be used after its source leaves the caller's scope.
	c.json("DELETE", "/data/sys_dw_tools/"+other, nil, 200, nil)
	c.json("GET", "/a/files/"+artifact.ID, nil, 403, nil)
	c.json("POST", "/a/operations/"+p.ID+"/preview-export", map[string]any{}, 403, nil)
}

func TestListopsUnchangedVersionConflict(t *testing.T) {
	c := newAPITest(t)
	id := c.create("sys_dw_tools", map[string]any{"name": "E1-conflict", "sys_dw_link": "initial"})
	p := c.plan("sys_dw_tools", "result", listops.PrepareRequest{
		Query:       listops.Query{Filter: map[string]any{"name": "E1-conflict"}},
		Assignments: map[string]listops.Assignment{"sys_dw_link": {Mode: "value", Value: "initial"}},
	})
	if p.Unchanged != 1 || len(p.Rows) != 1 {
		t.Fatal("unexpected preview", p.Unchanged, len(p.Rows))
	}
	// An unexpired plan prepared by the previous version has no unchanged markers.
	if _, err := c.db.Exec(context.Background(), `update a_list_operation
set payload=(payload-'unchanged') #- '{rows,0,unchanged}' where id=$1`, p.ID); err != nil {
		t.Fatal(err)
	}
	var restored struct {
		Plan listops.Plan `json:"plan"`
	}
	c.json("GET", "/a/operations/"+p.ID, nil, 200, &restored)
	if restored.Plan.Unchanged != 1 || !restored.Plan.Rows[0].Unchanged {
		t.Fatal("legacy preview lost frozen unchanged markers")
	}
	c.json("PATCH", "/data/sys_dw_tools/"+id, map[string]any{"sys_dw_link": "edited"}, 200, nil)
	result := c.execute(p, listops.ExecuteRequest{Key: "e1-unchanged-conflict"})
	if result.Failed != 1 || result.Skipped != 0 || result.Rows[0].ID != id {
		t.Fatal("stale row reported unchanged", result)
	}
}

func TestListopsCopyIncludeDetails(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	group := c.create("sys_limitvalue_group", map[string]any{"name": "E1-details"})
	c.create("sys_limitvalue", map[string]any{"sys_limitvalue_group_id": group, "value": "E1A", "description": "first"})
	c.create("sys_limitvalue", map[string]any{"sys_limitvalue_group_id": group, "value": "E1B", "description": "second"})
	// The fixed parent comes from the relationship even when the field cannot be written directly.
	var parentMask string
	if err := c.db.QueryRow(ctx, "select mask from sys_column where id=36").Scan(&parentMask); err != nil {
		t.Fatal(err)
	}
	execSQL(t, c, "update sys_column set mask=overlay(mask placing '0' from 2 for 1) where id=36")
	t.Cleanup(func() { execSQL(t, c, "update sys_column set mask=$1 where id=36", parentMask) })
	// The tab is not bundled: details are copied only on request.
	if _, err := c.db.Exec(ctx, "update sys_refbytable set is_bundled_when_copy='N' where id=40"); err != nil {
		t.Fatal(err)
	}
	children := func(id string) int {
		var n int
		_ = c.db.QueryRow(ctx, "select count(*) from sys_limitvalue where sys_limitvalue_group_id=$1", id).Scan(&n)
		return n
	}
	cleanupCopy := func(id string) {
		t.Cleanup(func() {
			_, _ = c.db.Exec(ctx, "delete from sys_limitvalue where sys_limitvalue_group_id=$1", id)
			_, _ = c.db.Exec(ctx, "delete from sys_limitvalue_group where id=$1", id)
		})
	}
	p := c.plan("sys_limitvalue_group", "copy", listops.PrepareRequest{Query: listops.Query{IDs: []string{group}}})
	var detail *listops.Detail
	for i := range p.Rows[0].Details {
		if p.Rows[0].Details[i].Table == "sys_limitvalue" {
			detail = &p.Rows[0].Details[i]
		}
	}
	if detail == nil || detail.Count != 2 || !detail.Readable || !detail.Creatable || detail.Bundled {
		t.Fatal("copy plan details", p.Rows[0].Details)
	}
	// Default: details are not copied.
	plain := c.execute(p, listops.ExecuteRequest{Key: "e1-copy-plain-01"})
	if plain.Succeeded != 1 {
		t.Fatal(plain)
	}
	cleanupCopy(plain.Rows[0].ID)
	if n := children(plain.Rows[0].ID); n != 0 {
		t.Fatal("details copied without include_details", n)
	}
	// include_details: master and details in one transaction; a detail failure rolls back the master.
	p = c.plan("sys_limitvalue_group", "copy", listops.PrepareRequest{Query: listops.Query{IDs: []string{group}}})
	var before, after int
	_ = c.db.QueryRow(ctx, "select count(*) from sys_limitvalue_group where name='E1-details'").Scan(&before)
	childWrites := 0
	c.app.MutationHook = func(_ context.Context, _ pgx.Tx, event MutationEvent) error {
		if event.Stage == "AC" && event.Table == "sys_limitvalue" {
			childWrites++
			if childWrites == 2 {
				return fail(422, "E1 detail rejected")
			}
		}
		return nil
	}
	failed := c.execute(p, listops.ExecuteRequest{Key: "e1-copy-detail-fail", IncludeDetails: true})
	c.app.MutationHook = nil
	if failed.Succeeded != 0 || failed.Failed != 1 || childWrites != 2 {
		t.Fatal(failed)
	}
	_ = c.db.QueryRow(ctx, "select count(*) from sys_limitvalue_group where name='E1-details'").Scan(&after)
	if after != before {
		t.Fatal("detail failure kept the copied master")
	}
	copied := c.execute(p, listops.ExecuteRequest{Key: "e1-copy-detail-ok-1", IncludeDetails: true})
	if copied.Succeeded != 1 {
		t.Fatal(copied)
	}
	cleanupCopy(copied.Rows[0].ID)
	if n := children(copied.Rows[0].ID); n != 2 {
		t.Fatal("details not copied", n)
	}
	var values string
	_ = c.db.QueryRow(ctx, "select string_agg(value,',' order by value) from sys_limitvalue where sys_limitvalue_group_id=$1", copied.Rows[0].ID).Scan(&values)
	if values != "E1A,E1B" {
		t.Fatal("detail values", values)
	}
	// include_details is only for copy.
	selected := c.plan("sys_limitvalue_group", "selected", listops.PrepareRequest{Query: listops.Query{IDs: []string{group}}})
	c.json("POST", "/a/operations/"+selected.ID+"/execute", listops.ExecuteRequest{Key: "e1-copy-wrong-kind", IncludeDetails: true}, 422, nil)

	// Without the create right on the detail table the whole copy is refused with a reason.
	var mask string
	if err := c.db.QueryRow(ctx, "select mask from sys_table where name='SYS_LIMITVALUE'").Scan(&mask); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, "update sys_table set mask=$1 where name='SYS_LIMITVALUE'", mask)
		publishMetadata(t, c)
	})
	if _, err := c.db.Exec(ctx, "update sys_table set mask=replace($1,'A','') where name='SYS_LIMITVALUE'", mask); err != nil {
		t.Fatal(err)
	}
	publishMetadata(t, c)
	denied := c.plan("sys_limitvalue_group", "copy", listops.PrepareRequest{Query: listops.Query{IDs: []string{group}}})
	for _, d := range denied.Rows[0].Details {
		if d.Table == "sys_limitvalue" && (d.Creatable || d.Reason == "") {
			t.Fatal("detail without create right reported creatable", d)
		}
	}
	_ = c.db.QueryRow(ctx, "select count(*) from sys_limitvalue_group where name='E1-details'").Scan(&before)
	response := c.send("POST", "/a/operations/"+denied.ID+"/execute", listops.ExecuteRequest{Key: "e1-copy-denied-01", IncludeDetails: true})
	if response.Code != 403 || !strings.Contains(response.Body.String(), "新增权限") {
		t.Fatal("copy with details lacking create right", response.Code, response.Body.String())
	}
	_ = c.db.QueryRow(ctx, "select count(*) from sys_limitvalue_group where name='E1-details'").Scan(&after)
	if after != before {
		t.Fatal("refused copy wrote the master")
	}
	// The same copy without details is still allowed.
	alone := c.execute(denied, listops.ExecuteRequest{Key: "e1-copy-denied-02"})
	if alone.Succeeded != 1 {
		t.Fatal(alone)
	}
	cleanupCopy(alone.Rows[0].ID)

	// No child rows would be written, so the missing create right does not block the copy.
	empty := c.plan("sys_limitvalue_group", "copy", listops.PrepareRequest{Query: listops.Query{IDs: []string{alone.Rows[0].ID}}})
	result := c.execute(empty, listops.ExecuteRequest{Key: "f4-copy-empty-child", IncludeDetails: true})
	if result.Succeeded != 1 || children(result.Rows[0].ID) != 0 {
		t.Fatal("empty child blocked or copied", result)
	}
	cleanupCopy(result.Rows[0].ID)

	// An unreadable relationship is skipped even when it has rows.
	if _, err := c.db.Exec(ctx, "update sys_table set mask=replace(replace($1,'A',''),'Q','') where name='SYS_LIMITVALUE'", mask); err != nil {
		t.Fatal(err)
	}
	publishMetadata(t, c)
	hidden := c.plan("sys_limitvalue_group", "copy", listops.PrepareRequest{Query: listops.Query{IDs: []string{group}}})
	result = c.execute(hidden, listops.ExecuteRequest{Key: "f4-copy-hidden-child", IncludeDetails: true})
	if result.Succeeded != 1 || children(result.Rows[0].ID) != 0 {
		t.Fatal("hidden child blocked or copied", result)
	}
	cleanupCopy(result.Rows[0].ID)
}

func TestListopsResultRunTransactions(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	prefix := "E1-row-commit-"
	for i := 0; i < 3; i++ {
		c.create("sys_dw_tools", map[string]any{"name": fmt.Sprint(prefix, i), "sys_dw_link": "old"})
	}
	p := c.plan("sys_dw_tools", "result", listops.PrepareRequest{Strategy: "atomic", Query: listops.Query{Filter: map[string]any{"name": prefix}},
		Assignments: map[string]listops.Assignment{"sys_dw_link": {Mode: "value", Value: "new"}}})
	if len(p.Rows) != 3 {
		t.Fatal(len(p.Rows))
	}
	req := listops.ExecuteRequest{Key: "e1-short-transaction", Background: true}
	queued := c.execute(p, req)
	if queued.State != "queued" || queued.RunID == "" || !strings.Contains(queued.Message, "按行提交") {
		t.Fatal(queued)
	}
	path := "/a/operations/" + p.ID + "/execute"
	c.json("POST", path, listops.ExecuteRequest{Key: req.Key}, 409, nil)
	replay := c.execute(p, req)
	if replay.State != "queued" || replay.RunID != queued.RunID {
		t.Fatal(replay)
	}
	claim, err := c.app.System.ClaimOperation(ctx, "e1-row-worker", p.ID)
	if err != nil || claim == nil {
		t.Fatal(err)
	}
	replay = c.execute(p, req)
	if replay.State != "running" || replay.RunID != queued.RunID {
		t.Fatal(replay)
	}
	// A separate connection observes the first business write and receipt while the second
	// row is uncommitted. Request cancellation before the second transaction's commit check.
	c.app.MutationHook = func(ctx context.Context, _ pgx.Tx, event MutationEvent) error {
		if event.Stage != "CheckMutable" || fmt.Sprint(event.ID) != p.Rows[1].Record.ID {
			return nil
		}
		var writes, receipts int
		err := c.db.QueryRow(ctx, `select (select count(*) from sys_dw_tools where name like $1 and sys_dw_link='new'),
jsonb_array_length(results) from a_list_operation where id=$2`, prefix+"%", p.ID).Scan(&writes, &receipts)
		if err != nil || writes != 1 || receipts != 1 {
			t.Errorf("prior commit: writes=%d receipts=%d err=%v", writes, receipts, err)
		}
		_, err = c.db.Exec(ctx, "update xhsky_c_job_run set cancel_requested=true where id=$1", queued.RunID)
		return err
	}
	defer func() { c.app.MutationHook = nil }()
	if err = c.app.System.Execute(ctx, "e1-row-worker", *claim); err != nil {
		t.Fatal(err)
	}
	c.app.MutationHook = nil
	replay = c.execute(p, req)
	if replay.State != "cancelled" || replay.Succeeded != 1 || len(replay.Rows) != 1 || replay.Rows[0].ID != p.Rows[0].Record.ID {
		t.Fatal(replay)
	}
	var count int
	if err = c.db.QueryRow(ctx, "select count(*) from sys_dw_tools where name like $1 and sys_dw_link='new'", prefix+"%").Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
	// A later run for the same operation must never replace the original run's status.
	req.Key = "e1-cancel-before-claim"
	next := c.execute(p, req)
	execSQL(t, c, "update xhsky_c_job_run set status='cancelled',finished_at=now() where id=$1", next.RunID)
	replay = c.execute(p, req)
	if replay.State != "cancelled" || replay.RunID != next.RunID {
		t.Fatal(replay)
	}
	req.Key = "e1-short-transaction"
	if replay = c.execute(p, req); replay.RunID != queued.RunID || replay.Succeeded != 1 {
		t.Fatal(replay)
	}
	// An old queue entry has only the system request key and a synchronous payload.
	req.Key = "e1-pre-reservation"
	old := c.execute(p, req)
	execSQL(t, c, `update xhsky_c_job_run set params=jsonb_set(params,'{request,background}','false'),status='cancelled',finished_at=now() where id=$1`, old.RunID)
	execSQL(t, c, "delete from a_list_attempt where operation_id=$1 and request_key=$2", p.ID, req.Key)
	if replay = c.execute(p, req); replay.State != "cancelled" || replay.RunID != old.RunID {
		t.Fatal(replay)
	}
	c.json("POST", path, listops.ExecuteRequest{Key: req.Key}, 409, nil)

}

func TestListopsUnchangedRequiresValidationAndRowAccess(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	c.create("sys_listuiconf", config("E1-unchanged-validate"))
	prepare := func(v any) listops.Plan {
		p := c.plan("sys_listuiconf", "result", listops.PrepareRequest{Query: listops.Query{Filter: map[string]any{"name": "E1-unchanged-validate"}},
			Assignments: map[string]listops.Assignment{"pagesize": {Mode: "value", Value: v}}})
		if p.Unchanged != 1 {
			t.Fatal(p)
		}
		return p
	}
	out := c.execute(prepare("10/1"), listops.ExecuteRequest{Key: "e1-invalid-number"})
	if out.Failed != 1 || out.Skipped != 0 || !strings.Contains(out.Rows[0].Error, "数字") {
		t.Fatal(out)
	}
	// Keep the row readable through a second group while the write grant excludes it.
	var group int64
	if err := c.db.QueryRow(ctx, "insert into xhsky_group(name,isactive) values('E1只读行',true) returning id").Scan(&group); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		execSQL(t, c, "delete from b_groupperm where group_id=$1", group)
		execSQL(t, c, "delete from xhsky_group_user where group_id=$1", group)
		execSQL(t, c, "delete from xhsky_group where id=$1", group)
	})
	execSQL(t, c, "insert into xhsky_group_user(group_id,user_id) values($1,1)", group)
	execSQL(t, c, `insert into b_groupperm(group_id,sys_directory_id,permission,sqlfilter,fkfilters)
values($1,150201,1,'{"kind":"true"}','[]')`, group)
	var old []byte
	if err := c.db.QueryRow(ctx, "select sqlfilter from b_groupperm where group_id=1 and sys_directory_id=150201").Scan(&old); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		execSQL(t, c, "update b_groupperm set sqlfilter=$1 where group_id=1 and sys_directory_id=150201", old)
	})
	execSQL(t, c, `update b_groupperm set sqlfilter='{"kind":"false"}' where group_id=1 and sys_directory_id=150201`)
	out = c.execute(prepare(10), listops.ExecuteRequest{Key: "e1-row-access-denied"})
	if out.Failed != 1 || out.Skipped != 0 {
		t.Fatal(out)
	}
}

func TestListopsPreviewFrozenReferences(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	c.create("sys_listdataconf", map[string]any{"name": "E1-frozen-ref", "sys_table_id": 150004, "mainurl": "/", "maintarget": "_self"})
	const linkedID = 119890
	execSQL(t, c, `insert into sys_column(id,sys_table_id,dbname,description,coltype,mask,isactive,xhsky_source)
values($1,150001,'SYS_TABLE_ID;SYS_TABLECATEGORY_ID;NAME','关联分类','VARCHAR2(80)','0010101000','Y','{"physical":false,"key":"e1_linked_category"}')`, linkedID)
	t.Cleanup(func() { execSQL(t, c, "delete from sys_column where id=$1", linkedID) })
	// Publish fixed scopes first. Moving only the target's data afterwards keeps
	// the source schema and primary record visible throughout the test.
	for _, id := range []int{10010, 10011} {
		var old *string
		if err := c.db.QueryRow(ctx, "select filter from sys_table where id=$1", id).Scan(&old); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { execSQL(t, c, "update sys_table set filter=$1 where id=$2", old, id) })
		field := "description"
		if id == 10011 {
			field = "name"
		}
		execSQL(t, c, "update sys_table set filter=$1 where id=$2", fmt.Sprintf(`{"kind":"predicate","field":"%s","op":"ne","values":["E1-hidden-target"]}`,
			field), id)
	}
	p := c.plan("sys_listdataconf", "result", listops.PrepareRequest{Query: listops.Query{Filter: map[string]any{"name": "E1-frozen-ref"}},
		Assignments: map[string]listops.Assignment{"sys_table_id": {Mode: "value", Value: 150002}}})
	if len(p.Rows) != 1 || p.Rows[0].Record.Values["e1_linked_category"] == nil || p.Rows[0].Record.Values["sys_table_id__label"] == nil {
		t.Fatal(p.Rows)
	}
	path := "/a/operations/" + p.ID + "/preview-export"
	var file listops.Artifact
	c.json("POST", path, map[string]any{}, 200, &file)
	c.manualPublication = true
	for _, tc := range []struct {
		name, table, field string
		id                 int
	}{{"new target", "sys_table", "description", 150002}, {"old target", "sys_table", "description", 150004}, {"linked target", "sys_tablecategory",
		"name", 150099}} {
		t.Run(tc.name, func(t *testing.T) {
			var old *string
			if err := c.db.QueryRow(ctx, "select "+tc.field+" from "+tc.table+" where id=$1", tc.id).Scan(&old); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { execSQL(t, c, "update "+tc.table+" set "+tc.field+"=$1 where id=$2", old, tc.id) })
			execSQL(t, c, "update "+tc.table+" set "+tc.field+"='E1-hidden-target' where id=$1", tc.id)
			var detail struct{ Plan listops.Plan }
			c.json("GET", "/a/operations/"+p.ID, nil, 200, &detail)
			row := detail.Plan.Rows[0]
			if row.Record.Values["name"] != "E1-frozen-ref" || len(row.Record.LinkSources) > 0 {
				t.Fatal("visible record or private paths", row.Record)
			}
			switch tc.name {
			case "old target":
				for _, key := range []string{"sys_table_id", "sys_table_id_label", "sys_table_id__label", "sys_table_id_ak"} {
					if row.Record.Values[key] != nil {
						t.Fatal("revoked source reference", key, row.Record.Values[key])
					}
				}
			case "new target":
				if _, assigned := detail.Plan.Assignments["sys_table_id"]; assigned || row.Draft["sys_table_id"] != nil {
					t.Fatal("revoked proposed target", row.Draft, detail.Plan.Assignments)
				}
			case "linked target":
				if assignment := detail.Plan.Assignments["sys_table_id"]; assignment.Mode != "value" || fmt.Sprint(assignment.Value) != "150002" {
					t.Fatal("stored assignment missing", detail.Plan.Assignments)
				}
				if row.Record.Values["e1_linked_category"] != nil || row.Record.Values["sys_table_id__label"] == nil {
					t.Fatal("linked column projection", row.Record.Values)
				}
			}
			for _, w := range []*httptest.ResponseRecorder{c.send("POST", path, map[string]any{}), c.send("GET", "/a/files/"+file.ID, nil)} {
				if w.Code != 403 || !strings.Contains(w.Body.String(), "重新生成") {
					t.Fatal(w.Code, w.Body.String()[:min(160, w.Body.Len())])
				}
			}
		})
	}
}

func TestListopsCopyDetailLimitAndBundledPreflight(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	group := c.create("sys_limitvalue_group", map[string]any{"name": "E1-bounded-read"})
	execSQL(t, c, `insert into sys_limitvalue(sys_limitvalue_group_id,value,description)
select $1,i::text,'detail' from generate_series(1,$2::int) i`, group, listops.MaxScopeRows+2)
	t.Cleanup(func() { execSQL(t, c, "delete from sys_limitvalue where sys_limitvalue_group_id=$1", group) })
	p := c.plan("sys_limitvalue_group", "copy", listops.PrepareRequest{Query: listops.Query{IDs: []string{group}}})
	path := "/a/operations/" + p.ID + "/execute"
	r := c.send("POST", path, listops.ExecuteRequest{Key: "e1-limit-preflight", IncludeDetails: true})
	if r.Code != 422 || !strings.Contains(r.Body.String(), "超过上限") {
		t.Fatal(r.Code, r.Body.String())
	}

	// Lock only the row beyond LIMIT+1 on another connection. The writer's
	// overflow probe must finish without waiting for that lock.
	func() {
		blocker, err := c.db.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer blocker.Rollback(ctx)
		if _, err = blocker.Exec(ctx, "select id from sys_limitvalue where sys_limitvalue_group_id=$1 order by id desc limit 1 for update", group); err != nil {
			t.Fatal(err)
		}
		tx, err := c.db.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		if _, err = tx.Exec(ctx, "set local lock_timeout='1s'"); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("POST", "/api/a", nil).WithContext(context.WithValue(ctx, userKey, identity{ID: 1}))
		k := listopsKernel{c.app, req}
		err = k.copyChildren(k.WithTx(ctx, tx), "sys_limitvalue_group", group, 0, true, func(Tab, *Model, map[string]any) error {
			t.Fatal("oversized detail set reached the writer")
			return nil
		})
		if err == nil || !strings.Contains(err.Error(), "超过上限") {
			t.Fatal("bounded FOR UPDATE", err)
		}
	}()

	// One-to-one bundled tabs must undergo the same pre-write permission check.
	execSQL(t, c, "delete from sys_limitvalue where sys_limitvalue_group_id=$1 and value<>'1'", group)
	var assoc, bundled, mask string
	if err := c.db.QueryRow(ctx, "select assoctype,is_bundled_when_copy from sys_refbytable where id=40").Scan(&assoc, &bundled); err != nil {
		t.Fatal(err)
	}
	if err := c.db.QueryRow(ctx, "select mask from sys_table where id=10004").Scan(&mask); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		execSQL(t, c, "update sys_refbytable set assoctype=$1,is_bundled_when_copy=$2 where id=40", assoc, bundled)
		execSQL(t, c, "update sys_table set mask=$1 where id=10004", mask)
	})
	execSQL(t, c, "update sys_refbytable set assoctype='1',is_bundled_when_copy='Y' where id=40")
	execSQL(t, c, "update sys_table set mask=replace(mask,'A','') where id=10004")
	p = c.plan("sys_limitvalue_group", "copy", listops.PrepareRequest{Query: listops.Query{IDs: []string{group}}})
	c.app.MutationHook = func(context.Context, pgx.Tx, MutationEvent) error {
		t.Error("master write started before preflight")
		return nil
	}
	defer func() { c.app.MutationHook = nil }()
	c.json("POST", "/a/operations/"+p.ID+"/execute", listops.ExecuteRequest{Key: "e1-bundled-one-denied", IncludeDetails: true}, 403, nil)
}

func TestListopsRecursiveDetailPreflight(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	var subsystem, mask string
	if err := c.db.QueryRow(ctx, "select sys_subsystem_id::text from sys_tablecategory where id=150099").Scan(&subsystem); err != nil {
		t.Fatal(err)
	}
	if err := c.db.QueryRow(ctx, "select mask from sys_table where id=10010").Scan(&mask); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { execSQL(t, c, "update sys_table set mask=$1 where id=10010", mask) })
	// Put a known grandchild on the source path subsystem → category → table.
	for _, rel := range []struct {
		parent, child int
		fk, bundled   string
	}{{14443, 10011, "SYS_SUBSYSTEM_ID", "N"}, {10011, 10010, "SYS_TABLECATEGORY_ID", "Y"}} {
		var id int64
		if err := c.db.QueryRow(ctx, `insert into sys_refbytable(sys_table_id,sys_refby_table_id,sys_refby_column_id,orderno,description,is_bundled_when_copy)
values($1,$2,(select id from sys_column where sys_table_id=$2 and dbname=$3),-1000,'E1递归明细',$4) returning id`, rel.parent, rel.child, rel.fk,
			rel.bundled).Scan(&id); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { execSQL(t, c, "delete from sys_refbytable where id=$1", id) })
	}
	execSQL(t, c, "update sys_table set mask=replace(mask,'A','') where id=10010")
	p := c.plan("sys_subsystem", "copy", listops.PrepareRequest{Query: listops.Query{IDs: []string{subsystem}}})
	if !slices.ContainsFunc(p.Rows[0].Details, func(d listops.Detail) bool {
		return d.Table == "sys_tablecategory" && d.Creatable && strings.Contains(d.CopyBlocked, "E1递归明细")
	}) {
		t.Fatal("grandchild denial missing from copy preview", p.Rows[0].Details)
	}
	c.app.MutationHook = func(context.Context, pgx.Tx, MutationEvent) error {
		t.Error("master write began before grandchild authorization")
		return nil
	}
	defer func() { c.app.MutationHook = nil }()
	w := c.send("POST", "/a/operations/"+p.ID+"/execute", listops.ExecuteRequest{Key: "e1-recursive-denied", IncludeDetails: true})
	if w.Code != 403 || !strings.Contains(w.Body.String(), "E1递归明细") {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestListopsResultTimeoutKeepsCommittedRows(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		c.create("sys_dw_tools", map[string]any{"name": fmt.Sprint("E1-timeout-", i), "sys_dw_link": "initial"})
	}
	prepare := func(value string) listops.Plan {
		return c.plan("sys_dw_tools", "result", listops.PrepareRequest{Query: listops.Query{Filter: map[string]any{"name": "E1-timeout-"}},
			Assignments: map[string]listops.Assignment{"sys_dw_link": {Mode: "value", Value: value}}})
	}
	small := prepare("initial")
	var sync listops.Outcome
	c.json("POST", "/a/operations/"+small.ID+"/execute", map[string]any{"key": "e1-automatic-small"}, 200, &sync)
	if sync.State != "succeeded" || sync.Unchanged != 2 || sync.RunID != "" {
		t.Fatal(sync)
	}
	p := prepare("done")
	req := listops.ExecuteRequest{Key: "e1-timeout-worker", Background: true}
	c.execute(p, req)
	claim, err := c.app.System.ClaimOperation(ctx, "E1-deadline", p.ID)
	if err != nil || claim == nil {
		t.Fatal(err)
	}
	c.app.MutationHook = func(ctx context.Context, _ pgx.Tx, event MutationEvent) error {
		if fmt.Sprint(event.ID) == p.Rows[1].Record.ID && event.Stage == "CheckMutable" {
			<-ctx.Done()
			return ctx.Err()
		}
		return nil
	}
	defer func() { c.app.MutationHook = nil }()
	deadline, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	if err = c.app.System.Execute(deadline, "E1-deadline", *claim); err != nil {
		t.Fatal(err)
	}
	out := c.execute(p, req)
	if out.State != "timed_out" || out.Succeeded != 1 || len(out.Rows) != 1 || out.Rows[0].ID != p.Rows[0].Record.ID {
		t.Fatal(out)
	}
	var count int
	if err = c.db.QueryRow(ctx, "select count(*) from sys_dw_tools where name like 'E1-timeout-%' and sys_dw_link='done'").Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
}

func TestListopsParentCopyProjectedValues(t *testing.T) {
	c := newAPITest(t)
	group := c.create("sys_limitvalue_group", map[string]any{"name": "F4-parent"})
	child := c.create("sys_limitvalue", map[string]any{"sys_limitvalue_group_id": group, "value": "F4", "description": "source"})
	const where = " from sys_column where sys_table_id=10004 and dbname='DESCRIPTION'"
	var mask string
	var def *string
	if err := c.db.QueryRow(context.Background(), "select mask, defaultvalue"+where).Scan(&mask, &def); err != nil {
		t.Fatal(err)
	}
	set := func(mask string, def any) {
		execSQL(t, c, "update sys_column set mask=$1,defaultvalue=$2 where sys_table_id=10004 and dbname='DESCRIPTION'", mask, def)
	}
	t.Cleanup(func() { set(mask, def) })
	draft := func() map[string]any {
		p := c.plan("sys_limitvalue", "copy", listops.PrepareRequest{
			Query: listops.Query{IDs: []string{child}, Parent: &listops.Parent{Table: "sys_limitvalue_group", ID: group}},
		})
		return p.Rows[0].Draft
	}
	set("1100100000", "F4-default") // regular list only
	if v := draft()["description"]; v != "F4-default" {
		t.Fatal("hidden source overwrote default", v)
	}
	set("1100010000", "F4-default") // child list only
	if v := draft()["description"]; v != "source" {
		t.Fatal("child-scene source missing", v)
	}
	execSQL(t, c, "update sys_limitvalue set description=null where id=$1", child)
	if v, ok := draft()["description"]; !ok || v != nil {
		t.Fatal("projected null was replaced with default", v, ok)
	}
	const fkWhere = " where sys_table_id=10004 and dbname='SYS_LIMITVALUE_GROUP_ID'"
	var fkMask string
	if err := c.db.QueryRow(context.Background(), "select mask from sys_column"+fkWhere).Scan(&fkMask); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { execSQL(t, c, "update sys_column set mask=$1"+fkWhere, fkMask) })
	execSQL(t, c, "update sys_column set mask='1100010000'"+fkWhere)
	plan := c.plan("sys_limitvalue", "copy", listops.PrepareRequest{
		Query: listops.Query{IDs: []string{child}, Parent: &listops.Parent{Table: "sys_limitvalue_group", ID: group}},
	})
	var detail struct{ Plan listops.Plan }
	c.json("GET", "/a/operations/"+plan.ID, nil, 200, &detail)
	for _, p := range []listops.Plan{plan, detail.Plan} {
		row := p.Rows[0]
		if fmt.Sprint(row.Record.Values["sys_limitvalue_group_id"]) != group ||
			row.Record.Values["sys_limitvalue_group_id__label"] != "F4-parent" ||
			fmt.Sprint(row.Draft["sys_limitvalue_group_id"]) != group {
			t.Fatal("child-scene reference was lost", row)
		}
	}

}

func TestListopsResumeConditionRules(t *testing.T) {
	c := newAPITest(t)
	group := c.create("sys_limitvalue_group", map[string]any{"name": "F4-rules"})
	c.create("sys_limitvalue", map[string]any{"sys_limitvalue_group_id": group, "value": "F4-rules", "description": "rule"})
	var display *string
	const fieldWhere = " where sys_table_id=10004 and dbname='SYS_LIMITVALUE_GROUP_ID'"
	if err := c.db.QueryRow(context.Background(), "select displaytype from sys_column"+fieldWhere).Scan(&display); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { execSQL(t, c, "update sys_column set displaytype=$1"+fieldWhere, display) })
	execSQL(t, c, "update sys_column set displaytype='popup-multi'"+fieldWhere)
	rules := []any{map[string]any{"filter": map[string]any{"name": "F4"}, "label": "stale", "count": 600}, map[string]any{"ids": []any{group}, "exclude": true}}
	request := listops.PrepareRequest{Query: listops.Query{Filter: map[string]any{"value": "F4-rules"}}, Assignments: map[string]listops.Assignment{
		"sys_limitvalue_group_id": {Mode: "value", Value: map[string]any{"rules": rules}}, "description": {Mode: "value", Value: "other"}}}
	read := func() listops.Plan {
		p := c.plan("sys_limitvalue", "result", request)
		var data struct{ Plan listops.Plan }
		c.json("GET", "/a/operations/"+p.ID, nil, 200, &data)
		return data.Plan
	}
	p := read()
	want := map[string]any{"rules": []any{
		map[string]any{"filter": map[string]any{"name": "F4"}, "exclude": false},
		map[string]any{"ids": []any{group}, "exclude": true},
	}}
	if p.ResumeError != "" || len(p.Rows) != 1 ||
		listops.Digest(p.Assignments["sys_limitvalue_group_id"].Value) != listops.Digest(want) ||
		listops.Digest(p.Rows[0].Draft["sys_limitvalue_group_id"]) != listops.Digest(want) {
		t.Fatal("condition rules lost", p.ResumeError, p.Assignments, p.Rows)
	}
	for _, mode := range []string{"quick", "input"} {
		rules[0] = map[string]any{"filter": map[string]any{"modifierid": map[string]any{mode: "admin", "ids": []any{group}}}}
		mixed := read()
		if !strings.Contains(mixed.ResumeError, "混用") || mixed.Rows[0].Draft["sys_limitvalue_group_id"] != nil ||
			mixed.Assignments["sys_limitvalue_group_id"].Mode != "" {
			t.Fatal("mixed filter resumed", mixed.ResumeError, mixed.Assignments)
		}
	}
	rules[0] = map[string]any{"filter": map[string]any{"name": map[string]any{"quick": "F4", "input": "unused"}}}
	quick := read()
	wantQuick := map[string]any{"rules": []any{
		map[string]any{"filter": map[string]any{"name": map[string]any{"quick": "F4"}}, "exclude": false},
		map[string]any{"ids": []any{group}, "exclude": true},
	}}
	if quick.ResumeError != "" || listops.Digest(quick.Assignments["sys_limitvalue_group_id"].Value) != listops.Digest(wantQuick) {
		t.Fatal("quick priority", quick.ResumeError, quick.Assignments)
	}
	rules[1] = map[string]any{"ids": []any{"999999999999"}, "exclude": true}
	p = read()
	if _, ok := p.Assignments["sys_limitvalue_group_id"]; ok || p.ResumeError == "" || p.Assignments["description"].Value != "other" {
		t.Fatal("unsafe partial resume", p.ResumeError, p.Assignments)
	}
}

func TestListopsFormulaDraftAfterLinkedAccessChange(t *testing.T) {
	c := newAPITest(t)
	group := c.create("sys_limitvalue_group", map[string]any{"name": "900211"})
	c.create("sys_limitvalue", map[string]any{"sys_limitvalue_group_id": group, "value": "F4-formula", "description": "public", "orderno": 900212})
	const linkedID = 119889
	execSQL(t, c, `insert into sys_column(id,sys_table_id,dbname,description,coltype,mask,isactive,xhsky_source)
values($1,10004,'SYS_LIMITVALUE_GROUP_ID;NAME','关联数值','VARCHAR2(80)','0010101000','Y','{"physical":false,"key":"f4_linked_amount"}')`, linkedID)
	t.Cleanup(func() { execSQL(t, c, "delete from sys_column where id=$1", linkedID) })
	var filter *string
	if err := c.db.QueryRow(context.Background(), "select filter from sys_table where name='SYS_LIMITVALUE_GROUP'").Scan(&filter); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { execSQL(t, c, "update sys_table set filter=$1 where name='SYS_LIMITVALUE_GROUP'", filter) })
	execSQL(t, c, `update sys_table set filter='{"kind":"predicate","field":"name","op":"ne","values":["F4-hidden-formula"]}' where name='SYS_LIMITVALUE_GROUP'`)
	request := listops.PrepareRequest{Query: listops.Query{Filter: map[string]any{"value": "F4-formula"}}, Assignments: map[string]listops.Assignment{
		"orderno": {Mode: "formula", Value: "${OLD.f4_linked_amount + 1}"}, "description": {Mode: "value", Value: "public"}}}
	p := c.plan("sys_limitvalue", "result", request)
	legacy := c.plan("sys_limitvalue", "result", request)
	execSQL(t, c, "update a_list_operation set payload=payload-'formula_inputs' where id=$1", legacy.ID)
	c.manualPublication = true
	read := func(id string) listops.Plan {
		var response struct{ Plan listops.Plan }
		c.json("GET", "/a/operations/"+id, nil, 200, &response)
		return response.Plan
	}
	if plan := read(p.ID); plan.Rows[0].Draft["orderno"] == nil || !plan.Rows[0].Unchanged || plan.Unchanged != 1 {
		t.Fatal("visible comparison was hidden", plan)
	}
	if out := c.execute(p, listops.ExecuteRequest{Key: "f4-rv3-unchanged"}); out.Unchanged != 1 {
		t.Fatal("expected skipped receipt", out)
	}
	execSQL(t, c, "update sys_limitvalue_group set name='F4-hidden-formula' where id=$1", group)
	for _, id := range []string{p.ID, legacy.ID} {
		plan := read(id)
		row := plan.Rows[0]
		if !row.ComparisonHidden || row.Unchanged || plan.Unchanged != 0 {
			t.Fatal("revoked comparison leaked", plan)
		}
		if row.Record.Values["f4_linked_amount"] != nil || row.Draft["orderno"] != nil || row.Draft["description"] != "public" {
			t.Fatal("revoked formula dependency", row)
		}
	}
	var data struct{ Outcome listops.Outcome }
	c.json("GET", "/a/operations/"+p.ID, nil, 200, &data)
	if data.Outcome.Unchanged != 0 || data.Outcome.Skipped != 0 || len(data.Outcome.Rows) != 0 {
		t.Fatal("hidden comparison in receipt", data.Outcome)
	}
	var recent struct{ Operations []listops.OperationSummary }
	c.json("GET", "/a/lists/sys_limitvalue/operations?kind=result", nil, 200, &recent)
	if !slices.ContainsFunc(recent.Operations, func(op listops.OperationSummary) bool {
		return op.OperationID == p.ID && op.Unchanged == 0 && op.Skipped == 0
	}) {
		t.Fatal("hidden comparison in recent counts", recent)
	}

}
