package app

import (
	"fmt"
	"strings"
	"testing"

	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/listops"
)

func TestF6RReportSnapshotPermissions(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	reportExportGrant(t, c)
	template := c.crmReport("销售漏斗")
	reportPreserveStatistics(t, c, template)
	path := "/e/report-query/" + str(template)
	dimension := c.fixtureID("select id from re_cxtab_dimension where re_cxtab_id=$1 and description='阶段'", template)
	measure := c.fixtureID("select id from re_cxtab_fact where re_cxtab_id=$1 and description='预计金额合计'", template)
	amount := c.crmItem("crm_opportunity.expected_amount")
	var oldLink, oldMask string
	var oldGrade *int
	if err := c.db.QueryRow(t.Context(), `select d.columnlink,c.mask,f.sgrade from re_cxtab_dimension d
		cross join sys_column c cross join re_cxtab_fact f where d.id=$1 and c.id=$2 and f.id=$3`,
		dimension, amount, measure).Scan(&oldLink, &oldMask, &oldGrade); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		execSQL(t, c, "update re_cxtab_dimension set columnlink=$1 where id=$2", oldLink, dimension)
		execSQL(t, c, "update sys_column set mask=$1 where id=$2", oldMask, amount)
		execSQL(t, c, "update re_cxtab_fact set sgrade=$1 where id=$2", oldGrade, measure)
		publishMetadata(t, c)
	})
	execSQL(t, c, "update re_cxtab_dimension set columnlink='CRM_OPPORTUNITY.ACCOUNT_ID;TEAM_ID;NAME' where id=$1", dimension)
	publishMetadata(t, c)

	var query struct{ Revision int64 }
	c.json("GET", path, nil, 200, &query)
	ref := reportEnqueue(t, c, path, "f6r-report-snapshot", reportQueryInput{Revision: query.Revision, Dimensions: []int64{dimension}})
	reportCleanupRun(t, c, ref.RunID)
	ctx := t.Context()
	for {
		claim, err := c.app.System.Claim(ctx, "f6r-report")
		if err != nil || claim == nil {
			t.Fatalf("claim report: %+v %v", claim, err)
		}
		if err = c.app.System.Execute(ctx, "f6r-report", *claim); err != nil {
			t.Fatal(err)
		}
		if str(claim.ID) == ref.RunID {
			break
		}
	}
	run := path + "/history/" + ref.RunID
	layout := reportPivotLayout{Rows: []int64{dimension}, Measures: []int64{measure}}
	membersPath := run + "/pivot/members/" + str(dimension)
	var members struct{ Items []string }
	c.json("GET", membersPath, nil, 200, &members)
	if len(members.Items) == 0 || members.Items[0] == "" {
		t.Fatalf("expected materialized two-hop members, got %+v", members)
	}
	check := func(status int) {
		t.Helper()
		c.json("GET", run, nil, status, nil)
		c.json("GET", run+"/pivot", nil, status, nil)
		c.json("POST", run+"/pivot", layout, status, nil)
		c.json("POST", run+"/pivot/export", layout, status, nil)
		c.json("GET", membersPath, nil, status, nil)
		c.json("GET", run+"/pivot/members/"+str(-measure), nil, status, nil)
	}
	check(200)
	t.Run("DimensionField", func(t *testing.T) {
		column := c.crmItem("crm_team.name")
		var mask string
		if err := c.db.QueryRow(ctx, "select mask from sys_column where id=$1", column).Scan(&mask); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			execSQL(t, c, "update sys_column set mask=$1 where id=$2", mask, column)
			publishMetadata(t, c)
		})
		execSQL(t, c, "update sys_column set mask='0000000000' where id=$1", column)
		publishMetadata(t, c)
		check(403)
	})
	t.Run("FactField", func(t *testing.T) {
		execSQL(t, c, "update sys_column set mask='0000000000' where id=$1", amount)
		publishMetadata(t, c)
		check(403)
		execSQL(t, c, "update sys_column set mask=$1 where id=$2", oldMask, amount)
		publishMetadata(t, c)
		check(200)
	})
	t.Run("MeasureGrade", func(t *testing.T) {
		execSQL(t, c, "update re_cxtab_fact set sgrade=(select sgrade+1 from xhsky_user where id=1) where id=$1", measure)
		publishMetadata(t, c)
		check(403)
		execSQL(t, c, "update re_cxtab_fact set sgrade=$1 where id=$2", oldGrade, measure)
		publishMetadata(t, c)
		check(200)
	})
	t.Run("ReferenceRow", func(t *testing.T) {
		dir := c.crmItem("dir.team")
		preserveBAAdminGrants(t, c, dir)
		team := c.fixtureID("select id from crm_team where name=$1", members.Items[0])
		factID := c.fixtureID("select (source_facts->'ids'->>0)::bigint from xhsky_ba_report_result where run_id=$1", ref.RunID)
		execSQL(t, c, "update b_groupperm set sqlfilter=$1 where group_id=1 and sys_directory_id=$2",
			fmt.Sprintf(`{"kind":"predicate","field":"id","op":"ne","values":[%d]}`, team), dir)
		c.json("GET", "/data/crm_opportunity/"+str(factID), nil, 200, nil)
		check(403)
	})
	t.Run("MissingOldReferenceEvidence", func(t *testing.T) {
		check(200)
		execSQL(t, c, "update xhsky_ba_report_result set source_facts=source_facts-'reference_digest' where run_id=$1", ref.RunID)
		check(403)
	})
}

