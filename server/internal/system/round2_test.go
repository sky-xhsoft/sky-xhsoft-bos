package system

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/store"
	"xh-sky/server/internal/testutil"
)

func TestCreateInstanceTypedParamsAtomicSnapshotAndIdempotency(t *testing.T) {
	f := fixtureJobs(t, HandlerSpec{}, handlerFunc(func(context.Context, pgx.Tx, RunContext) (JobResult, error) { return JobResult{}, nil }))
	ctx := context.Background()
	_, err := f.db.Exec(ctx, `insert into sys_process_para(sys_process_id,orderno,name,description,valuetype,valuelength,valuedefault,nullable) values
 ($1,1,'s','字符','S',4,'abcd','N'),($1,2,'n','数字','N',30,'1.2345','N'),
 ($1,3,'d','日期','D',10,'2028-02-29','N'),($1,4,'b','长文','B',50,null,'Y')`, f.process)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.db.Exec(ctx, "update sys_processqueue set isactive='N' where id=$1", f.queue)
	testutil.PublishMetadata(t, f.db)
	if _, err = f.s.CreateInstance(ctx, f.sub, f.process, f.queue, 1, "inactive", map[string]any{}, f.key+"inactive"); err == nil {
		t.Fatal("inactive queue accepted new instance")
	}
	_, _ = f.db.Exec(ctx, "update sys_processqueue set isactive='Y' where id=$1", f.queue)
	testutil.PublishMetadata(t, f.db)
	for _, input := range []map[string]any{{"s": "longer"}, {"n": "1.00001"}, {"d": "2027-02-29"}, {"sql": "select 1"}, {"s": ""}} {
		if _, err = f.s.CreateInstance(ctx, f.sub, f.process, f.queue, 1, "same", input, fmt.Sprint(f.key, input)); err == nil {
			t.Fatal("invalid typed input accepted", input)
		}
	}
	var count int
	_ = f.db.QueryRow(ctx, "select count(*) from sys_pinstance where sys_processqueue_id=$1", f.queue).Scan(&count)
	if count != 0 {
		t.Fatal("failed creation left orphan", count)
	}
	input := map[string]any{"b": "true is long text"}
	id, err := f.s.CreateInstance(ctx, f.sub, f.process, f.queue, 1, "same", input, f.key+"typed")
	if err != nil {
		t.Fatal(err)
	}
	repeated, err := f.s.CreateInstance(ctx, f.sub, f.process, f.queue, 1, "same", input, f.key+"typed")
	if err != nil || repeated != id {
		t.Fatal("creation not idempotent", repeated, err)
	}
	var version int64
	_ = f.db.QueryRow(ctx, "select version from sys_pinstance where id=$1", id).Scan(&version)
	run, err := f.s.RunNow(ctx, f.sub, id, version, f.key+"run")
	if err != nil {
		t.Fatal(err)
	}
	// Saved edits after enqueue cannot alter frozen values, including ranges and INFO.
	_, err = f.db.Exec(ctx, "update sys_pinstance_para set p_string='late' where sys_pinstance_id=$1 and name='s'", id)
	if err != nil {
		t.Fatal(err)
	}
	var raw []byte
	_ = f.db.QueryRow(ctx, "select params from xhsky_c_job_run where id=$1", run.RunID).Scan(&raw)
	var params map[string]any
	_ = json.Unmarshal(raw, &params)
	if params["s"] != "abcd" || params["n"] != "1.2345" || params["d"] != "2028-02-29" || params["b"] != "true is long text" {
		t.Fatal("typed defaults or frozen values lost", params)
	}
	if len(params["__c_parameters"].([]any)) != 4 {
		t.Fatal("original parameter rows not frozen")
	}
	runUntil(t, f, 1)
	repeatedRun, err := f.s.RunNow(ctx, f.sub, id, version, f.key+"run")
	if err != nil || repeatedRun.RunID != run.RunID {
		t.Fatal("lost-response replay failed after instance version changed", repeatedRun, err)
	}
}

