package app

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

func sameJSON(t *testing.T, got, want any) {
	t.Helper()
	a, _ := json.Marshal(got)
	b, _ := json.Marshal(want)
	if string(a) != string(b) {
		t.Fatalf("result differs\ngot %s\nwant %s", a, b)
	}
}
func TestQ3cScreensMatchSingleReads(t *testing.T) {
	c := newAPITest(t)
	for _, table := range []string{"crm_contact", "q4_test_fields", "sys_table", "sys_column", "sys_param"} {
		var screen map[string]any
		c.json("GET", "/data/"+table+"?screen=1&subtotal=optional", nil, 200, &screen)
		var model map[string]any
		c.json("GET", "/meta/"+table, nil, 200, &model)
		sameJSON(t, screen["model"], model)
		state := screen["query"].(map[string]any)
		raw, _ := json.Marshal(state["filter"])
		q := url.Values{"filter": {string(raw)}, "sort": {str(state["sort"])}, "direction": {str(state["direction"])},
			"start": {"0"}, "page_size": {str(state["page_size"])}, "subtotal": {"1"}}
		if state["sort"] == "" {
			q.Del("direction")
		}
		var plain map[string]any
		c.json("GET", "/data/"+table+"?"+q.Encode(), nil, 200, &plain)
		delete(screen, "model")
		delete(screen, "query")
		sameJSON(t, screen, plain)
		var first map[string]any
		c.json("GET", "/data/"+table+"?screen=1", nil, 200, &first)
		if _, ok := first["subtotal"]; ok {
			t.Fatal("default screen must not wait for totals", table)
		}
		delete(first, "model")
		delete(first, "query")
		delete(plain, "subtotal")
		sameJSON(t, first, plain)
	}
	parent := c.fixtureContact("夹具联系人甲")
	other := c.fixtureContact("夹具联系人乙")
	prefPath := "/data/crm_contact_pref/" + str(c.fixtureID("select id from crm_contact_pref where contact_id=$1", parent))
	for _, entry := range []struct{ path, table string }{
		{"/data/q4_test_fields/974201", "q4_test_fields"},
		{"/data/sys_table/10010", "sys_table"},
		{prefPath + "?parent_table=crm_contact&parent_id=" + str(parent), "crm_contact_pref"},
	} {
		var row, model, screen map[string]any
		c.json("GET", entry.path, nil, 200, &row)
		c.json("GET", "/meta/"+entry.table, nil, 200, &model)
		join := "?"
		if entry.table == "crm_contact_pref" {
			join = "&"
		}
		c.json("GET", entry.path+join+"screen=1", nil, 200, &screen)
		sameJSON(t, screen["record"], row)
		sameJSON(t, screen["model"], model)
		if entry.table == "crm_contact_pref" && screen["parent_key"] != "contact_id" {
			t.Fatal(screen)
		}
	}
	c.json("GET", prefPath+"?screen=1&parent_table=crm_contact&parent_id="+str(other), nil, 404, nil)
	c.json("GET", prefPath+"?screen=1&parent_table=sys_table&parent_id=10010", nil, 400, nil)
	c.json("GET", "/data/crm_contact/0?screen=1", nil, 400, nil)
}

