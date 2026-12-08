package app

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"net/http/httptest"
	"strings"
	"testing"
	"xh-sky/server/internal/listops"
	"xh-sky/server/internal/workflow"
)

func TestG3StatePublicationAndTransition(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	form := c.crmItem("crm_product")
	base := fmt.Sprintf("/forms/%d/state/", form)
	t.Cleanup(func() {
		for _, table := range stateDraftTables {
			execSQL(t, c, "delete from "+table+" where sys_table_id=$1", form)
		}
		publishFixtureChanges(t, c)
	})
	draft := func(kind, code, raw string) {
		c.json("PUT", base+kind, calculationDraft{Code: code, Definition: json.RawMessage(raw)}, 200, nil)
	}
	execSQL(t, c, `insert into public.sys_action(id,name,sys_table_id,displaytype,actiontype,isactive)
 values(9901031,'G3_SUCCESS',$1,'objbutton','managed','Y'),(9901032,'G3_ROLLBACK',$1,'objbutton','managed','Y')`, form)
	execSQL(t, c, `update sys_action set scripts='api.select("crm_product", api.record.id);' where id=9901031;
 update sys_action set scripts='api.find("crm_product",{name:"G3 no matching record"});' where id=9901032`)
	t.Cleanup(func() { execSQL(t, c, "delete from public.sys_action where id in (9901031,9901032)") })
	draft("model", "", `{"field":"specification","states":[{"value":"OPEN","sort":1},{"value":"DONE","sort":2,"terminal":true}]}`)
	draft("locks", "closed_standard_price", `{"state":"DONE","field":"standard_price","operation":"update"}`)
	draft("transitions", "finish", `{"source":"OPEN","target":"DONE","condition":"standard_price > 0","confirmation":"确认完成？","action_id":9901031}`)
	var role int64
	if err := c.db.QueryRow(t.Context(), "insert into xhsky_group(name,sys_client_id) select 'G3 restricted',sys_client_id from xhsky_user where id=1 returning id").Scan(&role); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { execSQL(t, c, "delete from xhsky_group where id=$1", role) })
	draft("transitions", "restricted", fmt.Sprintf(`{"source":"OPEN","target":"DONE","role_id":%d}`, role))
	draft("transitions", "rollback", `{"source":"OPEN","target":"DONE","action_id":9901032}`)
	c.json("POST", "/b/publish", map[string]any{}, 200, nil)
	id := c.create("crm_product", map[string]any{"name": "G3 transition", "code": "G3-P", "category_id": c.fixtureID("select id from crm_product_category where code='FIXTURE'"), "unit": "EACH", "standard_price": 2})
	path := "/data/crm_product/" + id
	var view stateView
	c.json("GET", path+"/transitions", nil, 200, &view)
	if view.Source != "OPEN" || len(view.Choices) != 2 || view.Version == "" {
		t.Fatal(view)
	}
	input := transitionInput{Target: "DONE", Source: view.Source, Code: "finish", Version: view.Version}
	c.json("POST", path+"/transitions", input, 422, nil)
	c.json("POST", path+"/transitions", transitionInput{Source: view.Source, Version: view.Version, Target: "DONE", Code: "restricted"}, 422, nil)
	c.json("PATCH", path, map[string]any{"specification": "DONE"}, 422, nil)
	c.json("POST", path+"/transitions", transitionInput{Source: view.Source, Version: view.Version, Target: "DONE", Code: "rollback"}, 422, nil)
	// The failing G1 action rolls back the state change, so the original row version still succeeds.
	input.Confirmed = true
	input.Source = "BAD"
	c.json("POST", path+"/transitions", input, 409, nil)
	input.Source = "OPEN"
	c.json("POST", path+"/transitions", input, 200, nil)
	c.json("POST", path+"/transitions", input, 409, nil)
	c.json("PATCH", path, map[string]any{"standard_price": 3}, 422, nil)
	var sideEffects int
	if err := c.db.QueryRow(t.Context(), `select count(*) from b_audit where operation='action.step' and target_id=9901031 and details->>'source'=$1`, id).Scan(&sideEffects); err != nil || sideEffects != 1 {
		t.Fatal(sideEffects, err)
	}
	bulk := c.plan("crm_product", "selected", listops.PrepareRequest{Query: listops.Query{IDs: []string{id}}})
	out := c.execute(bulk, listops.ExecuteRequest{Key: "g3-locked-selected", Rows: []map[string]any{{"standard_price": 9}}})
	if !out.RolledBack || len(out.Rows) != 1 || out.Rows[0].Field != "standard_price" {
		t.Fatal(out)
	}
	file, err := listops.ParseFile("g3.csv", []byte("id,standard_price\n"+id+",9\n"), ',')
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("GET", "/api/a", nil).WithContext(context.WithValue(t.Context(), userKey, identity{ID: 1}))
	preview, err := c.app.listopsEngine(req).PrepareImport(t.Context(), "crm_product", file, listops.ImportOptions{Mode: "update"})
	if err != nil || len(preview.Rows) != 1 || !strings.Contains(preview.Rows[0].Error, "锁定") {
		t.Fatal(preview.Rows, err)
	}
	draft("transitions", "bad", `{"source":"DONE","target":"OPEN"}`)
	c.json("POST", "/b/publish", map[string]any{}, 422, nil)
	c.json("GET", path+"/transitions", nil, 200, &view)
	if view.Source != "DONE" || len(view.Choices) != 0 {
		t.Fatal(view)
	}
}

