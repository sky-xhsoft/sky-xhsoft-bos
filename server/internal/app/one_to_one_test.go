package app

import (
	"context"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestOneToOneProfile(t *testing.T) {
	c := newAPITest(t)
	seeded := c.fixtureContact("夹具联系人甲")
	parent := c.create("crm_contact", map[string]any{"account_id": c.fixtureAccount("夹具客户甲"), "name": "CX3-5 empty profile"})
	query := "?parent_table=crm_contact&parent_id=" + parent
	path := "/data/crm_contact_pref"
	var model Model
	c.json("GET", "/meta/crm_contact", nil, 200, &model)
	var relation *Tab
	for i := range model.Tabs {
		if model.Tabs[i].Table == "crm_contact_pref" {
			relation = &model.Tabs[i]
		}
	}
	if relation == nil || relation.Assoc != "1" || relation.ForeignKey != "contact_id" || relation.DisplayMode != "I" {
		t.Fatalf("profile relation: %+v", relation)
	}
	var rows struct {
		Total int64            `json:"total"`
		Rows  []map[string]any `json:"rows"`
	}
	c.json("GET", path+"?parent_table=crm_contact&parent_id="+str(seeded), nil, 200, &rows)
	if rows.Total != 1 || number(rows.Rows[0]["contact_id"]) != seeded {
		t.Fatal("seeded single profile", rows)
	}
	c.json("GET", path+query, nil, 200, &rows)
	if rows.Total != 0 {
		t.Fatal("new parent must have an empty profile", rows)
	}
	c.json("POST", path+query, map[string]any{"contact_id": seeded, "notes": "forged parent"}, 422, nil)
	var result map[string]any
	c.json("POST", path+query, map[string]any{"notes": "邮件联系", "channel": "EMAIL"}, 201, &result)
	id := fmt.Sprint(result["id"])
	c.json("GET", path+"/"+id+query, nil, 200, &result)
	if fmt.Sprint(result["contact_id"]) != parent || result["notes"] != "邮件联系" || result["channel"] != "EMAIL" {
		t.Fatal("full object and fixed parent", result)
	}
	c.json("GET", path+"/"+id+"?parent_table=crm_contact&parent_id="+str(seeded), nil, 404, nil)
	c.json("PATCH", path+"/"+id+query, map[string]any{"notes": "电话回访"}, 200, nil)
	c.json("PATCH", path+"/"+id+query, map[string]any{"contact_id": seeded}, 422, nil)
	for _, suffix := range []string{query, ""} {
		response := c.send("POST", path+suffix, map[string]any{"contact_id": parent, "channel": "EMAIL", "notes": "second"})
		if response.Code != 409 || !strings.Contains(response.Body.String(), "一对一关联记录已存在") {
			t.Fatal("duplicate bypass", suffix, response.Code, response.Body.String())
		}
	}
	// A standalone PATCH cannot move a profile onto an occupied contact either.
	c.json("PATCH", path+"/"+id, map[string]any{"contact_id": seeded}, 409, nil)
	c.json("GET", path+"/"+id+query, nil, 200, &result)
	if fmt.Sprint(result["contact_id"]) != parent || result["notes"] != "电话回访" {
		t.Fatal("rejected writes changed profile", result)
	}
	// Directory permissions remain authoritative for the inline single-object form.
	var permission int
	if err := c.db.QueryRow(context.Background(), "select permission from b_groupperm where group_id=1 and sys_directory_id=(select sys_directory_id from sys_table where lower(name)='crm_contact_pref')").Scan(
		&permission); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		execSQL(t, c, "update b_groupperm set permission=$1 where group_id=1 and sys_directory_id=(select sys_directory_id from sys_table where lower(name)='crm_contact_pref')", permission)
	})
	execSQL(t, c, "update b_groupperm set permission=1 where group_id=1 and sys_directory_id=(select sys_directory_id from sys_table where lower(name)='crm_contact_pref')")
	c.json("GET", path+"/"+id+query, nil, 200, &result)
	c.json("PATCH", path+"/"+id+query, map[string]any{"notes": "forbidden"}, 403, nil)
	c.json("POST", path+query, map[string]any{"notes": "forbidden"}, 403, nil)
	execSQL(t, c, "update b_groupperm set permission=$1 where group_id=1 and sys_directory_id=(select sys_directory_id from sys_table where lower(name)='crm_contact_pref')", permission)
	c.json("DELETE", path+"/"+id+query, nil, 403, nil)
	execSQL(t, c, "delete from crm_contact_pref where id=$1", id)
	c.json("GET", path+query, nil, 200, &rows)
	if rows.Total != 0 {
		t.Fatal("delete should restore empty state", rows)
	}
}