func TestQ3cCountsMatchChildrenAndPermissions(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	parent := c.fixtureContact("夹具联系人甲")
	check := func(table string, id int64) recordCounts {
		t.Helper()
		var counts recordCounts
		c.json("GET", "/data/"+table+"/"+str(id)+"/counts", nil, 200, &counts)
		for _, child := range counts.Tabs {
			var list struct {
				Total int64 `json:"total"`
			}
			c.json("GET", "/data/"+child+"?page_size=1&parent_table="+table+"&parent_id="+str(id), nil, 200, &list)
			value, ok := counts.Counts[child]
			if !ok || value != list.Total {
				t.Fatalf("%s count %v want %d", child, counts, list.Total)
			}
		}
		return counts
	}
	check("q4_test_fields", 974201)
	check("sys_table", 10010)
	check("crm_contact", parent)
	c.json("GET", "/data/crm_contact/999999999/counts", nil, 403, nil)
	c.json("GET", "/data/crm_contact/no/counts", nil, 400, nil)
	// A child's row scope is applied to its count, and a denied sibling disappears.
	var permission int
	var scope []byte
	if err := c.db.QueryRow(ctx, "select permission,sqlfilter from b_groupperm where group_id=1 and sys_directory_id=(select sys_directory_id from sys_table where lower(name)='crm_contact_pref')").Scan(&permission,
		&scope); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		execSQL(t, c, "update b_groupperm set permission=$1,sqlfilter=$2 where group_id=1 and sys_directory_id=(select sys_directory_id from sys_table where lower(name)='crm_contact_pref')", permission, scope)
	})
	execSQL(t, c, `update b_groupperm set sqlfilter='{"kind":"false"}' where group_id=1 and sys_directory_id=(select sys_directory_id from sys_table where lower(name)='crm_contact_pref')`)
	counts := check("crm_contact", parent)
	if counts.Counts["crm_contact_pref"] != 0 {
		t.Fatal(counts)
	}
	execSQL(t, c, "update b_groupperm set permission=0 where group_id=1 and sys_directory_id=(select sys_directory_id from sys_table where lower(name)='crm_contact_pref')")
	c.json("GET", "/data/crm_contact_pref?parent_table=crm_contact&parent_id="+str(parent), nil, 403, nil)
	var denied recordCounts
	denied = recordCounts{}
	c.json("GET", "/data/crm_contact/"+str(parent)+"/counts", nil, 200, &denied)
	if _, ok := denied.Counts["crm_contact_pref"]; ok {
		t.Fatal("denied child leaked", denied)
	}
	// FILTER hides a tab based on the master, not on the child rows.
	var old *string
	if err := c.db.QueryRow(ctx, "select filter from sys_refbytable where id=(select local_id from xhsky_package_item where package_key='crm' and stable_key='relation.contact.task')").Scan(&old); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		execSQL(t, c, "update sys_refbytable set filter=$1 where id=(select local_id from xhsky_package_item where package_key='crm' and stable_key='relation.contact.task')", old)
	})
	execSQL(t, c, "update sys_refbytable set filter='CRM_CONTACT.NAME=''Q3c absent''' where id=(select local_id from xhsky_package_item where package_key='crm' and stable_key='relation.contact.task')")
	denied = recordCounts{}
	c.json("GET", "/data/crm_contact/"+str(parent)+"/counts", nil, 200, &denied)
	if _, ok := denied.Counts["crm_task"]; ok {
		t.Fatal("filtered tab leaked", denied)
	}
	// Parent row authorization cannot be bypassed by a count request.
	var filter *string
	if err := c.db.QueryRow(ctx, "select filter from sys_table where lower(name)='crm_contact'").Scan(&filter); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { execSQL(t, c, "update sys_table set filter=$1 where lower(name)='crm_contact'", filter) })
	execSQL(t, c, "update sys_table set filter='CRM_CONTACT.NAME=''Q3c absent''' where lower(name)='crm_contact'")
	c.json("GET", "/data/crm_contact/"+str(parent)+"/counts", nil, 403, nil)
	c.json("GET", "/data/crm_contact/"+str(parent)+"?screen=1", nil, 404, nil)
}

type countedReads struct {
	security.DB
	registry *meta.Registry
	count    int
}

func (d *countedReads) MetadataRegistry() *meta.Registry { return d.registry }

func (d *countedReads) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	d.count++
	return d.DB.Query(ctx, sql, args...)
}
func (d *countedReads) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	d.count++
	return d.DB.QueryRow(ctx, sql, args...)
}

