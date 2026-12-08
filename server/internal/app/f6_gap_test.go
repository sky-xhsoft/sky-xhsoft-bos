package app

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"xh-sky/server/internal/catalog"
)

// F6-GAP items 1 and 2: the offset comes from a related table's numeric field (one or several
// reference hops) and the anchor is the later / earlier of several date fields.
func TestF6GapTimeRuleOffsetPathAndMultiAnchor(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	ctx := t.Context()
	form := c.crmItem("crm_opportunity")
	path := "/forms/" + str(form) + "/time-rules"
	team := c.fixtureID("select id from crm_team where code='FIXTURE'")
	t.Cleanup(func() {
		execSQL(t, c, fmt.Sprintf("delete from sys_time_rule where sys_table_id=%d and code='gap_due'", form))
		publishFixtureChanges(t, c)
	})
	grand := c.create("crm_account", map[string]any{"name": "GAP grandparent", "team_id": team})
	parent := c.create("crm_account", map[string]any{"name": "GAP parent", "team_id": team, "parent_id": grand})
	id := c.create("crm_opportunity", map[string]any{"name": "GAP reminder", "team_id": team, "account_id": parent, "expected_on": "2099-01-02"})
	execSQL(t, c, "update crm_account set employee_count=3 where id=$1", parent)
	execSQL(t, c, "update crm_account set employee_count=10 where id=$1", grand)
	// Explicit UTC literals: the stored values must not depend on the database session time zone.
	execSQL(t, c, "update crm_opportunity set expected_on='2099-01-02 00:00:00+00',closed_on='2099-03-05 00:00:00+00' where id=$1", id)
	def := map[string]any{"anchor_fields": []string{"expected_on", "closed_on"}, "anchor_pick": "latest", "offset_field": "account_id.employee_count",
		"timezone": "UTC", "unit": "days", "period": "once", "condition": `name == "GAP reminder"`, "recipient": "ownerid", "message": "请检查 {record}"}
	var list []calculationDraft
	replace := func(status int) {
		t.Helper()
		if len(list) > 0 {
			list[0].Definition, _ = json.Marshal(def)
			c.json("PUT", path, list[0], 200, nil)
		} else {
			c.json("PUT", path, map[string]any{"code": "gap_due", "definition": def}, 200, nil)
		}
		c.json("POST", "/b/publish", map[string]any{}, status, nil)
		c.json("GET", path, nil, 200, &list)
	}
	replace(200)
	run := func() {
		t.Helper()
		c.runPublishedTimeRuleBatch(list[0].ID, number(id))
	}
	due := func(want string) {
		t.Helper()
		var got []time.Time
		rows, err := c.db.Query(ctx, "select due_at from xhsky_time.slot where record_id=$1 and kind='remind' and due_at is not null order by due_at", id)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var d time.Time
			if err = rows.Scan(&d); err != nil {
				t.Fatal(err)
			}
			got = append(got, d)
		}
		if want == "" {
			if len(got) != 0 {
				t.Fatalf("want no slot, got %v", got)
			}
			return
		}
		if len(got) != 1 || got[0].UTC().Format("2006-01-02 15:04") != want {
			t.Fatalf("due %v, want %s", got, want)
		}
	}
	run()
	due("2099-03-08 00:00") // the later anchor (closed_on) + 3 days from the related account
	// The related value is read at every scan: a new value moves the due point.
	execSQL(t, c, "update crm_account set employee_count=10 where id=$1", parent)
	run()
	due("2099-03-15 00:00")
	// Empty anchors are ignored: the other date field carries the rule.
	execSQL(t, c, "update crm_opportunity set closed_on=null where id=$1", id)
	run()
	due("2099-01-12 00:00")
	// No related value: not eligible, so no slot remains.
	execSQL(t, c, "update crm_opportunity set closed_on='2099-03-05 00:00:00+00' where id=$1", id)
	execSQL(t, c, "update crm_account set employee_count=null where id=$1", parent)
	run()
	due("")
	execSQL(t, c, "update crm_account set employee_count=3 where id=$1", parent)
	run()
	due("2099-03-08 00:00")
	// Earliest anchor, and a two-hop path (opportunity -> account -> parent account).
	def["anchor_pick"] = "earliest"
	def["offset_field"] = "account_id.parent_id.employee_count"
	replace(200)
	run()
	due("2099-01-12 00:00")
	// Publication rejects an invalid path, a non-numeric end and bad anchor lists.
	for _, change := range []map[string]any{
		{"offset_field": "account_id.name"}, {"offset_field": "name.employee_count"}, {"offset_field": "account_id.gone"},
		{"anchor_fields": []string{"expected_on"}}, {"anchor_fields": []string{"expected_on", "name"}}, {"anchor_pick": "middle"},
		{"anchor_field": "expected_on"},
	} {
		good := map[string]any{}
		for k, v := range change {
			good[k] = def[k]
			def[k] = v
		}
		replace(422)
		for k, v := range good {
			if v == nil {
				delete(def, k)
			} else {
				def[k] = v
			}
		}
		replace(200)
	}
}