func TestUnknownResolutionUnblocksAndRejectsExpiredOwner(t *testing.T) {
	f := fixtureJobs(t, HandlerSpec{}, handlerFunc(func(context.Context, pgx.Tx, RunContext) (JobResult, error) { return JobResult{}, nil }))
	ctx := context.Background()
	run := f.enqueue(t, map[string]any{}, "unknown")
	old, err := f.s.Claim(ctx, "lost")
	if err != nil || old == nil {
		t.Fatal(err)
	}
	_, _ = f.db.Exec(ctx, "update sys_processqueue set lease_until=now()-interval '1 second' where id=$1", f.queue)
	if err = f.s.finishFailure(ctx, *old, registered{}, context.Canceled, nil); err == nil {
		t.Fatal("expired worker wrote terminal result")
	}
	_, err = f.s.Claim(ctx, "replacement")
	if err != nil {
		t.Fatal(err)
	}
	next := f.enqueue(t, map[string]any{}, "next")
	if claim, err := f.s.Claim(ctx, "blocked"); err != nil || claim != nil {
		t.Fatal("unknown did not block", err)
	}
	var version int64
	_ = f.db.QueryRow(ctx, "select version from xhsky_c_job_run where id=$1", run.RunID).Scan(&version)
	if err = f.s.ResolveUnknown(ctx, f.sub, run.RunID, version-1, "failed", "checked", "receipt"); err == nil {
		t.Fatal("stale resolution accepted")
	}
	if err = f.s.ResolveUnknown(ctx, f.sub, run.RunID, version, "failed", "checked by operator", "local receipt #1"); err != nil {
		t.Fatal(err)
	}
	if err = f.s.ResolveUnknown(ctx, f.sub, run.RunID, version, "failed", "again", "same receipt"); err == nil {
		t.Fatal("immutable resolution replaced")
	}
	runUntil(t, f, 2)
	if statusRun(t, f, next.RunID) != "succeeded" {
		t.Fatal("queue remained blocked after resolution")
	}
	var resolutions int
	_ = f.db.QueryRow(ctx, "select count(*) from xhsky_c_job_log where run_id=$1 and level='warn'", run.RunID).Scan(&resolutions)
	if resolutions != 1 {
		t.Fatal("resolution audit missing")
	}
}

func TestQueueStartStopPersistenceAndMisfireCoalescing(t *testing.T) {
	f := fixtureJobs(t, HandlerSpec{}, handlerFunc(func(context.Context, pgx.Tx, RunContext) (JobResult, error) { return JobResult{}, nil }))
	ctx := context.Background()
	_, err := f.s.CreateInstance(ctx, f.sub, f.process, f.queue, 1, "cycle", map[string]any{}, f.key+"create")
	if err != nil {
		t.Fatal(err)
	}
	started, err := f.s.QueueControl(ctx, f.sub, f.queue, 1, true)
	if err != nil || started["enabled"] != true {
		t.Fatal("start failed", err, started)
	}
	repeated, err := NewService(f.db).QueueControl(ctx, f.sub, f.queue, integer(started["version"]), true)
	if err != nil || integer(repeated["version"]) != integer(started["version"]) {
		t.Fatal("start not persistent/idempotent", err)
	}
	_, _ = f.db.Exec(ctx, "update sys_processqueue set proctype='C',next_fire_at=now()-interval '10 seconds' where id=$1", f.queue)
	testutil.PublishMetadata(t, f.db)
	if err = f.s.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	_, _ = f.db.Exec(ctx, "update sys_processqueue set next_fire_at=now()-interval '5 seconds' where id=$1", f.queue)
	for range 3 {
		if err = f.s.Tick(ctx); err != nil {
			t.Fatal(err)
		}
	}
	var count int
	_ = f.db.QueryRow(ctx, "select count(*) from xhsky_c_job_cycle where queue_id=$1", f.queue).Scan(&count)
	if count != 1 {
		t.Fatal("busy misfires accumulated cycles", count)
	}
	runUntil(t, f, 1)
	// All missed fires become one pending cycle; no unbounded replay.
	if err = f.s.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	_ = f.db.QueryRow(ctx, "select count(*) from xhsky_c_job_cycle where queue_id=$1", f.queue).Scan(&count)
	if count != 2 {
		t.Fatal("pending misfire lost", count)
	}
	var version int64
	_ = f.db.QueryRow(ctx, "select version from sys_processqueue where id=$1", f.queue).Scan(&version)
	stopped, err := f.s.QueueControl(ctx, f.sub, f.queue, version, false)
	if err != nil || stopped["enabled"] != false {
		t.Fatal("stop failed", err)
	}
	var enabled bool
	_ = NewService(f.db).DB.QueryRow(ctx, "select enabled from sys_processqueue where id=$1", f.queue).Scan(&enabled)
	if enabled {
		t.Fatal("stop was only in memory")
	}
}