func TestF6RListExportReferenceRevocation(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	contact := c.fixtureContact("夹具联系人甲")
	account := c.fixtureID("select account_id from crm_contact where id=$1", contact)
	var accountName string
	if err := c.db.QueryRow(t.Context(), "select name from crm_account where id=$1", account).Scan(&accountName); err != nil {
		t.Fatal(err)
	}
	dir := c.crmItem("dir.account")
	preserveBAAdminGrants(t, c, dir)

	export := func() string {
		t.Helper()
		var file listops.Artifact
		c.json("POST", "/a/lists/crm_contact/exports", listops.ExportRequest{
			Format: "csv", Columns: []string{"name", "account_id"}, Filename: listops.NewID(),
		}, 200, &file)
		t.Cleanup(func() { execSQL(t, c, "delete from a_list_artifact where id=$1", file.ID) })
		return file.ID
	}
	file := export()
	path := "/a/files/" + file
	w := c.send("GET", path, nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), accountName) {
		t.Fatalf("missing original reference label: %d %s", w.Code, w.Body)
	}
	execSQL(t, c, "update b_groupperm set sqlfilter=$1 where group_id=1 and sys_directory_id=$2",
		fmt.Sprintf(`{"kind":"predicate","field":"id","op":"ne","values":[%d]}`, account), dir)
	c.json("GET", "/data/crm_contact/"+str(contact), nil, 200, nil)
	c.json("GET", path, nil, 403, nil)
	w = c.send("GET", "/a/files/"+export(), nil)
	if w.Code != 200 || strings.Contains(w.Body.String(), accountName) {
		t.Fatalf("fresh export unexpectedly contains revoked label: %d %s", w.Code, w.Body)
	}
	execSQL(t, c, "update b_groupperm set sqlfilter='{\"kind\":\"true\"}' where group_id=1 and sys_directory_id=$1", dir)
	c.json("GET", path, nil, 200, nil)
	execSQL(t, c, "update a_list_artifact set source_query=source_query-'reference_digest' where id=$1", file)
	c.json("GET", path, nil, 403, nil)
}

