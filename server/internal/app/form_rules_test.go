package app

import (
	"context"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"xh-sky/server/internal/listops"

	"xh-sky/server/internal/formrules"
)

// Draft editors share one definition and one optimistic version. Rejected
// publication preserves the last good runtime, including its physical trigger.
func TestG2DraftPublicationAndWrite(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	ctx := context.Background()
	var form, col int64
	if err := c.db.QueryRow(ctx, `select t.id,c.id from sys_table t join sys_column c on c.sys_table_id=t.id
        where lower(t.name)='sys_listuiconf' and lower(c.dbname)='pagesize'`).Scan(&form, &col); err != nil {
		t.Fatal(err)
	}
	byForm := fmt.Sprintf("/forms/%d/validation-rules", form)
	byField := fmt.Sprintf("/fields/%d/validation-rules", col)
	d := ruleDraft{Source: formrules.Validation, Rule: formrules.Rule{Code: "g2_page_limit", Assertion: "range", Event: "save", Fields: []string{"pagesize"},
		ErrorField: "pagesize", Message: "每页最多三十行", Options: formrules.Options{Max: "30"}, Condition: []formrules.Condition{{Field: "name", Op: "eq", Value: "G2 test"}}}}
	c.json("PUT", byField, d, 200, nil)
	var list struct {
		Rules []ruleDraft `json:"rules"`
	}
	c.json("GET", byForm, nil, 200, &list)
	if len(list.Rules) != 1 {
		t.Fatal(list.Rules)
	}
	d = list.Rules[0]
	c.json("POST", "/b/publish", map[string]any{}, 200, nil)
	v := config("G2 test")
	v["pagesize"] = 31
	var response struct {
		Error  string            `json:"error"`
		Fields map[string]string `json:"fieldErrors"`
	}
	c.json("POST", "/data/sys_listuiconf", v, 422, &response)
	if response.Fields["pagesize"] != d.Rule.Message {
		t.Fatal(response)
	}
	record := c.create("sys_listuiconf", config("G2 test"))
	t.Cleanup(func() {
		execSQL(t, c, "delete from sys_validation_rule where code='g2_page_limit'")
		publishFixtureChanges(t, c)
	})
	first := c.fixtureContact("夹具联系人甲")
	execSQL(t, c, fmt.Sprintf(`create function public.fix_g2_save_rule(bigint,jsonb) returns table(code integer,message text)
		language plpgsql as $$
		begin
			update public.sys_listuiconf set pagesize=31 where name='G2 test';
			if ($2->>'id')::bigint=%d then
				set constraints xhsky_validation.xhsky_validate_pending_save immediate;
			end if;
			return query select 1, 'saved'::text;
		end $$;
		insert into sys_action(id,name,sys_table_id,displaytype,actiontype,scripts,isactive)
		values(9900001,'FIX_G2_SAVE_RULE',%d,'objbutton','sp','fix_g2_save_rule','Y')`, first, c.crmItem("crm_contact")))
	t.Cleanup(func() {
		execSQL(t, c, "delete from sys_action where id=9900001; drop function public.fix_g2_save_rule(bigint,jsonb)")
	})
	c.json("POST", "/b/publish", map[string]any{}, 200, nil)
	for _, id := range []int64{first, c.fixtureContact("夹具联系人乙")} {
		response.Fields = nil
		c.json("POST", "/b/actions/crm_contact/9900001/execute",
			map[string]any{"ids": []int64{id}, "request_key": fmt.Sprintf("g2-procedure-%d", id)}, 422, &response)
		if response.Fields["pagesize"] != d.Rule.Message {
			t.Fatal("procedure response lost field error", response)
		}
	}
	batch := c.plan("sys_listuiconf", "selected", listops.PrepareRequest{Query: listops.Query{IDs: []string{record}}})
	outcome := c.execute(batch, listops.ExecuteRequest{Key: "g2-selected-invalid", Rows: []map[string]any{{"pagesize": 31}}})
	if !outcome.RolledBack || len(outcome.Rows) != 1 || outcome.Rows[0].Field != "pagesize" {
		t.Fatal(outcome)
	}
	input, err := listops.ParseFile("g2.csv", []byte("id,pagesize\n"+record+",31\n"), ',')
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("GET", "/api/a", nil).WithContext(context.WithValue(ctx, userKey, identity{ID: 1}))
	preview, err := c.app.listopsEngine(req).PrepareImport(ctx, "sys_listuiconf", input, listops.ImportOptions{Mode: "update"})
	if err != nil || len(preview.Rows) != 1 || !strings.Contains(preview.Rows[0].Error, "pagesize："+d.Rule.Message) {
		t.Fatal(preview.Rows, err)
	}
	d.Rule.Fields = []string{"unpublished_field"}
	c.json("PUT", byForm, d, 200, nil)
	c.json("PUT", byForm, d, 409, nil)
	c.json("POST", "/b/publish", map[string]any{}, 422, nil)
	c.json("PATCH", "/data/sys_listuiconf/"+record, map[string]int{"pagesize": 31}, 422, nil)
	c.json("GET", byField, nil, 200, &list)
	c.json("DELETE", byField, list.Rules[0], 200, nil)
	c.json("POST", "/b/publish", map[string]any{}, 200, nil)
	c.json("PATCH", "/data/sys_listuiconf/"+record, map[string]int{"pagesize": 31}, 200, nil)
	execSQL(t, c, "delete from b_security_admin where user_id=1")
	t.Cleanup(func() { execSQL(t, c, "insert into b_security_admin(user_id) values(1) on conflict do nothing") })
	c.json("GET", byForm, nil, 403, nil)
	c.json("PUT", byField, d, 403, nil)
}
