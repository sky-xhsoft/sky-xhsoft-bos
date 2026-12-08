package workflow_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"xh-sky/server/internal/testfixtures"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/workflow"
)

type rtFixture struct {
	*fixture
	serial int
	svc    *workflow.Runtime
}

func runtimeSetup(t *testing.T) *rtFixture {
	f := setup(t)
	return &rtFixture{fixture: f, svc: f.handler.Workflow}
}
func (f *rtFixture) key() string { f.serial++; return fmt.Sprintf("%s%d", f.prefix, f.serial) }
func (f *rtFixture) sql(q string, args ...any) {
	f.t.Helper()
	if _, err := f.db.Exec(context.Background(), q, args...); err != nil {
		f.t.Fatal(err)
	}
}
func (f *rtFixture) user(label string) int64 {
	f.t.Helper()
	var id int64
	err := f.db.QueryRow(context.Background(), `insert into xhsky_user(username,display_name,password_hash)
 select $1,$2,password_hash from xhsky_user where id=1 returning id`, f.key(), label).Scan(&id)
	if err != nil {
		f.t.Fatal(err)
	}
	return id
}
func (f *rtFixture) doc(name string) int64 {
	return f.create(testfixtures.Document, map[string]any{"name": f.prefix + name, "amount_cents": 12000})
}
func (f *rtFixture) flow(name string, permit int, users []int64, extra map[string]any) (int64, int64) {
	f.serial++
	pid := f.create("au_process", map[string]any{"name": f.prefix + name, "sys_table_id": testfixtures.DocumentID, "priority": 1000 + f.serial,
		"filterobj": fmt.Sprintf(`{"name":%q}`, f.prefix+name)})
	vals := map[string]any{"name": f.prefix + name + "-1", "au_process_id": pid, "orderno": 10, "permit_num": permit, "waittime": 1}
	for k, v := range extra {
		vals[k] = v
	}
	filter, hasFilter := vals["filterobj"]
	delete(vals, "filterobj")
	phase := f.create("au_phase", vals)
	if hasFilter {
		f.call("PATCH", fmt.Sprintf("/data/au_phase/%d", phase), map[string]any{"_version": 1, "filterobj": filter}, "", 200)
	}
	for _, u := range users {
		f.create("au_phase_user", map[string]any{"au_phase_id": phase, "sys_user_id": u})
	}
	return pid, phase
}
func (f *rtFixture) command(actor int64, c workflow.Command) workflow.Result {
	f.t.Helper()
	out, err := f.svc.Execute(context.Background(), actor, c, f.key())
	if err != nil {
		f.t.Fatalf("%s: %v", c.Action, err)
	}
	return out
}
func (f *rtFixture) bad(actor int64, c workflow.Command, status int) {
	f.t.Helper()
	_, err := f.svc.Execute(context.Background(), actor, c, f.key())
	var e *workflow.Error
	if !errors.As(err, &e) || e.Status != status {
		f.t.Fatalf("%s want %d: %v", c.Action, status, err)
	}
}
func (f *rtFixture) start(id int64) workflow.Result {
	return f.command(1, workflow.Command{Table: testfixtures.Document, Action: "submit", ID: id,
		Version: int64(f.row(testfixtures.Document, id)["version"].(float64))})
}
func (f *rtFixture) version(phase int64) int64 {
	return int64(f.count("select version from au_phaseinstance where id=$1", phase))
}
func (f *rtFixture) vote(actor, phase int64, action string) workflow.Result {
	return f.command(actor, workflow.Command{Table: testfixtures.Document, Action: action, PhaseID: phase, Version: f.version(phase), Comments: "意见"})
}
func TestRuntimeLifecycle(t *testing.T) {
	f := runtimeSetup(t)
	u := f.user("审核甲")
	v := f.user("审核乙")
	ctx := context.Background()
	t.Run("MatchPriorityConditionAndPinnedStages", func(t *testing.T) {
		pid, h := f.flow("priority", 2, []int64{u, v}, nil)
		second := f.create("au_phase", map[string]any{"name": f.prefix + "second", "au_process_id": pid, "orderno": 20, "permit_num": 1, "succ_action": "A"})
		_ = second
		high := f.create("au_process", map[string]any{"name": f.prefix + "high", "sys_table_id": testfixtures.DocumentID, "priority": 99999,
			"filterobj": fmt.Sprintf(`{"name":%q,"amount_cents":{"min":50000}}`, f.prefix+"priority")})
		f.create("au_phase", map[string]any{"name": f.prefix + "highphase", "au_process_id": high, "orderno": 10, "permit_num": 1, "succ_action": "R"})
		id := f.doc("priority")
		r := f.start(id)
		if r.Status != 3 || r.Approval != "W" {
			t.Fatal(r)
		}
		f.call("PATCH", fmt.Sprintf("/data/q4_test_document/%d", id), map[string]any{"_version": r.Version, "amount_cents": 1}, "", 409)
		// Definition changes must not lower the running threshold or alter the later auto action.
		f.call("PATCH", fmt.Sprintf("/data/au_phase/%d", h), map[string]any{"_version": f.row("au_phase", h)["version"], "permit_num": 1}, "", 200)
		f.call("PATCH", fmt.Sprintf("/data/au_phase/%d", second), map[string]any{"_version": f.row("au_phase", second)["version"], "succ_action": "R"}, "", 200)
		r = f.vote(u, r.PhaseID, "accept")
		if r.Status != 3 {
			t.Fatal("snapshot threshold changed", r)
		}
		r = f.vote(v, r.PhaseID, "accept")
		if r.Status != 2 || r.Approval != "A" || r.Execution != "succeeded" {
			t.Fatal(r)
		}
		if f.count("select count(*) from au_phaseinstance where round_id=$1 and state='A'", r.RoundID) != 2 {
			t.Fatal("later stage not pinned")
		}
		if f.count("select count(*) from q4_test_posting where document_id=$1", id) != 1 {
			t.Fatal("callback count")
		}
		if f.count("select count(*) from au_comments where tablename='q4_test_document' and record_id=$1", id) != 2 {
			t.Fatal("comments missing")
		}
		f.bad(u, workflow.Command{Table: testfixtures.Document, Action: "reject", PhaseID: r.PhaseID, Version: f.version(r.PhaseID)}, 409)
	})
	t.Run("RejectThresholdResubmitVoidAndUnsubmit", func(t *testing.T) {
		_, _ = f.flow("resubmit", 2, []int64{u, v, 1}, map[string]any{"reject_num": 2})
		id := f.doc("resubmit")
		r := f.start(id)
		first := r.RoundID
		f.bad(1, workflow.Command{Table: testfixtures.Document, Action: "unsubmit", ID: id, Version: r.Version}, 409)
		f.bad(1, workflow.Command{Table: testfixtures.Document, Action: "void", ID: id, Version: r.Version}, 409)
		r = f.vote(u, r.PhaseID, "reject")
		if r.Status != 3 {
			t.Fatal("one rejection ended round", r)
		}
		r = f.vote(v, r.PhaseID, "reject")
		if r.Status != 1 || r.Approval != "R" {
			t.Fatal(r)
		}
		r = f.command(1, workflow.Command{Table: testfixtures.Document, Action: "void", ID: id, Version: r.Version})
		f.bad(1, workflow.Command{Table: testfixtures.Document, Action: "submit", ID: id, Version: r.Version}, 409)
		r = f.command(1, workflow.Command{Table: testfixtures.Document, Action: "unvoid", ID: id, Version: r.Version})
		f.call("PATCH", fmt.Sprintf("/data/q4_test_document/%d", id), map[string]any{"_version": r.Version, "description": "修订"}, "", 200)
		r = f.start(id)
		if r.RoundID == first {
			t.Fatal("reused rejected round")
		}
		r = f.vote(u, r.PhaseID, "accept")
		r = f.vote(v, r.PhaseID, "accept")
		r = f.command(1, workflow.Command{Table: testfixtures.Document, Action: "unsubmit", ID: id, Version: r.Version})
		if r.Status != 1 ||
			f.count("select count(*) from au_phaseinstance where round_id=$1", first) != 1 {
			t.Fatal("unsubmit lost history", r)
		}
		if f.count("select count(*) from q4_test_posting where document_id=$1 and reversed", id) != 1 {
			t.Fatal("business reversal missing")
		}
	})
	t.Run("NoMatchZeroStageInactiveAndAutomaticReject", func(t *testing.T) {
		id := f.doc("no-match")
		r := f.start(id)
		if r.Status != 2 {
			t.Fatal(r)
		}
		pid := f.create("au_process", map[string]any{"name": f.prefix + "empty", "sys_table_id": testfixtures.DocumentID,
			"filterobj": fmt.Sprintf(`{"name":%q}`, f.prefix+"empty")})
		id = f.doc("empty")
		f.bad(1, workflow.Command{Table: testfixtures.Document, Action: "submit", ID: id, Version: 1}, 422)
		inactive := f.create("au_phase", map[string]any{"name": f.prefix + "inactive", "au_process_id": pid, "orderno": 10, "permit_num": 1})
		f.call("PATCH", fmt.Sprintf("/data/au_phase/%d", inactive), map[string]any{"_version": f.row("au_phase", inactive)["version"], "isactive": "N"}, "", 200)
		f.bad(1, workflow.Command{Table: testfixtures.Document, Action: "submit", ID: id, Version: 1}, 422)
		f.flow("no-people", 1, nil, nil)
		id = f.doc("no-people")
		r = f.start(id)
		if r.Status != 1 || r.Approval != "R" || !strings.Contains(r.Message, "人数不足") {
			t.Fatal(r)
		}
		if f.count("select count(*) from d_workflow_round where id=$1", r.RoundID) != 1 {
			t.Fatal("auto rejection rolled back")
		}
		f.flow("auto-fail", 1, nil, map[string]any{"filterobj": `{"amount_cents":{"min":99999}}`, "fail_action": "R"})
		id = f.doc("auto-fail")
		r = f.start(id)
		if r.Approval != "R" {
			t.Fatal(r)
		}
		f.flow("auto-approve", 1, []int64{u}, map[string]any{"succ_action": "A"})
		id = f.doc("auto-approve")
		r = f.start(id)
		if r.Status != 2 || f.count("select count(*) from au_pi_user where au_pi_id=$1 and state='W'", r.PhaseID) != 1 {
			t.Fatal("invented automatic votes", r)
		}
		if f.count("select count(*) from au_comments where record_id=$1 and tablename='q4_test_document'", id) != 0 {
			t.Fatal("invented comments")
		}
	})
	t.Run("CommentsAppendOnlyAndTaskReadAuthorization", func(t *testing.T) {
		f.flow("access", 1, []int64{u}, nil)
		id := f.doc("access")
		r := f.start(id)
		if _, err := f.svc.Detail(ctx, u, "", 0, r.PhaseID); err != nil {
			t.Fatal("task-specific read denied", err)
		}
		if _, err := f.svc.Detail(ctx, v, "", 0, r.PhaseID); err == nil {
			t.Fatal("unrelated user read document")
		}
		f.command(u, workflow.Command{Table: testfixtures.Document, Action: "comment", ID: id, Comments: "人工批注"})
		f.bad(v, workflow.Command{Table: testfixtures.Document, Action: "comment", ID: id, Comments: "越权"}, 403)
		f.bad(u, workflow.Command{Table: testfixtures.Document, Action: "comment", ID: id, Comments: strings.Repeat("长", 256)}, 422)
		r = f.vote(u, r.PhaseID, "accept")
		detail, err := f.svc.Detail(ctx, u, testfixtures.Document, id, 0)
		if err != nil {
			t.Fatal(err)
		}
		comments := detail["comments"].([]map[string]any)
		if len(comments) != 2 || comments[0]["content"] != "(批准)意见" {
			t.Fatal(comments)
		}
		f.call("PATCH", fmt.Sprintf("/data/au_comments/%v", comments[0]["id"]), map[string]any{"content": "改写"}, "", 403)
	})
}

