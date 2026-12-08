package app

import (
	"context"
	"testing"
)

// Reproduce test-db-leftover without deleting or executing anyone else's work.
func seedUnrelatedOperationQueue(t *testing.T, c *apiTest, operation string) func() {
	t.Helper()
	ctx := context.Background()
	marker := operation + "-unrelated"
	_, err := c.db.Exec(ctx, `with source as (
 select * from xhsky_c_job_run where params->>'operation_id'=$1
 ), instances as (
 insert into sys_pinstance(orderno,sys_processqueue_id,sys_process_id,sys_client_id,sys_org_id,state)
 select i.orderno,i.sys_processqueue_id,i.sys_process_id,i.sys_client_id,i.sys_org_id,'U'
 from source s join sys_pinstance i on i.id=s.instance_id cross join generate_series(1,203) returning id
 ) insert into xhsky_c_job_run(queue_id,instance_id,tenant_id,org_id,actor_id,handler_key,handler_version,
 params,status,next_attempt_at,spec_snapshot)
 select s.queue_id,i.id,s.tenant_id,s.org_id,s.actor_id,s.handler_key,s.handler_version,
 jsonb_build_object('operation_id',$2::text),'queued',now()-interval '1 day',s.spec_snapshot
 from source s cross join instances i`, operation, marker)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, err := c.db.Exec(ctx, `with removed as (delete from xhsky_c_job_run where params->>'operation_id'=$1 returning instance_id)
 delete from sys_pinstance where id in(select instance_id from removed)`, marker)
		if err != nil {
			t.Error(err)
		}
	})
	return func() {
		t.Helper()
		var count int
		err := c.db.QueryRow(ctx, `select count(*) from xhsky_c_job_run
 where params->>'operation_id'=$1 and status='queued' and attempt_count=0`, marker).Scan(&count)
		if err != nil || count != 203 {
			t.Fatal("unrelated queued jobs were touched", count, err)
		}
	}
}
