package workflow

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

type captureApprovalNotice struct{ notice Notice }

func (p *captureApprovalNotice) RecordTx(_ context.Context, _ pgx.Tx, notice Notice) error {
	p.notice = notice
	return nil
}

func TestMatchProcessOrganizationHierarchy(t *testing.T) {
	ctx := context.Background()
	db, err := pgx.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal("cannot connect to test database")
	}
	defer db.Close(ctx)
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	var isolated bool
	if err := tx.QueryRow(ctx, `select current_database() ~ '^xhsky_test(_[a-z][a-z0-9]{0,15})?$'`).Scan(&isolated); err != nil || !isolated {
		t.Fatal("isolated test database required")
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`insert into sys_org(id,sys_client_id,name,parent_org_id) values (721,1,'分公司',1),(722,1,'门店',721),(723,1,'平级',721);
		insert into au_process_tpl(id,sys_client_id,sys_org_id,name,sys_table_id) values(987711,1,722,'单据',130013);
		update xhsky_meta_runtime.au_process set isactive='N' where sys_table_id=130013;
		insert into xhsky_meta_runtime.au_process(id,sys_table_id,sys_client_id,sys_org_id,name,priority,isactive,version) values
		  (987721,130013,1,722,'本级',1,'Y',1),(987722,130013,1,721,'上级',2,'Y',1),
		  (987723,130013,1,721,'优先上级',3,'Y',1),(987724,130013,1,1,'总部',50,'Y',1),
		  (987725,130013,null,null,'全局',100,'Y',1),(987726,130013,1,723,'平级',200,'Y',1),
		  (987727,130013,2,722,'跨租户',300,'Y',1);
		insert into xhsky_meta_runtime.au_definition_revision(id,process_id,version,actor_id,snapshot)
		 select id,id,1,1,'{"phases":[{"isactive":"Y","orderno":1,"permit_num":1}]}'
		 from xhsky_meta_runtime.au_process where id between 987721 and 987727`)
	var runtime Runtime
	exec(`insert into xhsky_user(id,username,password_hash,display_name,sys_client_id,sys_org_id)
			values(987739,'f2_branch','','门店操作员',1,722);
			insert into au_process(id,name,sys_table_id) values(987740,'F2流程',130013);
			insert into au_phase(id,au_process_id,name,orderno,permit_num) values(987741,987740,'首阶段',1,1),(987742,987740,'次阶段',2,1);
			insert into au_phaseinstance(id,au_process_id,au_phase_id,state) values
			(987743,987740,987741,'W'),(987744,987740,987742,'W'),(987745,987740,987741,'W')`)
	t.Run("SlotsFollowDocumentAcrossStages", func(t *testing.T) {
		doc, err := document(ctx, tx, "au_process_tpl", 987711, true)
		if err != nil {
			t.Fatal(err)
		}
		h := map[string]any{"userfilter": `{"ids":[1]}`}
		for i, actor := range []int64{987739, 1} {
			phase := int64(987743 + i)
			n, err := runtime.createSlots(ctx, tx, actor, "au_process_tpl", doc, phase, h)
			if err != nil || n != 1 {
				t.Fatal(n, err)
			}
			var tenant, org, owner int64
			if err := tx.QueryRow(ctx, "select sys_client_id,sys_org_id,ownerid from au_pi_user where au_pi_id=$1", phase).
				Scan(&tenant, &org, &owner); err != nil || tenant != 1 || org != 722 || owner != actor {
				t.Fatal(tenant, org, owner, err)
			}
		}
	})
	t.Run("SharedDocumentHistoryIsTenantPrivate", func(t *testing.T) {
		exec("savepoint f2_shared")
		t.Cleanup(func() {
			exec("rollback to savepoint f2_shared")
			if err := meta.Load(ctx, tx); err != nil {
				t.Error(err)
			}
		})
		exec(`insert into sys_org(id,sys_client_id,name) values(987760,2,'F2租户乙');
			insert into xhsky_user(id,username,password_hash,display_name,sys_client_id,sys_org_id)
			  values(987761,'f2_outside','','租户乙读者',2,987760);
			insert into xhsky_group(id,name,sys_client_id) values(987762,'F2审批读者',2);
			insert into xhsky_group_user(group_id,user_id) values(987762,987761);
			insert into b_groupperm(group_id,sys_directory_id,permission)
			  select 987762,id,1 from sys_directory where id in (130200,130201,130203);
			create table public.f2_shared_document as select id,name,status,au_state,au_pi_id,round_no,execution_id,version,isactive,modifierid,modifieddate
			  from au_process_tpl where false;
			insert into f2_shared_document(id,name,status,au_state,au_pi_id,round_no,version,isactive)
			  values(987763,'共享审批单',3,'W',987746,1,1,'Y');
			insert into xhsky_meta_runtime.sys_table(id,name,sys_tablecategory_id,sys_directory_id,isactive,mask,props)
			  select 987765,'F2_SHARED_DOCUMENT',sys_tablecategory_id,987766,'Y','QS','{"cross_tenant_shared":true}' from sys_table where id=130013;
			insert into public.sys_directory(id,name,isactive) values(987766,'F2_SHARED_DOCUMENT','Y');
			insert into xhsky_meta_runtime.sys_directory(id,name,sys_table_id,isactive) values(987766,'F2_SHARED_DOCUMENT',987765,'Y');
			insert into b_groupperm(group_id,sys_directory_id,permission) values(1,987766,1),(987762,987766,1);
			insert into xhsky_meta_runtime.sys_column(id,sys_table_id,dbname,coltype,isactive,mask)
			  select 987770+a.attnum,987765,upper(a.attname),
			    case when a.atttypid='bigint'::regtype then 'NUMBER(10)' else 'VARCHAR2(255)' end,'Y','1111111111'
			  from pg_attribute a
			  where a.attrelid='f2_shared_document'::regclass and a.attnum>0;
			insert into xhsky_meta_runtime.sys_workflow_binding(sys_table_id,definition)
             select 987765,jsonb_build_object('roles',jsonb_object_agg(k,k)) from unnest(array['status','au_state','au_pi_id','round_no','execution_id','version','isactive']) k;
            insert into d_workflow_round(id,document_table,document_id,round_no,snapshot,state,initiator_id,tenant_id)
			  values(987764,'f2_shared_document',987763,1,'{}','W',1,1);
			insert into au_phaseinstance(id,au_process_id,au_phase_id,state,round_id)
			  values(987746,987740,987741,'W',987764)`)
		if err := meta.Load(ctx, tx); err != nil {
			t.Fatal(err)
		}
		doc, err := document(ctx, tx, "f2_shared_document", 987763, true)
		if err != nil {
			t.Fatal(err)
		}
		h := map[string]any{"userfilter": `{"ids":[1,987761]}`}
		n, err := runtime.createSlots(ctx, tx, 1, "f2_shared_document", doc, 987746, h)
		if err != nil || n != 1 {
			t.Fatal(n, err)
		}
		service := security.Service{DB: tx}
		checkScope := func(table string, id int64, viewer int64, visible bool) {
			t.Helper()
			d, err := service.Authorize(ctx, security.Subject{UserID: viewer}, security.Resource{Table: table, ObjectID: &id}, security.Query)
			if err != nil || d.Allowed != visible {
				t.Fatal(table, id, viewer, d.Allowed, d.Reason, err)
			}
		}
		var slot int64
		if err := tx.QueryRow(ctx, "select id from au_pi_user where au_pi_id=987746 and sys_client_id=1 and sys_org_id=1").Scan(&slot); err != nil {
			t.Fatal(err)
		}
		checkScope("au_pi_user", slot, 1, true)
		checkScope("au_pi_user", slot, 987761, false)
		command := Command{PhaseID: 987746, Comments: "甲租户审批意见"}
		_, err = runtime.vote(ctx, tx, 1, command, map[string]any{"document_table": "f2_shared_document", "document_id": 987763}, "A")
		if err != nil {
			t.Fatal(err)
		}
		var comment int64
		if err := tx.QueryRow(ctx, "select id from au_comments where opinion_id=$1 and sys_client_id=1 and sys_org_id=1", slot).Scan(&comment); err != nil {
			t.Fatal(err)
		}
		checkScope("au_pi_user", slot, 987761, false)
		checkScope("au_comments", comment, 1, true)
		checkScope("au_comments", comment, 987761, false)
		exec(`update d_workflow_round set state='A' where id=987764;
			insert into d_business_execution(id,round_id,state,message) values(987764,987764,'reversed','甲轮回执');
			update f2_shared_document set execution_id=987764,status=1 where id=987763`)
		receiptMessage := func(detail map[string]any) string {
			t.Helper()
			if detail["execution"] == nil {
				return ""
			}
			return textValue(detail["execution"].(map[string]any)["message"])
		}
		for _, viewer := range []int64{1, 987761} {
			detail, err := NewRuntime(tx).Detail(ctx, viewer, "f2_shared_document", 987763, 0)
			if err != nil {
				t.Fatal(err)
			}
			want := 0
			if viewer == 1 {
				want = 1
			}
			if (viewer == 1 && receiptMessage(detail) != "甲轮回执") || (viewer != 1 && detail["execution"] != nil) {
				t.Fatalf("viewer %d execution=%v", viewer, detail["execution"])
			}
			if len(detail["phases"].([]map[string]any)) != want || len(detail["comments"].([]map[string]any)) != want {
				t.Fatalf("viewer %d phases=%v comments=%v", viewer, detail["phases"], detail["comments"])
			}
		}
		// A new submission by tenant B runs without any approval phase.
		exec("update b_groupperm set permission=5 where group_id=987762 and sys_directory_id=987766")
		submitter := NewRuntime(tx)
		submitter.Notices = &captureApprovalNotice{}
		submitter.Program = func(context.Context, pgx.Tx, string, int64, int64, bool) (string, error) { return "乙轮回执", nil }
		cmd := Command{Action: "submit", Table: "f2_shared_document", ID: 987763, Version: 1}
		out, err := submitter.Execute(ctx, 987761, cmd, "f2-shared-submit")
		if err != nil || out.Execution != "succeeded" || out.PhaseID != 0 {
			t.Fatal(out, err)
		}
		undo := Command{Action: "unsubmit", Table: cmd.Table, ID: cmd.ID, Version: out.Version}
		if _, err := submitter.documentCommand(ctx, tx, 1, undo); err == nil || !strings.Contains(err.Error(), "没有可操作的提交结果") {
			t.Fatal("tenant A accessed tenant B's execution", err)
		}
		// Even a stale document pointer cannot select an execution from the wrong round.
		exec("update f2_shared_document set execution_id=987764 where id=987763")
		for _, tc := range []struct {
			viewer, phase int64
			want          string
		}{{1, 0, ""}, {987761, 0, "乙轮回执"}, {1, 987746, "甲轮回执"}, {987761, 987746, ""}} {
			detail, err := submitter.Detail(ctx, tc.viewer, cmd.Table, cmd.ID, tc.phase)
			if err != nil || receiptMessage(detail) != tc.want {
				t.Fatalf("viewer %d phase %d execution=%v err=%v", tc.viewer, tc.phase, detail["execution"], err)
			}
		}
		if saved, err := submitter.Execute(ctx, 987761, cmd, "f2-shared-submit"); err != nil || saved.ExecutionID != out.ExecutionID {
			t.Fatal("same tenant replay", saved, err)
		}
		exec(`update xhsky_user set sys_client_id=1,sys_org_id=1 where id=987761;
			insert into xhsky_group_user(group_id,user_id) values(1,987761);
			update b_groupperm set permission=5 where group_id=1 and sys_directory_id=987766`)
		if saved, err := submitter.Execute(ctx, 987761, cmd, "f2-shared-submit"); err == nil ||
			!strings.Contains(err.Error(), "无权读取该审批轮次") || saved.ExecutionID != 0 {
			t.Fatal("transferred actor replayed private result", saved, err)
		}
	})
	t.Run("SummaryTemplateCommentsUseActorOrganization", func(t *testing.T) {
		exec("update sys_org set issummary='Y' where id=722")
		doc, err := document(ctx, tx, "au_process_tpl", 987711, true)
		if err != nil {
			t.Fatal(err)
		}
		h := map[string]any{"userfilter": `{"ids":[1]}`}
		exec("savepoint f2_submit")
		exec(`insert into au_definition_revision(id,process_id,version,actor_id,snapshot) values
			  (987747,987740,17,1,'{"process":{"id":987740},"phases":[{"id":987741,"isactive":"Y","orderno":1,"permit_num":1,
			    "users":[{"isactive":"Y","sys_user_id":1}],"succ_action":"W","timeout_action":"W"}]}');
			insert into xhsky_meta_runtime.au_process(id,sys_table_id,sys_client_id,sys_org_id,name,priority,isactive,version)
			  values(987740,130013,1,722,'F2流程',999,'Y',17);
			insert into xhsky_meta_runtime.au_definition_revision select * from au_definition_revision where id=987747`)
		submitter := NewRuntime(tx)
		var notices captureApprovalNotice
		submitter.Notices = &notices
		out, err := submitter.Execute(ctx, 1, Command{Action: "submit", Table: "au_process_tpl", ID: 987711, Version: intValue(doc["version"])}, "f2-summary")
		if err != nil || out.Approval != "W" || len(notices.notice.Recipients) != 1 || notices.notice.Recipients[0] != 1 {
			t.Fatal("submit summary template", out, notices.notice, err)
		}
		var owned bool
		if err := tx.QueryRow(ctx, "select sys_client_id=1 and sys_org_id=1 from au_pi_user where au_pi_id=$1", out.PhaseID).Scan(&owned); err != nil || !owned {
			t.Fatal(owned, err)
		}
		exec("rollback to savepoint f2_submit")
		if _, err := runtime.createSlots(ctx, tx, 1, "business", doc, 987745, h); err == nil || !strings.Contains(err.Error(), "非汇总组织") {
			t.Fatal("summary business document accepted", err)
		}
		doc["sys_client_id"] = 2
		if _, err := runtime.createSlots(ctx, tx, 1, "au_process_tpl", doc, 987745, h); err == nil || !strings.Contains(err.Error(), "其他租户") {
			t.Fatal("foreign template accepted", err)
		}
		cmd := Command{Table: "au_process_tpl", ID: 987711, Comments: "O3-comment"}
		if _, err := runtime.addComment(ctx, tx, 1, cmd); err != nil {
			t.Fatal(err)
		}
		var org int64
		if err := tx.QueryRow(ctx, "select sys_org_id from au_comments where record_id=987711 and content='O3-comment'").Scan(&org); err != nil || org != 1 {
			t.Fatal(org, err)
		}
		exec("update xhsky_user set sys_org_id=722 where id=1")
		if _, err := runtime.addComment(ctx, tx, 1, cmd); err == nil {
			t.Fatal("business comment on summary accepted")
		}
		exec("update xhsky_user set sys_org_id=1 where id=1")
	})
	t.Run("VisiblePhaseAndAssignees", func(t *testing.T) {
		exec(`update xhsky_meta_runtime.au_definition_revision set snapshot='{"phases":[
			{"id":1,"isactive":"Y","orderno":1,"permit_num":1,"sys_client_id":1,"sys_org_id":721,"users":[
			{"id":1,"sys_org_id":0},{"id":2,"sys_client_id":1,"sys_org_id":722},{"id":3,"sys_org_id":1},{"id":4,"sys_org_id":723},{"id":5,"sys_client_id":2}]},
			{"id":2,"isactive":"Y","sys_org_id":723},{"id":3,"isactive":"Y","sys_client_id":2}]}' where id=987721`)
		d, rev, err := runtime.matchProcess(ctx, tx, "au_process_tpl", 987711)
		if err != nil || rev != 987721 || len(d.Phases) != 1 {
			t.Fatal(d, rev, err)
		}
		users := d.Phases[0]["users"].([]any)
		if len(users) != 3 {
			t.Fatal(users)
		}
		for i, user := range users {
			if intValue(user.(map[string]any)["id"]) != int64(i+1) {
				t.Fatal(users)
			}
		}
	})
	t.Run("AuthorizeCascadeBeforeDelete", func(t *testing.T) {
		exec(`update xhsky_user set sys_org_id=722 where id=1;
			delete from b_security_admin where user_id=1;
			insert into au_process(id,name,sys_table_id,sys_client_id,sys_org_id) values(987750,'O3级联',130013,1,722);
			insert into au_phase(id,au_process_id,name,orderno,permit_num,sys_client_id,sys_org_id) values(987751,987750,'阶段',1,1,1,721);
			insert into au_phase_user(id,au_phase_id,sys_user_id,sys_client_id,sys_org_id) values(987752,987751,1,1,721)`)
		check := func(table string, id int64, want bool) {
			t.Helper()
			_, err := DeleteDefinition(ctx, tx, table, id, 1)
			if (err == nil) != want {
				t.Fatalf("%s delete allowed=%v: %v", table, want, err)
			}
			var count int
			if err := tx.QueryRow(ctx, `select (select count(*) from au_process where id=987750)+(select count(*) from au_phase where`+
				` id=987751)+(select count(*) from au_phase_user where id=987752)`).Scan(&count); err != nil || !want && count != 3 || want && count != 0 {
				t.Fatal(count, err)
			}
		}
		check("au_process", 987750, false)
		exec("update au_phase set sys_org_id=722 where id=987751")
		check("au_process", 987750, false)
		check("au_phase", 987751, false)
		exec("update au_phase_user set sys_org_id=722 where id=987752")
		check("au_process", 987750, true)
	})
	for _, want := range []int64{987721, 987723, 987722, 987724, 987725, 0} {
		_, revision, err := runtime.matchProcess(ctx, tx, "au_process_tpl", 987711)
		if err != nil || revision != want {
			t.Fatalf("matched revision %d, want %d: %v", revision, want, err)
		}
		exec("update xhsky_meta_runtime.au_process set isactive='N' where id=$1", want)
	}
	// These test-only changes roll back along with the damaged edges.
	exec(`set local statement_timeout='4s';
		alter table public.sys_org disable trigger check_org_parent;
		update sys_org set parent_org_id=722 where id=721;
		update xhsky_meta_runtime.au_process set isactive='Y' where id=987723`)
	if _, revision, err := runtime.matchProcess(ctx, tx, "au_process_tpl", 987711); err != nil || revision != 987723 {
		t.Fatalf("cyclic ancestry: revision %d, %v", revision, err)
	}
	exec(`alter table public.sys_org drop constraint ad_org_ad_client_id_parent_org_id_fkey;
		insert into sys_org(id,sys_client_id,name) values(724,2,'外租户上级');
		update sys_org set parent_org_id=724 where id=722;
		update xhsky_meta_runtime.au_process set isactive='Y',sys_client_id=null,sys_org_id=724 where id=987726;
		update xhsky_meta_runtime.au_process set isactive='Y' where id=987725`)
	if _, revision, err := runtime.matchProcess(ctx, tx, "au_process_tpl", 987711); err != nil || revision != 987725 {
		t.Fatalf("foreign parent must fall back to global: revision %d, %v", revision, err)
	}

}
