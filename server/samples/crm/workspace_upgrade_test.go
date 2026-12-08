package crm_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"xh-sky/server/internal/app"
	"xh-sky/server/internal/packagebundle"
	"xh-sky/server/internal/store"
)

// upgradeDB copies this run's installed template database (scripts/go-test.sh,
// XHSKY_TEST_TEMPLATE) into a database of its own, so the previous package
// versions can be installed on an empty installation the way the store
// package's migration tests replay upgrades.
func upgradeDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	adminURL, tag := os.Getenv("XHSKY_TEST_ADMIN_URL"), os.Getenv("GO_TEST_DB_TAG")
	if adminURL == "" || tag == "" {
		t.Skip("use scripts/go-test.sh with GO_TEST_DB_TAG to provision the upgrade database")
	}
	name := "xhsky_test_" + tag + "upg"
	if !store.IsTestDatabase(name) {
		t.Fatal("invalid isolated database name", name)
	}
	cfg, err := pgxpool.ParseConfig(adminURL)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Database = "postgres"
	admin, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	// The name carries this run's tag; an interrupted run may have left it behind.
	if _, err = admin.Exec(ctx, "drop database if exists "+name+" with (force)"); err != nil {
		t.Fatal(err)
	}
	if _, err = admin.Exec(ctx, "create database "+name+" template xhsky_test_tpl"+tag); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "drop database if exists "+name+" with (force)"); err != nil {
			t.Error(err)
		}
	})
	cfg.ConnConfig.Database = name
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	return db
}

// previousVersions rebuilds the packages an installed site has before the CRM
// custom pages left the menu: crm version 4 (the subsystem without a url) and
// crm-workspace version 3 (工作空间 / CRM 首页 and 工作空间 / 商机看板 active,
// CRM 首页 marked as the subsystem home, both granted to the three roles). They
// differ from the shipped versions only there.
func readArchive(t *testing.T, name string) packagebundle.Archive {
	t.Helper()
	raw, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	var archive packagebundle.Archive
	if err = json.Unmarshal(raw, &archive); err != nil {
		t.Fatal(err)
	}
	return archive
}

// pack checks the rebuilt manifest and packs it the way the shipped archives are.
func pack(t *testing.T, m packagebundle.Manifest) packagebundle.Archive {
	t.Helper()
	if _, err := m.Plan(); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return packagebundle.Pack(raw)
}

// queryGrant is the manifest item of a query grant of the package's group
// role.<role> on the directory dir.<directory>, as the versions before the
// entries were retired carried them. The shipped package grants no directory.
func queryGrant(role, directory string) packagebundle.Item {
	return packagebundle.Item{Key: "grant." + role + "." + directory, Type: "grant", Phase: packagebundle.Phase("grant"), Source: 1, Policy: "preserve",
		Refs: map[string]string{"group": "role." + role, "directory": "dir." + directory}, Values: map[string]string{"permission": "1"}}
}

func previousVersions(t *testing.T) (crm, workspace packagebundle.Archive) {
	t.Helper()
	crm, workspace = readArchive(t, "crm-v1.json"), readArchive(t, "crm-workspace.json")
	m, err := crm.Open()
	if err != nil {
		t.Fatal(err)
	}
	m.Version = 4
	found := false
	for i := range m.Items {
		if it := &m.Items[i]; it.Key == "crm" {
			delete(it.Values, "url")
			it.Source = 1
			found = true
		}
	}
	if !found {
		t.Fatal("crm package has no subsystem item")
	}
	crm = pack(t, m)
	m, err = workspace.Open()
	if err != nil {
		t.Fatal(err)
	}
	m.Version = 3
	items := make([]packagebundle.Item, 0, len(m.Items)+6)
	for _, it := range m.Items {
		switch it.Key {
		case "dir.home", "dir.board":
			it.Values["isactive"] = "Y"
			if it.Key == "dir.home" {
				it.Values["nav_home"] = "true"
			}
		case "role.admin", "role.sales", "role.manager":
			for _, directory := range []string{"home", "board"} {
				items = append(items, queryGrant(strings.TrimPrefix(it.Key, "role."), directory))
			}
		}
		items = append(items, it)
	}
	if n := len(m.Items); n != len(items)-6 {
		t.Fatal("workspace package grants", n, len(items))
	}
	m.Items = items
	return crm, pack(t, m)
}

