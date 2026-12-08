package crm_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"xh-sky/server/internal/app"
	"xh-sky/server/internal/packagebundle"
	"xh-sky/server/internal/store"
)

// boardDB copies this run's installed template database (scripts/go-test.sh,
// XHSKY_TEST_TEMPLATE) into a database of its own, so the sample can be
// installed on an empty installation independently of the other tests.
func boardDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	adminURL, tag := os.Getenv("XHSKY_TEST_ADMIN_URL"), os.Getenv("GO_TEST_DB_TAG")
	if adminURL == "" || tag == "" {
		t.Skip("use scripts/go-test.sh with GO_TEST_DB_TAG to provision the board action database")
	}
	name := "xhsky_test_" + tag + "brd"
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
		if _, err = admin.Exec(context.Background(), "drop database if exists "+name+" with (force)"); err != nil {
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

// checkBoardAction verifies the 商机看板 entry of the opportunity list (X2a):
// the url action CRM_OPPORTUNITY_BOARD, a list menu item that opens the page
// crm:board for crm_opportunity and needs no selected row. It returns the
// action's ID.
func checkBoardAction(t *testing.T, c *sampleClient) int64 {
	t.Helper()
	raw, err := json.Marshal(c.requestAny(t, "GET", "/b/actions/crm_opportunity", "", 200))
	if err != nil {
		t.Fatal(err)
	}
	var actions []struct {
		ID        int64  `json:"id"`
		Name      string `json:"name"`
		Label     string `json:"label"`
		Placement string `json:"placement"`
		Type      string `json:"type"`
		Enabled   bool   `json:"enabled"`
		ReadOnly  bool   `json:"read_only"`
		Reason    string `json:"reason"`
	}
	if err = json.Unmarshal(raw, &actions); err != nil {
		t.Fatal(err)
	}
	found := []int64{}
	for _, a := range actions {
		if a.Label != "商机看板" {
			continue
		}
		if a.Name != "CRM_OPPORTUNITY_BOARD" || a.Placement != "listmenuitem" || a.Type != "url" || !a.Enabled || !a.ReadOnly || a.Reason != "" {
			t.Fatalf("board action: %+v", a)
		}
		found = append(found, a.ID)
	}
	if len(found) != 1 {
		t.Fatalf("the opportunity list must offer one 商机看板 action: %v", found)
	}
	effect := c.request(t, "POST", fmt.Sprintf("/b/actions/crm_opportunity/%d/execute", found[0]),
		fmt.Sprintf(`{"ids":[],"request_key":"board-action-sample-%d","confirmed":true}`, found[0]), 200)
	if target := `{"kind":"page","page_key":"crm:board","props":{"table":"crm_opportunity"}}`; effect["code"] != json.Number("12") || effect["target"] != target {
		t.Fatalf("board action effect: %v", effect)
	}
	return found[0]
}

// X2a: a fresh installation gets 商机看板 as a list menu action on 商机 from
// configuration.hurl. An instance configured before the action was added
// (the former configuration.hurl) gets it from opportunity-board.hurl.
func TestBoardAction(t *testing.T) {
	db := boardDB(t)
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
	raw, err := os.ReadFile("crm-v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var archive packagebundle.Archive
	if err = json.Unmarshal(raw, &archive); err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(map[string]any{"archive": archive, "bindings": map[string]int64{"role.admin": group}})
	if err != nil {
		t.Fatal(err)
	}
	if got := c.request(t, "POST", "/b/packages/install", string(payload), 200)["installed"]; got != true {
		t.Fatalf("crm installed=%v", got)
	}
	vars := map[string]string{"report_queue": fmt.Sprint(queue), "reviewer": fmt.Sprint(user["id"]), "admin_role": fmt.Sprint(group)}
	var category int64
	if err = db.QueryRow(ctx, "select local_id from xhsky_package_item where package_key='crm' and stable_key='category.analysis'").Scan(&category); err != nil {
		t.Fatal(err)
	}
	vars["analysis_category_id"] = fmt.Sprint(category)
	c.apply(t, "configuration.hurl", vars)
	// The workspace package publishes the configuration made before it.
	c.installWorkspace(t, vars, true)
	action := checkBoardAction(t, &c)

	// The state of an instance configured before the action existed: no
	// CRM_OPPORTUNITY_BOARD. The incremental file adds it.
	if _, err = db.Exec(ctx, "delete from sys_action where id=$1", action); err != nil {
		t.Fatal(err)
	}
	c.request(t, "POST", "/b/publish", "{}", 200)
	if n := c.apply(t, "opportunity-board.hurl", map[string]string{}); n != 2 {
		t.Fatal("opportunity-board.hurl requests", n)
	}
	c.request(t, "POST", "/b/publish", "{}", 200)
	if again := checkBoardAction(t, &c); again == action {
		t.Fatal("the incremental file did not create the action", again)
	}
	t.Log("商机看板 is the list menu action CRM_OPPORTUNITY_BOARD on 商机, opening crm:board?table=crm_opportunity")
}
