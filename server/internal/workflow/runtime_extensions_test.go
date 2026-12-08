package workflow_test

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"
	"xh-sky/server/internal/testfixtures"

	"xh-sky/server/internal/workflow"
)

func TestRuntimeTemplateApprovalAndTaskScan(t *testing.T) {
	f := runtimeSetup(t)
	ctx := context.Background()
	u := f.user("模板审批人")
	t.Run("TemplateSubmitMayRequireApproval", func(t *testing.T) {
		id := f.template("approved-template")
		name := f.row("au_process_tpl", id)["name"].(string)
		pid := f.create("au_process", map[string]any{"name": f.prefix + "template-control", "sys_table_id": 130013,
			"filterobj": fmt.Sprintf(`{"name":%q}`, name)})
		h := f.create("au_phase", map[string]any{"name": f.prefix + "template-control-phase", "au_process_id": pid, "orderno": 10, "permit_num": 1})
		f.create("au_phase_user", map[string]any{"au_phase_id": h, "sys_user_id": u})
		r := f.call("POST", fmt.Sprintf("/d/templates/%d/submit", id), map[string]any{"version": 1}, f.key(), 200)
		phase := int64(r["phaseId"].(float64))
		if r["status"] != float64(3) || f.count("select count(*) from au_process where name=$1", name) != 0 {
			t.Fatal("template bypassed approval", r)
		}
		f.call("POST", fmt.Sprintf("/d/templates/%d/generate", id), map[string]any{"version": r["version"]}, f.key(), 409)
		f.call("PATCH", fmt.Sprintf("/data/au_process_tpl/%d", id), map[string]any{"_version": r["version"], "name": "changed"}, "", 409)
		out := f.vote(u, phase, "accept")
		if out.Status != 1 || out.Message != workflow.GenerationMessage || out.Execution != "succeeded" {
			t.Fatal(out)
		}
		if f.count("select count(*) from au_process where name=$1", name) != 1 {
			t.Fatal("template callback missing")
		}
		f.call("PATCH", fmt.Sprintf("/data/au_process_tpl/%d", id), map[string]any{"_version": out.Version, "name": name + "-next"}, "", 200)
	})
	t.Run("TaskScanContinuesAfterOneFailureAndUsesPinnedDeadline", func(t *testing.T) {
		f.flow("scan-bad", 1, []int64{u}, nil)
		bad := f.start(f.doc("scan-bad"))
		f.flow("scan-good", 1, []int64{u}, nil)
		good := f.start(f.doc("scan-good"))
		f.sql("update xhsky_c_job_run set next_attempt_at='2000-01-01' where handler_key='workflow.timeout' and (params->>'phase_id')::bigint=$1", bad.PhaseID)
		if _, err := f.svc.HandleTimeout(ctx, bad.PhaseID); err == nil {
			t.Fatal("queue deadline overrode pinned phase deadline")
		}
		f.sql("update au_phaseinstance set deadline='2000-01-01' where id=$1 or id=$2", bad.PhaseID, good.PhaseID)
		f.sql(`update xhsky_c_job_run set next_attempt_at='2000-01-01'
 where handler_key='workflow.timeout' and (params->>'phase_id')::bigint in($1,$2)`, bad.PhaseID, good.PhaseID)
		f.sql("update xhsky_c_job_run set actor_id=$2 where handler_key='workflow.timeout' and (params->>'phase_id')::bigint=$1", bad.PhaseID, u)
		// A fixture-only marker scopes the normal leased claimant to these two jobs;
		// other regression cases may leave due jobs in the same shared test database.
		operation := f.key()
		f.sql(`update xhsky_c_job_run set params=params || jsonb_build_object('operation_id',$3::text)
 where handler_key='workflow.timeout' and (params->>'phase_id')::bigint in($1,$2)`, bad.PhaseID, good.PhaseID, operation)
		seen := map[int64]bool{}
		for range 2 {
			claim, err := f.handler.System.ClaimOperation(ctx, "D-test", operation)
			if err != nil || claim == nil {
				t.Fatal("missing due job", err)
			}
			var params struct {
				Phase int64 `json:"phase_id"`
			}
			if err = json.Unmarshal(claim.Params, &params); err != nil || claim.Handler != "workflow.timeout" ||
				(params.Phase != bad.PhaseID && params.Phase != good.PhaseID) || seen[params.Phase] {
				t.Fatal("claimed unrelated or duplicate timeout", claim, err)
			}
			seen[params.Phase] = true
			if err = f.handler.System.Execute(ctx, "D-test", *claim); err != nil {
				t.Fatal(err)
			}
		}
		if f.count(`select count(*) from xhsky_c_job_run where handler_key='workflow.timeout'
 and (params->>'phase_id')::bigint=$1 and status='failed'`, bad.PhaseID) != 1 {
			t.Fatal("unauthorized task not failed")
		}
		if f.count("select count(*) from au_phaseinstance where id=$1 and state='W'", bad.PhaseID) != 1 {
			t.Fatal("unauthorized task ran")
		}
		if f.count("select count(*) from au_phaseinstance where id=$1 and state='R'", good.PhaseID) != 1 {
			t.Fatal("later task was blocked by earlier failure")
		}

	})
	t.Run("ConcurrentOutSettingsCannotCreateCycle", func(t *testing.T) {
		a := f.user("外出甲")
		b := f.user("外出乙")
		keys := []string{f.key(), f.key()}
		errs := make([]error, 2)
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, errs[0] = f.svc.Execute(ctx, a, workflow.Command{Table: testfixtures.Document, Action: "settings", Version: 1, IsOut: true, TargetID: b}, keys[0])
		}()
		go func() {
			defer wg.Done()
			_, errs[1] = f.svc.Execute(ctx, b, workflow.Command{Table: testfixtures.Document, Action: "settings", Version: 1, IsOut: true, TargetID: a}, keys[1])
		}()
		wg.Wait()
		count := 0
		for _, err := range errs {
			if err == nil {
				count++
			}
		}
		if count != 1 {
			t.Fatal(errs)
		}
	})
	t.Run("DefinitionDisabledStopsNewOnlyAndHigherPriorityWins", func(t *testing.T) {
		pid, _ := f.flow("priority-active", 1, []int64{u}, nil)
		low := f.start(f.doc("priority-active-first"))
		high := f.create("au_process", map[string]any{"name": f.prefix + "priority-high", "sys_table_id": testfixtures.DocumentID, "priority": 999999,
			"filterobj": fmt.Sprintf(`{"name":%q}`, f.prefix+"priority-active")})
		f.create("au_phase", map[string]any{"name": f.prefix + "priority-high-phase", "au_process_id": high, "orderno": 10, "permit_num": 1, "succ_action": "R"})
		r := f.start(f.doc("priority-active-second"))
		if r.Approval != "R" {
			t.Fatal("higher priority not selected", r)
		}
		f.call("PATCH", fmt.Sprintf("/data/au_process/%d", pid), map[string]any{"_version": f.row("au_process", pid)["version"], "isactive": "N"}, "", 200)
		r = f.vote(u, low.PhaseID, "accept")
		if r.Status != 2 {
			t.Fatal("disabled definition altered old round", r)
		}
	})
	f.svc.Now = time.Now
}