// intermediateVersion rebuilds crm-workspace version 4, the version that
// retired CRM 首页 (X1) and still had 工作空间 / 商机看板 active and granted to
// the three roles. It differs from the shipped version only there.
func intermediateVersion(t *testing.T) packagebundle.Archive {
	t.Helper()
	m, err := readArchive(t, "crm-workspace.json").Open()
	if err != nil {
		t.Fatal(err)
	}
	m.Version = 4
	items := make([]packagebundle.Item, 0, len(m.Items)+3)
	for _, it := range m.Items {
		switch it.Key {
		case "dir.board":
			it.Values["isactive"] = "Y"
		case "role.admin", "role.sales", "role.manager":
			items = append(items, queryGrant(strings.TrimPrefix(it.Key, "role."), "board"))
		}
		items = append(items, it)
	}
	if n := len(m.Items); n != len(items)-3 {
		t.Fatal("workspace package grants", n, len(items))
	}
	m.Items = items
	return pack(t, m)
}

// crmNavigation returns the 工作空间 entries of the 客户关系 menu (label and
// table), the home target of its module and the menu entry the home highlights.
// An empty 工作空间 category has no entry, so it is not in the menu.
func crmNavigation(t *testing.T, c *sampleClient) (entries [][2]string, home map[string]any, homeMenu string) {
	t.Helper()
	for _, raw := range c.requestAny(t, "GET", "/menu", "", 200).([]any) {
		if it := raw.(map[string]any); it["subsystem"] == "客户关系" && it["category"] == "工作空间" {
			entries = append(entries, [2]string{fmt.Sprint(it["label"]), fmt.Sprint(it["table"])})
		}
	}
	var nav struct {
		Modules []struct {
			Name string         `json:"config_name"`
			Home map[string]any `json:"home_target"`
			Menu string         `json:"home_menu"`
		}
	}
	raw, err := json.Marshal(c.requestAny(t, "GET", "/b/navigation", "", 200))
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &nav); err != nil {
		t.Fatal(err)
	}
	for _, m := range nav.Modules {
		if m.Name == "客户关系" {
			home, homeMenu = m.Home, m.Menu
		}
	}
	if home == nil {
		t.Fatal("the CRM module has no home target", nav.Modules)
	}
	return entries, home, homeMenu
}

