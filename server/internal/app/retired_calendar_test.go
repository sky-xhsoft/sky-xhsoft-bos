package app

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"xh-sky/server/internal/listops"

	"xh-sky/server/internal/published"
	"xh-sky/server/internal/store"
)

func TestCalendarRetirement(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	t.Chdir("../..")
	for range 2 {
		if err := store.Install(ctx, c.db); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"t_month", "t_day"} {
		for _, path := range []string{"/meta/" + name, "/data/" + name, "/data/" + name + "/1", "/data/" + name + "/export?format=csv"} {
			c.json("GET", path, nil, 404, nil)
		}
		c.json("POST", "/data/"+name, map[string]any{}, 404, nil)
	}
	for _, query := range []string{
		`select count(*) from sys_table where id in(150006,150010)`,
		`select count(*) from sys_column where sys_table_id in(150006,150010)`,
		`select count(*) from sys_directory where id in(150205,150209)`,
		`select count(*) from b_groupperm where sys_directory_id in(150205,150209)`,
		`select count(*) from xhsky_group_permission where table_name in('t_month','t_day')`,
		`select count(*) from xhsky_meta_runtime.sys_table where id in(150006,150010)`,
		`select count(*) from xhsky_meta_runtime.sys_column where sys_table_id in(150006,150010)`,
		`select count(*) from pg_class where relname in('t_month','t_day','t_month_id_seq','t_day_id_seq')`,
		`select count(*) from pg_trigger where tgname='f_month_neighbor_metadata'`,
		`select count(*) from pg_proc where proname='f_month_neighbor_metadata'`,
	} {
		var n int
		if err := c.db.QueryRow(ctx, query).Scan(&n); err != nil || n != 0 {
			t.Fatal(query, n, err)
		}
	}
	var menu []map[string]any
	c.json("GET", "/menu", nil, 200, &menu)
	for _, entry := range menu {
		if entry["table"] == "t_month" || entry["table"] == "t_day" {
			t.Fatal(entry)
		}
	}
	for _, name := range []string{"sys_listdataconf", "sys_listuiconf", "sys_objuiconf", "sys_dw_tools", "crm_account", "crm_contact"} {
		c.json("GET", "/meta/"+name, nil, 200, nil)
	}
	for _, sql := range []string{
		`insert into sys_table(id,name,isactive) values(150006,'Q4_RENAMED','N')`,
		`insert into sys_table(id,name,isactive) values(150010,'Q4_RENAMED','N')`,
		`insert into sys_table(id,name,isactive) values(979990,'T_MONTH','N')`,
		`insert into sys_table(id,name,isactive) values(979990,'t_day','N')`,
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

// Excel serial dates and ISO dates use the retained field schema, without calendar tables.
func TestCalendarRetainsDateImportConversion(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	r := httptest.NewRequest("GET", "/api/a", nil)
	r = r.WithContext(context.WithValue(ctx, userKey, identity{ID: 1, Name: "admin"}))
	engine := c.app.listopsEngine(r)
	for _, format := range []string{"csv", "xlsx"} {
		rows := [][]string{{"name", "start_date"}, {"Q4-date-" + format, "45351"}}
		var data []byte
		var err error
		if format == "csv" {
			data, err = listops.CSV(rows, ',')
		} else {
			data, err = listops.XLSX(rows)
		}
		if err != nil {
			t.Fatal(err)
		}
		sheet, err := listops.ParseFile("dates."+format, data, ',')
		if err != nil {
			t.Fatal(err)
		}
		plan, err := engine.PrepareImport(ctx, "q4_test_fields", sheet, listops.ImportOptions{Mode: "create", Strategy: "atomic"})
		if err != nil || len(plan.Rows) != 1 || plan.Rows[0].Error != "" {
			t.Fatal(plan, err)
		}
		c.t.Cleanup(func() { _, _ = c.db.Exec(ctx, "delete from a_list_operation where id=$1", plan.ID) })
		outcome := c.execute(plan, listops.ExecuteRequest{Key: "Q4-calendar-date-" + format})
		if outcome.Succeeded != 1 {
			t.Fatal(outcome)
		}
		var id, date string
		query := "select id::text,start_date::text from q4_test_fields where name=$1"
		if err = c.db.QueryRow(ctx, query, rows[1][0]).Scan(&id, &date); err != nil || date != "2024-02-29" {
			t.Fatal(id, date, err)
		}
		c.cleanup("q4_test_fields", id)
	}
}
