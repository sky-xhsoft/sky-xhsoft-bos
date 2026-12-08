package app

import (
	"fmt"
	"strings"
	"testing"
	"time"
	"xh-sky/server/internal/catalog"
)

// Exercise every configured placement and effect on the installed contact form.
func TestDemoActions(t *testing.T) {
	c := newAPITest(t)
	contact := c.fixtureContact("夹具联系人甲")
	actionID := func(suffix string) int64 {
		return c.fixtureID("select id from sys_action where name=$1", "Q4_CONTACT_"+suffix)
	}
	var list []catalog.Action
	c.json("GET", "/b/actions/crm_contact?id="+str(contact), nil, 200, &list)
	got := map[int64]catalog.Action{}
	for _, a := range list {
		got[a.ID] = a
	}
	for _, placement := range []string{"listbutton", "listmenuitem", "objbutton", "objmenuitem", "tabbutton", "treenode", "accord"} {
		a := got[actionID(strings.ToUpper(placement))]
		if !a.Enabled || a.Placement != placement {
			t.Fatalf("missing contact %s: %+v", placement, a)
		}
	}
	stamp := time.Now().UnixNano()
	run := func(suffix string) catalog.Effect {
		var out catalog.Effect
		id := actionID(suffix)
		c.json("POST", fmt.Sprintf("/b/actions/crm_contact/%d/execute", id), map[string]any{"ids": []int64{contact}, "request_key": fmt.Sprintf("contact-%d-%d", id, stamp), "confirmed": true}, 200, &out)
		return out
	}
	for _, tc := range []struct {
		suffix string
		code   int
		target string
	}{
		{"LISTBUTTON", 5, "/?table=CRM_CONTACT&id=" + str(contact)},
		{"LISTMENUITEM", 9, `[{"kind":"navigate","table":"crm_account"}]`},
		{"OBJBUTTON", 6, str(c.fixtureID("select id from sys_process where name='本地演示程序'"))},
		{"OBJMENUITEM", 0, ""},
		{"TABBUTTON", 9, fmt.Sprintf(`[{"kind":"message","text":"联系人 %d"}]`, contact)},
		{"TREENODE", 9, `[{"kind":"open","url":"/?from=contact","target":"_blank"}]`},
		{"ACCORD", 9, `[{"kind":"navigate","table":"crm_product"}]`},
		{"SP_0", 0, ""}, {"SP_1", 1, ""}, {"SP_2", 2, ""}, {"SP_3", 5, "/?contact=1"},
		{"SP_4", 9, `[{"kind":"message","text":"联系人已检查"}]`}, {"SP_99", 99, ""},
	} {
		e := run(tc.suffix)
		if e.Code != tc.code || e.Target != tc.target || tc.code == 5 && e.UI != "_blank" || tc.code == 0 && e.Message != "已检查联系人" {
			t.Fatalf("%s: %+v", tc.suffix, e)
		}
	}
	t.Run("ProcedureLosesSelectedWritePermission", func(t *testing.T) {
		client := *c
		client.t = t
		c := &client
		dir := c.crmItem("dir.account")
		account := c.fixtureAccount("夹具客户甲")
		preserveBAAdminGrants(t, c, dir)
		var owner *int64
		if err := c.db.QueryRow(t.Context(), "select ownerid from crm_contact where id=$1", contact).Scan(&owner); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			execSQL(t, c, "update crm_contact set ownerid=$1 where id=$2", owner, contact)
			execSQL(t, c, "delete from sys_action where id=9900002; drop function public.fix_g5_revoke(bigint,jsonb)")
		})
		execSQL(t, c, fmt.Sprintf(`update crm_contact set ownerid=1 where id=%[1]d;
			update b_groupperm set relation_policy='{"enabled":true,"rules":[{
			"operations":["query","modify"],"condition":{"kind":"true"},"path":[{
				"table":"crm_contact","direction":"reverse","field":"account_id",
				"condition":{"kind":"predicate","field":"ownerid","op":"eq","context":"userId"}}]}]}'
			where group_id=1 and sys_directory_id=%[2]d;
			create function public.fix_g5_revoke(bigint,jsonb) returns table(code integer,message text)
			language plpgsql as $$
			begin
				update crm_contact set ownerid=null where id=%[1]d;
				return query select 1, 'revoked'::text;
			end $$;
			insert into sys_action(id,name,sys_table_id,displaytype,actiontype,scripts,isactive)
			values(9900002,'FIX_G5_REVOKE',%[3]d,'objbutton','sp','fix_g5_revoke','Y')`, contact, dir, c.crmItem("crm_account")))
		c.json("POST", "/b/actions/crm_account/9900002/execute",
			map[string]any{"ids": []int64{account}, "request_key": "g5-procedure-revoke"}, 403, nil)
		var retained, receipt bool
		if err := c.db.QueryRow(t.Context(), `select exists(select from crm_contact where id=$1 and ownerid=1),
			exists(select from b_action_request where request_key='g5-procedure-revoke')`, contact).Scan(&retained, &receipt); err != nil || !retained || receipt {
			t.Fatal("procedure write or receipt escaped rollback", retained, receipt, err)
		}
	})
	var empty int
	if err := c.db.QueryRow(t.Context(), "select count(*) from sys_action where starts_with(name,'Q4_CONTACT_') and (coalesce(scripts,'')='' or content is not null)").Scan(&empty); err != nil || empty != 0 {
		t.Fatal(empty, err)
	}
	other := c.fixtureContact("夹具联系人乙")
	execSQL(t, c, "update crm_contact set isactive='N' where id=$1", other)
	t.Cleanup(func() { execSQL(t, c, "update crm_contact set isactive='Y' where id=$1", other) })
	c.json("GET", "/b/actions/crm_contact?id="+str(other), nil, 200, &list)
	tab := actionID("TABBUTTON")
	for _, a := range list {
		if a.ID == tab {
			t.Fatal("inactive contact has tab action")
		}
	}
}
