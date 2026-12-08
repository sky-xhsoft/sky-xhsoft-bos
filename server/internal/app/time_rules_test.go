package app

import (
	"encoding/json"
	"fmt"
	"testing"

	"xh-sky/server/internal/security"
)

// Run one scan and delivery batch for the published rule starting at the test
// record. The worker rotates across CRM rules and scans one page per rule.
func (c *apiTest) runPublishedTimeRuleBatch(ruleID, recordID int64) {
	t := c.t
	t.Helper()
	ctx := t.Context()
	tx, err := security.BeginPolicy(ctx, c.db, true)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	sub, err := taskSubject(ctx, tx, 1)
	if err != nil {
		t.Fatal(err)
	}
	scan := timeScan{app: c.app, tx: tx, sub: sub}
	p := timePlan{ID: ruleID, After: recordID - 1}
	if err = tx.QueryRow(ctx, "select version,definition,now() from xhsky_time.plan where rule_id=$1", ruleID).
		Scan(&p.Version, &p.Plan, &scan.now); err != nil {
		t.Fatal(err)
	}
	if _, err = scan.page(ctx, p); err != nil {
		t.Fatal(err)
	}
	if err = scan.deliverDue(ctx, p); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestG6TimeRulePublicationAndReceipts(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	ctx := t.Context()
	form := c.crmItem("crm_opportunity")
	path := "/forms/" + str(form) + "/time-rules"
	team := c.fixtureID("select id from crm_team where code='FIXTURE'")
	t.Cleanup(func() {
		execSQL(t, c, fmt.Sprintf("delete from sys_time_rule where sys_table_id=%d and code='g6_due';delete from sys_action where id=9911033", form))
		publishFixtureChanges(t, c)
	})
	execSQL(t, c, fmt.Sprintf(`insert into sys_action(id,name,sys_table_id,displaytype,actiontype,isactive,managed_options) values(9911033,'G6_NOTIFY',%d,'objbutton','managed','Y','{"events":["notify"]}');
        update sys_action set scripts='api.select("crm_opportunity",api.record.id);' where id=9911033`, form))
	parent := c.create("crm_account", map[string]any{"name": "G6 parent", "team_id": team})
	id := c.create("crm_opportunity", map[string]any{"name": "G6 reminder", "team_id": team, "account_id": parent, "expected_on": "2020-01-02", "manual_amount": 2})
	def := map[string]any{"anchor_field": "expected_on", "timezone": "Asia/Shanghai", "offset_field": "manual_amount", "unit": "hours", "before": true, "period": "once", "condition": `name == "G6 reminder" && account_id.name == "G6 parent"`, "recipient": "ownerid", "message": "请检查 {record}", "escalate_minutes": 30, "escalate_to": "account_id.ownerid"}
	c.json("PUT", path, map[string]any{"code": "g6_due", "definition": def}, 200, nil)
	c.json("POST", "/b/publish", map[string]any{}, 200, nil)
	var list []calculationDraft
	c.json("GET", path, nil, 200, &list)
	if len(list) != 1 {
		t.Fatal(list)
	}
	def["timezone"] = "no/such-zone"
	list[0].Definition, _ = json.Marshal(def)
	c.json("PUT", path, list[0], 200, nil)
	c.json("POST", "/b/publish", map[string]any{}, 422, nil)
	run := func() {
		t.Helper()
		c.runPublishedTimeRuleBatch(list[0].ID, number(id))
	}
	run()
	run()
	count := func(sql string, want int) {
		t.Helper()
		var n int
		if err := c.db.QueryRow(ctx, sql, id).Scan(&n); err != nil || n != want {
			t.Fatalf("count %d want %d: %v (%s)", n, want, err, sql)
		}
	}
	count("select count(*) from xhsky_time.receipt where record_id=$1 and status='sent' and recipient=1", 2)
	count("select count(*) from xhsky_c_notification where kind='TIME_RULE' and document_id=$1", 2)
	count("select count(*) from b_audit where operation='action.step' and target_id=9911033 and details->>'source'=$1", 2)
	var panel struct{ Workflow []notificationItem }
	c.json("GET", "/me/notifications", nil, 200, &panel)
	var found int
	for _, n := range panel.Workflow {
		if n.Summary == "请检查 "+id {
			found++
		}
	}
	if found != 2 {
		t.Fatal(panel.Workflow)
	}
	// Move the anchor forward, then change the source after discovery and before delivery.
	execSQL(t, c, "update crm_opportunity set expected_on='2099-01-01' where id=$1", id)
	run()
	count("select count(*) from xhsky_time.slot where record_id=$1 and due_at is not null", 2)
	execSQL(t, c, "update crm_opportunity set name='completed' where id=$1", id)
	run()
	count("select count(*) from xhsky_time.receipt where record_id=$1 and status='cancelled'", 2)
	count("select count(*) from xhsky_time.slot where record_id=$1", 0)
	// A missing/inactive recipient is recorded, without emitting another message.
	execSQL(t, c, "update crm_account set ownerid=null where id=$1", parent)
	execSQL(t, c, "update crm_opportunity set name='G6 reminder',expected_on='2020-02-02',ownerid=null where id=$1", id)
	run()
	count("select count(*) from xhsky_time.receipt where record_id=$1 and status='no_recipient'", 2)
	count("select count(*) from xhsky_c_notification where kind='TIME_RULE' and document_id=$1", 2)
	execSQL(t, c, "update crm_account set ownerid=1 where id=$1", parent)
	execSQL(t, c, "update crm_opportunity set ownerid=1 where id=$1", id)
	run()
	count("select count(*) from xhsky_time.receipt where record_id=$1 and status='sent' and first_missing_at is not null", 2)
	var receipts []map[string]any
	c.json("GET", path+"?view=receipts", nil, 200, &receipts)
	if len(receipts) != 6 {
		t.Fatalf("expected 6 visible receipts, got %v", receipts)
	}
	// A new template revision must not replay a completed event or its G1 binding.
	c.json("GET", path, nil, 200, &list)
	def["timezone"] = "Asia/Shanghai"
	def["message"] = "新版 {record}"
	list[0].Definition, _ = json.Marshal(def)
	c.json("PUT", path, list[0], 200, nil)
	c.json("POST", "/b/publish", map[string]any{}, 200, nil)
	run()
	count("select count(*) from xhsky_c_notification where kind='TIME_RULE' and document_id=$1", 4)
	count("select count(*) from b_audit where operation='action.step' and target_id=9911033 and details->>'source'=$1", 4)

	// A backlog advances by original weekly occurrences, independently of the scan time.
	replace := func() {
		t.Helper()
		c.json("GET", path, nil, 200, &list)
		list[0].Definition, _ = json.Marshal(def)
		c.json("PUT", path, list[0], 200, nil)
		c.json("POST", "/b/publish", map[string]any{}, 200, nil)
	}
	def["period"] = "weekly"
	def["anchor_date"] = "2021-01-01"
	delete(def, "anchor_field")
	replace()
	run()
	run()
	count(`select count(*) from xhsky_time.receipt where record_id=$1 and kind='remind' and status='sent'
        and due_at in ('2020-12-31 22:00+08'::timestamptz,'2021-01-07 22:00+08'::timestamptz)`, 2)
	def["disabled"] = true
	replace()
	count("select count(*) from xhsky_time.slot where record_id=$1", 0)
	count("select count(*) from xhsky_time.receipt where record_id=$1 and status='cancelled'", 4)

}

func TestG6ManagedActionRetryAndRecordVersion(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	ctx := t.Context()
	const actionID = 9901033
	form := c.crmItem("crm_opportunity")
	path := "/forms/" + str(form) + "/time-rules"
	team := c.fixtureID("select id from crm_team where code='FIXTURE'")
	id := c.create("crm_opportunity", map[string]any{"name": "G6 scheduled action", "expected_on": "2030-01-02", "account_id": c.fixtureAccount("夹具客户甲"), "team_id": team, "manual_amount": 1})
	t.Cleanup(func() {
		execSQL(t, c, fmt.Sprintf("delete from sys_time_rule where sys_table_id=%d and code='g6_action';delete from sys_action where id=9901033", form))
		publishFixtureChanges(t, c)
	})
	execSQL(t, c, fmt.Sprintf(`insert into sys_action(id,name,sys_table_id,displaytype,actiontype,isactive) values(9901033,'G6_ACTION',%d,'objbutton','managed','Y');
        update sys_action set scripts='api.update(api.record,{loss_reason:"PRICE"}); api.find("crm_account",{name:"G6 gate"});' where id=9901033`, form))
	rule := map[string]any{"anchor_date": "2020-01-02", "timezone": "UTC", "unit": "days", "period": "once", "condition": "name == \"G6 scheduled action\" && manual_amount == 1", "action_id": actionID}
	c.json("PUT", path, map[string]any{"code": "g6_action", "definition": rule}, 200, nil)
	c.json("POST", "/b/publish", map[string]any{}, 200, nil)
	// Commit discovery and delivery separately so a newer ownership version can win in between.
	transact := func(deliver bool) error {
		tx, err := security.BeginPolicy(ctx, c.db, true)
		if err != nil {
			return err
		}
		defer tx.Rollback(ctx)
		sub, err := taskSubject(ctx, tx, 1)
		if err != nil {
			return err
		}
		scan := timeScan{app: c.app, tx: tx, sub: sub}
		var p timePlan
		if err = tx.QueryRow(ctx, "select rule_id,version,definition,now() from xhsky_time.plan where definition->>'Code'='g6_action'").Scan(&p.ID, &p.Version, &p.Plan, &scan.now); err != nil {
			return err
		}
		if deliver {
			err = scan.deliverDue(ctx, p)
		} else {
			_, err = scan.page(ctx, p)
		}
		if err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
	run := func(deliver bool) {
		t.Helper()
		if err := transact(deliver); err != nil {
			t.Fatal(err)
		}
	}
	count := func(q string, want int) {
		t.Helper()
		var n int
		if err := c.db.QueryRow(ctx, q, id).Scan(&n); err != nil || n != want {
			t.Fatal(q, n, want, err)
		}
	}
	run(false)
	execSQL(t, c, "update crm_opportunity set manual_amount=2 where id=$1", id)
	run(true)
	count("select count(*) from xhsky_time.receipt where record_id=$1 and rule_id=(select rule_id from xhsky_time.plan where definition->>'Code'='g6_action') and kind='action' and status='cancelled'", 1)
	execSQL(t, c, "update crm_opportunity set manual_amount=1 where id=$1", id)
	run(false)
	run(true)
	count("select count(*) from xhsky_time.receipt where record_id=$1 and rule_id=(select rule_id from xhsky_time.plan where definition->>'Code'='g6_action') and status='failed' and failed_attempts=1", 1)
	count("select count(*) from crm_opportunity where id=$1 and loss_reason='PRICE'", 0)
	c.create("crm_account", map[string]any{"name": "G6 gate", "team_id": team})
	execSQL(t, c, "update xhsky_time.slot set retry_at=now() where kind='action' and record_id=$1", id)
	results := make(chan error, 2)
	for range 2 {
		go func() { results <- transact(true) }()
	}
	for range 2 {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	count("select count(*) from crm_opportunity where id=$1 and loss_reason='PRICE'", 1)
	count("select count(*) from xhsky_time.receipt where record_id=$1 and rule_id=(select rule_id from xhsky_time.plan where definition->>'Code'='g6_action') and status='executed' and failed_attempts=1", 1)
	count("select count(*) from b_audit where operation='action.step' and target_id=9901033 and details->>'source'=$1", 2)
}

func TestF6RDeferredUniqueFailureKeepsTimeBatch(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	ctx := t.Context()
	const actionID int64 = 9906048
	form := c.crmItem("crm_product")
	categoryForm := c.crmItem("crm_product_category")
	category := c.fixtureID("select id from crm_product_category where code='FIXTURE'")
	blocker := c.create("crm_product_category", map[string]any{"name": "F6R duplicate category", "code": "F6R-BLOCK"})
	bad := c.create("crm_product", map[string]any{"name": "F6R duplicate category", "code": "F6R-CAT-BAD", "category_id": category, "unit": "EACH", "standard_price": 1})
	good := c.create("crm_product", map[string]any{"name": "F6R allowed category", "code": "F6R-CAT-GOOD", "category_id": category, "unit": "EACH", "standard_price": 1})
	t.Cleanup(func() {
		execSQL(t, c, "delete from sys_time_rule where sys_table_id=$1 and code='f6r_deferred'", form)
		execSQL(t, c, "delete from sys_action where id=$1", actionID)
		execSQL(t, c, "delete from sys_unique_rule where sys_table_id=$1 and code='f6r_category_name'", categoryForm)
		publishMetadata(t, c)
		execSQL(t, c, "delete from crm_product where id in ($1,$2)", bad, good)
		execSQL(t, c, "delete from crm_product_category where code in ('F6R-BLOCK','F6R-CAT-BAD','F6R-CAT-GOOD')")
	})
	execSQL(t, c, `insert into sys_unique_rule(sys_table_id,code,fields,error_field,message)
		values($1,'f6r_category_name','["name"]','name','该分类名称已在使用')`, categoryForm)
	execSQL(t, c, `insert into sys_action(id,name,sys_table_id,displaytype,actiontype,isactive)
		values($1,'F6R_DEFERRED_ACTION',$2,'objbutton','managed','Y')`, actionID, form)
	execSQL(t, c, `update sys_action set scripts='api.create("crm_product_category",{name:api.field("name"),code:api.field("code")});' where id=$1`, actionID)
	path := "/forms/" + str(form) + "/time-rules"
	definition := map[string]any{
		"anchor_date": "2020-01-02", "timezone": "UTC", "unit": "days", "period": "once", "action_id": actionID,
		"condition": `code == "F6R-CAT-BAD" || code == "F6R-CAT-GOOD"`,
	}
	c.json("PUT", path, map[string]any{"code": "f6r_deferred", "definition": definition}, 200, nil)
	c.json("POST", "/b/publish", map[string]any{}, 200, nil)
	ruleID := c.fixtureID("select rule_id from xhsky_time.plan where definition->>'Code'='f6r_deferred'")
	// Use this rule's batch independently of the worker's cross-rule rotation.
	run := func() {
		t.Helper()
		tx, err := security.BeginPolicy(ctx, c.db, true)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		sub, err := taskSubject(ctx, tx, 1)
		if err != nil {
			t.Fatal(err)
		}
		scan := timeScan{app: c.app, tx: tx, sub: sub}
		p := timePlan{ID: ruleID, After: number(bad) - 1}
		if err = tx.QueryRow(ctx, "select version,definition,now() from xhsky_time.plan where rule_id=$1", ruleID).
			Scan(&p.Version, &p.Plan, &scan.now); err != nil {
			t.Fatal(err)
		}
		if _, err = scan.page(ctx, p); err != nil {
			t.Fatal(err)
		}
		if err = scan.deliverDue(ctx, p); err != nil {
			t.Fatal(err)
		}
		if err = tx.Commit(ctx); err != nil {
			t.Fatalf("time batch commit: %v", err)
		}
	}
	run()
	var firstID int64
	var ok bool
	if err := c.db.QueryRow(ctx, `select
		(select count(*)=1 from xhsky_time.receipt where rule_id=$3 and record_id=$1 and kind='action' and status='failed' and failed_attempts=1)
		and (select count(*)=1 from xhsky_time.receipt where rule_id=$3 and record_id=$2 and kind='action' and status='executed')
		and (select count(*)=1 from xhsky_time.slot where rule_id=$3 and record_id=$1 and kind='action' and retry_at>now() and due_at<now())
		and (select count(*)=0 from crm_product_category where code='F6R-CAT-BAD'),
		(select id from crm_product_category where code='F6R-CAT-GOOD')`, bad, good, ruleID).Scan(&ok, &firstID); err != nil || !ok {
		t.Fatalf("the failed item must retry and the successful item must persist: %v %d %v", ok, firstID, err)
	}
	execSQL(t, c, "update crm_product_category set name='F6R cleared category' where id=$1", blocker)
	execSQL(t, c, "update xhsky_time.slot set retry_at=now() where rule_id=$1 and kind='action' and record_id=$2", ruleID, bad)
	run()
	if err := c.db.QueryRow(ctx, `select
		(select count(*)=2 from crm_product_category where code in ('F6R-CAT-BAD','F6R-CAT-GOOD'))
		and (select count(*)=1 from crm_product_category where code='F6R-CAT-GOOD' and id=$3)
		and (select count(*)=1 from xhsky_time.receipt where rule_id=$4 and record_id=$1 and kind='action' and status='executed' and failed_attempts=1)
		and (select count(*)=1 from xhsky_time.receipt where rule_id=$4 and record_id=$2 and kind='action' and status='executed')`, bad, good, firstID, ruleID).Scan(&ok); err != nil || !ok {
		t.Fatalf("retry must only execute the failed item: %v %v", ok, err)
	}
}
