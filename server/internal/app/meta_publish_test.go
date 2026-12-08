package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/security"
	"xh-sky/server/internal/store"
	"xh-sky/server/internal/testutil"

	"xh-sky/server/internal/published"
	"xh-sky/server/internal/report"
	"xh-sky/server/internal/system"
)

// publishMetadata is shared by fixtures that intentionally change runtime rules.
// Draft-isolation tests call it only at their explicit publication boundary.
func publishMetadata(t *testing.T, c *apiTest) {
	t.Helper()
	publishTestMetadata(t, c.db)
}
func publishTestMetadata(t *testing.T, db security.DB) {
	t.Helper()
	testutil.PublishMetadata(t, db)
}

func TestMetadataPublicationIsolationAndRestart(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	ctx := context.Background()
	var id int64
	var old string
	if err := c.db.QueryRow(ctx, "select id,description from sys_column where sys_table_id=(select id from sys_table where lower(name)='crm_product_category') and dbname='NAME'").Scan(&id, &old); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, "update sys_column set description=$1 where id=$2", old, id)
		publishMetadata(t, c)
	})
	readLabel := func(a *App) string {
		t.Helper()
		m, err := a.model(ctx, "crm_product_category")
		if err != nil {
			t.Fatal(err)
		}
		return m.field("name").Label
	}
	next := old + "发布测试"
	if _, err := c.db.Exec(ctx, "update sys_column set description=$1 where id=$2", next, id); err != nil {
		t.Fatal(err)
	}
	if got := readLabel(c.app); got != old {
		t.Fatalf("draft leaked: %s", got)
	}
	// A second process/application and a restarted application use the same durable publication.
	if got := readLabel(New(c.db)); got != old {
		t.Fatalf("restart read draft: %s", got)
	}
	var draft map[string]any
	c.json("GET", "/data/sys_column/"+str(id), nil, 200, &draft)
	if draft["description"] != next {
		t.Fatalf("editor cannot read draft: %v", draft["description"])
	}
	c.json("POST", "/b/commands/RELOAD_SCHEMA", map[string]any{"confirmed": true}, 200, nil)
	if got := readLabel(c.app); got != next {
		t.Fatalf("not published: %s", got)
	}
	if got := readLabel(New(c.db)); got != next {
		t.Fatalf("restart missed publication: %s", got)
	}
}

func TestMetadataPublicationErrorsAreAtomic(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	ctx := context.Background()
	var id int64
	var original []byte
	var regex *string
	var originalFilter *string
	if err := c.db.QueryRow(ctx, "select filter from sys_table where lower(name)='crm_product_category'").Scan(&originalFilter); err != nil {
		t.Fatal(err)
	}
	if err := c.db.QueryRow(ctx, "select id,xhsky_source,regexpression from sys_column where sys_table_id=(select id from sys_table where lower(name)='crm_product_category') and dbname='NAME'").
		Scan(&id, &original, &regex); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, "update sys_column set xhsky_source=$1,regexpression=$2 where id=$3", original, regex, id)
		_, _ = c.db.Exec(ctx, "update sys_table set filter=$1 where lower(name)='crm_product_category'", originalFilter)
		publishMetadata(t, c)
	})
	before, err := published.Current(ctx, c.db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.db.Exec(ctx,
		"update sys_column set xhsky_source=jsonb_set(xhsky_source,'{reference_table}','999999999'),regexpression='[' where id=$1", id); err != nil {
		t.Fatal(err)
	}
	execSQL(t, c, "update sys_table set filter='CRM_PRODUCT_CATEGORY.CX6_MISSING_COLUMN = 1' where lower(name)='crm_product_category'")
	response := c.send("POST", "/b/commands/RELOAD_SCHEMA", map[string]any{"confirmed": true})
	if response.Code != 422 {
		t.Fatalf("%d %s", response.Code, response.Body.String())
	}
	var result struct {
		Errors []published.Issue `json:"errors"`
	}
	if err = json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Errors) < 3 || !strings.Contains(response.Body.String(), "过滤条件不能编译") {
		t.Fatalf("need individual errors: %s", response.Body.String())
	}
	after, err := published.Current(ctx, c.db)
	if err != nil || before.Version != after.Version {
		t.Fatalf("publication changed: %v %v", after, err)
	}
	c.json("GET", "/meta/crm_product_category", nil, 200, nil)
	c.json("GET", "/data/sys_column/"+str(id), nil, 200, nil)
	// Startup reads a valid publication even while the draft is invalid.
	req := httptest.NewRequest(http.MethodGet, "/api/meta/crm_product_category", nil)
	req.AddCookie(c.cookie)
	out := httptest.NewRecorder()
	New(c.db).ServeHTTP(out, req)
	if out.Code != 200 {
		t.Fatal(out.Body.String())
	}
}