// X1, X2b: a site that installed crm 4 and crm-workspace 3 (工作空间 / CRM 首页
// is the menu entry marked as the subsystem home, 工作空间 / 商机看板 is granted)
// upgrades to crm 5 and crm-workspace 5 on the normal install path, through
// crm-workspace 4. Both menu
// entries are retired (商机看板 is the list menu action on 商机), the
// subsystem's web link opens crm:home, and installing the same versions again
// reports installed=false.
func TestWorkspaceUpgrade(t *testing.T) {
	db := upgradeDB(t)
	ctx := context.Background()
	c := sampleClient{app: app.New(db)}
	body, err := json.Marshal(map[string]string{"username": "admin", "password": os.Getenv("XHSKY_ADMIN_PASSWORD")})
	if err != nil {
		t.Fatal(err)
	}
	user := c.request(t, "POST", "/login", string(body), 200)
	c.csrf = user["csrf"].(string)
	var group, queue int64
	if err = db.QueryRow(ctx, `select id from xhsky_group where name='管理员' and isactive and sys_client_id=(select sys_client_id from xhsky_user where id=$1)`, user["id"]).Scan(&group); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(ctx, "select id from sys_processqueue where name='LOCAL_MESSAGES' and isactive='Y'").Scan(&queue); err != nil {
		t.Fatal(err)
	}
	install := func(key string, archive packagebundle.Archive, want bool) {
		t.Helper()
		payload, err := json.Marshal(map[string]any{"archive": archive, "bindings": map[string]int64{"role.admin": group}})
		if err != nil {
			t.Fatal(err)
		}
		if got := c.request(t, "POST", "/b/packages/install", string(payload), 200)["installed"]; got != want {
			t.Fatalf("%s installed=%v, want %t", key, got, want)
		}
	}
	crm, workspace := previousVersions(t)

	// The site before the change.
	install("crm 4", crm, true)
	install("crm 4 again", crm, false)
	vars := map[string]string{"report_queue": fmt.Sprint(queue), "reviewer": fmt.Sprint(user["id"]), "admin_role": fmt.Sprint(group)}
	var category int64
	if err = db.QueryRow(ctx, "select local_id from xhsky_package_item where package_key='crm' and stable_key='category.analysis'").Scan(&category); err != nil {
		t.Fatal(err)
	}
	vars["analysis_category_id"] = fmt.Sprint(category)
	c.apply(t, "configuration.hurl", vars)
	c.installWorkspaceArchive(t, vars, true, workspace)
	entries, home, homeMenu := crmNavigation(t, &c)
	// The menu names its entries managed:directory:<id>.
	if len(entries) != 2 || entries[0][0] != "CRM 首页" || !strings.HasPrefix(entries[0][1], "managed:directory:") || entries[1][0] != "商机看板" ||
		home["kind"] != "page" || home["page_key"] != "crm:home" || homeMenu != entries[0][1] {
		t.Fatalf("the previous versions must make CRM 首页 the subsystem home menu entry: %v %v %q", entries, home, homeMenu)
	}
	matrixRows := func() (retired, board int) {
		t.Helper()
		for _, raw := range c.request(t, "GET", fmt.Sprintf("/b/groups/%d/permissions", group), "", 200)["rows"].([]any) {
			switch fmt.Sprint(raw.(map[string]any)["label"]) {
			case "CRM 首页":
				retired++
			case "商机看板":
				board++
			}
		}
		return retired, board
	}
	if retired, board := matrixRows(); retired != 1 || board != 1 {
		t.Fatal("permission matrix rows before the upgrade", retired, board)
	}

	// The upgrade, in the documented order. A site that stopped at crm 5 with
	// crm-workspace 4 (CRM 首页 already retired) has 商机看板 as its only entry
	// of the 工作空间 category; version 5 retires it.
	crm, workspace = readArchive(t, "crm-v1.json"), readArchive(t, "crm-workspace.json")
	install("crm 5", crm, true)
	c.installWorkspaceArchive(t, vars, true, intermediateVersion(t))
	entries, home, homeMenu = crmNavigation(t, &c)
	if len(entries) != 1 || entries[0][0] != "商机看板" || !strings.HasPrefix(entries[0][1], "managed:directory:") ||
		home["kind"] != "page" || home["page_key"] != "crm:home" || homeMenu != "" {
		t.Fatalf("crm-workspace 4 must leave 商机看板 as the only workspace entry: %v %v %q", entries, home, homeMenu)
	}
	if retired, board := matrixRows(); retired != 0 || board != 1 {
		t.Fatal("permission matrix rows with crm-workspace 4", retired, board)
	}
	c.installWorkspaceArchive(t, vars, true, workspace)
	install("crm 5 again", crm, false)
	c.installWorkspaceArchive(t, vars, false, workspace)
	checkWorkspace(t, &c, db, 3)
	entries, home, homeMenu = crmNavigation(t, &c)
	if len(entries) != 0 || home["kind"] != "page" || home["page_key"] != "crm:home" || homeMenu != "" {
		t.Fatalf("CRM navigation after the upgrade: %v %v %q", entries, home, homeMenu)
	}
	// The retired directories keep their records and are disabled by the
	// package, which records the disabled values as its own.
	rows, err := db.Query(ctx, `select d.name,d.isactive,coalesce((to_jsonb(d)->>'nav_home')::text,'false'),
 i.applied->>'isactive',coalesce(i.applied->>'nav_home','<none>'),(select count(*) from b_groupperm p where p.sys_directory_id=d.id)
 from sys_directory d join xhsky_package_item i on i.local_id=d.id and i.package_key='crm-workspace' and i.kind='directory'
 where d.name in ('CRM 首页','商机看板') order by d.id`)
	if err != nil {
		t.Fatal(err)
	}
	// name: isactive, nav_home, the package's applied isactive and nav_home,
	// and the grants left on it
	type retiredDirectory struct {
		active, marked, appliedActive, appliedMarked string
		grants                                       int
	}
	retired := map[string]retiredDirectory{}
	for rows.Next() {
		var name string
		var state retiredDirectory
		if err = rows.Scan(&name, &state.active, &state.marked, &state.appliedActive, &state.appliedMarked, &state.grants); err != nil {
			t.Fatal(err)
		}
		retired[name] = state
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	rows.Close()
	for name, want := range map[string]retiredDirectory{
		"CRM 首页": {"N", "false", "N", "false", 3}, "商机看板": {"N", "false", "N", "<none>", 3},
	} {
		if got := retired[name]; got != want {
			t.Fatalf("retired %s directory: %+v, want %+v", name, got, want)
		}
	}
	// Grants are not removed by a package upgrade: the three version 3 made on
	// each directory stay, on directories that are no longer listed or a home.
	// The permission matrix lists active directories only.
	retiredRows, boardRows := matrixRows()
	if retiredRows != 0 || boardRows != 0 {
		t.Fatal("permission matrix rows", retiredRows, boardRows)
	}
	var version int
	if err = db.QueryRow(ctx, `select version from xhsky_package_install where client_id=0 and package_key='crm-workspace'`).Scan(&version); err != nil || version != 5 {
		t.Fatal("workspace package version", version, err)
	}
	for key, archive := range map[string]packagebundle.Archive{"crm": crm, "crm-workspace": workspace} {
		manifest, err := archive.Open()
		if err != nil {
			t.Fatal(err)
		}
		download := c.request(t, "GET", fmt.Sprintf("/b/packages?key=%s&version=%d&published=1&download=1", key, manifest.Version), "", 200)
		if download["sha256"] != archive.SHA256 {
			t.Fatal("published download differs from the distributed archive", key)
		}
	}
	t.Log("crm 4 → 5 and crm-workspace 3 → 4 → 5: CRM 首页 and 商机看板 menu entries retired, subsystem web link crm:home")
}
