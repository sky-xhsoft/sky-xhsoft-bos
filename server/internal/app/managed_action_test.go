package app

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/managedaction"
	"xh-sky/server/internal/published"
	"xh-sky/server/internal/security"
)

func TestG1ManagedTransaction(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	category := c.fixtureID("select id from crm_product_category where code='FIXTURE'")
	firstID := c.fixtureID("select id from crm_product where code='FIXTURE-P'")
	secondID := number(c.create("crm_product", map[string]any{"code": "G1-P2", "name": "G1 产品乙", "category_id": category, "unit": "EACH", "standard_price": 100}))
	form := c.crmItem("crm_product")
	field := c.crmItem("crm_product.category_id")
	execSQL(t, c, fmt.Sprintf(`insert into public.sys_action(id,name,description,sys_table_id,displaytype,actiontype,isactive,comments) values(9900029,'G1_TEST','跨表动作',%d,'objbutton','managed','Y','确认创建？')`, form))
	t.Cleanup(func() { execSQL(t, c, "delete from public.sys_action where id=9900029"); publishFixtureChanges(t, c) })
	var oldCategory int64
	if err := c.db.QueryRow(t.Context(), "select category_id from crm_product where id=$1", firstID).Scan(&oldCategory); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		execSQL(t, c, fmt.Sprintf("update crm_product set category_id=%d where id=%d; update sys_column set modifiable='Y' where id=%d; delete from crm_product_category where name='G1 transaction';delete from b_action_request where user_id=1 and request_key='g1-tx-retry'", oldCategory, firstID, field))
	})
	execSQL(t, c, "update sys_column set modifiable='N' where id=$1", field)
	const execute = "/b/actions/crm_product/9900029/execute"
	options := managedaction.Options{Parameters: []managedaction.Parameter{{Key: "category", Label: "分类", Required: true}, {Key: "chosen", Label: "产品", Table: "crm_product", Required: true}}}
	script := fmt.Sprintf(`api.select("crm_product",api.param("chosen"));
if (api.record.id === %d) api.fail("第二行失败");
const created = api.create("crm_product_category",{name:api.param("category"),code:"G1-CAT"});
const found = api.find("crm_product_category",{name:api.get(created,"name")});
api.update(api.record,{category_id:found},{controlled:["category_id"]});
return {open:created};`, secondID)
	save := func(src string, opts managedaction.Options) {
		t.Helper()
		execSQL(t, c, "update sys_action set scripts=$1, managed_options=$2 where id=9900029", src, opts)
	}
	save(script, options)
	c.json("POST", "/b/publish", map[string]any{}, 200, nil)
	count := func(want int) {
		t.Helper()
		var n int
		if err := c.db.QueryRow(t.Context(), "select count(*) from crm_product_category where name='G1 transaction'").Scan(&n); err != nil || n != want {
			t.Fatalf("created=%d, want %d: %v", n, want, err)
		}
	}
	in := catalog.ActionInput{IDs: []int64{firstID}, RequestKey: "g1-tx-retry", Parameters: map[string]string{"category": "G1 transaction", "chosen": str(firstID)}}
	c.json("POST", execute, in, 422, nil)
	count(0)
	in.Confirmed = true
	in.Parameters["chosen"] = "99999029"
	c.json("POST", execute, in, 403, nil)
	count(0)
	in.Parameters["chosen"] = str(firstID)
	c.json("PATCH", "/data/crm_product/"+str(firstID), map[string]any{"category_id": oldCategory}, 422, nil)
	in.IDs = []int64{firstID, secondID}
	response := c.send("POST", execute, in)
	if response.Code != 422 || !strings.Contains(response.Body.String(), "第 2 行") || !strings.Contains(response.Body.String(), "第二行失败") {
		t.Fatalf("script failure: %d %s", response.Code, response.Body.String())
	}
	count(0)
	var linked int64
	if err := c.db.QueryRow(t.Context(), "select category_id from crm_product where id=$1", firstID).Scan(&linked); err != nil || linked != oldCategory {
		t.Fatalf("batch rollback: %d %v", linked, err)
	}
	in.IDs = []int64{firstID}
	var first, again catalog.Effect
	responses := make(chan *httptest.ResponseRecorder, 2)
	for i := 0; i < 2; i++ {
		go func() { responses <- c.send("POST", execute, in) }()
	}
	for _, out := range []*catalog.Effect{&first, &again} {
		response := <-responses
		if response.Code != 200 {
			t.Fatalf("concurrent retry %d: %s", response.Code, response.Body.String())
		}
		if err := json.Unmarshal(response.Body.Bytes(), out); err != nil {
			t.Fatal(err)
		}
	}
	count(1)
	if first.Code != 7 || first.Target != again.Target {
		t.Fatalf("navigation: %+v %+v", first, again)
	}
	if err := c.db.QueryRow(t.Context(), "select category_id from crm_product where id=$1", firstID).Scan(&linked); err != nil || first.Target != fmt.Sprintf("crm_product_category/%d", linked) {
		t.Fatalf("writeback: %+v %d %v", first, linked, err)
	}
	in.Parameters["category"] = "other"
	c.json("POST", execute, in, 409, nil)
	save("const ok = 1;\nlet invalid = ;", options)
	c.json("POST", "/b/publish", map[string]any{}, 422, nil)
	in.Parameters["category"] = "G1 transaction"
	c.json("POST", execute, in, 200, nil)
	count(1)
	// One published action can be invoked by all three event producers.
	save(`api.update(api.select("crm_product_category",api.field("category_id")),{sort_no:"29"});`, managedaction.Options{Events: []string{"submit", "complete", "notify"}})
	c.json("POST", "/b/publish", map[string]any{}, 200, nil)
	tx, err := security.BeginPolicy(t.Context(), c.db, true)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(t.Context())
	var before int
	if err = tx.QueryRow(t.Context(), "select count(*) from b_action_request where user_id=1").Scan(&before); err != nil {
		t.Fatal(err)
	}
	for _, event := range []string{"submit", "complete", "notify"} {
		for i := 0; i < 2; i++ {
			if err = c.app.RunManagedEvent(t.Context(), tx, 1, "crm_product", firstID, event, "delivery-1"); err != nil {
				t.Fatal(event, err)
			}
		}
	}
	var n int
	if err = tx.QueryRow(t.Context(), "select count(*) from b_action_request where user_id=1").Scan(&n); err != nil || n-before != 3 {
		t.Fatalf("event receipts: %d %v", n, err)
	}
	// A failing second binding rolls back the first even when the event producer
	// handles the error and keeps inspecting its transaction.
	if _, err = tx.Exec(t.Context(), fmt.Sprintf(`insert into public.sys_action(id,name,sys_table_id,displaytype,actiontype,isactive,managed_options,priority)
 values(9900031,'G1_SECOND',%d,'objbutton','managed','Y','{"events":["notify"]}',99);
 update public.sys_action set priority=1 where id=9900029;
 update sys_action set scripts='api.find("crm_product_category",{name:"absent G1 target"});' where id=9900031`, form)); err != nil {
		t.Fatal(err)
	}
	if _, err = published.Publish(t.Context(), tx, nil, "G1 event rollback"); err != nil {
		t.Fatal(err)
	}
	if err = c.app.RunManagedEvent(t.Context(), tx, 1, "crm_product", firstID, "notify", "delivery-2"); err == nil {
		t.Fatal("missing event target accepted")
	}
	var after int
	if err = tx.QueryRow(t.Context(), "select count(*) from b_action_request where user_id=1").Scan(&after); err != nil || after != n {
		t.Fatalf("partial event receipt: %d %v", after, err)
	}

}

