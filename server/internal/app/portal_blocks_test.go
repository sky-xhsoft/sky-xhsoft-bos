package app

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"xh-sky/server/internal/listops"
)

// X3: a portal made of blocks. Blocks are ordinary configuration edited through
// the generic object page; reading the portal applies the reader's personal
// layout and never returns the rows of a list block the reader may not read.
func TestPortalBlocks(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	ctx := context.Background()
	publish := func() {
		t.Helper()
		c.json("POST", "/b/publish", map[string]any{}, 200, nil)
	}
	t.Cleanup(func() {
		execSQL(t, c, "delete from sys_announcement where title='X3-block-source'")
		publish()
	})
	// JSONB columns travel as text through the generic object API.
	sizes := `{"widths":[6,12],"heights":["compact","standard","tall"]}`
	// The list block reads the published-announcement view (migration 1068): a
	// form that is not one of the configuration forms every portal reader needs.
	var source string
	if err := c.db.QueryRow(ctx, `insert into sys_announcement(sys_client_id,title,body,status,publish_at)
values (1,'X3-block-source','正文','published',now()) returning id::text`).Scan(&source); err != nil {
		t.Fatal(err)
	}
	data := c.create("sys_listdataconf", map[string]any{
		"name": "X3-block-data", "sys_table_id": 190740, "mainurl": "/object?table=sys_v_announcement&id=@ID@",
		"maintarget": "_self", "columnmasks": "8", "filter": "SYS_V_ANNOUNCEMENT.TITLE='X3-block-source'",
	})
	ui := c.create("sys_listuiconf", map[string]any{"name": "X3-block-ui", "liststyle": "TABLE",
		"columncount": 1, "pagesize": 10, "morestyle": "NONE"})
	// A portal made of blocks names no list configuration of its own.
	portal := c.create("sys_portal", map[string]any{"name": "X3-blocks", "title": "X3 区块门户"})
	block := func(values map[string]any) string {
		values["portal_id"] = portal
		return c.create("sys_portal_block", values)
	}
	base := map[string]any{"order_no": 10, "row_limit": 5, "default_width": 12, "default_height": "standard",
		"allowed_sizes": sizes, "isactive": "Y"}
	listValues := map[string]any{"block_key": "items", "title": "条目", "kind": "list", "order_no": 20,
		"default_width": 6, "default_height": "compact", "dataconf_id": data, "listuiconf_id": ui}
	for key, value := range base {
		if _, set := listValues[key]; !set {
			listValues[key] = value
		}
	}
	items := block(listValues)
	inboxValues := map[string]any{"block_key": "inbox", "title": "待办", "kind": "component", "component_key": "bogus"}
	for key, value := range base {
		inboxValues[key] = value
	}
	inbox := block(inboxValues)
	var rejected struct{ Errors []struct{ Reason string } }
	c.json("POST", "/b/publish", map[string]any{}, 422, &rejected)
	if len(rejected.Errors) != 1 || !strings.Contains(rejected.Errors[0].Reason, "组件键未在组件注册表登记") {
		t.Fatalf("unregistered component published: %+v", rejected)
	}
	c.json("PATCH", "/data/sys_portal_block/"+inbox, map[string]any{"component_key": "inbox"}, 200, nil)
	publish()
	path := "/a/portal/" + portal
	read := func(client *apiTest) listops.PortalResult {
		t.Helper()
		var result listops.PortalResult
		client.json("GET", path, nil, 200, &result)
		return result
	}
	keys := func(result listops.PortalResult) string {
		out := make([]string, 0, len(result.Blocks))
		for _, b := range result.Blocks {
			out = append(out, fmt.Sprintf("%s:%s:%d:%s", b.Key, b.Kind, b.Width, b.Height))
		}
		return strings.Join(out, " ")
	}
	result := read(c)
	if result.Title != "X3 区块门户" || keys(result) != "inbox:component:12:standard items:list:6:compact" ||
		result.Layout != nil || len(result.Catalog) != 2 || result.Total != 0 || len(result.Rows) != 0 {
		t.Fatalf("default block page: %s layout=%v catalog=%d", keys(result), result.Layout, len(result.Catalog))
	}
	notice := result.Blocks[1]
	// The tenant column scopes every row and is never a portal column.
	if notice.List == nil || notice.List.Table != "sys_v_announcement" || notice.List.Total != 1 || len(notice.List.Rows) != 1 ||
		notice.List.Rows[0].ID != source || notice.List.Title != "条目" || notice.List.PageSize != 5 ||
		len(notice.List.Columns) != 3 || notice.List.Columns[0].Key != "title" ||
		// The block's fixed filter is applied, not handed out.
		notice.List.Data["filter"] != nil || notice.List.Data["mainurl"] == "" ||
		notice.List.ObjectUI["cols"] != nil || result.Blocks[0].List != nil || result.Blocks[0].Component != "inbox" {
		t.Fatalf("list block: %+v", notice.List)
	}
	var choices struct {
		Rows []struct {
			ID    int64
			Title string
		}
	}
	c.json("GET", "/a/portal", nil, 200, &choices)
	if !slices.ContainsFunc(choices.Rows, func(row struct {
		ID    int64
		Title string
	}) bool {
		return fmt.Sprint(row.ID) == portal && row.Title == "X3 区块门户"
	}) {
		t.Fatalf("block portal missing from the portal choices: %v", choices)
	}

	// Personal layout: order, sizes and visibility, saved on sys_portal_layout.
	layout := []portalComponent{{Key: "items", Width: 12, Height: "tall", Visible: true},
		{Key: "inbox", Width: 6, Height: "compact", Visible: true}}
	c.json("PUT", path+"/layout", map[string]any{"components": layout, "previous": nil}, 200, nil)
	result = read(c)
	if keys(result) != "items:list:12:tall inbox:component:6:compact" || len(result.Layout) != 2 ||
		result.Layout[0].Key != "items" || result.Layout[0].Width != 12 || result.Layout[0].Height != "tall" {
		t.Fatalf("saved layout not applied: %s %v", keys(result), result.Layout)
	}
	for _, tc := range []struct {
		name   string
		update func([]portalComponent) []portalComponent
	}{
		{"unknown block", func(l []portalComponent) []portalComponent {
			return append(l, portalComponent{Key: "recent", Width: 6, Visible: true})
		}},
		{"width not offered", func(l []portalComponent) []portalComponent { l[0].Width = 7; return l }},
		{"height not offered", func(l []portalComponent) []portalComponent { l[0].Height = "compact"; l[1].Height = "huge"; return l }},
	} {
		c.json("PUT", path+"/layout", map[string]any{"components": tc.update(slices.Clone(layout)), "previous": result.Layout}, 422, nil)
	}
	// A stale copy of the saved layout is refused; the stored one is kept.
	stale := slices.Clone(layout)
	stale[0].Height = "standard"
	c.json("PUT", path+"/layout", map[string]any{"components": []portalComponent{{Key: "inbox", Width: 12, Visible: true}}, "previous": stale}, 409, nil)
	if keys(read(c)) != "items:list:12:tall inbox:component:6:compact" {
		t.Fatal("stale save changed the layout")
	}
	hidden := []portalComponent{{Key: "inbox", Width: 6, Height: "compact", Visible: true},
		{Key: "items", Width: 12, Height: "tall", Visible: false}}
	c.json("PUT", path+"/layout", map[string]any{"components": hidden, "previous": read(c).Layout}, 200, nil)
	result = read(c)
	if keys(result) != "inbox:component:6:compact" || len(result.Catalog) != 2 {
		t.Fatalf("hidden block shown: %s", keys(result))
	}
	// A block added to the portal after the reader saved a layout still shows.
	c.json("PATCH", "/data/sys_portal_block/"+items, map[string]any{"block_key": "later"}, 200, nil)
	publish()
	if got := keys(read(c)); got != "inbox:component:6:compact later:list:6:compact" {
		t.Fatalf("a block unknown to the saved layout is appended: %s", got)
	}
	c.json("DELETE", path+"/layout", map[string]any{"previous": read(c).Layout}, 200, nil)
	result = read(c)
	if result.Layout != nil || keys(result) != "inbox:component:12:standard later:list:6:compact" {
		t.Fatalf("reset did not restore the configured layout: %s %v", keys(result), result.Layout)
	}
	var left int
	if err := c.db.QueryRow(ctx, "select count(*) from sys_portal_layout where portal_id=$1", portal).Scan(&left); err != nil || left != 0 {
		t.Fatalf("personal layout rows left: %d %v", left, err)
	}

	// A reader who may open the portal (its record is all a portal of blocks
	// requires) but not the source form of a list block, gets that block
	// without any of its rows. Configurations are not among the reader's grants.
	reader := limitedReader(t, c, 9450831, 150220)
	view := read(&reader)
	if keys(view) != "inbox:component:12:standard later:list:6:compact" || view.Blocks[1].Available ||
		view.Blocks[1].List != nil || view.Catalog[1].Available || !view.Catalog[0].Available {
		t.Fatalf("unreadable list block leaked: %s", keys(view))
	}
	// A hidden block is saved as a hidden entry; an entry missing from the
	// saved layout would be a block the reader never saved, and would show.
	reader.json("PUT", path+"/layout", map[string]any{"components": []portalComponent{
		{Key: "inbox", Width: 6, Height: "compact", Visible: true},
		{Key: "later", Width: 12, Height: "tall", Visible: false}}, "previous": nil}, 200, nil)
	if got := keys(read(&reader)); got != "inbox:component:6:compact" {
		t.Fatalf("reader layout: %s", got)
	}
	// The reader's layout does not touch the administrator's.
	if got := keys(read(c)); got != "inbox:component:12:standard later:list:6:compact" {
		t.Fatalf("reader layout changed another reader's page: %s", got)
	}
}

