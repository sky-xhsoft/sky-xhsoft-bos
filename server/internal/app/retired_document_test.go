package app

import (
	"context"
	"strings"
	"testing"

	"xh-sky/server/internal/published"
	"xh-sky/server/internal/store"
	"xh-sky/server/internal/workflow"
)

func TestDocumentRetirement(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	t.Chdir("../..")
	for range 2 {
		if err := store.Install(ctx, c.db); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"d_demo_document", "d_demo_posting"} {
		for _, path := range []string{"/meta/" + name, "/data/" + name, "/data/" + name + "/1000001"} {
			c.json("GET", path, nil, 404, nil)
		}
		c.json("POST", "/data/"+name, map[string]any{}, 404, nil)
		c.json("GET", "/d/documents/"+name+"/1000001", nil, 422, nil)
	}
	for _, action := range []string{"submit", "retry", "void", "unvoid", "unsubmit", "comment"} {
		for _, table := range []string{"", "d_demo_document", "d_demo_posting"} {
			_, err := c.app.Workflow.Execute(ctx, 1, workflow.Command{Action: action, Table: table, ID: 1000001, Version: 1}, "q4-retired-"+action+table)
			e, ok := err.(*workflow.Error)
			if !ok || e.Status != 422 || e.Field != "table" {
				t.Fatal(action, table, err)
			}
		}
	}
	// Phase-based actions and settings have no implicit document target.
	c.json("GET", "/d/settings", nil, 200, nil)
	c.json("GET", "/d/inbox", nil, 200, nil)
	c.json("GET", "/d/phases/99999999", nil, 404, nil)
	for _, schema := range []string{"public", "xhsky_meta_runtime"} {
		for table, where := range map[string]string{
			"sys_table": "id=130020", "sys_column": "sys_table_id=130020", "sys_directory": "id=130206",
			"b_groupperm": "sys_directory_id=130206", "xhsky_group_permission": "table_name='d_demo_document'",
			"au_process": "sys_table_id=130020",
		} {
			if schema == "xhsky_meta_runtime" && (table == "b_groupperm" || table == "xhsky_group_permission") {
				continue
			} // live authorization, never projected
			var n int
			if err := c.db.QueryRow(ctx, "select count(*) from "+schema+"."+table+" where "+where).Scan(&n); err != nil || n != 0 {
				t.Fatal(schema, table, n, err)
			}
		}
	}
	var n int
	if err := c.db.QueryRow(ctx, `select count(*) from pg_class
 where relname in('d_demo_document','d_demo_posting','d_demo_document_id_seq')`).Scan(&n); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	if err := c.db.QueryRow(ctx, `select count(*) from sys_limitvalue_group where id in(130100,130102)`).Scan(&n); err != nil || n != 2 {
		t.Fatal("shared options", n, err)
	}
	for _, name := range []string{"crm_quote", "crm_contact", "au_process_tpl", "au_process", "au_phase"} {
		c.json("GET", "/meta/"+name, nil, 200, nil)
	}
	for _, sql := range []string{
		`insert into sys_table(id,name,isactive) values(130020,'Q4_RENAMED','N')`,
		`insert into sys_table(id,name,isactive) values(979990,'D_DEMO_DOCUMENT','N')`,
		`insert into sys_table(id,name,isactive) values(979990,'d_demo_posting','N')`,
	} {
		tx, err := c.db.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		before, err := published.Current(ctx, tx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = tx.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
		if _, err = published.Publish(ctx, tx, nil, "test"); err == nil || !strings.Contains(err.Error(), "此表已退役") {
			t.Fatal(sql, err)
		}
		after, err := published.Current(ctx, tx)
		if err != nil || before.Version != after.Version {
			t.Fatal("publication changed", err)
		}
		if err = tx.Rollback(ctx); err != nil {
			t.Fatal(err)
		}
	}
}