func TestF6RReminderWindowAndUnread(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	visible := c.fixtureContact("夹具联系人甲")
	revoked := c.fixtureContact("夹具联系人乙")
	dir := c.crmItem("dir.contact")
	preserveBAAdminGrants(t, c, dir)
	t.Cleanup(func() {
		execSQL(t, c, `delete from xhsky_notification_read where item_key in
			(select 'notice:'||id from xhsky_c_notification where event_key like 'f6r-window-%')`)
		execSQL(t, c, "delete from xhsky_c_notification where event_key like 'f6r-window-%'")
	})
	execSQL(t, c, `insert into xhsky_c_notification(tenant_id,org_id,actor_id,event_key,kind,document_table,document_id,recipients,payload,created_at)
		select u.sys_client_id,u.sys_org_id,u.id,'f6r-window-'||n,'TIME_RULE','crm_contact',
			case when n=0 then $1::bigint else $2::bigint end,array[u.id],jsonb_build_object('message','F6R reminder '||n,'stage','remind'),
			now()+make_interval(secs=>n)
		from xhsky_user u cross join generate_series(0,20) n where u.id=1`, visible, revoked)
	key := fmt.Sprint("notice:", c.fixtureID("select id from xhsky_c_notification where event_key='f6r-window-0'"))
	blocked := fmt.Sprint("notice:", c.fixtureID("select id from xhsky_c_notification where event_key='f6r-window-20'"))
	var feed struct {
		Workflow       []notificationItem
		Counts, Unread map[string]int
	}
	c.json("GET", "/me/notifications?limit=20", nil, 200, &feed)
	if len(feed.Workflow) != 20 || feed.Workflow[0].Key != blocked {
		t.Fatalf("the newest 20 reminders should fill the initial window: %+v", feed.Workflow)
	}
	execSQL(t, c, "update b_groupperm set sqlfilter=$1 where group_id=1 and sys_directory_id=$2",
		fmt.Sprintf(`{"kind":"predicate","field":"id","op":"ne","values":[%d]}`, revoked), dir)
	c.json("GET", "/me/notifications?limit=1", nil, 200, &feed)
	if len(feed.Workflow) != 1 || feed.Workflow[0].Key != key || !feed.Workflow[0].Unread ||
		feed.Counts["workflow"] != 1 || feed.Unread["workflow"] != 1 {
		t.Fatalf("older visible reminder should fill the window and count: %+v", feed)
	}
	c.json("POST", "/me/notifications/read", map[string]any{"keys": []string{blocked}}, 403, nil)
	c.json("POST", "/me/notifications/read", map[string]any{"keys": []string{key}}, 200, nil)
	c.json("GET", "/me/notifications?limit=1", nil, 200, &feed)
	if len(feed.Workflow) != 1 || feed.Workflow[0].Key != key || feed.Workflow[0].Unread ||
		feed.Counts["workflow"] != 1 || feed.Unread["workflow"] != 0 {
		t.Fatalf("read state should update the count for the visible reminder: %+v", feed)
	}
}

func TestF6RManagedReplayRechecksSourceQuery(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	const action int64 = 9906047
	dir := c.crmItem("dir.product")
	preserveBAAdminGrants(t, c, dir)
	product := c.fixtureID("select id from crm_product where code='FIXTURE-P'")
	form := c.crmItem("crm_product")
	execSQL(t, c, `insert into sys_action(id,name,sys_table_id,displaytype,actiontype,isactive,scripts)
		values($1,'F6R_REPLAY',$2,'objbutton','managed','Y','return {open:api.select("crm_product_category",api.field("category_id"))};')`, action, form)
	t.Cleanup(func() {
		execSQL(t, c, "delete from b_action_request where user_id=1 and request_key='f6r-replay'")
		execSQL(t, c, "delete from sys_action where id=$1", action)
		publishMetadata(t, c)
	})
	publishMetadata(t, c)
	path := "/b/actions/crm_product/" + str(action) + "/execute"
	input := catalog.ActionInput{IDs: []int64{product}, RequestKey: "f6r-replay"}
	var first, replay catalog.Effect
	c.json("POST", path, input, 200, &first)
	c.json("POST", path, input, 200, &replay)
	if first.Code != catalog.EffectOpenRecord || !strings.HasPrefix(first.Target, "crm_product_category/") || first.Target != replay.Target {
		t.Fatalf("expected stable navigation: %+v %+v", first, replay)
	}
	execSQL(t, c, `update b_groupperm set relation_policy='{"enabled":true,"rules":[
		{"operations":["query"],"condition":{"kind":"false"}},
		{"operations":["modify"],"condition":{"kind":"true"}}]}' where group_id=1 and sys_directory_id=$1`, dir)
	c.json("GET", "/data/"+first.Target, nil, 200, nil)
	c.json("POST", path, input, 403, nil)
	execSQL(t, c, `update b_groupperm set relation_policy='{"enabled":true,"rules":[
		{"operations":["query"],"condition":{"kind":"true"}},
		{"operations":["modify"],"condition":{"kind":"false"}}]}' where group_id=1 and sys_directory_id=$1`, dir)
	c.json("GET", "/data/crm_product/"+str(product), nil, 200, nil)
	c.json("POST", path, input, 403, nil)
}
