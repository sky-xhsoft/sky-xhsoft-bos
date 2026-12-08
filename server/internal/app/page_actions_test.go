package app

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"xh-sky/server/internal/catalog"
)

// X2a: a url action whose content is a page target opens that page. The CRM
// sample's configuration.hurl creates 商机看板 (CRM_OPPORTUNITY_BOARD,
// listmenuitem) on 商机 with the content crm:board?table=crm_opportunity.
func TestURLActionOpensPageTarget(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	const host, target = "crm_opportunity", `{"kind":"page","page_key":"crm:board","props":{"table":"crm_opportunity"}}`
	var actions []catalog.Action
	c.json("GET", "/b/actions/"+host, nil, 200, &actions)
	board := slices.IndexFunc(actions, func(a catalog.Action) bool { return a.Name == "CRM_OPPORTUNITY_BOARD" })
	if board < 0 {
		t.Fatalf("the CRM configuration must create the board action: %+v", actions)
	}
	if a := actions[board]; a.Placement != "listmenuitem" || a.Label != "商机看板" || a.Type != "url" || !a.Enabled || !a.ReadOnly || a.Reason != "" {
		t.Fatalf("board action: %+v", a)
	}
	// The list menu opens the page without a selected row and for a selection;
	// a repeated request returns its receipt.
	opportunity := c.fixtureID("select id from crm_opportunity order by id limit 1")
	for i, ids := range [][]int64{nil, {opportunity}} {
		var effect catalog.Effect
		input := catalog.ActionInput{IDs: ids, RequestKey: fmt.Sprintf("board-page-%d", i), Confirmed: true}
		for range 2 {
			c.json("POST", fmt.Sprintf("/b/actions/%s/%d/execute", host, actions[board].ID), input, 200, &effect)
		}
		if effect.Code != catalog.EffectNavigate || effect.Target != target || effect.Message != "" {
			t.Fatalf("ids=%v: effect %+v", ids, effect)
		}
	}

	// A page parameter table needs its query right, as a navigation url does.
	// The row is removed when the test ends; the publication follows it.
	t.Cleanup(func() { publishMetadata(t, c) })
	id := number(c.create("sys_action", map[string]any{
		"name": "X2A_HIDDEN_PAGE", "description": "隐藏页面入口", "sys_table_id": c.crmItem(host),
		"displaytype": "listmenuitem", "priority": 30, "actiontype": "url", "scripts": "crm:board?table=crm_campaign",
	}))
	// Actions run from the published version.
	c.json("POST", "/b/publish", map[string]any{}, 200, nil)
	execute := fmt.Sprintf("/b/actions/%s/%d/execute", host, id)
	var effect catalog.Effect
	c.json("POST", execute, catalog.ActionInput{RequestKey: "hidden-page-allowed"}, 200, &effect)
	if want := `{"kind":"page","page_key":"crm:board","props":{"table":"crm_campaign"}}`; effect.Code != catalog.EffectNavigate || effect.Target != want {
		t.Fatalf("effect %+v", effect)
	}
	campaign := c.fixtureID("select sys_directory_id from sys_table where lower(name)='crm_campaign'")
	preserveBAAdminGrants(t, c, campaign)
	execSQL(t, c, `insert into b_groupperm(group_id,sys_directory_id,permission,sqlfilter) values(1,$1,0,'{"kind":"true"}') on conflict(group_id,sys_directory_id) do update set permission=0`, campaign)
	c.json("POST", execute, catalog.ActionInput{RequestKey: "hidden-page-denied"}, 403, nil)

	// Publication rejects a url action written as a malformed page target and
	// accepts the corrected content.
	execSQL(t, c, "update sys_action set scripts='crm:board?' where id=$1", id)
	var rejected map[string]any
	c.json("POST", "/b/publish", map[string]any{}, 422, &rejected)
	if raw := fmt.Sprint(rejected["errors"]); !strings.Contains(raw, "动作内容不是有效的页面目标") || !strings.Contains(raw, fmt.Sprint(id)) {
		t.Fatalf("publication issues: %v", rejected)
	}
	execSQL(t, c, "update sys_action set scripts='crm:board?table=crm_opportunity' where id=$1", id)
	c.json("POST", "/b/publish", map[string]any{}, 200, nil)
	c.json("POST", execute, catalog.ActionInput{RequestKey: "hidden-page-fixed"}, 200, &effect)
	if effect.Code != catalog.EffectNavigate || effect.Target != target {
		t.Fatalf("effect after publication %+v", effect)
	}
}
