package app

import (
	"testing"
)

func TestReportMaintenanceMenuGrants(t *testing.T) {
	c := newAPITest(t)
	preserveBAAdminGrants(t, c, 170912, 150219, 172001)
	const grants = `insert into b_groupperm(group_id,sys_directory_id,permission,sqlfilter) values
 (1,170912,1,'{"kind":"true"}'),(1,150219,0,'{"kind":"true"}'),(1,172001,1,'{"kind":"true"}')
 on conflict(group_id,sys_directory_id) do update set permission=excluded.permission,sqlfilter=excluded.sqlfilter`
	execSQL(t, c, grants)
	var menu []struct {
		Category int    `json:"category_id"`
		Table    string `json:"table"`
	}
	c.json("GET", "/menu", nil, 200, &menu)
	categories := map[string]int{}
	for _, item := range menu {
		categories[item.Table] = item.Category
	}
	for table, want := range map[string]int{"re_query": 159, "re_report": 159, "re_print_template": 0, "sys_option": 150099} {
		if got := categories[table]; got != want {
			t.Errorf("%s menu category: got %d, want %d", table, got, want)
		}
	}
	c.json("GET", "/data/re_query", nil, 200, nil)
	c.json("GET", "/data/re_report", nil, 200, nil)
	c.json("GET", "/data/re_print_template", nil, 403, nil)
}