// F6-GAP item 3 (I2: as a script): api.query + api.update / api.remove handle the child rows of a relation,
// authorized per row, in one transaction, bounded by a row limit.
func TestF6GapBatchActionScript(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	const actionID = 9930049
	form := c.crmItem("crm_product_category")
	other := number(c.create("crm_product_category", map[string]any{"code": "GAP-OTHER", "name": "GAP other category"}))
	mine := number(c.create("crm_product_category", map[string]any{"code": "GAP-MINE", "name": "GAP mine category"}))
	product := func(code, name string, parent int64) int64 {
		return number(c.create("crm_product", map[string]any{"code": code, "name": name, "category_id": parent, "unit": "EACH", "standard_price": 1}))
	}
	keep, change1, change2, drop1, drop2 := product("GAP-KEEP", "keep", mine), product("GAP-C1", "retire", mine), product("GAP-C2", "retire", mine), product("GAP-D1", "x", mine), product("GAP-D2", "x", mine)
	foreign := product("GAP-F", "retire", other)
	t.Cleanup(func() {
		execSQL(t, c, "delete from sys_action where id=$1", actionID)
		execSQL(t, c, "delete from crm_product where code like 'GAP-%'")
		execSQL(t, c, "delete from crm_product_category where code in ('GAP-OTHER','GAP-MINE')")
		publishFixtureChanges(t, c)
	})
	// Products cannot be deleted in the sample; allow it for this test, published with the action.
	execSQL(t, c, "update sys_table set mask='QAMD' where lower(name)='crm_product' and mask='QAM'")
	t.Cleanup(func() {
		execSQL(t, c, "update sys_table set mask='QAM' where lower(name)='crm_product' and mask='QAMD'")
		publishFixtureChanges(t, c)
	})
	execSQL(t, c, `insert into public.sys_action(id,name,sys_table_id,displaytype,actiontype,isactive) values($1,'GAP_BATCH',$2,'objbutton','managed','Y')`, actionID, form)
	execute := fmt.Sprintf("/b/actions/crm_product_category/%d/execute", actionID)
	batch := func(limit int, name string) string {
		return fmt.Sprintf(`for (const row of api.query("crm_product", {category_id:api.record.id, name:%q}, {limit:%d})) api.update(row,{specification:"RETIRED"});
for (const row of api.query("crm_product",{category_id:api.record.id,name:"x"},{limit:%d})) api.remove(row);`, name, limit, limit)
	}
	put := func(script string, publish int) {
		t.Helper()
		execSQL(t, c, "update sys_action set scripts=$1 where id=$2", script, actionID)
		c.json("POST", "/b/publish", map[string]any{}, publish, nil)
	}
	put("for (", 422)
	// The row limit is enforced: three matches against a limit of two roll everything back.
	put(batch(2, "retire"), 200)
	in := catalog.ActionInput{IDs: []int64{mine}, RequestKey: "gap-batch-1", Confirmed: true}
	execSQL(t, c, "update crm_product set name='retire' where id=$1", drop1) // 3 matches for the update step
	c.json("POST", execute, in, 422, nil)
	count := func(query string, want int, args ...any) {
		t.Helper()
		var n int
		if err := c.db.QueryRow(t.Context(), query, args...).Scan(&n); err != nil || n != want {
			t.Fatalf("%s = %d, want %d: %v", query, n, want, err)
		}
	}
	count("select count(*) from crm_product where category_id=$1 and specification='RETIRED'", 0, mine)
	count("select count(*) from crm_product where category_id=$1", 5, mine)
	execSQL(t, c, "update crm_product set name='x' where id=$1", drop1)
	// Within the limit: children of this parent only, matching rows only.
	put(batch(5, "retire"), 200)
	in.RequestKey = "gap-batch-2"
	c.json("POST", execute, in, 200, nil)
	count("select count(*) from crm_product where id=any($1) and specification='RETIRED'", 2, []int64{change1, change2})
	count("select count(*) from crm_product where id=any($1) and specification is null", 2, []int64{keep, foreign})
	count("select count(*) from crm_product where id=any($1)", 0, []int64{drop1, drop2})
	count("select count(*) from crm_product where category_id=$1", 3, mine)
	count("select count(*) from crm_product where id=$1 and specification is null and name='retire'", 1, foreign)
	count("select count(*) from b_audit where operation='action.step' and target_id=$1 and details->>'operation'='delete'", 2, int64(actionID))
	// Another step fails after a batch step: the whole execution, batch effects included, rolls back.
	steps := batch(5, "retire")
	execSQL(t, c, "update crm_product set specification=null where id=any($1)", []int64{change1, change2})
	steps += `api.find("crm_product_category",{name:"GAP nothing matches"});`
	put(steps, 200)
	execSQL(t, c, "update crm_product set name='x' where id=$1", keep)
	in.RequestKey = "gap-batch-3"
	c.json("POST", execute, in, 422, nil)
	count("select count(*) from crm_product where id=$1", 1, keep)
	count("select count(*) from crm_product where id=any($1) and specification='RETIRED'", 0, []int64{change1, change2})
}
