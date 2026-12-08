package workflow_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
	"xh-sky/server/internal/testfixtures"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/workflow"
)

func TestRuntimeAssignments(t *testing.T) {
	f := runtimeSetup(t)
	ctx := context.Background()
	u := f.user("原审核人")
	v := f.user("代理人")
	w := f.user("二级代理人")
	x := f.user("另一审核人")
	set := func(actor, target int64, out bool) {
		settings, err := f.svc.Settings(ctx, actor)
		if err != nil {
			t.Fatal(err)
		}
		f.command(actor, workflow.Command{Table: testfixtures.Document, Action: "settings", Version: settings["version"].(int64), TargetID: target, IsOut: out})
	}
	t.Run("FourSourcesAllUserLinksActiveDeduplicate", func(t *testing.T) {
		_, h := f.flow("four-sources", 4, []int64{u}, map[string]any{"userfilter": fmt.Sprintf(`{"ids":[%d,1]}`, u)})
		var group int64
		if err := f.db.QueryRow(ctx, "insert into xhsky_group(name) values($1) returning id", f.key()).Scan(&group); err != nil {
			t.Fatal(err)
		}
		f.sql("insert into xhsky_group_user(group_id,user_id) values($1,$2),($1,$3)", group, u, v)
		f.create("au_phase_user", map[string]any{"au_phase_id": h, "groupid": group})
		f.create("au_phase_user", map[string]any{"au_phase_id": h, "userlink": "reviewer_id"})
		f.create("au_phase_user", map[string]any{"au_phase_id": h, "userlink": "alternate_id"})
		id := f.create(testfixtures.Document, map[string]any{"name": f.prefix + "four-sources", "reviewer_id": w, "alternate_id": x})
		f.sql("update xhsky_user set isactive=false where id=$1", x)
		r := f.start(id)
		f.sql("update xhsky_user set isactive=true where id=$1", x)
		if r.Status != 3 || f.count("select count(*) from au_pi_user where au_pi_id=$1", r.PhaseID) != 4 {
			t.Fatal("sources were not unioned", r)
		}
		if f.count("select count(*) from au_pi_user where au_pi_id=$1 and sys_user_id=$2", r.PhaseID, w) != 1 {
			t.Fatal("second userlink lost")
		}
	})
	t.Run("OutSettingsFutureOnlyAndProxyMultiSlotVote", func(t *testing.T) {
		f.flow("out-setting", 2, []int64{u, x}, nil)
		before := f.doc("out-setting-before")
		old := f.start(before)
		set(v, w, true)
		set(u, v, true)
		set(x, v, true)
		if f.count("select count(*) from au_pi_user where au_pi_id=$1 and assignee_id is not null", old.PhaseID) != 0 {
			t.Fatal("setting reassigned existing slots")
		}
		id := f.doc("out-setting-after")
		r := f.start(id)
		if f.count("select count(*) from au_pi_user where au_pi_id=$1 and assignee_id=$2 and assign_cnt=2", r.PhaseID, w) != 2 {
			t.Fatal("chain not followed")
		}
		inbox, err := f.svc.Inbox(ctx, w, false, 1, 100)
		if err != nil {
			t.Fatal(err)
		}
		found := 0
		for _, row := range inbox["rows"].([]map[string]any) {
			if int64(row["id"].(float64)) == r.PhaseID {
				found++
			}
		}
		if found != 1 {
			t.Fatal("multi slot duplicated inbox row", found)
		}
		f.bad(w, workflow.Command{Table: testfixtures.Document, Action: "assign", PhaseID: r.PhaseID, Version: 1, TargetID: 1}, 422)
		set(u, 0, false)
		set(x, 0, false)
		set(v, 0, false)
		if f.count("select count(*) from au_pi_user where au_pi_id=$1 and assignee_id=$2", r.PhaseID, w) != 2 {
			t.Fatal("cancel out cancelled assignment")
		}
		r = f.vote(w, r.PhaseID, "accept")
		if r.Status != 2 || len(r.Slots) != 2 {
			t.Fatal("proxy did not vote original slots", r)
		}
		if f.count("select count(*) from au_comments where record_id=$1 and actor_id=$2 and ownerid<>actor_id", id, w) != 2 {
			t.Fatal("proxy identity lost")
		}
	})
	t.Run("ManualAssignmentCancelAndCycles", func(t *testing.T) {
		f.flow("assign", 1, []int64{u}, nil)
		id := f.doc("assign")
		r := f.start(id)
		set(v, w, true)
		r = f.command(u, workflow.Command{Table: testfixtures.Document, Action: "assign", PhaseID: r.PhaseID, Version: 1, TargetID: v})
		if f.count("select count(*) from au_pi_user where au_pi_id=$1 and assignee_id=$2 and assign_cnt=2", r.PhaseID, w) != 1 {
			t.Fatal("manual chain")
		}
		f.bad(u, workflow.Command{Table: testfixtures.Document, Action: "accept", PhaseID: r.PhaseID, Version: f.version(r.PhaseID)}, 403)
		f.bad(w, workflow.Command{Table: testfixtures.Document, Action: "assign", PhaseID: r.PhaseID, Version: f.version(r.PhaseID), TargetID: u}, 422)
		f.command(u, workflow.Command{Table: testfixtures.Document, Action: "cancel_assign", PhaseID: r.PhaseID, Version: f.version(r.PhaseID)})
		if f.count("select count(*) from au_pi_user where au_pi_id=$1 and assignee_id is null and assign_cnt=0", r.PhaseID) != 1 {
			t.Fatal("cancel did not restore original")
		}
		if f.count("select count(*) from d_assignment_event e join au_pi_user s on s.id=e.slot_id where s.au_pi_id=$1", r.PhaseID) != 2 {
			t.Fatal("assignment history lost")
		}
		set(u, v, true)
		settings, _ := f.svc.Settings(ctx, w)
		f.bad(w, workflow.Command{Table: testfixtures.Document, Action: "settings", Version: settings["version"].(int64), IsOut: true, TargetID: u}, 422)
		set(u, 0, false)
		set(v, 0, false)
	})
	t.Run("AssignmentLimitAndAutoAssignDisabled", func(t *testing.T) {
		f.flow("no-auto", 1, []int64{u}, map[string]any{"auto_assign": "N"})
		set(u, v, true)
		id := f.doc("no-auto")
		r := f.start(id)
		if f.count("select count(*) from au_pi_user where au_pi_id=$1 and assignee_id is null", r.PhaseID) != 1 {
			t.Fatal("disabled auto assign ran")
		}
		set(u, 0, false)
		f.sql("update au_pi_user set assign_cnt=10 where au_pi_id=$1", r.PhaseID)
		f.bad(u, workflow.Command{Table: testfixtures.Document, Action: "assign", PhaseID: r.PhaseID, Version: 1, TargetID: v}, 422)
	})
	t.Run("AssignVersusVoteAndCancelVersusDelegate", func(t *testing.T) {
		for _, cancel := range []bool{false, true} {
			name := fmt.Sprintf("race-assign-%t", cancel)
			f.flow(name, 1, []int64{u}, nil)
			id := f.doc(name)
			r := f.start(id)
			actor := u
			action := "assign"
			if cancel {
				f.command(u, workflow.Command{Table: testfixtures.Document, Action: "assign", PhaseID: r.PhaseID, Version: 1, TargetID: v})
				actor = v
				action = "cancel_assign"
			}
			version := f.version(r.PhaseID)
			keys := []string{f.key(), f.key()}
			errs := make([]error, 2)
			var wg sync.WaitGroup
			wg.Add(2)
			go func() {
				defer wg.Done()
				_, errs[0] = f.svc.Execute(ctx, u,
					workflow.Command{Table: testfixtures.Document, Action: action, PhaseID: r.PhaseID, Version: version, TargetID: v}, keys[0])
			}()
			go func() {
				defer wg.Done()
				_, errs[1] = f.svc.Execute(ctx, actor, workflow.Command{Table: testfixtures.Document, Action: "accept", PhaseID: r.PhaseID, Version: version}, keys[1])
			}()
			wg.Wait()
			success := 0
			for _, err := range errs {
				if err == nil {
					success++
				} else {
					var e *workflow.Error
					if !errors.As(err, &e) || e.Status != 409 {
						t.Fatal(err)
					}
				}
			}
			if success != 1 {
				t.Fatal("both racing commands committed", errs)
			}
		}
	})
}