// limitedReader signs in a user of the system client whose only group holds a
// read grant on the given directories.
func limitedReader(t *testing.T, c *apiTest, id int64, directories ...int64) apiTest {
	t.Helper()
	t.Cleanup(func() {
		execSQL(t, c, "delete from sys_portal_layout where user_id=$1", id)
		execSQL(t, c, "delete from xhsky_session where user_id=$1", id)
		execSQL(t, c, "delete from b_groupperm where group_id=$1", id)
		execSQL(t, c, "delete from xhsky_group_user where user_id=$1", id)
		execSQL(t, c, "delete from xhsky_group where id=$1", id)
		execSQL(t, c, "delete from xhsky_user where id=$1", id)
	})
	execSQL(t, c, `insert into xhsky_user(id,username,password_hash,display_name,sys_client_id)
values($1,$2,'unused','区块读者',1)`, id, fmt.Sprintf("x3-reader-%d", id))
	execSQL(t, c, "insert into xhsky_group(id,name,sys_client_id) values($1,$2,1)", id, fmt.Sprintf("X3 读者 %d", id))
	execSQL(t, c, "insert into xhsky_group_user(user_id,group_id) values($1,$1)", id)
	for _, directory := range directories {
		execSQL(t, c, "insert into b_groupperm(group_id,sys_directory_id,permission) values($1,$2,1)", id, directory)
	}
	token := random()
	execSQL(t, c, "insert into xhsky_session(token_hash,user_id,csrf,expires_at) values($1,$2,'x3-reader',now()+interval '1 hour')", hash(token), id)
	reader := *c
	reader.cookie = &http.Cookie{Name: "xhsky_session", Value: token}
	reader.csrf = "x3-reader"
	return reader
}

