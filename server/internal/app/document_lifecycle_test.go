package app

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"net/http/httptest"
	"strings"
	"testing"
	"xh-sky/server/internal/meta"
	b "xh-sky/server/internal/packagebundle"
	"xh-sky/server/internal/published"
	"xh-sky/server/internal/security"
	"xh-sky/server/internal/workflow"
)

func TestLifecycleStageAndCompatibility(t *testing.T) {
	c := newAPITest(t)
	ctx := t.Context()
	tx, e := security.BeginPolicy(ctx, c.db, true)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	check := func(sql string, args ...any) {
		t.Helper()
		var ok bool
		if err := tx.QueryRow(ctx, sql, args...).Scan(&ok); err != nil || !ok {
			t.Fatal(sql, err)
		}
	}
	exec(`insert into sys_action(id,name,description,sys_table_id,displaytype,actiontype,isactive,managed_options) values
        (9905039,'F504_STAGE','阶段动作',973000,'objbutton','managed','Y','{}');
        update sys_action set scripts='api.select("q4_test_document",api.record.id);' where id=9905039;
        update sys_workflow_binding set definition=definition||'{"programs":[{"key":"site_check","action_id":9905039,"result":"A"}]}'::jsonb
        where sys_table_id=973000;
        create temporary table f504_effect(id bigint);
        create function public.f504_before(i bigint) returns void language sql as 'insert into f504_effect values(i)';
        update sys_table set props='{"before_submit":"f504_before"}' where id=973000;
        insert into xhsky_lifecycle_legacy values(973000,'q4_test_document','before_submit','F504_BEFORE','void');
        insert into au_process(id,name,sys_table_id,priority) values(9905040,'F504 阶段',973000,9900);
        insert into au_phase(id,au_process_id,name,orderno,permit_num,succ_action,succ_program)
        values(9905041,9905040,'已登记步骤',1,1,'P','site_check');
        insert into q4_test_document(id,name,ownerid,modifierid,sys_client_id,sys_org_id)
        values(9905042,'F504 单据',1,1,1,1),(9905043,'F504 第二单',1,1,1,1)`)
	if _, e = published.Publish(ctx, tx, nil, "F504 stage"); e != nil {
		t.Fatal(e)
	}
	rt := *c.app.Workflow
	rt.DB = tx
	cmd := workflow.Command{Action: "submit", Table: "q4_test_document", ID: 9905042, Version: 1}
	// A rejected callback or version must leave all participants unchanged.
	bad := cmd
	bad.Version = 2
	if _, e = rt.Execute(ctx, 1, bad, "f504-stale"); e == nil {
		t.Fatal("accepted forged version")
	}
	denied := rt
	denied.StageAction = func(context.Context, pgx.Tx, int64, string, int64, int64, string) error {
		return security.Deny("阶段动作拒绝")
	}
	if _, e = denied.Execute(ctx, 1, cmd, "f504-denied"); e == nil {
		t.Fatal("accepted denied stage")
	}
	check("select not exists(select from f504_effect) and not exists(select from d_workflow_round where document_table=$1 and document_id=$2)", cmd.Table, cmd.ID)
	first, e := rt.Execute(ctx, 1, cmd, "f504-stage")
	if e != nil || first.Status != 2 {
		t.Fatal(first, e)
	}
	again, e := rt.Execute(ctx, 1, cmd, "f504-stage")
	if e != nil || again.ExecutionID != first.ExecutionID {
		t.Fatal(again, e)
	}
	check(`select (select count(*)=1 from f504_effect) and (select count(*)=1 from b_action_request where request_key like 'stage/%/9905039')
        and exists(select from au_phaseinstance where round_id=$1 and definition->>'succ_result'='A' and definition->>'succ_action_id'='9905039')`, first.RoundID)
	key := workflow.DocumentKey{Table: cmd.Table, ID: cmd.ID}
	states, err := rt.DocumentStates(ctx, tx, 1, []workflow.DocumentKey{key, key, {Table: cmd.Table, ID: 9905043}})
	if err != nil || len(states) != 2 || states[key].Name != "F504 单据" || states[key].NameColumn != "name" || states[key].Status != 2 || states[key].Round != 1 {
		t.Fatal("批量状态与引用标签", states, err)
	}
	exec("update sys_workflow_binding set definition=definition||'{\"managed_submit\":true}' where sys_table_id=973000")
	if _, e = published.Publish(ctx, tx, nil, "F504 switch"); e != nil {
		t.Fatal(e)
	}
	cmd.ID = 9905043
	if _, e = rt.Execute(ctx, 1, cmd, "f504-managed"); e != nil {
		t.Fatal(e)
	}
	check("select count(*)=1 from f504_effect")
	// Resume a waiting round whose retained timeout definition predates action IDs.
	exec(`insert into q4_test_document(id,name,ownerid,modifierid,sys_client_id,sys_org_id)
	values(9905049,'旧轮次超时',1,1,1,1);
	insert into d_workflow_round(id,document_table,document_id,round_no,state,snapshot,tenant_id,initiator_id)
	values(9905049,'q4_test_document',9905049,1,'W','{"process":{"id":9905040},"phases":[]}',1,1);
	insert into au_phaseinstance(id,au_process_id,au_phase_id,round_id,state,position,definition,deadline)
	values(9905049,9905040,9905041,9905049,'W',0,'{"timeout_action":"P","timeout_program":"site_check"}',now()-interval '1 hour');
	insert into au_pi_user(au_pi_id,sys_user_id,state,sys_client_id,sys_org_id) values(9905049,1,'W',1,1);
	select set_config('xhsky_state.workflow','q4_test_document/9905049',true);
	update q4_test_document set status=3,au_state='W',au_pi_id=9905049,round_no=1 where id=9905049;
	select set_config('xhsky_state.workflow','',true)`)
	for i := 0; i < 2; i++ {
		recovered, err := rt.HandleTimeoutTx(ctx, tx, 9905049, 1)
		if err != nil || recovered.Status != 2 {
			t.Fatal("恢复旧阶段", recovered, err)
		}
	}
	check(`select (select count(*)=1 from b_action_request where request_key='stage/9905049/timeout/9905039')
		and (select state='succeeded' and attempts=1 from d_business_execution where round_id=9905049)
		and (select not definition ? 'timeout_action_id' from au_phaseinstance where id=9905049)`)
	// Export the program as a dependency, and resolve it to a different target action ID.
	var bindID int64
	if e = tx.QueryRow(ctx, "select id from sys_workflow_binding where sys_table_id=973000").Scan(&bindID); e != nil {
		t.Fatal(e)
	}
	s, e := security.LoadSubject(ctx, tx, 1)
	if e != nil {
		t.Fatal(e)
	}
	manifest := b.Manifest{Key: "f504.site", Version: 1, Items: []b.Item{{Key: "approval", Type: "workflow-binding", Phase: "define", Policy: "fail", Source: 1}}}
	rctx := context.WithValue(context.WithValue(ctx, transactionKey{}, security.DB(tx)), userKey, identity{ID: 1})
	req := httptest.NewRequestWithContext(rctx, "GET", "/api/b/packages", nil)
	if e = c.app.capturePackage(req, &manifest, map[string]int64{"approval": bindID}, s); e != nil {
		t.Fatal(e)
	}
	it := manifest.Items[0]
	var d meta.BindingDefinition
	if e = json.Unmarshal([]byte(it.Values["definition"]), &d); e != nil || len(d.Programs) != 1 || d.Programs[0].ActionID != 0 || it.Refs["program.site_check"] == "" {
		t.Fatal(it, e)
	}
	if _, e = manifest.Plan(); e != nil {
		t.Fatal(e)
	}
	exec(`delete from sys_workflow_binding where sys_table_id=973000`)
	if _, e = published.Publish(ctx, tx, nil, "F504 missing stage"); e == nil || !strings.Contains(e.Error(), "阶段程序未登记") {
		t.Fatal("未登记程序应阻止发布", e)
	}
	check("select exists(select from xhsky_meta_runtime.sys_workflow_binding where sys_table_id=973000 and definition->'programs'->0->>'key'='site_check')")
	// Replace the installation-local action and its steps after retiring the phase.
	exec(`update au_phase set succ_action='W',succ_program=null where id=9905041;
        insert into sys_action(id,name,description,sys_table_id,displaytype,actiontype,isactive,managed_options,scripts)
          select 9905044,'F504_STAGE_NEW',description,sys_table_id,displaytype,actiontype,isactive,managed_options,scripts from sys_action where id=9905039;
        update sys_action set name='F504_OLD',isactive='N' where id=9905039;
        update sys_action set name='F504_STAGE' where id=9905044`)
	if _, e = published.Publish(ctx, tx, nil, "F504 target"); e != nil {
		t.Fatal(e)
	}
	installer := packageInstall{ctx: ctx, tx: tx, subject: s, manifest: manifest}
	if _, e = installer.install(); e != nil {
		t.Fatal(e)
	}
	check("select definition->'programs'->0->>'action_id'='9905044' from sys_workflow_binding where sys_table_id=973000")
	tooMany := make([]workflow.DocumentKey, workflow.StateReadLimit+1)
	if _, e = rt.DocumentStates(ctx, tx, 1, tooMany); e == nil {
		t.Fatal("unbounded state read")
	}
}