func TestLiveWorkerSettings(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	ctx := context.Background()
	var id int64
	var old string
	if err := c.db.QueryRow(ctx, "select id,value from sys_param where name='jobs.poll_ms' and sys_client_id=1 limit 1").Scan(&id, &old); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, "update sys_param set value=$1 where id=$2", old, id)
		publishMetadata(t, c)
	})
	worker := system.NewService(c.db)
	before, err := worker.LoadWorkerSettings(ctx, "cx6-worker")
	if err != nil {
		t.Fatal(err)
	}
	next := time.Duration(37) * time.Millisecond
	if before == next {
		next = 41 * time.Millisecond
	}
	if _, err = c.db.Exec(ctx, "update sys_param set value=$1 where id=$2", str(next.Milliseconds()), id); err != nil {
		t.Fatal(err)
	}
	got, err := worker.LoadWorkerSettings(ctx, "cx6-worker")
	if err != nil || got != next {
		t.Fatalf("worker missed live parameter: %v %v", got, err)
	}
	publishMetadata(t, c)
	got, err = worker.LoadWorkerSettings(ctx, "cx6-worker")
	if err != nil || got != next {
		t.Fatalf("worker stale: %v %v", got, err)
	}
}

// Existing integration fixtures opt into the explicit reload step here before
// exercising their runtime assertion. Publication-isolation cases disable it.
var fixturePublicationMu sync.Mutex

func publishFixtureChanges(t *testing.T, c *apiTest) {
	t.Helper()
	fixturePublicationMu.Lock()
	defer fixturePublicationMu.Unlock()
	fingerprint, err := published.Fingerprint(context.Background(), c.db)
	if err != nil {
		t.Fatal(err)
	}
	if fingerprint == c.metadataFingerprint {
		return
	}
	status, err := published.Inspect(context.Background(), c.db)
	if err != nil {
		t.Fatal(err)
	}
	if status.Count > 0 {
		publishMetadata(t, c)
	}
	c.metadataFingerprint = fingerprint
}

func TestMetadataDeploymentPublishesAndRejectsBadDraft(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	ctx := context.Background()
	var id int64
	var old string
	if err := c.db.QueryRow(ctx, "select id,description from sys_column where sys_table_id=(select id from sys_table where lower(name)='crm_product_category') and dbname='NAME'").Scan(&id, &old); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, "update sys_column set description=$1,regexpression=null where id=$2", old, id)
		publishMetadata(t, c)
	})
	cwd, _ := os.Getwd()
	if err := os.Chdir("../.."); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(cwd)
	before, _ := published.Current(ctx, c.db)
	if _, err := c.db.Exec(ctx, "update sys_column set description=$1 where id=$2", old+"migrate", id); err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(ctx, c.db); err != nil {
		t.Fatal(err)
	}
	after, _ := published.Current(ctx, c.db)
	if after.Version <= before.Version {
		t.Fatal("deployment did not publish")
	}
	if _, err := c.db.Exec(ctx, "update sys_column set regexpression='[' where id=$1", id); err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(ctx, c.db); err == nil {
		t.Fatal("deployment accepted invalid draft")
	}
	retained, _ := published.Current(ctx, c.db)
	if retained.Version != after.Version {
		t.Fatal("failed deployment switched publication")
	}
	if _, err := c.db.Exec(ctx, "update sys_column set regexpression=null where id=$1", id); err != nil {
		t.Fatal(err)
	}
}

