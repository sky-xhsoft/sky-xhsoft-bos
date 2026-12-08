package app

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"xh-sky/server/internal/timerule"
)

type upcomingTestResult struct {
	Truncated bool
	Items     []struct {
		RuleID int64  `json:"rule_id"`
		Rule   string `json:"rule"`
		Form   string `json:"form"`
		Record int64  `json:"record_id"`
		Kind   string `json:"kind"`
		Due    string `json:"due"`
	}
}

// kinds lists "<record>:<kind>" for the given records, in response order.
func (u upcomingTestResult) kinds(records ...int64) []string {
	var out []string
	for _, x := range u.Items {
		if slices.Contains(records, x.Record) {
			out = append(out, fmt.Sprintf("%d:%s", x.Record, x.Kind))
		}
	}
	return out
}

// H5: the pool recycle sample rule (daily, later of two anchors, offset through team -> pool rule)
// forecast as the caller, with list read scope applied.
func TestH5UpcomingPoolRecycle(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	team := c.fixtureID("select id from crm_team where code='FIXTURE'")
	rule := c.fixtureID("select id from crm_pool_rule where name='测试公海规则'")
	execSQL(t, c, "update crm_team set pool_rule_id=$2 where id=$1", team, rule)
	execSQL(t, c, "update crm_pool_rule set idle_days=30 where id=$1", rule)
	dir := c.crmItem("dir.account")
	preserveBAAdminGrants(t, c, dir)
	t.Cleanup(func() {
		mine := "(select id from crm_account where name like 'H5 %')"
		execSQL(t, c, "delete from crm_contract where account_id in "+mine)
		execSQL(t, c, "delete from crm_account where name like 'H5 %'")
		execSQL(t, c, "update crm_team set pool_rule_id=null where id=$1", team)
	})
	account := func(name string, assignedDays int, deal bool) int64 {
		id := number(c.create("crm_account", map[string]any{"name": name, "team_id": team}))
		if deal {
			day := func(n int) string { return time.Now().AddDate(0, 0, n).UTC().Format("2006-01-02") }
			c.create("crm_contract", map[string]any{"name": name + " contract", "account_id": id, "assignee_id": 1, "team_id": team,
				"signed_on": day(-100), "start_on": day(-93), "end_on": day(272), "amount": 100, "renew_days": 30})
		}
		execSQL(t, c, "update crm_account set assignee_id=1, assigned_at=now()-make_interval(days=>$2) where id=$1", id, assignedDays)
		return id
	}
	soon := account("H5 soon", 28, false)     // first recycle in two days
	far := account("H5 far", 5, false)        // first recycle in 25 days
	stale := account("H5 stale", 40, false)   // first recycle passed; the daily rule repeats
	dealt := account("H5 dealt", 28, true)    // deal closed: the condition fails
	hidden := account("H5 hidden", 29, false) // excluded from the caller's read scope below
	all := []int64{soon, far, stale, dealt, hidden}
	form := c.crmItem("crm_account")
	path := "/forms/" + str(form) + "/time-rules/upcoming?rule=pool_recycle&within=3d"

	var got upcomingTestResult
	c.json("GET", path+"&occurrence=first", nil, 200, &got)
	if k := got.kinds(all...); !slices.Equal(k, []string{fmt.Sprint(soon, ":action"), fmt.Sprint(hidden, ":action")}) &&
		!slices.Equal(k, []string{fmt.Sprint(hidden, ":action"), fmt.Sprint(soon, ":action")}) {
		t.Fatalf("first occurrences: %v (%+v)", k, got)
	}
	// Expected: the anchor as the scheduler parses it, plus idle_days, in the rule's time zone.
	var anchor string
	if err := c.db.QueryRow(t.Context(), "select to_jsonb(assigned_at)#>>'{}' from crm_account where id=$1", soon).Scan(&anchor); err != nil {
		t.Fatal(err)
	}
	zone, _ := time.LoadLocation("Asia/Shanghai")
	base, err := timerule.ParseAnchor(anchor, zone)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range got.Items {
		due, err := time.Parse(time.RFC3339Nano, x.Due)
		if x.Record == soon && (err != nil || x.Rule != "pool_recycle" || x.Form != "crm_account" || !due.Equal(base.AddDate(0, 0, 30))) {
			t.Fatalf("soon item: %+v %v (anchor %s)", x, err, anchor)
		}
	}
	c.json("GET", path, nil, 200, &got)
	if k := got.kinds(soon, stale, far, dealt); len(k) != 2 || !slices.Contains(k, fmt.Sprint(stale, ":action")) || !slices.Contains(k, fmt.Sprint(soon, ":action")) {
		t.Fatalf("next occurrences: %v", k)
	}

	// The same request by rule ID; the caller's list scope hides one record.
	ruleID := c.fixtureID("select id from xhsky_meta_runtime.sys_time_rule where code='pool_recycle'")
	execSQL(t, c, "update b_groupperm set sqlfilter=$1 where group_id=1 and sys_directory_id=$2",
		fmt.Sprintf(`{"kind":"predicate","field":"id","op":"ne","values":[%d]}`, hidden), dir)
	c.json("GET", fmt.Sprintf("/time-rules/%d/upcoming?within=72h&occurrence=first", ruleID), nil, 200, &got)
	if k := got.kinds(all...); !slices.Equal(k, []string{fmt.Sprint(soon, ":action")}) {
		t.Fatalf("scoped first occurrences: %v", k)
	}
	// A G5 relation predicate hiding every row applies as well.
	execSQL(t, c, `update b_groupperm set sqlfilter='{"kind":"true"}', relation_policy='{"enabled":true,"rules":[
		{"operations":["query"],"condition":{"kind":"predicate","field":"id","op":"ne","values":[`+fmt.Sprint(soon)+`]}},
		{"operations":["modify"],"condition":{"kind":"true"}}]}' where group_id=1 and sys_directory_id=$1`, dir)
	c.json("GET", fmt.Sprintf("/time-rules/%d/upcoming?within=72h&occurrence=first", ruleID), nil, 200, &got)
	if k := got.kinds(all...); !slices.Equal(k, []string{fmt.Sprint(hidden, ":action")}) {
		t.Fatalf("relation-scoped first occurrences: %v", k)
	}
	// Optional candidate restriction by a readable field.
	c.json("GET", path+"&occurrence=first&scope_field=assignee_id&scope_ids=999999999", nil, 200, &got)
	if k := got.kinds(all...); len(k) != 0 {
		t.Fatalf("scope_ids restriction: %v", k)
	}
	c.json("GET", path+"&occurrence=first&scope_field=no_such_field&scope_ids=1", nil, 400, nil)
	c.json("GET", "/forms/"+str(form)+"/time-rules/upcoming", nil, 400, nil)
	c.json("GET", "/forms/"+str(form)+"/time-rules/upcoming?within=91d", nil, 400, nil)
	c.json("GET", "/forms/"+str(form)+"/time-rules/upcoming?within=1d&rule=no_such_rule", nil, 404, nil)
	c.json("GET", "/time-rules/999999999/upcoming?within=1d", nil, 404, nil)
}