func TestG3MappedWorkflow(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	form := c.crmItem("crm_quote")
	base := fmt.Sprintf("/forms/%d/state/", form)
	id := c.create("crm_quote", map[string]any{"account_id": c.fixtureAccount("夹具客户甲"), "discount_pct": 40, "valid_until": "2035-12-31T23:59:59Z"})
	path := "/data/crm_quote/" + id
	readScreenVersion := func() int64 {
		t.Helper()
		var screen struct {
			Record struct {
				Version int64 `json:"_version"`
			}
		}
		c.json("GET", path+"?screen=1", nil, 200, &screen)
		if screen.Record.Version < 1 {
			t.Fatal("object screen did not return the quote workflow version")
		}
		return screen.Record.Version
	}
	beforeLine := readScreenVersion()
	c.create("crm_quote_line", map[string]any{"quote_id": id, "line_no": 10, "quantity": 2, "discount_pct": 40, "product_id": c.fixtureID("select id from crm_product where code='FIXTURE-P'")})
	var status, version, phase int64
	var business, outcome string
	read := func() {
		t.Helper()
		if err := c.db.QueryRow(t.Context(), "select review_status,version,coalesce(review_phase_id,0),quote_state,coalesce(review_state,'') from crm_quote where id=$1", id).Scan(&status, &version, &phase, &business, &outcome); err != nil {
			t.Fatal(err)
		}
	}
	serial := 0
	command := func(action string) {
		t.Helper()
		read()
		cmd := workflow.Command{Table: "crm_quote", ID: number(id), Action: action, Version: version}
		if action == "reject" || action == "accept" {
			cmd.PhaseID = phase
			if err := c.db.QueryRow(t.Context(), "select version from au_phaseinstance where id=$1", phase).Scan(&cmd.Version); err != nil {
				t.Fatal(err)
			}
		}
		serial++
		if _, err := c.app.Workflow.Execute(t.Context(), 1, cmd, fmt.Sprintf("g3-%s-%d", id, serial)); err != nil {
			t.Fatal(action, err)
		}
	}
	submitRequest := func(version int64, want int) {
		t.Helper()
		r := httptest.NewRequest("POST", "/api"+path+"/submit", nil)
		r.AddCookie(c.cookie)
		r.Header.Set("X-XHSKY-CSRF", c.csrf)
		r.Header.Set("X-XHSKY-Workflow-Version", fmt.Sprint(version))
		w := httptest.NewRecorder()
		c.app.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("submit %d, want %d: %s", w.Code, want, w.Body.String())
		}
	}
	submit := func() {
		t.Helper()
		submitRequest(readScreenVersion(), 200)
	}
	c.json("POST", path+"/submit", nil, 409, nil)
	submitRequest(beforeLine, 409)
	submit()
	read()
	if status != 3 || phase == 0 || business != "REVIEW" || outcome != "W" {
		t.Fatal(status, phase, business, outcome)
	}
	changeDate := func(want int) {
		t.Helper()
		c.json("PATCH", path, map[string]any{"_version": version, "valid_until": "2036-01-01T00:00:00Z"}, want, nil)
	}
	changeDate(422)
	var screen struct {
		Locks       map[string]string `json:"_state_locks"`
		Permissions map[string]bool   `json:"_permissions"`
	}
	c.json("GET", path, nil, 200, &screen)
	if screen.Locks["M"] != "审批中的单据不能修改" || screen.Permissions["M"] || screen.Permissions["D"] {
		t.Fatal("编辑器未使用审批守卫", screen)
	}
	var inbox struct{ Rows []map[string]any }
	c.json("GET", "/d/inbox?page_size=100", nil, 200, &inbox)
	found := false
	for _, r := range inbox.Rows {
		if number(r["id"]) == phase {
			found = true
		}
	}
	if !found {
		t.Fatal("映射单据缺少待办")
	}
	var notifications struct {
		Approval, Workflow []notificationItem
		Unread             map[string]int
	}
	c.json("GET", "/me/notifications", nil, 200, &notifications)
	var pendingKey string
	for _, item := range notifications.Approval {
		if item.Table == "crm_quote" && item.DocumentID == number(id) && item.PhaseID == phase &&
			item.Unread && strings.HasPrefix(item.Title, "报价单 ") && strings.Contains(item.Summary, "主管审批") {
			pendingKey = item.Key
		}
	}
	if pendingKey == "" {
		t.Fatalf("missing pending quote notification: %+v", notifications.Approval)
	}
	unread := notifications.Unread["approval"]
	t.Cleanup(func() {
		execSQL(t, c, "delete from xhsky_notification_read where user_id=1 and item_key=$1", pendingKey)
	})
	c.json("POST", "/me/notifications/read", map[string]any{"keys": []string{pendingKey}}, 200, nil)
	c.json("POST", "/me/notifications/read", map[string]any{"keys": []string{"invalid-key"}}, 422, nil)
	c.json("GET", "/me/notifications", nil, 200, &notifications)
	if notifications.Unread["approval"] != unread-1 {
		t.Fatal("marking one quote approval read", unread, notifications.Unread)
	}
	var bindings []calculationDraft
	c.json("GET", base+"workflow", nil, 200, &bindings)
	t.Cleanup(func() {
		execSQL(t, c, "insert into sys_workflow_binding(sys_table_id,definition) values ($1,$2) on conflict(sys_table_id) do update set definition=excluded.definition", form, bindings[0].Definition)
		publishFixtureChanges(t, c)
	})
	c.json("DELETE", base+"workflow", bindings[0], 200, nil)
	c.json("POST", "/b/publish", map[string]any{}, 422, nil)
	c.json("PUT", base+"workflow", calculationDraft{Definition: bindings[0].Definition}, 200, nil)
	command("withdraw")
	read()
	if business != "DRAFT" || outcome != "C" {
		t.Fatal(business, outcome)
	}
	changeDate(200)
	submit()
	command("reject")
	read()
	if business != "DRAFT" || outcome != "R" {
		t.Fatal(business, outcome)
	}
	submit()
	originalProgram := c.app.Workflow.Program
	c.app.Workflow.Program = func(context.Context, pgx.Tx, string, int64, int64, bool) (string, error) {
		return "", fmt.Errorf("G3 retry fixture")
	}
	command("accept")
	read()
	if status != 1 || outcome != "A" || business != "REVIEW" {
		t.Fatal("执行失败应保留审批结果", status, outcome, business)
	}
	c.app.Workflow.Program = originalProgram
	command("retry")
	read()
	if business != "APPROVED" || status != 2 || outcome != "A" {
		t.Fatal(status, business, outcome)
	}
	var detail struct {
		Version   int64
		Lifecycle map[string]any
	}
	c.json("GET", "/d/documents/crm_quote/"+id, nil, 200, &detail)
	if detail.Version != version {
		t.Fatal(detail.Version, version)
	}
	var attempts int
	if err := c.db.QueryRow(t.Context(), "select attempts from d_business_execution where id=(select execution_id from crm_quote where id=$1)", id).Scan(&attempts); err != nil || attempts != 2 {
		t.Fatal(attempts, err)
	}
	c.json("GET", "/me/notifications", nil, 200, &notifications)
	approved := 0
	failedReceipt := false
	for _, item := range notifications.Workflow {
		if item.Table == "crm_quote" && item.DocumentID == number(id) && item.Tone == "danger" && strings.Contains(item.Summary, "G3 retry fixture") {
			failedReceipt = true
		}
		if item.Table == "crm_quote" && item.DocumentID == number(id) && item.Tone == "success" {
			if !item.Unread || !strings.HasPrefix(item.Title, "报价单 ") || !strings.Contains(item.Summary, "审批") {
				t.Fatal("quote approval outcome", item)
			}
			approved++
		}
	}
	if !failedReceipt {
		t.Fatal("重试后原失败原因丢失", notifications.Workflow)
	}
	if approved != 1 {
		t.Fatalf("expected one combined approval and execution notice, got %d: %+v", approved, notifications.Workflow)
	}
	command("unsubmit")
}

