package crm_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// checkWorkspace verifies what crm-workspace.json installs (H12, I1): the
// subsystem's web link opening the custom page crm:home (crm package version
// 5; the former CRM 首页 menu entry is retired in workspace version 4) and the
// list menu action 商机看板 on 商机 opening crm:board (the former 工作空间 /
// 商机看板 menu entry is retired in workspace version 5), so the package
// installs no active menu entry; the
// no-deal pool rule, and the configuration the restored front-end pages read
// (the portal by name and the three statistical reports in the CRM menu). It
// holds after a fresh installation and after the upgrade from versions 4 / 3;
// retiredGrants is the number of grants left on each retired directory (CRM 首页
// and 商机看板), which a package upgrade does not remove (0 on a fresh
// installation, 3 after the upgrade).
func checkWorkspace(t *testing.T, c *sampleClient, db *pgxpool.Pool, retiredGrants int) {
	t.Helper()
	ctx := context.Background()
	var account int64
	if err := db.QueryRow(ctx, "select id from sys_table where lower(name)='crm_account'").Scan(&account); err != nil {
		t.Fatal(err)
	}
	// The pages are written in url (I1); there is no page registry. CRM 首页 is
	// the subsystem's own web link; its former menu entry stays retired.
	var pages bool
	if err := db.QueryRow(ctx, `select (select url='crm:home' from xhsky_meta_runtime.sys_subsystem where name='客户关系' and isactive='Y')
 and (select count(*)=2 from xhsky_meta_runtime.sys_directory d join xhsky_package_item i
   on i.local_id=d.id and i.package_key='crm-workspace' and i.kind='directory'
   where d.name in ('CRM 首页','商机看板') and d.isactive='N'
   and d.url = case d.name when 'CRM 首页' then 'crm:home' else 'crm:board?table=crm_opportunity' end)
 and not exists(select from xhsky_meta_runtime.sys_directory d join xhsky_package_item i
   on i.local_id=d.id and i.package_key='crm-workspace' and i.kind='directory'
   where d.isactive='Y' or coalesce((to_jsonb(d)->>'nav_home')::boolean,false))
 and to_regclass('public.sys_page') is null`).Scan(&pages); err != nil || !pages {
		t.Fatal("workspace pages", pages, err)
	}
	// 商机看板 is the list menu action on 商机 (X2a's configuration.hurl).
	checkBoardAction(t, c)
	type target struct {
		Kind    string         `json:"kind"`
		PageKey string         `json:"page_key"`
		Props   map[string]any `json:"props"`
		Report  int64          `json:"report_id"`
		Table   string         `json:"table"`
	}
	type entry struct {
		Table, Label, Category, Subsystem string
		Module                            int64
		Target                            *target
	}
	var items []entry
	decode := func(path string, out any) {
		t.Helper()
		raw, err := json.Marshal(c.requestAny(t, "GET", path, "", 200))
		if err != nil {
			t.Fatal(err)
		}
		if err = json.Unmarshal(raw, out); err != nil {
			t.Fatal(path, err)
		}
	}
	decode("/menu", &items)
	reports := map[string]bool{}
	for _, it := range items {
		if it.Category == "工作空间" {
			t.Fatalf("the 工作空间 category has no active directory and must not be in the menu: %+v", it)
		}
		if it.Subsystem != "客户关系" {
			continue
		}
		switch it.Label {
		case "CRM 首页", "商机看板":
			t.Fatalf("retired %s menu entry is still listed", it.Label)
		case "客户分布", "成交分析", "销售漏斗":
			// CrmHome finds its reports by these menu labels and G8n report targets.
			// (report_id, or the legacy ba_report_<id> key).
			reports[it.Label] = it.Target != nil && (it.Target.Report > 0 || strings.HasPrefix(it.Target.Table, "ba_report_"))
		}
	}
	if len(reports) != 3 || !reports["客户分布"] || !reports["成交分析"] || !reports["销售漏斗"] {
		t.Fatalf("CRM home reports in the menu: %v", reports)
	}
	var portals int
	if err := db.QueryRow(ctx, "select count(*) from xhsky_meta_runtime.sys_portal where name='CRM 我的待办' and isactive='Y'").Scan(&portals); err != nil || portals != 1 {
		t.Fatal("CRM home portal", portals, err)
	}
	var nav struct {
		Modules []struct {
			ID   int64
			Name string  `json:"config_name"`
			Home *target `json:"home_target"`
			Menu string  `json:"home_menu"`
		}
	}
	decode("/b/navigation", &nav)
	found := false
	for _, m := range nav.Modules {
		if m.Name == "客户关系" {
			// The subsystem's url is the home: no menu entry to highlight.
			found = m.Home != nil && m.Home.Kind == "page" && m.Home.PageKey == "crm:home" && len(m.Home.Props) == 0 && m.Menu == ""
		}
	}
	if !found {
		t.Fatalf("CRM subsystem home: %+v", nav.Modules)
	}
	// The generic dashboard and board configuration is gone with the package's version 1.
	var leftovers bool
	if err := db.QueryRow(ctx, `select to_regclass('public.sys_dashboard_widget') is not null or to_regclass('public.sys_view_layout') is not null
 or exists(select from information_schema.columns where table_schema='public' and table_name='sys_portal' and column_name='dashboard_periods')`).Scan(&leftovers); err != nil || leftovers {
		t.Fatal("dashboard configuration left", leftovers, err)
	}
	c.request(t, "GET", fmt.Sprintf("/forms/%d/time-rules/upcoming?rule=pool_no_deal&within=3d&occurrence=first", account), "", 200)

	// The installer refuses to grant an inactive directory, so neither retired
	// directory gets a grant from the package. The grants an earlier version
	// made stay, because a package upgrade does not remove them.
	var grants, board, home int
	if err := db.QueryRow(ctx, `select (select count(*) from b_groupperm p join sys_directory d on d.id=p.sys_directory_id
 join xhsky_group g on g.id=p.group_id where d.name='商机看板' and g.name in ('管理员','CRM 销售','CRM 主管') and p.permission=1),
 (select count(*) from b_groupperm p join sys_directory d on d.id=p.sys_directory_id where d.name='商机看板'),
 (select count(*) from b_groupperm p join sys_directory d on d.id=p.sys_directory_id where d.name='CRM 首页')`).Scan(&grants, &board, &home); err != nil || grants != retiredGrants || board != retiredGrants || home != retiredGrants {
		t.Fatal("workspace grants", grants, board, home, err)
	}
	t.Log("workspace package installed: no menu entry, custom pages crm:home and crm:board, their reports and no-deal pool rule")
}

// requestAny is request for responses that are not JSON objects.
func (c *sampleClient) requestAny(t *testing.T, method, path, body string, status int) any {
	t.Helper()
	r := httptest.NewRequest(method, "/api"+path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(c.cookie)
	r.Header.Set("X-XHSKY-CSRF", c.csrf)
	w := httptest.NewRecorder()
	c.app.ServeHTTP(w, r)
	if w.Code != status {
		t.Fatalf("%s %s: HTTP %d, want %d: %s", method, path, w.Code, status, w.Body)
	}
	var result any
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(method, path, err)
	}
	return result
}