func TestMetadataDeletedDraftKeepsPublishedSequence(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	ctx := context.Background()
	var id int64
	if err := c.db.QueryRow(ctx, `insert into sys_sequence(name,currentnext,cycletype,vformat,isactive,sys_client_id,sys_org_id)
 values('CX6_sequence',40,'N','{next}','Y',1,1) returning id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, "delete from b_sequence_request where sequence_id=$1", id)
		_, _ = c.db.Exec(ctx, "delete from sys_sequence where id=$1", id)
		publishMetadata(t, c)
	})
	publishMetadata(t, c)
	if _, err := c.db.Exec(ctx, "delete from sys_sequence where id=$1", id); err != nil {
		t.Fatal(err)
	}
	value, err := catalog.AllocateNumber(ctx, c.db, id, "cx6-after-draft-delete", time.Now())
	if err != nil || value != "41" {
		t.Fatalf("published sequence disappeared: %s %v", value, err)
	}
	publishMetadata(t, c)
	if _, err = catalog.AllocateNumber(ctx, c.db, id, "cx6-after-publish-delete", time.Now()); err == nil {
		t.Fatal("deleted publication still allocates")
	}
}

func TestMetadataPublicationMenuPermissionsAndSharedViews(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	ctx := context.Background()
	var subsystem, directory int64
	var oldName string
	var permission *int64
	if err := c.db.QueryRow(ctx, `select s.id,s.name,t.sys_directory_id from sys_table t
 join sys_tablecategory cat on cat.id=t.sys_tablecategory_id join sys_subsystem s on s.id=cat.sys_subsystem_id
 where lower(t.name)='crm_product_category'`).Scan(&subsystem, &oldName, &directory); err != nil {
		t.Fatal(err)
	}
	if err := c.db.QueryRow(ctx, "select (select permission from b_groupperm where group_id=1 and sys_directory_id=$1)", directory).Scan(&permission); err != nil {
		t.Fatal(err)
	}
	var shared int64
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, "update sys_subsystem set name=$1 where id=$2", oldName, subsystem)
		if permission == nil {
			_, _ = c.db.Exec(ctx, "delete from b_groupperm where group_id=1 and sys_directory_id=$1", directory)
		} else {
			_, _ = c.db.Exec(ctx, "update b_groupperm set permission=$1 where group_id=1 and sys_directory_id=$2", *permission, directory)
		}
		_, _ = c.db.Exec(ctx, "delete from xhsky_user_view where id=$1", -shared)
		publishMetadata(t, c)
	})
	menu := func() string {
		r := c.send("GET", "/menu", nil)
		if r.Code != 200 {
			t.Fatal(r.Body.String())
		}
		return r.Body.String()
	}
	before := menu()
	const next = "CX6发布菜单"
	execSQL(t, c, "update sys_subsystem set name=$1 where id=$2", next, subsystem)
	execSQL(t, c, `insert into b_groupperm(group_id,sys_directory_id,permission) values(1,$1,0)
 on conflict(group_id,sys_directory_id) do update set permission=0`, directory)
	var created map[string]any
	c.json("POST", "/views/sys_dw_tools", map[string]any{"view": map[string]any{
		"name": "CX6共享视图", "shared": true, "selections": []map[string]string{{"c": "SYS_DW_TOOLS.NAME", "d": "名称", "key": "name"}},
		"conditions": []any{}, "orders": []any{},
	}}, 200, &created)
	shared = number(created["id"])
	readView := func() bool {
		var model Model
		c.json("GET", "/meta/sys_dw_tools", nil, 200, &model)
		for _, l := range model.Layouts {
			if l.ID == shared {
				return true
			}
		}
		return false
	}
	if menu() == before || strings.Contains(menu(), next) || !readView() {
		t.Fatal("permissions/shared views must be live while subsystem structure stays published")
	}
	c.json("GET", "/meta/crm_product_category", nil, 403, nil)
	c.json("POST", "/b/commands/RELOAD_SCHEMA", map[string]any{"confirmed": true}, 200, nil)
	if !strings.Contains(menu(), next) || !readView() {
		t.Fatal("published menu or shared view is missing")
	}
	c.json("GET", "/meta/crm_product_category", nil, 403, nil)
}

func TestMetadataPublicationReportDefinitions(t *testing.T) {
	c, id, definition := reportFixture(t)
	path := "/e/config/templates/" + id
	c.json("PUT", path+"/definition", reportValidDefinition(definition), 200, nil)
	query := c.create("re_query", map[string]any{"name": "CX6查询", "re_cxtab_id": id, "is_share": "N"})
	queryPath := "/e/queries/" + query
	var before, queryBefore report.DefinitionView
	c.json("GET", path+"/definition?published=1", nil, 200, &before)
	c.json("GET", queryPath+"/definition?published=1", nil, 200, &queryBefore)
	c.manualPublication = true
	c.json("PATCH", "/data/re_v_cxtab/"+id, map[string]any{"name": "CX6报表草稿"}, 200, nil)
	c.json("PATCH", "/data/re_query/"+query, map[string]any{"name": "CX6查询草稿"}, 200, nil)
	for _, test := range []struct {
		path   string
		before report.DefinitionView
	}{{path, before}, {queryPath, queryBefore}} {
		var draft, runtime report.DefinitionView
		c.json("GET", test.path+"/definition", nil, 200, &draft)
		c.json("GET", test.path+"/definition?published=1", nil, 200, &runtime)
		if draft.Name == test.before.Name || runtime.Name != test.before.Name || runtime.Revision != test.before.Revision {
			t.Fatalf("report draft leaked: before=%+v draft=%+v runtime=%+v", test.before, draft, runtime)
		}
		c.json("POST", test.path+"/run", report.RunInput{Revision: runtime.Revision}, 200, nil)
	}
	c.json("POST", "/b/commands/RELOAD_SCHEMA", map[string]any{"confirmed": true}, 200, nil)
	c.json("GET", path+"/definition?published=1", nil, 200, &definition)
	if definition.Name != "CX6报表草稿" {
		t.Fatal("published report definition not refreshed")
	}
}

// A new form requires physical storage before the publication may advance.
func TestMetadataPublicationRejectsUnregisteredDraftTable(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	ctx := context.Background()
	const tableID, columnID = int64(990001), int64(990002)
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, "delete from sys_column where id=$1", columnID)
		_, _ = c.db.Exec(ctx, "delete from sys_table where id=$1", tableID)
		publishMetadata(t, c)
	})
	if _, err := c.db.Exec(ctx, `insert into sys_table select (jsonb_populate_record(null::sys_table,
 to_jsonb(t) || jsonb_build_object('id',$1::bigint,'name','T_CX6_PENDING_DRAFT','description','CX6 pending draft',
 'realtable_id',null,'pk_column_id',null,'ak_column_id',null,'dk_column_id',null,'parent_column_id',null,'summary_column_id',null))).*
 from sys_table t where lower(name)='crm_product_category'`, tableID); err != nil {
		t.Fatal(err)
	}
	if _, err := c.db.Exec(ctx, `insert into sys_column select (jsonb_populate_record(null::sys_column,
 to_jsonb(c) || jsonb_build_object('id',$1::bigint,'sys_table_id',$2::bigint,'dbname','(T_CX6_PENDING_DRAFT.ID+100)',
 'xhsky_source','{}'::jsonb,'ref_column_id',null,'sys_limitvalue_group_id',null))).*
 from sys_column c where sys_table_id=(select id from sys_table where lower(name)='crm_product_category') and dbname='NAME'`, columnID, tableID); err != nil {
		t.Fatal(err)
	}
	before, err := published.Current(ctx, c.db)
	if err != nil {
		t.Fatal(err)
	}
	response := c.send("POST", "/b/commands/RELOAD_SCHEMA", map[string]any{"confirmed": true})
	if response.Code != 422 || !strings.Contains(response.Body.String(), "t_cx6_pending_draft") || !strings.Contains(response.Body.String(),
		"请先在表SQL页签生成并执行创建语句") {
		t.Fatalf("missing table: %d %s", response.Code, response.Body.String())
	}
	direct := c.send("POST", "/b/publish", nil)
	if direct.Code != 422 {
		t.Fatalf("direct publish: %d %s", direct.Code, direct.Body.String())
	}
	var count int
	if err := c.db.QueryRow(ctx, `select count(*) from b_audit where details->'parameters'->'validation_errors' @>
		'[{"table":"t_cx6_pending_draft","field":"name","reason":"物理表或视图不存在，请先在表SQL页签生成并执行创建语句"}]'`).Scan(&count); err != nil || count < 2 {
		t.Fatalf("missing publication audit: %v", err)
	}
	after, err := published.Current(ctx, c.db)
	if err != nil || after.Version != before.Version {
		t.Fatalf("rejected publication changed version: %v %v", after, err)
	}
}