func TestQ3cCountQueryBudgetAndSnapshotParity(t *testing.T) {
	c := newAPITest(t)
	account := c.fixtureAccount("夹具客户甲")
	publishFixtureChanges(t, c)
	ctx := context.Background()
	tx, err := security.BeginPolicy(ctx, c.db, false)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	registry, err := meta.TransactionRegistry(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	db := &countedReads{DB: tx, registry: registry}
	ctx = context.WithValue(ctx, transactionKey{}, db)
	ctx = context.WithValue(ctx, userKey, identity{ID: 1})
	snapshot, err := security.WithReadSnapshot(ctx, db, 1)
	if err != nil {
		t.Fatal(err)
	}
	if db.count != 7 {
		t.Fatalf("snapshot queries %d want 7", db.count)
	}
	service := security.Service{DB: db}
	for _, table := range meta.Tables() {
		for _, op := range []security.Operation{security.Query, security.Modify} {
			a, ea := service.Authorize(ctx, security.Subject{UserID: 1}, security.Resource{Table: table}, op)
			before := db.count
			b, eb := service.Authorize(snapshot, security.Subject{UserID: 1}, security.Resource{Table: table}, op)
			if str(ea) != str(eb) || !reflect.DeepEqual(a, b) {
				t.Fatalf("%s %s snapshot differs: %v/%v\n%+v\n%+v", table, op, ea, eb, a, b)
			}
			if db.count != before {
				t.Fatalf("per-table authorization SQL for %s", table)
			}
		}
	}
	r := httptest.NewRequest("GET", "/api/data/crm_account/"+str(account)+"/counts", nil).WithContext(snapshot)
	r.SetPathValue("table", "crm_account")
	m, err := c.app.load(r, "Q")
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Tabs) < 8 {
		t.Fatal("missing multi-tab fixture", len(m.Tabs))
	}
	modelReads := -1
	for _, size := range []int{1, len(m.Tabs)} {
		one := *m
		one.Tabs = m.Tabs[:size]
		db.count = 0
		if err := c.app.secureModel(r, &one); err != nil {
			t.Fatal(err)
		}
		// Reference-chain fields retain their original metadata reads. Increasing
		// the number of child tabs must add no SQL to the complete model phase.
		if modelReads < 0 {
			modelReads = db.count
		} else if db.count != modelReads {
			t.Fatalf("model with %d tabs made %d SQL queries; one tab made %d", size, db.count, modelReads)
		}
		db.count = 0
		result, err := c.app.countTabs(r, &one, account)
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Counts) != size || db.count != 1 {
			t.Fatalf("%d tabs: %d SQL, result %+v", size, db.count, result)
		}
	}
	duplicate := m.Tabs[0]
	duplicate.ForeignKey = "id"
	m.Tabs = append(m.Tabs, duplicate)
	result, err := c.app.countTabs(r, m, account)
	if err != nil || result.Counts[duplicate.Table] != 1 {
		t.Fatal("duplicate relation must use first FK", result, err)
	}

}

func TestQ3cOptionalSubtotalFailureKeepsRows(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	tx, err := security.BeginPolicy(ctx, c.db, false)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	r := httptest.NewRequest("GET", "/api/data/q4_test_fields?subtotal=optional", nil)
	r = r.WithContext(context.WithValue(ctx, transactionKey{}, tx))
	// A real SQL arithmetic failure must be rolled back to the savepoint, so rows
	// already read and later response/version queries can still complete.
	m := &Model{Name: "q4_test_fields", Fields: []Field{{Key: "bad", Type: "number", SumMethod: "sum", Mask: "1111111111", Expr: "1/0"}}}
	if _, err = c.app.isolatedSubtotal(r, m, "TRUE", nil); err == nil {
		t.Fatal("expected sum error")
	}
	var alive int
	if err = tx.QueryRow(ctx, "select 1").Scan(&alive); err != nil || alive != 1 {
		t.Fatal("subtotal poisoned snapshot", err)
	}
	_ = tx.Rollback(ctx)
	var out map[string]any
	c.json("GET", "/data/q4_test_fields?subtotal=optional", nil, 200, &out)
	if out["rows"] == nil || out["subtotal"] == nil {
		t.Fatal(out)
	}
}

