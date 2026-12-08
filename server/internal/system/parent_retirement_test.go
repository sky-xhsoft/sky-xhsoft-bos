package system

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// Exercise retained task masters through the same CheckParent used by generic C saves.
// All storage changes roll back; no production test-only status field is installed.
func TestRetainedTaskParentTenantStateAndPermission(t *testing.T) {
	f := fixtureJobs(t, HandlerSpec{}, handlerFunc(func(context.Context, pgx.Tx, RunContext) (JobResult, error) { return JobResult{}, nil }))
	ctx := context.Background()
	tx, err := f.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	var id int64
	if err = tx.QueryRow(ctx, `insert into sys_pinstance(sys_client_id,sys_org_id,sys_processqueue_id,sys_process_id,orderno)
 values(1,1,$1,$2,1) returning id`, f.queue, f.process).Scan(&id); err != nil {
		t.Fatal(err)
	}
	values := map[string]any{"sys_pinstance_id": id}
	if err = f.s.CheckParent(ctx, tx, f.sub, "sys_pinstance_para", values, true); err != nil {
		t.Fatal("own draft parent", err)
	}
	foreign := f.sub
	foreign.TenantID = 2
	if err = f.s.CheckParent(ctx, tx, foreign, "sys_pinstance_para", values, true); err == nil {
		t.Fatal("cross tenant parent accepted")
	}
	// A live run locks its master against child edits, while reads remain available.
	if _, err = tx.Exec(ctx, `insert into xhsky_c_job_run(tenant_id,org_id,actor_id,queue_id,instance_id,handler_key,handler_version,status,params,request_key)
 values(1,1,1,$1,$2,'system.echo','1','queued','{}','Q4b5-parent')`, f.queue, id); err != nil {
		t.Fatal(err)
	}
	if err = f.s.CheckParent(ctx, tx, f.sub, "sys_pinstance_para", values, true); err == nil || !strings.Contains(err.Error(), "活动任务") {
		t.Fatal("busy parent editable", err)
	}
	if err = f.s.CheckParent(ctx, tx, f.sub, "sys_pinstance_para", values, false); err != nil {
		t.Fatal("busy parent unreadable", err)
	}
	// Generic submitted-master protection also remains when a C master has STATUS.
	if _, err = tx.Exec(ctx, `delete from xhsky_c_job_run where request_key='Q4b5-parent';
 alter table sys_pinstance add column status bigint default 2`); err != nil {
		t.Fatal(err)
	}
	if err = f.s.CheckParent(ctx, tx, f.sub, "sys_pinstance_para", values, true); err == nil || !strings.Contains(err.Error(), "已提交主单") {
		t.Fatal("submitted parent editable", err)
	}
	// Explicit parent Q must be enforced, even if the child itself is writable.
	f.s.Auth = denyTaskParent{}
	if err = f.s.CheckParent(ctx, tx, f.sub, "sys_pinstance_para", values, false); err == nil || !strings.Contains(err.Error(), "parent denied") {
		t.Fatal("parent permission bypass", err)
	}
}

type denyTaskParent struct{}

func (denyTaskParent) Authorize(_ context.Context, _ pgx.Tx, _ Subject, r Resource, _ string) error {
	if r.Table == "sys_pinstance" {
		return problem(403, "parent denied")
	}
	return nil
}