func TestOneToOneGenericConcurrentWrites(t *testing.T) {
	c := newAPITest(t)
	parent := c.create("crm_account", map[string]any{"team_id": c.fixtureID("select id from crm_team where code='FIXTURE'"), "name": "CX3-5 concurrent profile"})
	// This existing child table has NO unique constraint on account. Exercise the
	// generic guard, including calls without parent params.
	var assoc string
	var column *int64
	if err := c.db.QueryRow(context.Background(), "select assoctype,sys_refby_column_id from sys_refbytable where id=(select local_id from xhsky_package_item where package_key='crm' and stable_key='relation.account.contact')").Scan(&assoc, &column); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		execSQL(t, c, "delete from crm_contact where account_id=$1", parent)
		execSQL(t, c, "update sys_refbytable set assoctype=$1,sys_refby_column_id=$2 where id=(select local_id from xhsky_package_item where package_key='crm' and stable_key='relation.account.contact')", assoc, column)
	})
	execSQL(t, c, "update sys_refbytable set assoctype='1' where id=(select local_id from xhsky_package_item where package_key='crm' and stable_key='relation.account.contact')")
	start := make(chan struct{})
	results := make(chan *httptest.ResponseRecorder, 2)
	for i := range 2 {
		go func() {
			<-start
			results <- c.send("POST", "/data/crm_contact", map[string]any{"name": fmt.Sprintf("CX3-5-%s-%d", parent, i), "account_id": parent})
		}()
	}
	close(start)
	statuses := map[int]int{}
	for range 2 {
		response := <-results
		statuses[response.Code]++
		if response.Code != 201 && response.Code != 409 {
			t.Fatal(response.Code, response.Body.String())
		}
	}
	if statuses[201] != 1 || statuses[409] != 1 {
		t.Fatal("concurrent duplicate was not serialized", statuses)
	}
	var count int
	if err := c.db.QueryRow(context.Background(), "select count(*) from crm_contact where account_id=$1", parent).Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
	// A hidden existing row must still prevent a second record; table FILTER is
	// deliberately ignored by the cardinality check.
	var filter *string
	if err := c.db.QueryRow(context.Background(), "select filter from sys_table where lower(name)='crm_contact'").Scan(&filter); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { execSQL(t, c, "update sys_table set filter=$1 where lower(name)='crm_contact'", filter) })
	execSQL(t, c, "update sys_table set filter='CRM_CONTACT.NAME=''NEVER_VISIBLE_CX3_5''' where lower(name)='crm_contact'")
	c.json("POST", "/data/crm_contact", map[string]any{"name": "NEVER_VISIBLE_CX3_5", "account_id": parent}, 409, nil)
	execSQL(t, c, "update sys_table set filter=$1 where lower(name)='crm_contact'", filter)
	// Server callbacks cannot manufacture a second association after input validation.
	other := c.create("crm_account", map[string]any{"team_id": c.fixtureID("select id from crm_team where code='FIXTURE'"), "name": "CX3-5 callback parent"})
	c.app.MutationHook = func(ctx context.Context, tx pgx.Tx, event MutationEvent) error {
		if event.Table == "crm_contact" && event.Stage == "AC" {
			_, err := tx.Exec(ctx, "update crm_contact set account_id=$1 where id=$2", parent, event.ID)
			return err
		}
		return nil
	}
	c.json("POST", "/data/crm_contact", map[string]any{"name": "CX3-5 callback duplicate", "account_id": other}, 409, nil)
	c.app.MutationHook = nil
	// Switching back to n restores ordinary multiple-row behavior.
	execSQL(t, c, "update sys_refbytable set assoctype='n' where id=(select local_id from xhsky_package_item where package_key='crm' and stable_key='relation.account.contact')")
	c.json("POST", "/data/crm_contact", map[string]any{"name": "CX3-5 second many", "account_id": parent}, 201, nil)
}
