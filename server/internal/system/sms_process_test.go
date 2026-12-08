package system

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/testutil"
)

// Two registered processes may share a handler/version. A bound enqueue must
// retain the selected process, including in its idempotency comparison.
func TestSMSReportExplicitProcess(t *testing.T) {
	ctx := t.Context()
	db := testutil.InstalledDB(t)
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	s := NewService(db)
	err = s.RegisterLocal(HandlerSpec{Key: "sms.report", Version: "1", Timeout: time.Minute}, handlerFunc(func(context.Context, pgx.Tx, RunContext) (JobResult, error) { return JobResult{}, nil }))
	if err != nil {
		t.Fatal(err)
	}
	var second int64
	if err = tx.QueryRow(ctx, `insert into public.sys_process(name,handler_key,handler_version,isactive,sys_client_id,sys_org_id) values ('F510 second','sms.report','1','Y',0,0) returning id`).Scan(&second); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `insert into xhsky_meta_runtime.sys_process(id,name,handler_key,handler_version,isactive,sys_client_id,sys_org_id) select id,name,handler_key,handler_version,isactive,sys_client_id,sys_org_id from public.sys_process where id=$1`, second); err != nil {
		t.Fatal(err)
	}
	req := EnqueueRequest{Subject: Subject{UserID: 1, TenantID: 1, OrgID: 1}, QueueID: 120282, ProcessID: second, HandlerKey: "sms.report", HandlerVersion: "1", Params: []byte("{}"), IdempotencyKey: "f510.process"}
	one, err := s.EnqueueTx(ctx, tx, req)
	if err != nil {
		t.Fatal(err)
	}
	two, err := s.EnqueueTx(ctx, tx, req)
	if err != nil || two != one {
		t.Fatal(one, two, err)
	}
	var actual int64
	if err = tx.QueryRow(ctx, "select i.sys_process_id from xhsky_c_job_run r join sys_pinstance i on i.id=r.instance_id where r.id=$1", one.RunID).Scan(&actual); err != nil || actual != second {
		t.Fatal(actual, err)
	}
	req.ProcessID = 120282
	if _, err = s.EnqueueTx(ctx, tx, req); err == nil {
		t.Fatal("another process reused the same key")
	}
}
