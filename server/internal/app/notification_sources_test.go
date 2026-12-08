package app

import (
	"fmt"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
	b "xh-sky/server/internal/packagebundle"
	"xh-sky/server/internal/security"
	"xh-sky/server/internal/system"
)

func TestF509EventDeliveryAndSourcePublication(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	secondDevice := newAPITest(t)
	secondDevice.manualPublication = true
	ctx := t.Context()
	form := c.crmItem("crm_opportunity")
	team := c.fixtureID("select id from crm_team where code='FIXTURE'")
	account := c.create("crm_account", map[string]any{"name": "F509", "team_id": team})
	record := number(c.create("crm_opportunity", map[string]any{"name": "F509 event", "team_id": team, "account_id": account, "expected_on": "2027-01-02"}))
	var settings struct {
		Sources   []meta.NotificationSource
		Templates []meta.NotificationTemplate
	}
	c.json("GET", "/b/notification-settings", nil, 200, &settings)
	if len(settings.Sources) != 3 {
		t.Fatal(settings.Sources)
	}
	source := settings.Sources[1]
	if source.Category != "workflow" {
		t.Fatal(source)
	}
	original := source
	t.Cleanup(func() {
		execSQL(t, c, "delete from sys_time_rule where sys_table_id=$1 and code='f509_event'", form)
		execSQL(t, c, "delete from sys_action where id=9910509")
		execSQL(t, c, "update sys_notification_source set isactive=$2,label=$3,order_no=$4,template_ref=$5,category_key=$6 where id=$1", original.ID, original.Active, original.Label, original.Order, original.Template, original.Category)
		execSQL(t, c, "delete from sys_notification_template where template_key like 'f509.%'")
		publishFixtureChanges(t, c)
	})
	tpl := meta.NotificationTemplate{Key: "f509.remind", Kind: "rule", Subject: "提醒 {rule}", Body: "检查记录 {record}", Recipient: "account_id.ownerid", Channel: "local-recording", Active: "Y"}
	var saved struct{ ID int64 }
	c.json("PUT", "/b/notification-settings/templates", tpl, 200, &saved)
	templateID := saved.ID
	tpl.Key = "f509.private"
	tpl.Body = "{password}"
	c.json("PUT", "/b/notification-settings/templates", tpl, 422, nil)
	tpl.Key = "f509.feed"
	tpl.Body = "{summary}"
	tpl.Subject = "{title}"
	tpl.Events = map[string]meta.NotificationText{"TIME_RULE": {Subject: "收到 {title}", Body: "{summary}"}}
	tpl.Kind = "feed"
	tpl.Recipient = ""
	c.json("PUT", "/b/notification-settings/templates", tpl, 200, &saved)
	source.Category = "workflow_alerts"
	source.Label = "审批及提醒"
	source.Order = 1
	source.Template = saved.ID
	c.json("PUT", "/b/notification-settings/sources", source, 200, nil)
	c.json("PUT", "/b/notification-settings/sources", source, 409, nil)
	execSQL(t, c, "insert into sys_action(id,name,sys_table_id,displaytype,actiontype,isactive) values(9910509,'F509_EVENT_ACTION',$1,'objbutton','managed','Y')", form)
	execSQL(t, c, `update sys_action set scripts='api.select("crm_opportunity",api.record.id);' where id=9910509`)
	path := fmt.Sprintf("/forms/%d/time-rules", form)
	c.json("PUT", path, map[string]any{"code": "f509_event", "definition": map[string]any{"event_key": "complete", "action_id": 9910509, "template_ref": templateID, "timezone": "Asia/Shanghai", "condition": `name == "F509 event"`}}, 200, &saved)
	ruleID := saved.ID
	c.json("POST", "/b/publish", map[string]any{}, 200, nil)
	var captured b.Manifest
	c.json("POST", "/b/packages/capture", map[string]any{"manifest": b.Manifest{Key: "f509.capture", Version: 1, Items: []b.Item{
		{Key: "rule", Type: "time-rule", Source: 1, Phase: "define", Policy: "preserve"}, {Key: "template", Type: "notification-template", Source: 1, Phase: "define", Policy: "preserve"},
	}}, "sources": map[string]int64{"rule": ruleID, "template": templateID}}, 200, &captured)
	if _, err := captured.Plan(); err != nil {
		t.Fatal(err)
	}
	var linked bool
	for _, it := range captured.Items {
		if it.Key == "rule" {
			linked = it.Refs["template_ref"] == "template" && it.Refs["sys_table_id"] != "" && it.Refs["action_id"] != ""
		}
	}
	// Install the captured rule under a distinct local identity in this rollback-only target.
	for i := range captured.Items {
		it := &captured.Items[i]
		switch it.Type {
		case "time-rule":
			it.Values["code"] = "f509_import"
		case "notification-template":
			it.Values["template_key"] = "f509.import"
		}
	}
	func() {
		tx, err := security.BeginPolicy(ctx, c.db, true)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		sub, err := security.LoadSubject(ctx, tx, 1)
		if err != nil {
			t.Fatal(err)
		}
		installer := packageInstall{ctx: ctx, tx: tx, subject: sub, manifest: captured}
		if installed, err := installer.install(); err != nil || !installed {
			t.Fatal("包安装", installed, err)
		}
		var mapped int64
		if err = tx.QueryRow(ctx, `select t.id from xhsky_meta_runtime.sys_notification_template t join xhsky_meta_runtime.sys_time_rule r on r.definition->>'template_ref'=t.id::text where t.template_key='f509.import' and r.code='f509_import'`).Scan(&mapped); err != nil || mapped == templateID {
			t.Fatal("模板本地 ID", mapped, err)
		}
		if installed, err := installer.install(); err != nil || installed {
			t.Fatal("重复安装", installed, err)
		}
	}()
	if !linked {
		t.Fatal(captured)
	}
	occurrence := "f509-round"
	run := func(commit bool) error {
		tx, err := security.BeginPolicy(ctx, c.db, true)
		if err != nil {
			return err
		}
		defer tx.Rollback(ctx)
		if err = c.app.RunManagedEvent(ctx, tx, 1, "crm_opportunity", record, "complete", occurrence); err != nil {
			return err
		}
		if commit {
			return tx.Commit(ctx)
		}
		return nil
	}
	count := func(want int) {
		var n int
		err := c.db.QueryRow(ctx, `select count(*) from xhsky_time.receipt where record_id=$1 and rule_id=$2 and event_occurrence='f509-round' and status='sent'`, record, ruleID).Scan(&n)
		if err != nil || n != want {
			t.Fatal(n, want, err)
		}
	}
	if err := run(false); err != nil {
		t.Fatal(err)
	}
	count(0)
	ch := make(chan error, 2)
	for range 2 {
		go func() { ch <- run(true) }()
	}
	for range 2 {
		if err := <-ch; err != nil {
			t.Fatal(err)
		}
	}
	count(1)
	var steps int
	if err := c.db.QueryRow(ctx, "select count(*) from b_audit where operation='action.step' and target_id=9910509 and details->>'source'=$1", fmt.Sprint(record)).Scan(&steps); err != nil || steps != 1 {
		t.Fatal("事件动作重复执行", steps, err)
	}
	var feed struct {
		Workflow []notificationItem
		Sources  []feedSource
		Unread   map[string]int
	}
	c.json("GET", "/me/notifications", nil, 200, &feed)
	if feed.Sources[0].Category != source.Category || feed.Sources[0].Title != source.Label || feed.Unread["workflow"] < 1 {
		t.Fatal(feed)
	}
	var key string
	for _, i := range feed.Workflow {
		if i.DocumentID == record && i.Title == "收到 提醒 f509_event" && i.Summary == fmt.Sprintf("检查记录 %d", record) {
			if key != "" {
				t.Fatal("duplicate", i)
			}
			key = i.Key
		}
	}
	if key == "" {
		t.Fatal(feed.Workflow)
	}
	c.json("POST", "/me/notifications/read", map[string]any{"keys": []string{key}}, 200, nil)
	secondDevice.json("GET", "/me/notifications", nil, 200, &feed)
	if !slices.ContainsFunc(feed.Workflow, func(i notificationItem) bool { return i.Key == key && !i.Unread }) {
		t.Fatal(feed.Workflow)
	}
	// Missing recipients keep the original occurrence. The same actor's
	// scheduled scan catches it up after ownership is restored.
	occurrence = "f509-missing"
	execSQL(t, c, "update crm_account set ownerid=null where id=$1", account)
	if err := run(true); err != nil {
		t.Fatal(err)
	}
	execSQL(t, c, "update crm_account set ownerid=1 where id=$1", account)
	execSQL(t, c, `update xhsky_time.receipt set updated_at=now()-interval '6 minutes' where rule_id=$1 and event_occurrence='f509-missing'`, ruleID)
	// The worker rotates across all published CRM rules four per round; run this
	// event rule's recipient catch-up directly with the production scan.
	err := pgx.BeginFunc(ctx, c.db, func(tx pgx.Tx) error {
		sub, err := taskSubject(ctx, tx, 1)
		if err != nil {
			return err
		}
		scan := timeScan{app: c.app, tx: tx, sub: sub}
		p := timePlan{ID: ruleID}
		if err = tx.QueryRow(ctx, "select version,definition,now() from xhsky_time.plan where rule_id=$1", ruleID).
			Scan(&p.Version, &p.Plan, &scan.now); err != nil {
			return err
		}
		_, err = scan.retryEventRecipients(ctx, p)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	var attempts int
	err = c.db.QueryRow(ctx, `select attempts from xhsky_time.receipt where rule_id=$1 and event_occurrence='f509-missing' and status='sent' and first_missing_at is not null`, ruleID).Scan(&attempts)
	if err != nil || attempts != 2 {
		t.Fatal("补发回执", attempts, err)
	}
	c.json("GET", "/b/notification-settings", nil, 200, &settings)
	source = settings.Sources[0]
	source.Active = "N"
	c.json("PUT", "/b/notification-settings/sources", source, 200, nil)
	c.json("GET", "/me/notifications", nil, 200, &feed)
	if len(feed.Sources) != 3 {
		t.Fatal("草稿提前生效", feed.Sources)
	}
	c.json("POST", "/b/publish", map[string]any{}, 200, nil)
	c.json("GET", "/me/notifications", nil, 200, &feed)
	if len(feed.Sources) != 2 || len(feed.Workflow) != 0 || feed.Unread["workflow"] != 0 {
		t.Fatal(feed)
	}
	c.json("POST", "/me/notifications/read", map[string]any{"keys": []string{key}}, 403, nil)
	var portal struct{ Items []map[string]any }
	c.json("GET", "/c/me/feed", nil, 200, &portal)
	for _, i := range portal.Items {
		if i["id"] == key {
			t.Fatal("停用来源仍然可见", i)
		}
	}
}

func TestF509QueueRuleRevision(t *testing.T) {
	c := newAPITest(t)
	ctx := t.Context()
	var handlers []struct{ Key, Version string }
	c.json("GET", "/c/jobs/handlers", nil, 200, &handlers)
	for _, key := range []string{"message.dispatch", "notice.generate", "system.echo", "workflow.timeout", "list.import", "sms.report", "files.cleanup", "ba.report", "form.time_rules"} {
		if !slices.ContainsFunc(handlers, func(h struct{ Key, Version string }) bool { return h.Key == key && h.Version == "1" }) {
			t.Fatal(key, handlers)
		}
	}
	tx, err := security.BeginPolicy(ctx, c.db, true)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	sub, err := taskSubject(ctx, tx, 1)
	if err != nil {
		t.Fatal(err)
	}
	// A complete plan revision is enough to distinguish a stale queue run.
	// The old or forged instance parameter cannot choose the revision to execute.
	_, err = tx.Exec(ctx, `insert into xhsky_time.plan(rule_id,definition) values(9900509,'{"Form":"crm_opportunity","Code":"f509queued"}')`)
	if err != nil {
		t.Fatal(err)
	}
	// A run pins four rules, least recently scanned first. Mark the other published
	// rules (e.g. the CRM sample's) as just scanned so this run selects the test rule.
	_, err = tx.Exec(ctx, `insert into xhsky_time.scan(rule_id,actor_id,tenant_id,scanned_at)
 select rule_id,$1,$2,now() from xhsky_time.plan where rule_id<>9900509
 on conflict(rule_id,actor_id,tenant_id) do update set scanned_at=now()`, sub.UserID, sub.TenantID)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := c.app.System.EnqueueTx(ctx, tx, system.EnqueueRequest{Subject: sub, QueueID: 187938, HandlerKey: "form.time_rules", HandlerVersion: "1", IdempotencyKey: "f509-queue-revision", Params: []byte(`{"rule_versions":[5]}`)})
	if err != nil {
		t.Fatal(err)
	}
	var pinned bool
	err = tx.QueryRow(ctx, `select version=any(versions) from xhsky_time.plan,xhsky_time.run_plan where rule_id=9900509 and run_id=$1`, ref.RunID).Scan(&pinned)
	if err != nil || !pinned {
		t.Fatal(pinned, err)
	}
	_, err = tx.Exec(ctx, `update xhsky_time.plan set version=default where rule_id=9900509`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.app.timeRuleJob(ctx, tx, system.RunContext{Subject: sub, RunID: ref.RunID})
	if err != nil {
		t.Fatal(err)
	}
	var after int64
	err = tx.QueryRow(ctx, "select after_id from xhsky_time.scan where rule_id=9900509").Scan(&after)
	if err != pgx.ErrNoRows {
		t.Fatal("队列旧版本扫描了新版规则", after, err)
	}
}