func TestG1ClaimRequiresRelation(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	firstID := c.fixtureContact("夹具联系人甲")
	secondID := c.fixtureContact("夹具联系人乙")
	form := c.crmItem("crm_contact")
	ctx := t.Context()
	tx, err := security.BeginPolicy(ctx, c.db, true)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	// Only the local candidate and grants in this test transaction change.
	if _, err = tx.Exec(ctx, fmt.Sprintf(`insert into public.sys_action(id,name,sys_table_id,displaytype,actiontype,isactive,managed_options) values(9900030,'G1_CLAIM',%d,'objbutton','managed','Y','{"permission":"claim"}');
 update public.sys_action set scripts='api.update(api.record,{job_title:api.param("label")});', managed_options=managed_options||'{"parameters":[{"key":"label","label":"职务","required":true}]}'::jsonb where id=9900030`, form)); err != nil {
		t.Fatal(err)
	}
	if _, err = published.Publish(ctx, tx, nil, "G1 policy"); err != nil {
		t.Fatal(err)
	}
	input := catalog.ActionInput{IDs: []int64{firstID}, RequestKey: "g1-claim-policy", Parameters: map[string]string{"label": "Lost"}}
	execute := func() error {
		_, err := c.app.ExecuteManagedAction(ctx, tx, 1, "crm_contact", 9900030, input)
		return err
	}
	if err = execute(); err == nil {
		t.Fatal("ordinary write granted claim")
	}
	if _, err = tx.Exec(ctx, fmt.Sprintf(`update crm_contact set job_title='ALLOWED' where id=%d;
 update b_groupperm set relation_policy='{"enabled":true,"rules":[{"operations":["query"],"condition":{"kind":"true"}},{"operations":["claim"],"condition":{"kind":"predicate","field":"job_title","op":"eq","values":["ALLOWED"]}}]}' where group_id=1 and sys_directory_id=%d`, firstID, c.crmItem("dir.contact"))); err != nil {
		t.Fatal(err)
	}
	if err = execute(); err == nil {
		t.Fatal("claim kept writes after losing qualification")
	}
	var label string
	if err = tx.QueryRow(ctx, "select job_title from crm_contact where id=$1", firstID).Scan(&label); err != nil || label != "ALLOWED" {
		t.Fatal(label, err)
	}
	input.Parameters["label"] = "ALLOWED"
	if err = execute(); err != nil {
		t.Fatal("explicit claim grant", err)
	}
	if _, err = tx.Exec(ctx, "update crm_contact set job_title='ALLOWED' where id=$1", secondID); err != nil {
		t.Fatal(err)
	}
	input.IDs = []int64{firstID, secondID}
	input.RequestKey = "g1-batch-claim"
	effect, err := c.app.ExecuteManagedAction(ctx, tx, 1, "crm_contact", 9900030, input)
	if err != nil || effect.Code != 1 {
		t.Fatalf("batch claim: %+v %v", effect, err)
	}
	var sources int
	if err = tx.QueryRow(ctx, "select count(distinct details->>'source') from b_audit where target_id=9900030 and operation='action.step'").Scan(&sources); err != nil || sources != 2 {
		t.Fatalf("batch audit: %d %v", sources, err)
	}

}
