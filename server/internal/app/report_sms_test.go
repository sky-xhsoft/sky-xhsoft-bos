package app

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"reflect"
	"strings"
	"testing"
	"xh-sky/server/internal/published"

	"xh-sky/server/internal/system"
)

// R4 T11: 短信报表 needs ISSMS on the table and the user; the job runs the saved query as
// the user and records a local SMS for the user's phone.
func TestSMSReport(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := c.db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	var phone2 *string
	var issms *string
	if err := c.db.QueryRow(ctx, "select phone2, issms from xhsky_user where id=1").Scan(&phone2, &issms); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, "update sys_table set issms='N' where name='SYS_DW_TOOLS'")
		_, _ = c.db.Exec(ctx, "update xhsky_user set phone2=$1, issms=$2 where id=1", phone2, issms)
		_, _ = c.db.Exec(ctx, "delete from sys_message_addr where sys_message_id in (select id from sys_message where eventinfo like 'SYS_DW_TOOLS_R4%')")
		_, _ = c.db.Exec(ctx, "delete from sys_message where eventinfo like 'SYS_DW_TOOLS_R4%'")
		_, _ = c.db.Exec(ctx, "delete from sys_dw_tools where name like 'R4短信%'")
	})
	exec("insert into sys_dw_tools(name,sys_dw_link,isactive) values('R4短信一','https://example.com/1','Y'),('R4短信二','https://example.com/2','Y')")
	body := map[string]any{"filter": `{"name":{"input":"R4短信*"}}`, "lines": 5, "reportname": "R4日报$D", "recordno": "R4"}

	c.json("POST", "/sms-report/sys_dw_tools", body, 403, nil) // neither flag yet
	var host int64
	if err := c.db.QueryRow(ctx, "select id from sys_table where name='SYS_DW_TOOLS'").Scan(&host); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/forms/%d/sms-report-binding", host)
	var settings struct {
		Choices  map[string][]smsChoice
		Binding  smsDraft
		Defaults smsDraft
	}
	c.json("GET", path, nil, 200, &settings)
	if d := settings.Defaults; settings.Binding.Version != "" || d.Source != host || d.Process != 120282 || d.Queue != 120282 ||
		d.Policy != "requester" || d.Active != "Y" || d.Template != 0 {
		t.Fatalf("new binding defaults %+v", settings)
	}
	draft := map[string]any{"report_or_view_ref": host, "sys_process_id": 120282, "queue_id": 120282, "recipient_policy": "admin_group", "isactive": "Y"}
	c.json("PUT", path, draft, 200, nil)
	c.json("PUT", path, draft, 409, nil)
	exec("update sys_table set issms='Y' where name='SYS_DW_TOOLS'")
	t.Cleanup(func() {
		exec("delete from public.sys_sms_report_binding where sys_table_id=$1", host)
		exec("update sys_table set issms='N' where id=$1", host)
		c.json("POST", "/b/publish", map[string]any{}, 200, nil)
	})
	c.json("POST", "/b/publish", map[string]any{}, 200, nil)
	c.json("POST", "/sms-report/sys_dw_tools", body, 403, nil) // user flag missing
	exec("update xhsky_user set issms='Y', phone2='13800000000' where id=1")
	var m Model
	c.json("GET", "/meta/sys_dw_tools", nil, 200, &m)
	if !m.SMSReport {
		t.Fatal("sms_report flag not published")
	}
	c.json("POST", "/sms-report/sys_dw_tools", map[string]any{"lines": 500}, 422, nil)
	var out map[string]any
	c.json("POST", "/sms-report/sys_dw_tools", body, 200, &out)
	if out["message"] != "任务已生成" {
		t.Fatalf("enqueue %v", out)
	}
	// The job is queued on 120282; run its handler as the worker would (in a transaction).
	var params []byte
	var actor int64
	if err := c.db.QueryRow(ctx, `select params, actor_id from xhsky_c_job_run where handler_key='sms.report' and queue_id=120282
 and status='queued' and params->>'recordno'='R4' order by id desc limit 1`).Scan(&params, &actor); err != nil {
		t.Fatal("job not queued:", err)
	}
	reportCleanupRun(t, c, fmt.Sprint(out["run_id"]))
	tx, err := c.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	sub, err := taskSubject(ctx, tx, actor)
	if err != nil {
		t.Fatal(err)
	}
	run := system.RunContext{Subject: sub, Params: params, RunID: fmt.Sprint(out["run_id"])}
	testSMSGuards(t, c, tx, host, run)
	result, err := (applicationJobs{c.app}).smsReport(ctx, tx, run)
	if err != nil {
		_ = tx.Rollback(ctx)
		t.Fatal(err)
	}
	again, retryErr := (applicationJobs{c.app}).smsReport(ctx, tx, run)
	if retryErr != nil || string(again.Receipt) == "" {
		t.Fatalf("重试回执 %s %v", again.Receipt, retryErr)
	}
	var first, second map[string]any
	if json.Unmarshal(result.Receipt, &first) != nil || json.Unmarshal(again.Receipt, &second) != nil || !reflect.DeepEqual(first, second) {
		t.Fatal("重试改变回执")
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	dispatch := c.fixtureID("select id from xhsky_c_job_run where request_key=$1", "message:sms.report:"+run.RunID)
	reportCleanupRun(t, c, fmt.Sprint(dispatch))
	if !strings.Contains(result.Message, "1 位接收人") {
		t.Fatalf("job result %q", result.Message)
	}
	var subject, text string
	if err := c.db.QueryRow(ctx, "select subject, body_text from sys_message where eventinfo='SYS_DW_TOOLS_R4' order by id desc limit 1").
		Scan(&subject, &text); err != nil {
		t.Fatal("no local SMS recorded:", err)
	}
	if !strings.HasPrefix(subject, "R4日报") || !strings.HasSuffix(subject, "d") || strings.Contains(subject, "$D") {
		t.Fatalf("report name %q", subject)
	}
	if !strings.Contains(text, "R4短信一") || !strings.Contains(text, "R4短信二") {
		t.Fatalf("report body %q", text)
	}
	var addr string
	if err := c.db.QueryRow(ctx, `select addr from sys_message_addr where sys_message_id=(select id from sys_message
 where eventinfo='SYS_DW_TOOLS_R4' order by id desc limit 1)`).Scan(&addr); err != nil || addr != "13800000000" {
		t.Fatalf("recipient %q %v", addr, err)
	}
}