func TestParameterConsumerActivationAndMissingValue(t *testing.T) {
	s := NewService(migratedDB(t))
	ctx := context.Background()
	sub := Subject{TenantID: 1, OrgID: 1, UserID: 1}
	var value string
	var version int64
	if err := s.DB.QueryRow(ctx, "select value,version from sys_param where id=120261").Scan(&value, &version); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = s.DB.Exec(ctx, "update sys_param set value=$1,version=version+1 where id=120261", value)
	}()
	_, err := s.Save(ctx, sub, "sys_v_param", 120261, map[string]any{"version": version, "value": "40"})
	if err != nil {
		t.Fatal(err)
	}
	poll, err := s.LoadWorkerSettings(ctx, "C-test-activation")
	if err != nil || poll != 40*time.Millisecond {
		t.Fatal("restart parameter not consumed", poll, err)
	}
	if _, err = s.ResolveParameter(ctx, Subject{UserID: 1, TenantID: 1, OrgID: 1}, "C-no-such-parameter", "fallback"); err == nil {
		t.Fatal("missing parameter silently defaulted")
	}
}

func TestClaimServerAllowlistAndWaitingQueueDoesNotStarveOtherQueue(t *testing.T) {
	h := handlerFunc(func(context.Context, pgx.Tx, RunContext) (JobResult, error) { return JobResult{}, nil })
	first := fixtureJobs(t, HandlerSpec{}, h)
	second := fixtureJobs(t, HandlerSpec{}, h)
	first.enqueue(t, map[string]any{}, "waiting")
	next := second.enqueue(t, map[string]any{}, "ready")
	ctx := context.Background()
	_, _ = first.db.Exec(ctx, "update xhsky_c_job_run set status='retry_wait',next_attempt_at=now()+interval '1 minute' where queue_id=$1", first.queue)
	_, _ = first.db.Exec(ctx, "update sys_processqueue set svrs='node-x,node-y' where id=$1", second.queue)
	testutil.PublishMetadata(t, first.db)
	if claim, err := first.s.Claim(ctx, "wrong-node"); err != nil || claim != nil {
		t.Fatal("server allowlist ignored", claim, err)
	}
	first.s.WorkerTag = "node-y"
	claim, err := first.s.Claim(ctx, "matching-node")
	if err != nil || claim == nil || fmt.Sprint(claim.ID) != next.RunID {
		t.Fatal("retry_wait starved other queue", claim, err)
	}
	if err = first.s.Execute(ctx, "matching-node", *claim); err != nil {
		t.Fatal(err)
	}
	if statusRun(t, second, next.RunID) != "failed" {
		t.Fatal("unregistered handler executed")
	}
	// The second service owns this test handler; the first denied it rather than invoking arbitrary code.
}