// H4 (CRM-16, CRM-17, decision 3): an edge with input fields is offered before
// its condition is met; the POST writes the inputs through the ordinary record
// write path and evaluates the condition again in the same transaction.
func TestStateTransitionInputsAndFollowUpActions(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	form := c.crmItem("crm_product")
	base := fmt.Sprintf("/forms/%d/state/", form)
	t.Cleanup(func() {
		for _, table := range stateDraftTables {
			execSQL(t, c, "delete from "+table+" where sys_table_id=$1", form)
		}
		publishFixtureChanges(t, c)
	})
	draft := func(kind, code, raw string) {
		c.json("PUT", base+kind, calculationDraft{Code: code, Definition: json.RawMessage(raw)}, 200, nil)
	}
	const after, remedy = 9901041, 9901042
	execSQL(t, c, `insert into public.sys_action(id,name,description,sys_table_id,displaytype,actiontype,scripts,isactive)
 values($1,'R2_AFTER','R2 后续动作',$3,'objbutton','managed','api.select("crm_product", api.record.id);','Y'),
 ($2,'R2_REMEDY','R2 补救动作',$3,'objbutton','managed','api.select("crm_product", api.record.id);','Y')`, after, remedy, form)
	t.Cleanup(func() { execSQL(t, c, "delete from public.sys_action where id in ($1,$2)", after, remedy) })
	draft("model", "", `{"field":"specification","states":[{"value":"OPEN","sort":1},{"value":"DONE","sort":2,"terminal":true}]}`)
	draft("transitions", "upload", `{"source":"OPEN","target":"DONE","condition":"image_url != null",`+
		`"input_fields":[{"field":"image_url","required":true,"label":"产品图片"}]}`)
	draft("transitions", "reprice", `{"source":"OPEN","target":"DONE","condition":"standard_price > 100","input_fields":[{"field":"standard_price"}]}`)
	draft("transitions", "plain", fmt.Sprintf(`{"source":"OPEN","target":"DONE","condition":"standard_price > 1000","on_reject_action_id":%d}`, remedy))
	draft("transitions", "finish", fmt.Sprintf(`{"source":"OPEN","target":"DONE","condition":"standard_price > 0","after_action_id":%d}`, after))
	c.json("POST", "/b/publish", map[string]any{}, 200, nil)

	category := c.fixtureID("select id from crm_product_category where code='FIXTURE'")
	product := func(code string) string {
		return c.create("crm_product", map[string]any{"name": "R2 " + code, "code": code, "category_id": category, "unit": "EACH", "standard_price": 2})
	}
	// The state, the two input fields and the record version as stored.
	read := func(id string) (state, image, price, version string) {
		t.Helper()
		if err := c.db.QueryRow(t.Context(), `select specification,coalesce(image_url,''),standard_price::text,xmin::text
 from crm_product where id=$1`, id).Scan(&state, &image, &price, &version); err != nil {
			t.Fatal(err)
		}
		return state, image, price, version
	}
	offered := func(view stateView, code string) *edgeChoice {
		for i := range view.Choices {
			if view.Choices[i].Code == code {
				return &view.Choices[i]
			}
		}
		return nil
	}
	isBlocked := func(view stateView, code string) *blockedEdge {
		for i := range view.Blocked {
			if view.Blocked[i].Code == code {
				return &view.Blocked[i]
			}
		}
		return nil
	}
	post := func(path string, view stateView, code string, inputs map[string]any, status int) *httptest.ResponseRecorder {
		t.Helper()
		w := c.send("POST", path, transitionInput{Target: "DONE", Source: view.Source, Version: view.Version, Code: code, Inputs: inputs})
		if w.Code != status {
			t.Fatalf("%s with inputs %v: want %d got %d: %s", code, inputs, status, w.Code, w.Body.String())
		}
		return w
	}

	// Required input: missing, cleared and undeclared values are rejected without any write.
	id := product("R2-INPUT")
	path := "/data/crm_product/" + id + "/transitions"
	var view stateView
	c.json("GET", path, nil, 200, &view)
	upload := offered(view, "upload")
	if upload == nil || upload.Target != "DONE" || len(upload.InputFields) != 1 || upload.InputFields[0].Field != "image_url" ||
		!upload.InputFields[0].Required || upload.InputFields[0].Label != "产品图片" || isBlocked(view, "upload") != nil {
		t.Fatalf("edge with input fields is not offered while its condition is unmet: %+v", view)
	}
	_, wasImage, wasPrice, wasVersion := read(id)
	if wasImage != "" {
		t.Fatal("fixture starts without an image", wasImage)
	}
	const picture = "https://example.invalid/r2-product.png"
	for _, w := range []*httptest.ResponseRecorder{
		post(path, view, "upload", nil, 422),
		post(path, view, "upload", map[string]any{"image_url": nil}, 422),
		post(path, view, "upload", map[string]any{"image_url": ""}, 422),
	} {
		if !strings.Contains(w.Body.String(), "产品图片为必填项") {
			t.Fatalf("missing or cleared required input: %s", w.Body.String())
		}
	}
	if w := post(path, view, "upload", map[string]any{"image_url": picture, "unit": "BOX"}, 422); !strings.Contains(w.Body.String(), "输入字段 unit 未在此流转中声明") {
		t.Fatalf("undeclared input: %s", w.Body.String())
	}
	if state, image, price, version := read(id); state != "OPEN" || image != wasImage || price != wasPrice || version != wasVersion {
		t.Fatalf("rejected request wrote the record: %s %q %s %s", state, image, price, version)
	}
	w := post(path, view, "upload", map[string]any{"image_url": picture}, 200)
	if state, image, _, _ := read(id); state != "DONE" || image != picture {
		t.Fatalf("input was not saved with the transition: %s %q", state, image)
	}
	var done struct {
		State string `json:"state"`
	}
	if err := decodeTest(w.Body.Bytes(), &done); err != nil || done.State != "DONE" {
		t.Fatalf("transition response: %+v (%v)", done, err)
	}

	// The condition is evaluated after the write; an unmet one rolls back the input and the state.
	id = product("R2-REPRICE")
	path = "/data/crm_product/" + id + "/transitions"
	c.json("GET", path, nil, 200, &view)
	if reprice := offered(view, "reprice"); reprice == nil || len(reprice.InputFields) != 1 || reprice.InputFields[0].Required {
		t.Fatalf("optional input edge is not offered: %+v", view)
	}
	_, wasImage, wasPrice, wasVersion = read(id)
	if w := post(path, view, "reprice", map[string]any{"standard_price": 5}, 422); !strings.Contains(w.Body.String(), "当前状态、条件或角色不允许此流转") {
		t.Fatalf("unmet condition after the write: %s", w.Body.String())
	}
	if state, image, price, version := read(id); state != "OPEN" || image != wasImage || price != wasPrice || version != wasVersion {
		t.Fatalf("unmet condition did not roll back: %s %q %s (was %s) %s", state, image, price, wasPrice, version)
	}
	// Inputs take the ordinary write path, so a field the actor may not write is refused.
	var column int64
	var props *string
	if err := c.db.QueryRow(t.Context(), `select id,props from public.sys_column where sys_table_id=$1 and lower(dbname)='standard_price'`, form).
		Scan(&column, &props); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { execSQL(t, c, "update public.sys_column set props=$1 where id=$2", props, column) })
	execSQL(t, c, `update public.sys_column set props=coalesce(props,'{}')::jsonb||'{"sgrade":1000}'::jsonb where id=$1`, column)
	if w := post(path, view, "reprice", map[string]any{"standard_price": 200}, 403); !strings.Contains(w.Body.String(), "字段不可写：standard_price") {
		t.Fatalf("input without field write permission: %s", w.Body.String())
	}
	if state, _, price, version := read(id); state != "OPEN" || price != wasPrice || version != wasVersion {
		t.Fatalf("refused input wrote the record: %s %s (was %s) %s", state, price, wasPrice, version)
	}
	execSQL(t, c, "update public.sys_column set props=$1 where id=$2", props, column)

	// Edges without inputs keep their rule: an unmet one is blocked with its remedy action.
	id = product("R2-FOLLOW-UP")
	path = "/data/crm_product/" + id + "/transitions"
	c.json("GET", path, nil, 200, &view)
	finish := offered(view, "finish")
	if finish == nil || finish.AfterAction == nil || finish.AfterAction.ID != after || finish.AfterAction.Label != "R2 后续动作" || len(finish.InputFields) != 0 {
		t.Fatalf("follow-up action missing from the offered edge: %+v", view.Choices)
	}
	blocked := isBlocked(view, "plain")
	if blocked == nil || blocked.Target != "DONE" || blocked.OnRejectAction == nil || blocked.OnRejectAction.ID != remedy ||
		blocked.OnRejectAction.Label != "R2 补救动作" || offered(view, "plain") != nil || len(view.Blocked) != 1 {
		t.Fatalf("unmet edge is not blocked with its remedy action: %+v", view)
	}
	if w := post(path, view, "finish", map[string]any{"image_url": picture}, 422); !strings.Contains(w.Body.String(), "此流转不接受输入字段") {
		t.Fatalf("inputs on an edge without input fields: %s", w.Body.String())
	}
	if state, image, _, _ := read(id); state != "OPEN" || image != "" {
		t.Fatalf("refused inputs were written: %s %q", state, image)
	}
	w = post(path, view, "finish", nil, 200)
	var result struct {
		State       string    `json:"state"`
		AfterAction *followUp `json:"after_action"`
	}
	if err := decodeTest(w.Body.Bytes(), &result); err != nil || result.State != "DONE" || result.AfterAction == nil ||
		result.AfterAction.ID != after || result.AfterAction.Label != "R2 后续动作" {
		t.Fatalf("transition response: %+v (%v)", result, err)
	}
	if state, _, _, _ := read(id); state != "DONE" {
		t.Fatalf("transition was not applied: %s", state)
	}
}
