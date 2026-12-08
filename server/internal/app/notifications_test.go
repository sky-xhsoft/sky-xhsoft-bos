package app

import (
	"context"
	"net/http/httptest"
	"slices"
	"testing"

	"xh-sky/server/internal/workflow"
)

func TestWorkflowNoticeTenantTransfer(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	tx, err := c.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	exec := func(sql string) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	exec(`insert into sys_org(id,sys_client_id,name) values(987760,2,'F2乙');
		insert into xhsky_user(id,username,password_hash,display_name,sys_client_id,sys_org_id)
		  values(987761,'f2_recipient','','F2收件人',1,1),(987762,'f2_colleague','','乙收件人',2,987760);
		insert into au_process_tpl(id,name,sys_table_id,status) values(987750,'共享单',130013,2);
        insert into xhsky_group(id,name,sys_client_id) values(987753,'甲通知读者',1),(987754,'乙通知读者',2);
        insert into xhsky_group_user(group_id,user_id) values(987753,987761),(987754,987762),(987754,987761);
        insert into b_groupperm(group_id,sys_directory_id,permission)
          select g.id,t.sys_directory_id,1 from xhsky_group g,sys_table t where g.id in(987753,987754) and t.id=130013;
		insert into d_workflow_round(id,document_table,document_id,round_no,snapshot,state,initiator_id,tenant_id)
		  values(987770,'au_process_tpl',987750,1,'{}','R',987761,1),
		        (987771,'au_process_tpl',987750,2,'{}','A',987761,1),
		        (987772,'au_process_tpl',987750,3,'{}','A',987762,2);
		insert into au_process(id,name,sys_table_id) values(987773,'F2通知',130013);
		insert into au_phase(id,au_process_id,name,orderno,permit_num) values(987774,987773,'F2审批',1,1);
		insert into au_phaseinstance(id,au_process_id,au_phase_id,state,round_id,last_comments)
		  values(987775,987773,987774,'R',987770,'(驳回)甲的意见');
		insert into d_business_execution(round_id,state,message) values(987771,'succeeded','甲的回执'),(987772,'succeeded','乙的回执');
		insert into xhsky_c_notification(tenant_id,org_id,actor_id,event_key,kind,document_table,document_id,phase_id,recipients,payload) values
		  (1,1,987761,'987770:987775:REJECT:','REJECT','au_process_tpl',987750,987775,array[987761],'{}'),
		  (1,1,987761,'987771:0:BUSINESS_SUBMITTED:1','BUSINESS_SUBMITTED','au_process_tpl',987750,null,array[987761],'{}'),
		  (2,987760,987762,'987772:0:BUSINESS_SUBMITTED:1','BUSINESS_SUBMITTED','au_process_tpl',987750,null,array[987762],'{}')`)
	check := func(user int64, want ...string) {
		t.Helper()
		requestCtx := context.WithValue(ctx, transactionKey{}, tx)
		requestCtx = context.WithValue(requestCtx, userKey, identity{ID: user})
		req := httptest.NewRequestWithContext(requestCtx, "GET", "/api/me/notifications", nil)
		items, err := c.app.workflowNoticeItems(req, nil, 20)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, item := range items {
			got = append(got, item.Summary)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("recipient %d got %q, want %q", user, got, want)
		}
	}
	check(987761, "审批已通过，甲的回执", "已被驳回：甲的意见，可修改后重新提交")
	check(987762, "审批已通过，乙的回执")
	exec("update xhsky_user set sys_client_id=2,sys_org_id=987760 where id=987761")
	check(987761)
	exec("update xhsky_c_notification set recipients=array[987761,987762] where tenant_id=2 and document_table='au_process_tpl'")
	check(987761, "审批已通过，乙的回执")
	exec("update b_groupperm set permission=0 where group_id=987754")
	check(987761)
	check(987762)
	// Two full state batches, including an exact participant grant spanning the
	// 100-value predicate limit. A visible page must not truncate the total.
	exec(`delete from b_groupperm where group_id=987754;
	insert into au_process_tpl(id,name,sys_table_id,status,round_no)
		select v,'F504-'||v,130013,3,1 from generate_series(9905300,9905500) v;
	insert into d_workflow_round(id,document_table,document_id,round_no,snapshot,state,initiator_id,tenant_id)
		select v,'au_process_tpl',v,1,'{}','W',987762,2 from generate_series(9905300,9905500) v;
	insert into au_phaseinstance(id,au_process_id,au_phase_id,state,round_id)
		select v,987773,987774,'W',v from generate_series(9905300,9905500) v;
	update au_process_tpl set au_pi_id=id where id between 9905300 and 9905500;
	insert into au_pi_user(au_pi_id,sys_user_id,state,sys_client_id,sys_org_id)
		select v,987762,'W',2,987760 from generate_series(9905300,9905500) v`)
	runtime := *c.app.Workflow
	runtime.DB = tx
	var all []int64
	inbox, err := runtime.RecentInbox(ctx, 987762, 1, func(id int64) { all = append(all, id) })
	if err != nil || len(all) != 201 || number(inbox["total"]) != 201 || len(inbox["rows"].([]map[string]any)) != 1 || all[0] != 9905500 {
		t.Fatal("待办计数及最新阶段", len(all), err)
	}
	keys := []workflow.DocumentKey{{Table: "au_process_tpl", ID: 9905500}}
	exec(`insert into b_groupperm(group_id,sys_directory_id,permission) select 987754,sys_directory_id,0 from sys_table where id=130013`)
	states, err := runtime.DocumentStates(ctx, tx, 987762, keys)
	if err != nil || len(states) != 0 {
		t.Fatal("审批参与不能覆盖显式撤权", states, err)
	}
}
