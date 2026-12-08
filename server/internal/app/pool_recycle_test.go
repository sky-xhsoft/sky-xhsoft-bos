package app

import (
	"testing"
	"time"

	"xh-sky/server/internal/security"
	"xh-sky/server/internal/system"
)

// F6-POOL2: the sample package's daily pool recycle (time rule pool_recycle on crm_account plus the
// managed action CRM_POOL_RECYCLE) clears the owner and deactivates personal collaboration rows of a
// customer whose later date of assignment and last follow-up is older than the team's pool rule
// (crm_team.pool_rule_id -> crm_pool_rule.idle_days); the team and the source stay.
func TestF6PoolRecycleDaily(t *testing.T) {
	c := newAPITest(t)
	ctx := t.Context()
	team := c.fixtureID("select id from crm_team where code='FIXTURE'")
	rule := c.fixtureID("select id from crm_pool_rule where name='测试公海规则'")
	execSQL(t, c, "update crm_team set pool_rule_id=$2 where id=$1", team, rule)
	execSQL(t, c, "update crm_pool_rule set idle_days=30 where id=$1", rule)
	t.Cleanup(func() {
		mine := "(select id from crm_account where name like 'POOL2 %')"
		execSQL(t, c, "delete from crm_collaborator where account_id in "+mine)
		execSQL(t, c, "delete from crm_activity where account_id in "+mine)
		execSQL(t, c, "delete from crm_contract where account_id in "+mine)
		execSQL(t, c, "delete from xhsky_time.slot where record_id in "+mine)
		execSQL(t, c, "delete from crm_account where name like 'POOL2 %'")
		execSQL(t, c, "update crm_team set pool_rule_id=null where id=$1", team)
	})
	// last_follow_at and first_deal_on are calculated from activities and contracts, so create real rows;
	// the owner, assignment time and source are written last (they are not calculated).
	account := func(name string, assignedDays, followDays int, deal bool) int64 {
		id := number(c.create("crm_account", map[string]any{"name": name, "team_id": team}))
		c.create("crm_collaborator", map[string]any{"account_id": id, "member_id": 1, "access_level": "READ"})
		if followDays > 0 {
			c.create("crm_activity", map[string]any{"account_id": id, "subject": "POOL2 follow-up", "channel": "CALL", "body": "POOL2 follow-up", "assignee_id": 1,
				"occurred_at": time.Now().AddDate(0, 0, -followDays).UTC().Format(time.RFC3339)})
		}
		if deal {
			day := func(n int) string { return time.Now().AddDate(0, 0, n).UTC().Format("2006-01-02") }
			c.create("crm_contract", map[string]any{"name": name + " contract", "account_id": id, "assignee_id": 1, "team_id": team,
				"signed_on": day(-100), "start_on": day(-93), "end_on": day(272), "amount": 100, "renew_days": 30})
		}
		execSQL(t, c, "update crm_account set assignee_id=1, source='EXPO', assigned_at=now()-make_interval(days=>$2) where id=$1", id, assignedDays)
		return id
	}
	stale := account("POOL2 stale", 40, 35, false)       // later anchor 35 days ago > 30
	followed := account("POOL2 followed", 40, 10, false) // the later anchor (follow-up) is recent
	assigned := account("POOL2 assigned", 10, 60, false) // the later anchor (assignment) is recent
	dealt := account("POOL2 dealt", 40, 35, true)        // already deal-closed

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
		// Each run serves four rules, least recently scanned first; cover every published rule.
		var plans int
		if err = tx.QueryRow(ctx, "select count(*) from xhsky_time.plan").Scan(&plans); err != nil {
			t.Fatal(err)
		}
		for range (plans + 3) / 4 {
			if _, err = c.app.timeRuleJob(ctx, tx, system.RunContext{Subject: sub}); err != nil {
				t.Fatal(err)
			}
		}
		if err = tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
	run()
	run() // a second scan finds nothing more to do for the recycled customer
	check := func(id int64, owned bool, active int) {
		t.Helper()
		var got struct {
			Owned  bool
			Team   int64
			Source string
			Active int
			Total  int
		}
		if err := c.db.QueryRow(ctx, `select a.assignee_id is not null, a.team_id, a.source,
 (select count(*) from crm_collaborator where account_id=a.id and isactive='Y'),
 (select count(*) from crm_collaborator where account_id=a.id) from crm_account a where a.id=$1`, id).
			Scan(&got.Owned, &got.Team, &got.Source, &got.Active, &got.Total); err != nil {
			t.Fatal(err)
		}
		if got.Owned != owned || got.Active != active || got.Total != 1 || got.Team != team || got.Source != "EXPO" {
			t.Fatalf("account %d: %+v, want owned=%v active=%d total=1 team=%d source=EXPO", id, got, owned, active, team)
		}
	}
	check(stale, false, 0)
	check(followed, true, 1)
	check(assigned, true, 1)
	check(dealt, true, 1)
	var audited int
	if err := c.db.QueryRow(ctx, "select count(*) from b_audit where operation='action.step' and details->>'operation'='update' and details->>'table'='crm_collaborator' and details->>'source'=$1", str(stale)).Scan(&audited); err != nil || audited == 0 {
		t.Fatalf("batch_update audit rows = %d: %v", audited, err)
	}
}