func testSMSGuards(t *testing.T, c *apiTest, parent pgx.Tx, host int64, run system.RunContext) {
	t.Helper()
	ctx := t.Context()
	jobs := applicationJobs{c.app}
	handler := smsJob{jobs: jobs}
	var in smsReportParams
	if err := json.Unmarshal(run.Params, &in); err != nil {
		t.Fatal(err)
	}
	attempt := func(name string, check func(*testing.T, pgx.Tx)) {
		t.Run(name, func(t *testing.T) {
			tx, err := parent.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(ctx)
			check(t, tx)
		})
	}
	exec := func(t *testing.T, tx pgx.Tx, q string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	expectErr := func(t *testing.T, err error, text string) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), text) {
			t.Fatalf("want %q, got %v", text, err)
		}
	}
	attempt("QueueReplacement", func(t *testing.T, tx pgx.Tx) {
		exec(t, tx, "update xhsky_meta_runtime.sys_sms_report_binding set queue_id=120281 where sys_table_id=$1", host)
		p, err := published.ResolveSMSPlan(ctx, tx, host, false)
		if err != nil {
			t.Fatal(err)
		}
		next := in
		next.Version = p.Version()
		raw, _ := json.Marshal(next)
		expectErr(t, handler.AuthorizeTarget(ctx, tx, run.Subject, 120282, 120282, 0, raw), "目标")
		ref, err := c.app.System.EnqueueTx(ctx, tx, system.EnqueueRequest{QueueID: 120281, ProcessID: p.Process, Subject: run.Subject, HandlerKey: "sms.report", HandlerVersion: "1", IdempotencyKey: "f510.replacement", Params: raw})
		if err != nil {
			t.Fatal(err)
		}
		var ok bool
		if err = tx.QueryRow(ctx, `select r.queue_id=120281 and i.sys_process_id=120282 from xhsky_c_job_run r join sys_pinstance i on i.id=r.instance_id where r.id=$1`, ref.RunID).Scan(&ok); err != nil || !ok {
			t.Fatalf("替换队列 %v %v", ok, err)
		}
	})
	for name, cmd := range map[string]string{"QueueRemoved": "delete from xhsky_meta_runtime.sys_processqueue where id=120282", "QueueInactive": "update xhsky_meta_runtime.sys_processqueue set isactive='N' where id=120282"} {
		attempt(name, func(t *testing.T, tx pgx.Tx) {
			exec(t, tx, cmd)
			expectErr(t, handler.AuthorizeTarget(ctx, tx, run.Subject, 120282, 120282, 0, run.Params), "队列")
		})
	}
	attempt("ChannelRevoked", func(t *testing.T, tx pgx.Tx) {
		exec(t, tx, "update xhsky_user set issms='N' where id=$1", run.Subject.UserID)
		_, err := jobs.smsReport(ctx, tx, run)
		expectErr(t, err, "短信报表权限")
	})
	attempt("NoPhone", func(t *testing.T, tx pgx.Tx) {
		exec(t, tx, "update xhsky_user set phone=null,phone2=null where id=$1", run.Subject.UserID)
		_, err := jobs.smsReport(ctx, tx, run)
		expectErr(t, err, "没有手机号码")
	})
	attempt("LegacyRun", func(t *testing.T, tx pgx.Tx) {
		legacy := in
		legacy.Actor, legacy.Tenant, legacy.Org = 0, 0, 0
		legacy.Version = ""
		raw, _ := json.Marshal(legacy)
		exec(t, tx, "insert into xhsky_sms_report_legacy values($1,120282,120282,$2,$3)", run.RunID, run.Subject.UserID, raw)
		id := number(run.RunID)
		exec(t, tx, "update xhsky_meta_runtime.sys_sms_report_binding set queue_id=120281 where sys_table_id=$1", host)
		expectErr(t, handler.AuthorizeTarget(ctx, tx, run.Subject, 120282, 120282, 0, raw), "历史")
		if err := handler.AuthorizeTarget(ctx, tx, run.Subject, 120282, 120282, id, raw); err != nil {
			t.Fatal(err)
		}
		old := run
		old.Params = raw
		if _, err := jobs.smsReport(ctx, tx, old); err != nil {
			t.Fatal(err)
		}
	})
	attempt("WholeReportDenied", func(t *testing.T, tx pgx.Tx) {
		var group, user int64
		if err := tx.QueryRow(ctx, "insert into xhsky_group(name,sys_client_id) values('F510', $1) returning id", run.Subject.TenantID).Scan(&group); err != nil {
			t.Fatal(err)
		}
		if err := tx.QueryRow(ctx, `insert into xhsky_user(username,display_name,password_hash,phone,sys_client_id,sys_org_id)
   values('f510','F510','unused','13900000000',$1,$2) returning id`, run.Subject.TenantID, run.Subject.OrgID).Scan(&user); err != nil {
			t.Fatal(err)
		}
		exec(t, tx, "insert into xhsky_group_user(user_id,group_id) values($1,$3),($2,$3)", run.Subject.UserID, user, group)
		grouped := in
		grouped.GroupID = group
		testRun := run
		testRun.Params, _ = json.Marshal(grouped)
		_, err := jobs.smsReport(ctx, tx, testRun)
		expectErr(t, err, "整份短信报表拒投")
		var effects int
		if err = tx.QueryRow(ctx, "select count(*) from sys_message where eventinfo='SYS_DW_TOOLS_R4'").Scan(&effects); err != nil || effects != 0 {
			t.Fatal(effects, err)
		}
		exec(t, tx, "delete from b_security_admin where user_id=$1", run.Subject.UserID)
		expectErr(t, handler.AuthorizeTarget(ctx, tx, run.Subject, 120282, 120282, 0, testRun.Params), "管理员")
	})
}