// H5: a one-time rule on a date field with a constant offset before the anchor and an escalation
// after it; the SQL window prefilter must not drop rows the exact computation keeps.
func TestH5UpcomingOnceRule(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	form := c.crmItem("crm_opportunity")
	team := c.fixtureID("select id from crm_team where code='FIXTURE'")
	t.Cleanup(func() {
		execSQL(t, c, fmt.Sprintf("delete from sys_time_rule where sys_table_id=%d and code='h5_due'", form))
		publishFixtureChanges(t, c)
	})
	zone, _ := time.LoadLocation("Asia/Shanghai")
	day := func(n int) string { return time.Now().In(zone).AddDate(0, 0, n).Format(time.DateOnly) }
	account := c.fixtureAccount("夹具客户甲")
	opportunity := func(name string, days int) int64 {
		return number(c.create("crm_opportunity", map[string]any{"name": name, "team_id": team, "account_id": account, "expected_on": day(days), "manual_amount": 1}))
	}
	two := opportunity("H5 two", 2) // remind tomorrow, escalate in two days
	// Three days keeps the reminder (two days out) inside the 72h window at any time of day; with four
	// days it fell outside whenever the anchor's hour was later than the current hour in Shanghai.
	four := opportunity("H5 four", 3)
	ten := opportunity("H5 ten", 10)
	past := opportunity("H5 past", -1)
	def := map[string]any{"anchor_field": "expected_on", "timezone": "Asia/Shanghai", "offset": 1, "unit": "days", "before": true, "period": "once",
		"condition": `name != "x"`, "recipient": "ownerid", "message": "H5 {record}", "escalate_minutes": 60, "escalate_to": "ownerid"}
	c.json("PUT", "/forms/"+str(form)+"/time-rules", map[string]any{"code": "h5_due", "definition": def}, 200, nil)
	c.json("POST", "/b/publish", map[string]any{}, 200, nil)

	// Expected: each anchor as the scheduler parses it, reminded one day before and escalated
	// 60 minutes after, kept when inside [now, now+72h].
	now := time.Now()
	var want []string
	type due struct {
		at  time.Time
		key string
	}
	var dues []due
	for _, id := range []int64{two, four, ten, past} {
		var text string
		if err := c.db.QueryRow(t.Context(), "select to_jsonb(expected_on)#>>'{}' from crm_opportunity where id=$1", id).Scan(&text); err != nil {
			t.Fatal(err)
		}
		anchor, err := timerule.ParseAnchor(text, zone)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range []due{{anchor.AddDate(0, 0, -1), fmt.Sprint(id, ":remind")}, {anchor.Add(time.Hour), fmt.Sprint(id, ":escalate")}} {
			if d.at.After(now.Add(time.Minute)) && d.at.Before(now.Add(72*time.Hour-time.Minute)) {
				dues = append(dues, d)
			}
		}
	}
	slices.SortStableFunc(dues, func(x, y due) int { return x.at.Compare(y.at) })
	for _, d := range dues {
		want = append(want, d.key)
	}
	var got upcomingTestResult
	c.json("GET", "/forms/"+str(form)+"/time-rules/upcoming?rule=h5_due&within=72h", nil, 200, &got)
	if k := got.kinds(two, four, ten, past); !slices.Equal(k, want) || len(want) < 3 {
		t.Fatalf("once rule: %v want %v (%+v)", k, want, got)
	}
	// The limit keeps the earliest items and reports truncation.
	c.json("GET", "/forms/"+str(form)+"/time-rules/upcoming?rule=h5_due&within=72h&limit=1", nil, 200, &got)
	if len(got.Items) != 1 || !got.Truncated {
		t.Fatalf("limit: %+v", got)
	}
}