func TestWorkerReauthorizesRevokedIdentityBeforeBusinessWrite(t *testing.T) {
	var invoked bool
	f := fixtureJobs(t, HandlerSpec{}, handlerFunc(func(context.Context, pgx.Tx, RunContext) (JobResult, error) { invoked = true; return JobResult{}, nil }))
	ctx := context.Background()
	sub := ownAccount(t, f.db)
	t.Cleanup(func() {
		for _, query := range []string{
			"update xhsky_c_job_run set actor_id=1 where actor_id=$1",
			"update sys_pinstance set sys_user_id=1,ownerid=1,modifierid=1 where sys_user_id=$1",
		} {
			if _, err := f.db.Exec(ctx, query, sub.UserID); err != nil {
				t.Error(err)
			}
		}
	})
	_, err := f.db.Exec(ctx, "insert into xhsky_group_user(user_id,group_id) values($1,1)", sub.UserID)
	if err != nil {
		t.Fatal(err)
	}
	var ref RunRef
	err = f.s.transact(ctx, func(tx pgx.Tx) error {
		var e error
		ref, e = f.s.EnqueueTx(ctx, tx, EnqueueRequest{Subject: sub, QueueID: f.queue, HandlerKey: f.key, HandlerVersion: "1",
			Params: bodyJSON(map[string]any{}), IdempotencyKey: f.key + "revoke"})
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.db.Exec(ctx, "delete from xhsky_group_user where user_id=$1 and group_id=1", sub.UserID)
	runUntil(t, f, 1)
	if invoked || statusRun(t, f, ref.RunID) != "failed" {
		t.Fatal("revoked actor executed business handler")
	}
}

func TestInstallNeverRecyclesDeletedIdentity(t *testing.T) {
	db := migratedDB(t)
	ctx := context.Background()
	var first, next int64
	name := fmt.Sprint("Cseq", time.Now().UnixNano()%1000000000)
	if err := db.QueryRow(ctx, "insert into sys_trigger(name,cron) values($1,'0 0 0 * * ?') returning id", name).Scan(&first); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "delete from sys_trigger where id=$1", first); err != nil {
		t.Fatal(err)
	}
	t.Chdir("../..")
	if err := store.Install(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, "insert into sys_trigger(name,cron) values($1,'0 0 0 * * ?') returning id", name).Scan(&next); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec(ctx, "delete from sys_trigger where id=$1", next); err != nil {
			t.Error(err)
		}
	})
	if next <= first {
		t.Fatal("install recycled deleted identity", first, next)
	}
}
func TestMessageOriginAndAttachmentAuthorizationBoundaries(t *testing.T) {
	db := migratedDB(t)
	s := NewService(db)
	ctx := context.Background()
	sub := Subject{TenantID: 1, OrgID: 1, UserID: 1}
	var id int64
	err := db.QueryRow(ctx, `insert into sys_message(sys_client_id,sys_org_id,msgtype,state,scheduletime,handletime,eventinfo)
 values(1,1,'sms','1',now(),now(),'SYS_NOTICE2.123') returning id`).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec(ctx, "delete from sys_message where id=$1", id) })
	link, err := s.MessageLink(ctx, sub, id, false)
	if err != nil || link["kind"] != "none" {
		t.Fatal("notice event misinterpreted as underscore object reference", link, err)
	}
	link, err = s.MessageLink(ctx, sub, id, true)
	if err != nil || link["message"] != "没有附件" {
		t.Fatal("empty attachment not explicit", link, err)
	}
	_, _ = db.Exec(ctx, "update sys_message set attachurl='https://untrusted.invalid/private' where id=$1", id)
	if _, err = s.MessageLink(ctx, sub, id, true); err == nil {
		t.Fatal("raw URL bypassed file authorization")
	}
	if _, err = s.MessageLink(ctx, Subject{TenantID: 2, OrgID: 1, UserID: 1}, id, false); err == nil {
		t.Fatal("cross tenant message link exposed")
	}
}

func TestSystemQueueDeleteDeniedAndParameterScope(t *testing.T) {
	s := NewService(migratedDB(t))
	ctx := context.Background()
	sub := Subject{TenantID: 1, OrgID: 1, UserID: 1}
	var version int64
	if err := s.DB.QueryRow(ctx, "select version from sys_processqueue where id=120250").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Save(ctx, sub, "sys_processqueue", 120250, map[string]any{"version": version, "issystem": "N"}); err == nil {
		t.Fatal("reserved system queue declassified")
	}
	if err := s.Delete(ctx, sub, "sys_processqueue", 120250, version); err == nil {
		t.Fatal("system dispatcher queue deleted")
	}
	if _, err := s.Reference(ctx, sub, "sys_processqueue", "LOCAL_MESSAGES", 10); err != nil {
		t.Fatal("scoped reference query failed", err)
	}
}

type emptyReceiptSender struct{}

func (emptyReceiptSender) Send(context.Context, Delivery) (SendReceipt, error) {
	return SendReceipt{}, nil
}
func TestSenderWithoutReceiptCannotProduceFakeSuccess(t *testing.T) {
	db := migratedDB(t)
	s := NewService(db)
	s.Sender = emptyReceiptSender{}
	ctx := context.Background()
	sub := Subject{TenantID: 1, OrgID: 1, UserID: 1}
	saved, err := s.Save(ctx, sub, "sys_notice2", 0, map[string]any{"msgtype": "sms", "title": "C空回执验证", "recipients": `{"addresses":["local:receipt"]}`})
	if err != nil {
		t.Fatal(err)
	}
	id := integer(saved["id"])
	cleanupMessages(t, db, id)
	accepted, err := s.NoticeAction(ctx, sub, id, 1, "send-now", fmt.Sprint("Cnotice-receipt-", id))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.RunOnce(ctx, "receipt-test"); err != nil {
		t.Fatal(err)
	}
	var status, state string
	var deliveries int
	if err = db.QueryRow(ctx, "select status from xhsky_c_job_run where id=$1", accepted["run_id"]).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(ctx, "select state from sys_message where id=$1", accepted["message_id"]).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if status != "unknown" || state != "1" {
		t.Fatal("empty sender receipt reported success", status, state)
	}
	_ = db.QueryRow(ctx, `select count(*) from sys_message_addr where sys_message_id=$1 and state<>'1'`, accepted["message_id"]).Scan(&deliveries)
	if deliveries != 0 {
		t.Fatal("unknown receipt committed address side effects")
	}
}