func TestSMSReportProjectionRights(t *testing.T) {
	report := []smsRow{{id: 1, cells: map[string]string{"name": "甲", "ownerid": "姓名"}}, {id: 2, cells: map[string]string{"name": "乙"}}}
	if smsRowsVisible(report, report[:1]) || smsRowsVisible(report, []smsRow{{id: 1, cells: map[string]string{"name": "甲"}}, report[1]}) || !smsRowsVisible(report, []smsRow{report[1], report[0]}) {
		t.Fatal("行或引用标签校验错误")
	}
}

func TestSMSReportTemplateAndWorker(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	ctx := t.Context()
	form := c.crmItem("crm_opportunity")
	team := c.fixtureID("select id from crm_team where code='FIXTURE'")
	account := c.create("crm_account", map[string]any{"name": "F510 account", "team_id": team})
	row := c.create("crm_opportunity", map[string]any{"name": "F510 report", "team_id": team, "account_id": account, "expected_on": "2027-01-02"})
	var oldSMS, oldPhone, tableFlag *string
	if err := c.db.QueryRow(ctx, "select u.issms,u.phone2,h.issms from xhsky_user u, sys_table h where u.id=1 and h.id=$1", form).Scan(&oldSMS, &oldPhone, &tableFlag); err != nil {
		t.Fatal(err)
	}
	var tpl int64
	if err := c.db.QueryRow(ctx, `insert into sys_notification_template(template_key,kind,subject,body,recipient) values('f510.test','rule','日报 {record}','{rule}：{record}','account_id.ownerid') returning id`).Scan(&tpl); err != nil {
		t.Fatal(err)
	}
	execSQL(t, c, "update xhsky_user set issms='Y',phone2='13900000000' where id=1")
	execSQL(t, c, "update sys_table set issms='Y' where id=$1", form)
	t.Cleanup(func() {
		execSQL(t, c, "delete from sys_sms_report_binding where sys_table_id=$1", form)
		execSQL(t, c, "delete from sys_notification_template where id=$1", tpl)
		execSQL(t, c, "update sys_table set issms=$2 where id=$1", form, tableFlag)
		execSQL(t, c, "update xhsky_user set issms=$1,phone2=$2 where id=1", oldSMS, oldPhone)
		c.json("POST", "/b/publish", map[string]any{}, 200, nil)
	})
	path := fmt.Sprintf("/forms/%d/sms-report-binding", form)
	draft := map[string]any{"report_or_view_ref": form, "sys_process_id": 120282, "queue_id": 120282, "recipient_policy": "template", "template_ref": tpl, "isactive": "Y"}
	c.json("PUT", path, draft, 200, nil)
	c.json("POST", "/b/publish", map[string]any{}, 200, nil)
	const endpoint = "/sms-report/crm_opportunity"
	input := map[string]any{"filter": `{"name":"F510 report"}`, "lines": 200, "reportname": "汇总", "recordno": "F510"}
	var out struct {
		RunID string `json:"run_id"`
	}
	execute := func() {
		t.Helper()
		reportCleanupRun(t, c, out.RunID)
		// ClaimOperation selects this unit test's real run without claiming any fixture jobs.
		execSQL(t, c, `update xhsky_c_job_run set params=params||jsonb_build_object('operation_id','f510-'||id) where id=$1`, out.RunID)
		claim, err := c.app.System.ClaimOperation(ctx, "f510-worker", "f510-"+out.RunID)
		if err != nil || claim == nil {
			t.Fatalf("claim %v %v", claim, err)
		}
		if err = c.app.System.Execute(ctx, "f510-worker", *claim); err != nil {
			t.Fatal(err)
		}
	}
	c.json("POST", endpoint, input, 200, &out)
	execute()
	var status, subject, body string
	if err := c.db.QueryRow(ctx, `select r.status,m.subject,m.body_text from xhsky_c_job_run r join sys_message m on m.id=(r.receipt->>'message_id')::bigint where r.id=$1`, out.RunID).Scan(&status, &subject, &body); err != nil || status != "succeeded" || subject != "日报 "+row || !strings.Contains(body, "汇总："+row) {
		t.Fatalf("模板消息 %s %q %q %v", status, subject, body, err)
	}
	dispatch := c.fixtureID("select id from xhsky_c_job_run where request_key=$1", "message:sms.report:"+out.RunID)
	reportCleanupRun(t, c, fmt.Sprint(dispatch))
	msg := c.fixtureID("select (receipt->>'message_id')::bigint from xhsky_c_job_run where id=$1", out.RunID)
	t.Cleanup(func() {
		execSQL(t, c, "delete from sys_message_addr where sys_message_id=$1", msg)
		execSQL(t, c, "delete from sys_message where id=$1", msg)
	})
	var user, group int64
	if err := c.db.QueryRow(ctx, `insert into xhsky_user(username,display_name,password_hash,sys_client_id,sys_org_id,phone) select 'f510-worker-user','F510','unused',sys_client_id,sys_org_id,'13800000001' from xhsky_user where id=1 returning id`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if err := c.db.QueryRow(ctx, "insert into xhsky_group(name,sys_client_id) select 'f510-worker-group',sys_client_id from xhsky_user where id=1 returning id").Scan(&group); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		execSQL(t, c, "delete from xhsky_group_user where group_id=$1", group)
		execSQL(t, c, "delete from xhsky_group where id=$1", group)
		execSQL(t, c, "delete from xhsky_user where id=$1", user)
	})
	execSQL(t, c, "insert into xhsky_group_user(user_id,group_id) values(1,$1),($2,$1)", group, user)
	var settings struct{ Binding smsDraft }
	c.json("GET", path, nil, 200, &settings)
	settings.Binding.Policy = "admin_group"
	settings.Binding.Template = 0
	c.json("PUT", path, settings.Binding, 200, nil)
	c.json("POST", "/b/publish", map[string]any{}, 200, nil)
	c.create("crm_opportunity", map[string]any{"name": "F510 report B", "team_id": team, "account_id": account, "expected_on": "2027-01-03"})
	execSQL(t, c, `insert into b_groupperm(group_id,sys_directory_id,permission,sqlfilter)
 select $1,sys_directory_id,1,'{"kind":"predicate","field":"name","op":"eq","values":["F510 report"]}' from sys_table where id=$2`, group, form)
	t.Cleanup(func() { execSQL(t, c, "delete from b_groupperm where group_id=$1", group) })
	filter := `{"name":{"input":"F510 report*"}}`
	func() {
		tx, err := c.db.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		plan, err := published.ResolveSMSPlan(ctx, tx, form, false)
		if err != nil {
			t.Fatal(err)
		}
		query := smsReportParams{Table: "crm_opportunity", Filter: filter, Lines: 200}
		for uid, n := range map[int64]int{1: 2, user: 1} {
			rows, err := c.app.smsProjection(ctx, tx, uid, query, plan, nil)
			if err != nil || len(rows) != n {
				t.Fatalf("收件人 %d 的可见行数 %d，期望 %d (%v)", uid, len(rows), n, err)
			}
		}
	}()
	input["filter"] = filter
	input["group_id"] = group
	input["recordno"] = "F510-denied"
	c.json("POST", endpoint, input, 200, &out)
	execute()
	var denied bool
	if err := c.db.QueryRow(ctx, `select r.status='failed' and r.message like '%整份短信报表拒投%' and exists(select from xhsky_c_job_log where run_id=r.id and level='error' and message=r.message)
 and not exists(select from sys_message where eventinfo='CRM_OPPORTUNITY_F510-denied') and not exists(select from xhsky_sms_report_receipt where run_id=r.id) from xhsky_c_job_run r where id=$1`, out.RunID).Scan(&denied); err != nil || !denied {
		t.Fatalf("拒投、日志或回执 %v %v", denied, err)
	}
}