func TestRuntimeThresholds(t *testing.T) {
	one := int64(1)
	two := int64(2)
	cases := []struct {
		name       string
		a, r, n, p int64
		reject     *int64
		want       string
	}{
		{"accept precedes reject", 2, 2, 4, 2, &two, "A"}, {"all of N", 1, 0, 2, 2, nil, "W"},
		{"any of N", 1, 0, 3, 1, nil, "A"}, {"K of N", 2, 1, 4, 3, nil, "W"},
		{"accept impossible", 0, 2, 3, 2, nil, "R"}, {"explicit reject", 0, 1, 4, 2, &one, "R"},
		{"null reject is not one", 0, 1, 4, 2, nil, "W"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := workflow.EvaluateThresholds(c.a, c.r, c.n, c.p, c.reject); got != c.want {
				t.Fatal(got)
			}
		})
	}
}

type failingSubmitter struct{ testfixtures.Submitter }

func (failingSubmitter) Execute(ctx context.Context, tx pgx.Tx, doc map[string]any, eid, actor int64) (string, error) {
	if _, err := (testfixtures.Submitter{}).Execute(ctx, tx, doc, eid, actor); err != nil {
		return "", err
	}
	return "", errors.New("演示业务校验失败")
}

type failingNotice struct{}

func (failingNotice) RecordTx(context.Context, pgx.Tx, workflow.Notice) error {
	return errors.New("outbox write failed")
}
func TestRuntimeExecutionAndConcurrency(t *testing.T) {
	f := runtimeSetup(t)
	ctx := context.Background()
	u := f.user("并发甲")
	v := f.user("并发乙")
	t.Run("ConcurrentSubmitAndPayloadConflict", func(t *testing.T) {
		f.flow("concurrent-submit", 1, []int64{u}, nil)
		id := f.doc("concurrent-submit")
		c := workflow.Command{Table: testfixtures.Document, Action: "submit", ID: id, Version: 1}
		key := f.key()
		out := make([]workflow.Result, 8)
		errs := make([]error, 8)
		var wg sync.WaitGroup
		for i := range out {
			wg.Add(1)
			go func() { defer wg.Done(); out[i], errs[i] = f.svc.Execute(ctx, 1, c, key) }()
		}
		wg.Wait()
		for i := range out {
			if errs[i] != nil || out[i].RoundID != out[0].RoundID {
				t.Fatal(errs, out)
			}
		}
		if f.count("select count(*) from d_workflow_round where document_id=$1 and document_table='q4_test_document'", id) != 1 {
			t.Fatal("double round")
		}
		c.Version = 2
		if _, err := f.svc.Execute(ctx, 1, c, key); err == nil {
			t.Fatal("key payload conflict accepted")
		}
	})
	t.Run("SameTodoRetryAndConflictingDecision", func(t *testing.T) {
		f.flow("same-vote", 1, []int64{u}, nil)
		id := f.doc("same-vote")
		r := f.start(id)
		c := workflow.Command{Table: testfixtures.Document, Action: "accept", PhaseID: r.PhaseID, Version: 1, Comments: "一次"}
		key := f.key()
		errs := make([]error, 8)
		var wg sync.WaitGroup
		for i := range errs {
			wg.Add(1)
			go func() { defer wg.Done(); _, errs[i] = f.svc.Execute(ctx, u, c, key) }()
		}
		wg.Wait()
		for _, err := range errs {
			if err != nil {
				t.Fatal(err)
			}
		}
		if f.count("select count(*) from au_comments where tablename='q4_test_document' and record_id=$1", id) != 1 {
			t.Fatal("duplicate comment")
		}
		f.bad(u, workflow.Command{Table: testfixtures.Document, Action: "reject", PhaseID: r.PhaseID, Version: 1}, 409)
		if f.count("select count(*) from q4_test_posting where document_id=$1", id) != 1 {
			t.Fatal("duplicate callback")
		}
	})
	t.Run("TwoSimultaneousVotesVersionConflictThenExactlyOneAdvance", func(t *testing.T) {
		f.flow("two-votes", 2, []int64{u, v}, nil)
		id := f.doc("two-votes")
		r := f.start(id)
		actors := []int64{u, v}
		errs := make([]error, 2)
		var wg sync.WaitGroup
		keys := []string{f.key(), f.key()}
		for i := range actors {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, errs[i] = f.svc.Execute(ctx, actors[i],
					workflow.Command{Table: testfixtures.Document, Action: "accept", PhaseID: r.PhaseID, Version: 1}, keys[i])
			}()
		}
		wg.Wait()
		conflicts := 0
		for i, err := range errs {
			if err != nil {
				var e *workflow.Error
				if !errors.As(err, &e) || e.Status != 409 {
					t.Fatal(err)
				}
				conflicts++
				f.vote(actors[i], r.PhaseID, "accept")
			}
		}
		if conflicts != 1 ||
			f.count("select count(*) from q4_test_posting where document_id=$1", id) != 1 {
			t.Fatal("lost vote or double advance", conflicts)
		}
	})
	t.Run("FailedBusinessRollbackRetainsApprovalAndRetryOnce", func(t *testing.T) {
		f.flow("business-failure", 1, []int64{u}, nil)
		id := f.doc("business-failure")
		r := f.start(id)
		f.svc.Submitters[testfixtures.Document] = failingSubmitter{}
		r = f.vote(u, r.PhaseID, "accept")
		f.svc.Submitters[testfixtures.Document] = testfixtures.Submitter{}
		if r.Approval != "A" || r.Status != 1 || r.Execution != "failed" || !strings.Contains(r.Message, "提交失败") {
			t.Fatal(r)
		}
		if f.count("select count(*) from q4_test_posting where document_id=$1", id) != 0 {
			t.Fatal("failed business writes persisted")
		}
		if f.count("select count(*) from xhsky_c_notification where document_id=$1 and kind='BUSINESS_SUBMITTED'", id) != 0 {
			t.Fatal("false success notice")
		}
		f.bad(1, workflow.Command{Table: testfixtures.Document, Action: "submit", ID: id, Version: r.Version}, 409)
		f.call("PATCH", fmt.Sprintf("/data/q4_test_document/%d", id), map[string]any{"_version": r.Version, "name": "changed"}, "", 409)
		c := workflow.Command{Table: testfixtures.Document, Action: "retry", ID: id, Version: r.Version}
		key := f.key()
		errs := make([]error, 4)
		var wg sync.WaitGroup
		for i := range errs {
			wg.Add(1)
			go func() { defer wg.Done(); _, errs[i] = f.svc.Execute(ctx, 1, c, key) }()
		}
		wg.Wait()
		for _, err := range errs {
			if err != nil {
				t.Fatal(err)
			}
		}
		if f.count("select count(*) from q4_test_posting where document_id=$1", id) != 1 ||
			f.count("select attempts from d_business_execution where id=$1", r.ExecutionID) != 2 {
			t.Fatal("retry duplicated")
		}
		if f.count("select count(*) from au_comments where record_id=$1 and tablename='q4_test_document'", id) != 1 {
			t.Fatal("retry cast another vote")
		}
	})
	t.Run("DirectSubmitFailureAndOutboxFailureRollBack", func(t *testing.T) {
		id := f.doc("direct-failure")
		f.svc.Submitters[testfixtures.Document] = failingSubmitter{}
		f.bad(1, workflow.Command{Table: testfixtures.Document, Action: "submit", ID: id, Version: 1}, 422)
		f.svc.Submitters[testfixtures.Document] = testfixtures.Submitter{}
		if f.count("select count(*) from d_workflow_round where document_table='q4_test_document' and document_id=$1", id) != 0 {
			t.Fatal("direct failure left round")
		}
		f.flow("notice-failure", 1, []int64{u}, nil)
		id = f.doc("notice-failure")
		r := f.start(id)
		notices := f.svc.Notices
		f.svc.Notices = failingNotice{}
		if _, err := f.svc.Execute(ctx, u, workflow.Command{Table: testfixtures.Document, Action: "accept", PhaseID: r.PhaseID, Version: 1}, f.key()); err == nil {
			t.Fatal("notice failure swallowed")
		}
		f.svc.Notices = notices
		if f.count("select count(*) from au_pi_user where au_pi_id=$1 and state='W'", r.PhaseID) != 1 ||
			f.count("select count(*) from au_comments where record_id=$1 and tablename='q4_test_document'", id) != 0 {
			t.Fatal("decision escaped transaction")
		}
	})
}