func TestRuntimeTimeoutAndBatch(t *testing.T) {
	f := runtimeSetup(t)
	ctx := context.Background()
	u := f.user("超时审核人")
	v := f.user("转派目标")
	t.Run("DaysStrictDeadlineAndTimeoutKeepsVotes", func(t *testing.T) {
		f.flow("timeout", 1, []int64{u}, nil)
		id := f.doc("timeout")
		r := f.start(id)
		var created, deadline time.Time
		if err := f.db.QueryRow(ctx, "select creationdate,deadline from au_phaseinstance where id=$1", r.PhaseID).Scan(&created, &deadline); err != nil {
			t.Fatal(err)
		}
		if deadline.Sub(created) != 24*time.Hour {
			t.Fatal("timeout is not days")
		}
		f.svc.Now = func() time.Time { return deadline }
		if _, err := f.svc.HandleTimeout(ctx, r.PhaseID); err == nil {
			t.Fatal("fired at equal deadline")
		}
		f.svc.Now = func() time.Time { return deadline.Add(time.Nanosecond) }
		result, err := f.svc.HandleTimeout(ctx, r.PhaseID)
		if err != nil {
			t.Fatal(err)
		}
		if result.Approval != "R" || result.Status != 1 {
			t.Fatal(result)
		}
		again, err := f.svc.HandleTimeout(ctx, r.PhaseID)
		if err != nil || again.PhaseID != result.PhaseID {
			t.Fatal(again, err)
		}
		if f.count("select count(*) from au_pi_user where au_pi_id=$1 and state='W'", r.PhaseID) != 1 {
			t.Fatal("timeout fabricated votes")
		}
		if f.count("select count(*) from au_comments where record_id=$1 and tablename='q4_test_document'", id) != 0 {
			t.Fatal("timeout fabricated comments")
		}
		f.svc.Now = time.Now
	})
	t.Run("TimeoutVersusLastVoteOnlyOneTerminalOutcome", func(t *testing.T) {
		f.flow("timeout-race", 1, []int64{u}, map[string]any{"waittime": 0, "timeout_action": "A"})
		id := f.doc("timeout-race")
		r := f.start(id)
		key := f.key()
		var wg sync.WaitGroup
		errs := make([]error, 2)
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, errs[0] = f.svc.Execute(ctx, u, workflow.Command{Table: testfixtures.Document, Action: "accept", PhaseID: r.PhaseID, Version: 1}, key)
		}()
		go func() { defer wg.Done(); _, errs[1] = f.svc.HandleTimeout(ctx, r.PhaseID) }()
		wg.Wait()
		for _, err := range errs {
			if err != nil {
				var e *workflow.Error
				if !errors.As(err, &e) || e.Status != 409 {
					t.Fatal(err)
				}
			}
		}
		if f.count("select count(*) from q4_test_posting where document_id=$1", id) != 1 {
			t.Fatal("timeout double business effect")
		}
	})
	t.Run("ProgramsWhitelistedValidateResultAndRollback", func(t *testing.T) {
		f.flow("program", 1, nil, map[string]any{"succ_action": "P", "succ_program": "demo.accept"})
		id := f.doc("program")
		if r := f.start(id); r.Status != 2 {
			t.Fatal(r)
		}
		f.flow("bad-program", 1, nil, map[string]any{"succ_action": "P", "succ_program": "demo.reject"})
		f.svc.Programs["demo.reject"] = func(context.Context, pgx.Tx, int64) (string, error) { return "X", nil }
		id = f.doc("bad-program")
		f.bad(1, workflow.Command{Table: testfixtures.Document, Action: "submit", ID: id, Version: 1}, 422)
		if f.count("select count(*) from d_workflow_round where document_table='q4_test_document' and document_id=$1", id) != 0 {
			t.Fatal("bad program left partial round")
		}
		f.svc.Programs = workflow.LocalPrograms()
		f.flow("wait-timeout", 1, []int64{u}, map[string]any{"timeout_action": "W", "waittime": 0})
		r := f.start(f.doc("wait-timeout"))
		if f.count("select count(*) from xhsky_c_job_run where handler_key='workflow.timeout' and (params->>'phase_id')::bigint=$1", r.PhaseID) != 0 {
			t.Fatal("W scheduled")
		}
		f.flow("program-timeout", 1, []int64{u}, map[string]any{"timeout_action": "P", "timeout_program": "demo.reject", "waittime": 0})
		r = f.start(f.doc("program-timeout"))
		result, err := f.svc.HandleTimeout(ctx, r.PhaseID)
		if err != nil || result.Approval != "R" {
			t.Fatal(result, err)
		}
	})
	t.Run("BatchStalePrecheckAtomicAssignAndMixedVotes", func(t *testing.T) {
		f.flow("batch", 1, []int64{u}, nil)
		one := f.start(f.doc("batch-one"))
		two := f.start(f.doc("batch-two"))
		items := []workflow.Command{{Table: testfixtures.Document, Action: "assign", PhaseID: one.PhaseID, Version: 1, TargetID: v},
			{Table: testfixtures.Document, Action: "assign", PhaseID: two.PhaseID, Version: 1, TargetID: u}}
		if _, err := f.svc.Batch(ctx, u, items, f.key()); err == nil {
			t.Fatal("invalid batch assignment accepted")
		}
		if f.count("select count(*) from au_pi_user where au_pi_id=$1 and assignee_id is not null", one.PhaseID) != 0 {
			t.Fatal("partial batch assignment")
		}
		items = []workflow.Command{
			{Table: testfixtures.Document, Action: "accept", PhaseID: one.PhaseID, Version: 1},
			{Table: testfixtures.Document, Action: "accept", PhaseID: two.PhaseID, Version: 9}}
		if _, err := f.svc.Batch(ctx, u, items, f.key()); err == nil {
			t.Fatal("stale precheck skipped")
		}
		if f.count("select count(*) from au_pi_user where au_pi_id=$1 and state='A'", one.PhaseID) != 0 {
			t.Fatal("precheck partially voted")
		}
		// A permission failure is reported per document; valid decisions still commit.
		f.command(u, workflow.Command{Table: testfixtures.Document, Action: "assign", PhaseID: two.PhaseID, Version: 1, TargetID: v})
		items[1].Version = f.version(two.PhaseID)
		key := f.key()
		results, err := f.svc.Batch(ctx, u, items, key)
		if err != nil {
			t.Fatal(err)
		}
		if results[0].Result == nil || results[1].Error == "" {
			t.Fatal(results)
		}
		again, err := f.svc.Batch(ctx, u, items, key)
		if err != nil {
			t.Fatal(err)
		}
		a, _ := json.Marshal(results)
		b, _ := json.Marshal(again)
		if string(a) != string(b) {
			t.Fatal("batch replay changed")
		}
	})
	t.Run("IdentityCSRFUnknownHandlersAndPermissionRevocation", func(t *testing.T) {
		id := f.doc("security")
		f.call("POST", "/d/actions", map[string]any{"action": "submit", "id": id, "version": 1, "actor": 1}, f.key(), 400)
		f.call("POST", "/d/actions", map[string]any{"action": "execute_java", "id": id, "version": 1}, f.key(), 422)
		old := f.csrf
		f.csrf = "invalid"
		f.call("POST", "/d/actions", map[string]any{"action": "submit", "id": id, "version": 1}, f.key(), 403)
		f.csrf = old
		f.bad(u, workflow.Command{Table: testfixtures.Document, Action: "submit", ID: id, Version: 1}, 403)
		f.sql("update b_groupperm set permission=1 where group_id=1 and sys_directory_id=973020")
		f.bad(1, workflow.Command{Table: testfixtures.Document, Action: "submit", ID: id, Version: 1}, 403)
		f.sql("update b_groupperm set permission=15 where group_id=1 and sys_directory_id=973020")
		f.flow("length", 1, []int64{u}, nil)
		r := f.start(f.doc("length"))
		f.bad(u, workflow.Command{Table: testfixtures.Document, Action: "accept", PhaseID: r.PhaseID, Version: 1, Comments: strings.Repeat("中", 256)}, 422)
		f.command(u, workflow.Command{Table: testfixtures.Document, Action: "accept", PhaseID: r.PhaseID, Version: 1, Comments: strings.Repeat("中", 255)})
	})
}