// X3: the work home is the navigation address of system parameter
// portal.home_target (migration 1068), and the work home portal holds the five
// former home components.
func TestWorkHomePortal(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	publish := func() {
		t.Helper()
		c.json("POST", "/b/publish", map[string]any{}, 200, nil)
	}
	t.Cleanup(func() {
		execSQL(t, c, "delete from sys_portal_layout where portal_id=190752")
		execSQL(t, c, "delete from sys_announcement where title like 'X3-%'")
		execSQL(t, c, "update sys_param set isactive='Y',value='page:portal?portalId=190752' where id=190760")
		publish()
	})
	execSQL(t, c, `insert into sys_announcement(sys_client_id,title,body,status,publish_at,expire_at)
values (1,'X3-now','当前正文','published',now(),now()+interval '1 hour'),
 (1,'X3-previous','以前正文','published',now()-interval '1 hour',null),
 (1,'X3-open','未设时间','published',null,null),
 (1,'X3-future','','published',now()+interval '1 day',null),
 (1,'X3-expired','','published',now()-interval '1 day',now()),
 (1,'X3-draft','','draft',now(),null),
 (992,'X3-other','','published',now(),null)`)
	publish()
	keys := func(result listops.PortalResult) string {
		out := make([]string, 0, len(result.Blocks))
		for _, b := range result.Blocks {
			out = append(out, fmt.Sprintf("%s:%s:%d:%s:%d", b.Key, b.Kind, b.Width, b.Height, b.RowLimit))
		}
		return strings.Join(out, " ")
	}
	var result listops.PortalResult
	c.json("GET", "/a/portal/190752", nil, 200, &result)
	if result.Title != "工作首页" || keys(result) !=
		"inbox:component:12:standard:10 favorites:component:6:compact:100 exports:component:6:compact:5 notice:list:6:standard:5" ||
		len(result.Catalog) != 4 {
		t.Fatalf("work home blocks: %s catalog=%d", keys(result), len(result.Catalog))
	}
	notice := result.Blocks[3]
	titles := []string{}
	for _, row := range notice.List.Rows {
		titles = append(titles, fmt.Sprint(row.Values["title"]))
		// The block shows the configured columns only: title, body, publish time.
		if _, shown := row.Values["publish_at"]; row.Values["body"] == "" || !shown || row.Values["status"] != nil ||
			row.Values["expire_at"] != nil {
			t.Fatalf("announcement row: %v", row.Values)
		}
	}
	// newest first; a null publish time last; future, expired, draft and the
	// announcements of other tenants are not in the view.
	if notice.List.Table != "sys_v_announcement" || !slices.Equal(titles, []string{"X3-now", "X3-previous", "X3-open"}) ||
		notice.List.Total != 3 || len(notice.List.Columns) != 3 || notice.List.ID != "" {
		t.Fatalf("announcement block: %v %v", titles, notice.List)
	}
	var navigation struct {
		Home *navigationTarget `json:"home"`
	}
	c.json("GET", "/b/navigation", nil, 200, &navigation)
	if navigation.Home == nil || navigation.Home.Kind != "page" || navigation.Home.PageKey != "page:portal" ||
		navigation.Home.Table != "page:portal" || fmt.Sprint(navigation.Home.Props["portalId"]) != "190752" {
		t.Fatalf("work home target: %+v", navigation.Home)
	}
	for _, value := range []string{"", "page:portal?portalId=99999999", "page:portal?portalId=x", "page:portal",
		"portal:99999999", "page:managed?table=sys_table", "https://example.invalid/", "table:no_such_form"} {
		execSQL(t, c, "update sys_param set value=$1 where id=190760", value)
		navigation.Home = nil
		c.json("GET", "/b/navigation", nil, 200, &navigation)
		if navigation.Home != nil {
			t.Fatalf("address %q opened a work home: %+v", value, navigation.Home)
		}
	}
	execSQL(t, c, "update sys_param set value='page:portal?portalId=190752',isactive='N' where id=190760")
	navigation.Home = nil
	c.json("GET", "/b/navigation", nil, 200, &navigation)
	if navigation.Home != nil {
		t.Fatal("a disabled parameter still names the work home")
	}
	execSQL(t, c, "update sys_param set isactive='Y' where id=190760")
	// A reader without access to the portal gets no work home.
	reader := limitedReader(t, c, 9450832)
	reader.json("GET", "/b/navigation", nil, 200, &navigation)
	if navigation.Home != nil {
		t.Fatalf("reader without portal access got a work home: %+v", navigation.Home)
	}
	// The published-announcement view is granted on its own directory (190741;
	// migration 1068 copies the grants of 系统公告 once). A reader of the portal
	// without that grant gets the announcement block without rows...
	announce := limitedReader(t, c, 9450833, 150220)
	// Each read decodes into a fresh value: decoding into a used struct would
	// keep fields the response omits.
	home := func(client *apiTest) listops.PortalResult {
		t.Helper()
		var page listops.PortalResult
		client.json("GET", "/a/portal/190752", nil, 200, &page)
		return page
	}
	result = home(&announce)
	if result.Blocks[3].Available || result.Blocks[3].List != nil || !result.Blocks[0].Available {
		t.Fatalf("unreadable announcement block leaked: %+v", result.Blocks[3])
	}
	if raw := announce.send("GET", "/a/portal/190752", nil).Body.String(); strings.Contains(raw, `"list":`) ||
		strings.Contains(raw, "X3-now") || strings.Contains(raw, "sys_v_announcement") {
		t.Fatalf("unreadable announcement block leaked data: %s", raw)
	}
	navigation.Home = nil
	announce.json("GET", "/b/navigation", nil, 200, &navigation)
	if navigation.Home == nil || fmt.Sprint(navigation.Home.Props["portalId"]) != "190752" {
		t.Fatalf("reader of the portal got no work home target: %+v", navigation.Home)
	}
	// ...and a reader holding that grant sees it, holding only the reader's
	// tenant. (Grants are read when the reader first asks, so this is a second
	// reader rather than a later grant.)
	granted := limitedReader(t, c, 9450834, 150220, 190741)
	result = home(&granted)
	if result.Blocks[3].List == nil {
		t.Fatalf("granted announcement block is unreadable: %+v", result.Blocks[3])
	}
	titles = nil
	for _, row := range result.Blocks[3].List.Rows {
		titles = append(titles, fmt.Sprint(row.Values["title"]))
	}
	if !result.Blocks[3].Available || !slices.Equal(titles, []string{"X3-now", "X3-previous", "X3-open"}) {
		t.Fatalf("announcement reader: available=%v %v", result.Blocks[3].Available, titles)
	}
}
