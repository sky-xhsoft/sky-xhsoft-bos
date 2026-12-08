package app

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
)

func TestG7DuplicateWorkflow(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	var normalized bool
	if err := c.db.QueryRow(t.Context(), `select xhsky_merge.normal(' +８６ (010) 123-456 ','phone')='86010123456' and xhsky_merge.normal(' A@Example.COM ','email')='a@example.com' and xhsky_merge.normal(E'　a\t','trim')='a' and xhsky_merge.normal('()','phone') is null`).Scan(&normalized); err != nil || !normalized {
		t.Fatal(normalized, err)
	}
	form := c.crmItem("crm_product_category")
	byForm := "/forms/" + str(form) + "/duplicate-rules/"
	product := c.fixtureID("select id from crm_product where code='FIXTURE-P'")
	var oldFilter *string
	var oldCategory int64
	if err := c.db.QueryRow(t.Context(), "select filter from sys_table where id=$1", form).Scan(&oldFilter); err != nil {
		t.Fatal(err)
	}
	if err := c.db.QueryRow(t.Context(), "select category_id from crm_product where id=$1", product).Scan(&oldCategory); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := c.db.Exec(context.Background(), "update sys_table set filter=$1 where id=$2", oldFilter, form); err != nil {
			t.Error(err)
		}
		execSQL(t, c, fmt.Sprintf(`update crm_product set category_id=%d where id=%d;delete from xhsky_merge.history where form_name='crm_product_category' and source_id=9803201;delete from crm_product_category where id in(9803201,9803202,9803203);delete from sys_match_rule where sys_table_id=%d;delete from sys_merge_rule where sys_table_id=%d; delete from sys_action where id in(9803211,9803212)`, oldCategory, product, form, form))
		publishFixtureChanges(t, c)
	})
	execSQL(t, c, fmt.Sprintf(`update sys_table set filter='crm_product_category.isactive=''Y''' where id=%[1]d;
 insert into crm_product_category(id,code,name,sort_no,isactive,sys_client_id,sys_org_id) values(9803201,'G7-S','G7 source',4,'Y',1,1),(9803202,'G7-T','G7 target',5,'Y',1,1),(9803203,'G7-H','G7 hidden',0,'N',1,1);
 update crm_product set category_id=9803201 where id=%[2]d;
 insert into sys_action(id,name,sys_table_id,displaytype,actiontype,isactive) values(9803211,'G7_TARGET',%[1]d,'objbutton','managed','Y'),(9803212,'G7_ARCHIVE',%[1]d,'objbutton','managed','Y');
 update sys_action set managed_options='{"parameters":[{"key":"target","label":"保留对象","required":true,"table":"crm_product_category"}]}' where id=9803212;
 update sys_action set scripts='api.select("crm_product_category",api.record.id);' where id=9803211;
 update sys_action set scripts='api.update(api.record,{isactive:"N"});' where id=9803212`, form, product))
	d := duplicateRuleDraft{Definition: json.RawMessage(`{"groups":[{"mode":"any","effect":"block","fields":{"name":"fold"}}]}`)}
	c.json("PUT", "/fields/"+str(c.crmItem("crm_product_category.name"))+"/duplicate-rules/match", d, 200, nil)
	c.json("PUT", byForm+"match", d, 409, nil)
	c.json("PUT", byForm+"merge", duplicateRuleDraft{Definition: json.RawMessage(`{"keep":"selected","merge_action":9803211,"archive_action":9803212,"fields":{"sort_no":"choose"},"relations":[{"table":"crm_product","field":"category_id","policy":"move"}]} `)}, 200, nil)
	c.json("POST", "/b/publish", map[string]any{}, 200, nil)
	var saved duplicateRuleDraft
	c.json("GET", byForm+"match", nil, 200, &saved)
	invalid := saved
	invalid.Definition = json.RawMessage(`{"groups":[{"mode":"any","effect":"block","fields":{"missing_field":"fold"}}]}`)
	c.json("PUT", byForm+"match", invalid, 200, nil)
	c.json("POST", "/b/publish", map[string]any{}, 422, nil)
	var result matchResult
	c.json("POST", "/duplicates/crm_product_category/match", matchInput{Values: map[string]any{"name": " g7 TARGET "}}, 200, &result)
	if !result.Block || len(result.IDs) != 1 || result.IDs[0] != 9803202 {
		t.Fatal(result)
	}
	c.json("POST", "/duplicates/crm_product_category/match", matchInput{Values: map[string]any{"name": "G7 hidden"}}, 200, &result)
	if result.IDs == nil || len(result.IDs) != 0 || result.Block {
		t.Fatal("invisible candidate", result)
	}
	c.json("GET", byForm+"match", nil, 200, &invalid)
	saved.Version = invalid.Version
	c.json("PUT", byForm+"match", saved, 200, nil)
	execSQL(t, c, "update sys_table set filter=null where id=$1", form)
	c.json("POST", "/b/publish", map[string]any{}, 200, nil)
	c.json("PATCH", "/data/crm_product_category/9803201", map[string]any{"name": " G7 TARGET "}, 409, nil)
	in := mergeInput{Source: 9803201, Target: 9803202, Choices: map[string]string{"sort_no": "source"}}
	var p mergePreview
	c.json("POST", "/duplicates/crm_product_category/preview", in, 200, &p)
	if len(p.Links) != 1 || p.Links[0].ID != product {
		t.Fatal(p.Links)
	}
	in.Version = p.Version
	execSQL(t, c, "update crm_product set category_id=9803202 where id=$1", product)
	c.json("POST", "/duplicates/crm_product_category/execute", in, 409, nil)
	execSQL(t, c, "update crm_product set category_id=9803201 where id=$1", product)
	c.json("POST", "/duplicates/crm_product_category/preview", in, 200, &p)
	in.Version = p.Version
	execSQL(t, c, "update crm_product_category set sort_no=6 where id=9803201")
	c.json("POST", "/duplicates/crm_product_category/execute", in, 409, nil)
	c.json("POST", "/duplicates/crm_product_category/preview", in, 200, &p)
	in.Version = p.Version
	// A failing archive rolls the already applied target patch and FK movement back.
	execSQL(t, c, `create function g7_test_archive() returns trigger language plpgsql as $$ begin if new.id=9803201 and new.isactive='N' then raise exception using errcode='ZV422',column='isactive',message='G7 archive rejected';end if;return new;end $$;
 create trigger g7_test_archive before update on crm_product_category for each row execute function g7_test_archive()`)
	t.Cleanup(func() {
		execSQL(t, c, "drop trigger if exists g7_test_archive on crm_product_category; drop function if exists g7_test_archive()")
	})
	c.json("POST", "/duplicates/crm_product_category/execute", in, 422, nil)
	var undone bool
	if err := c.db.QueryRow(t.Context(), `select (select sort_no=5 from crm_product_category where id=9803202) and (select category_id=9803201 from crm_product where id=$1) and not exists(select from xhsky_merge.history where source_id=9803201)`, product).Scan(&undone); err != nil || !undone {
		t.Fatal(undone, err)
	}
	execSQL(t, c, "drop trigger g7_test_archive on crm_product_category")
	c.json("POST", "/duplicates/crm_product_category/execute", in, 200, nil)
	var replay struct{ Applied bool }
	c.json("POST", "/duplicates/crm_product_category/execute", in, 200, &replay)
	if !replay.Applied {
		t.Fatal("missing receipt")
	}
	in.Choices["sort_no"] = "target"
	c.json("POST", "/duplicates/crm_product_category/execute", in, 409, nil)
	var ok bool
	if err := c.db.QueryRow(t.Context(), `select (select sort_no=6 from crm_product_category where id=9803202) and (select isactive='N' from crm_product_category where id=9803201) and (select category_id=9803202 from crm_product where id=$1) and exists(select from xhsky_merge.history where source_id=9803201 and target_id=9803202)`, product).Scan(&ok); err != nil || !ok {
		t.Fatal(ok, err)
	}
}