func TestQ3cDraftCountsAndFieldScope(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	var before recordCounts
	c.json("GET", "/data/sys_table/10010/counts", nil, 200, &before)
	// An unpublished relationship edit is content in the sys_refbytable editor;
	// the published SYS_TABLE tabs themselves must not change yet.
	execSQL(t, c, `insert into sys_refbytable(sys_table_id,sys_refby_table_id,description,assoctype,inlinemode,displaymode,isactive)
 values(10010,10003,'Q3c draft count','n','N','T','Y')`)
	t.Cleanup(func() { execSQL(t, c, "delete from sys_refbytable where description='Q3c draft count'") })
	var after recordCounts
	c.json("GET", "/data/sys_table/10010/counts", nil, 200, &after)
	if after.Counts["sys_refbytable"] != before.Counts["sys_refbytable"]+1 || !reflect.DeepEqual(after.Tabs, before.Tabs) {
		t.Fatal("draft/published separation", before, after)
	}
	execSQL(t, c, "delete from sys_refbytable where description='Q3c draft count'")
	c.manualPublication = false
	var props *string
	if err := c.db.QueryRow(context.Background(), "select props from sys_column where sys_table_id=10010 and dbname='NAME'").Scan(&props); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		execSQL(t, c, "update sys_column set props=$1 where sys_table_id=10010 and dbname='NAME'", props)
	})
	execSQL(t, c, `update sys_column set props='{"sgrade":999}' where sys_table_id=10010 and dbname='NAME'`)
	for _, path := range []string{"/data/sys_table/10010", "/data/sys_table/10010?screen=1"} {
		var result map[string]any
		c.json("GET", path, nil, 200, &result)
		row := result
		if nested, ok := result["record"].(map[string]any); ok {
			row = nested
		}
		if _, ok := row["name"]; ok {
			t.Fatal("restricted field leaked", path)
		}
	}
}

func TestQ3cCParentCounts(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	var instance int64
	if err := c.db.QueryRow(ctx, `insert into sys_pinstance(sys_client_id,sys_org_id,sys_processqueue_id,sys_process_id,sys_user_id,orderno,state)
     values(1,1,120250,120252,1,1,'U') returning id`).Scan(&instance); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, table := range []string{"sys_pinstance_para", "sys_pinstance_log"} {
			if _, err := c.db.Exec(ctx, "delete from "+table+" where sys_pinstance_id=$1", instance); err != nil {
				t.Error(err)
			}
		}
		if _, err := c.db.Exec(ctx, "delete from sys_pinstance where id=$1", instance); err != nil {
			t.Error(err)
		}
	})
	if _, err := c.db.Exec(ctx, `insert into sys_pinstance_para(sys_client_id,sys_org_id,sys_pinstance_id,name,p_string)
     values(1,1,$1,'Q4b5-counts','retained')`, instance); err != nil {
		t.Fatal(err)
	}
	if _, err := c.db.Exec(ctx, `insert into sys_pinstance_log(sys_client_id,sys_org_id,sys_pinstance_id,p_msg) values(1,1,$1,'Q4b5 counts')`,
		instance); err != nil {
		t.Fatal(err)
	}
	for _, entry := range []struct {
		table string
		id    int64
	}{{"sys_process", 120250}, {"sys_pinstance", instance}} {
		var counts recordCounts
		c.json("GET", "/data/"+entry.table+"/"+str(entry.id)+"/counts", nil, 200, &counts)
		if entry.table == "sys_pinstance" && (counts.Counts["sys_pinstance_para"] != 1 || counts.Counts["sys_pinstance_log"] != 1) {
			t.Fatal("owned child fixture missing", counts)
		}
		for _, table := range counts.Tabs {
			var list struct {
				Total int64 `json:"total"`
			}
			c.json("GET", "/data/"+table+"?parent_table="+entry.table+"&parent_id="+str(entry.id), nil, 200, &list)
			count, ok := counts.Counts[table]
			if !ok || count != list.Total {
				t.Fatal("C parent mismatch", entry, table, counts, list)
			}
		}
	}
}