func TestProductionHandlersExcludeRetiredWait(t *testing.T) {
	s := NewService(nil)
	if _, err := s.resolve("system.wait", "1"); err == nil {
		t.Fatal("retired sample handler is registered")
	}
	for _, key := range []string{"system.echo", "notice.generate", "message.dispatch"} {
		if _, err := s.resolve(key, "1"); err != nil {
			t.Fatal(key, err)
		}
	}
}

func TestProcessParameterDefinitionsRespectTenantAndOrg(t *testing.T) {
	ctx := context.Background()
	db := publishedDB(t)
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `insert into xhsky_meta_runtime.sys_process_para(id,sys_process_id,orderno,name,description,valuetype,nullable`+
		`,valuelength,sys_client_id,sys_org_id,isactive)
		select 989700+i,989700,i,i::text,'parameter','S','Y',20,tenant,org,'Y'
		from (values (1,0,0),(2,1,11),(3,2,11),(4,1,12),(5,0,12)) p(i,tenant,org)`)
	if err != nil {
		t.Fatal(err)
	}
	fields, err := processParameters(ctx, tx, Subject{TenantID: 1, OrgID: 11}, 989700)
	if err != nil || len(fields) != 2 || fields[0].Name != "1" || fields[1].Name != "2" {
		t.Fatalf("visible parameter definitions: %+v, %v", fields, err)
	}
}

func TestQueueTriggerUsesQueueOrganization(t *testing.T) {
	f := fixtureJobs(t, HandlerSpec{}, handlerFunc(func(context.Context, pgx.Tx, RunContext) (JobResult, error) { return JobResult{}, nil }))
	ctx := context.Background()
	tx, err := f.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	ctx = WithTx(ctx, tx)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	// Both definitions are visible to the actor. The queue itself is global.
	exec("update public.sys_processqueue set sys_client_id=1,sys_org_id=1 where id=$1", f.queue)
	exec("update public.sys_trigger set sys_client_id=1,sys_org_id=1 where id=$1", f.trigger)
	if _, err = f.s.Save(ctx, f.sub, "sys_processqueue", f.queue, map[string]any{"version": 1, "sys_org_id": nil}); err == nil ||
		!strings.Contains(err.Error(), "队列组织范围") {
		t.Fatal("save", err)
	}
	exec("update public.sys_trigger set sys_org_id=0 where id=$1", f.trigger)
	if _, err = f.s.Save(ctx, f.sub, "sys_processqueue", f.queue, map[string]any{"version": 1, "sys_org_id": nil}); err != nil {
		t.Fatal("global save", err)
	}
	exec("update xhsky_meta_runtime.sys_processqueue set sys_client_id=1,sys_org_id=0 where id=$1", f.queue)
	exec("update xhsky_meta_runtime.sys_trigger set sys_org_id=1 where id=$1", f.trigger)
	if _, err = f.s.QueueControl(ctx, f.sub, f.queue, 1, true); err == nil {
		t.Fatal("started with a private timer")
	}
	exec("update xhsky_meta_state.sys_processqueue set enabled=true,next_fire_at=now()-interval '1 minute' where id=$1", f.queue)
	checkTick := func(want int) {
		t.Helper()
		if err := f.s.Tick(ctx); err != nil {
			t.Fatal(err)
		}
		var count int
		if err := tx.QueryRow(ctx, "select count(*) from xhsky_c_job_cycle where queue_id=$1", f.queue).Scan(&count); err != nil || count != want {
			t.Fatal(count, err)
		}
	}
	checkTick(0)
	exec("update xhsky_meta_runtime.sys_trigger set sys_client_id=2,sys_org_id=0 where id=$1", f.trigger)
	checkTick(0)
	if _, err = f.s.QueueControl(ctx, f.sub, f.queue, 1, true); err == nil {
		t.Fatal("accepted foreign timer on repeated start")
	}
	exec("update xhsky_meta_runtime.sys_trigger set sys_client_id=1 where id=$1", f.trigger)
	exec("update xhsky_meta_state.sys_processqueue set enabled=false where id=$1", f.queue)
	var version int64
	if err = tx.QueryRow(ctx, "select version from xhsky_meta_state.sys_processqueue where id=$1", f.queue).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if _, err = f.s.QueueControl(ctx, f.sub, f.queue, version, true); err != nil {
		t.Fatal("global start", err)
	}
	exec("update xhsky_meta_state.sys_processqueue set next_fire_at=now()-interval '1 minute' where id=$1", f.queue)
	checkTick(1)
}
