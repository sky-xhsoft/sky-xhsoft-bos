package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"xh-sky/server/internal/listops"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/published"
	"xh-sky/server/internal/store"
	"xh-sky/server/internal/testfixtures"
)

type apiTest struct {
	t                   *testing.T
	app                 *App
	db                  *pgxpool.Pool
	cookie              *http.Cookie
	csrf                string
	manualPublication   bool
	metadataFingerprint string
}

func newAPITest(t *testing.T) *apiTest {
	t.Helper()
	ctx := context.Background()
	db, err := store.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	var name string
	if err = db.QueryRow(ctx, "select current_database()").Scan(&name); err != nil || !store.IsTestDatabase(name) {
		t.Fatal("A tests require isolated test database")
	}
	cwd, _ := os.Getwd()
	if err = os.Chdir("../.."); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(cwd)
	if err = store.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err = testfixtures.Install(ctx, db); err != nil {
		t.Fatal(err)
	}
	c := &apiTest{t: t, app: New(db), db: db}
	testfixtures.Attach(c.app.Workflow)
	response := c.send("POST", "/login", map[string]any{"username": "admin", "password": os.Getenv("XHSKY_ADMIN_PASSWORD")})
	if response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	c.cookie = response.Result().Cookies()[0]
	var user identity
	_ = json.Unmarshal(response.Body.Bytes(), &user)
	c.csrf = user.CSRF
	return c
}
func (c *apiTest) send(method, path string, body any) *httptest.ResponseRecorder {
	if !c.manualPublication && path != "/b/commands/RELOAD_SCHEMA" && path != "/b/versions" {
		publishFixtureChanges(c.t, c)
	}
	raw, _ := json.Marshal(body)
	r := httptest.NewRequest(method, "/api"+path, bytes.NewReader(raw))
	r.Header.Set("Content-Type", "application/json")
	if c.cookie != nil {
		r.AddCookie(c.cookie)
		r.Header.Set("X-XHSKY-CSRF", c.csrf)
	}
	w := httptest.NewRecorder()
	c.app.ServeHTTP(w, r)
	return w
}
func (c *apiTest) json(method, path string, body any, status int, target any) {
	c.t.Helper()
	w := c.send(method, path, body)
	if w.Code != status {
		c.t.Fatalf("%s %s want %d got %d: %s", method, path, status, w.Code, w.Body.String())
	}
	if target != nil {
		if err := decodeTest(w.Body.Bytes(), target); err != nil {
			c.t.Fatal(err)
		}
	}
}
func decodeTest(raw []byte, value any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	return d.Decode(value)
}
func (c *apiTest) create(table string, values map[string]any) string {
	c.t.Helper()
	var row map[string]any
	c.json("POST", "/data/"+table, values, 201, &row)
	id := fmt.Sprint(row["id"])
	c.cleanup(table, id)
	return id
}
func (c *apiTest) cleanup(table, id string) {
	c.t.Cleanup(func() {
		if table == "sys_table" {
			// AD_TABLE_AC (Z, 0801) registers system fields and a directory; AD_TABLE_BD that
			// removed them in the original system is not ported yet.
			_, _ = c.db.Exec(context.Background(), `update sys_table set pk_column_id=null,ak_column_id=null,dk_column_id=null,
  sys_directory_id=null,parent_column_id=null,summary_column_id=null where id=$1`, id)
			_, _ = c.db.Exec(context.Background(), "delete from sys_column where sys_table_id=$1", id)
			_, _ = c.db.Exec(context.Background(), "delete from b_groupperm where sys_directory_id in (select id from sys_directory where sys_table_id=$1)", id)
			_, _ = c.db.Exec(context.Background(), "delete from sys_directory where sys_table_id=$1", id)
		}
		_, _ = c.db.Exec(context.Background(), "delete from "+meta.Quote(table)+" where id=$1", id)
	})
}
func (c *apiTest) plan(table, kind string, request listops.PrepareRequest) listops.Plan {
	c.t.Helper()
	var p listops.Plan
	c.json("POST", "/a/lists/"+table+"/plans/"+kind, request, 200, &p)
	c.t.Cleanup(func() { _, _ = c.db.Exec(context.Background(), "delete from a_list_operation where id=$1", p.ID) })
	return p
}
func (c *apiTest) execute(p listops.Plan, request listops.ExecuteRequest) listops.Outcome {
	c.t.Helper()
	var out listops.Outcome
	c.json("POST", "/a/operations/"+p.ID+"/execute", request, 200, &out)
	for _, row := range out.Rows {
		if row.Success && row.Action == "create" {
			c.cleanup(p.Table, row.ID)
		}
	}
	return out
}
func config(name string) map[string]any {
	return map[string]any{"name": name, "liststyle": "TABLE", "morestyle": "NONE", "columncount": 2, "pagesize": 10, "columnlengths": "100"}
}

func TestOperations(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	t.Run("CopyDraftNoWrite_NoSequence_Defaults_20Limit", func(t *testing.T) {
		id := c.create("sys_listuiconf", config("AOps-copy-source"))
		var before, after int
		_ = c.db.QueryRow(ctx, "select count(*) from sys_listuiconf").Scan(&before)
		var seqBefore, seqAfter int64
		const sequenceValue = "select pg_sequence_last_value(pg_get_serial_sequence('public.sys_listuiconf','id')::regclass)"
		if err := c.db.QueryRow(ctx, sequenceValue).Scan(&seqBefore); err != nil {
			t.Fatal(err)
		}
		p := c.plan("sys_listuiconf", "copy", listops.PrepareRequest{Query: listops.Query{IDs: []string{id}}})
		_ = c.db.QueryRow(ctx, "select count(*) from sys_listuiconf").Scan(&after)
		if err := c.db.QueryRow(ctx, sequenceValue).Scan(&seqAfter); err != nil {
			t.Fatal(err)
		}
		if before != after || seqBefore != seqAfter {
			t.Fatal("copy preparation wrote rows or allocated sequence")
		}
		for _, key := range []string{"id", "ownerid", "creationdate", "modifierid"} {
			if _, has := p.Rows[0].Draft[key]; has {
				t.Fatal("system field copied", key)
			}
		}
		draft := p.Rows[0].Draft
		draft["name"] = "AOps-copy-new"
		out := c.execute(p, listops.ExecuteRequest{Key: "copy-attempt-0001", Rows: []map[string]any{draft}})
		if out.Succeeded != 1 || out.Failed != 0 {
			t.Fatal(out)
		}
		again := c.execute(p, listops.ExecuteRequest{Key: "copy-attempt-0001", Rows: []map[string]any{draft}})
		if again.Rows[0].ID != out.Rows[0].ID {
			t.Fatal("copy retry inserted another row")
		}
		ids := []string{}
		for i := 0; i < 20; i++ {
			ids = append(ids, c.create("sys_dw_tools", map[string]any{"name": fmt.Sprintf("AOps-limit-%d", i), "sys_dw_link": "x"}))
		}
		twenty := c.plan("sys_dw_tools", "copy", listops.PrepareRequest{Query: listops.Query{IDs: ids}})
		if len(twenty.Rows) != 20 {
			t.Fatal(twenty)
		}
		ids = append(ids, id)
		c.json("POST", "/a/lists/sys_dw_tools/plans/copy", listops.PrepareRequest{Query: listops.Query{IDs: ids}}, 422, nil)
		c.json("POST", "/a/lists/sys_dw_tools/plans/selected", listops.PrepareRequest{Query: listops.Query{IDs: nil}}, 422, nil)
	})
	t.Run("MultiCopySourceSelection", func(t *testing.T) {
		firstParent := c.create("sys_limitvalue_group", map[string]any{"name": "D19E-parent"})
		otherParent := c.create("sys_limitvalue_group", map[string]any{"name": "D19E-other"})
		source := func(parent, value string) string {
			return c.create("sys_limitvalue", map[string]any{"sys_limitvalue_group_id": parent, "value": value, "description": value})
		}
		first, second, outside := source(firstParent, "Alpha"), source(firstParent, "Beta"), source(otherParent, "Gamma")
		q := listops.Query{IDs: []string{first, second}, Parent: &listops.Parent{Table: "sys_limitvalue_group", ID: firstParent}}
		p := c.plan("sys_limitvalue", "copy", listops.PrepareRequest{Query: q})
		if len(p.Rows) != 2 || p.Rows[0].Record.ID != first || p.Rows[1].Record.ID != second {
			t.Fatal("explicit parent-scoped sources", p.Rows)
		}
		q.IDs = append(q.IDs, outside, "9223372036854775807")
		var rejected struct{ Error string }
		c.json("POST", "/a/lists/sys_limitvalue/plans/copy", listops.PrepareRequest{Query: q}, 422, &rejected)
		if !strings.Contains(rejected.Error, "未能准备来源：#"+outside+"、#9223372036854775807。") {
			t.Fatal(rejected.Error)
		}
	})
	t.Run("MultiCopyDraftPartialRetry", func(t *testing.T) {
		first := c.create("sys_listuiconf", config("D19E-first"))
		second := c.create("sys_listuiconf", config("D19E-second"))
		p := c.plan("sys_listuiconf", "copy", listops.PrepareRequest{Query: listops.Query{IDs: []string{first, second}}})
		if len(p.Rows) != 2 || p.Rows[0].Draft["name"] != nil || p.Rows[1].Draft["name"] != nil || len(p.CopyUnique) == 0 {
			t.Fatal("expected blank unique names", p.CopyUnique)
		}
		rows := []map[string]any{p.Rows[0].Draft, p.Rows[1].Draft}
		rows[1]["name"] = "D19E-new-second"
		out := c.execute(p, listops.ExecuteRequest{Key: "d19e-partial", Rows: rows})
		if out.Succeeded != 1 || out.Failed != 1 || out.Rows[0].Error == "" {
			t.Fatal(out)
		}
		successID := out.Rows[1].ID
		rows[0]["name"] = "D19E-new-second"
		out = c.execute(p, listops.ExecuteRequest{Key: "d19e-duplicate", Rows: rows})
		if out.Failed != 1 || out.Succeeded != 1 {
			t.Fatal(out)
		}
		rows[0]["name"] = "D19E-new-first"
		out = c.execute(p, listops.ExecuteRequest{Key: "d19e-corrected", Rows: rows})
		if out.Succeeded != 2 || out.Failed != 0 {
			t.Fatal(out)
		}
		for _, row := range out.Rows {
			if row.Index == 2 && row.ID != successID {
				t.Fatal("successful draft inserted twice", out)
			}
		}
	})
	t.Run("MultiCopyDetailsPerRow", func(t *testing.T) {
		ids := []string{}
		for _, name := range []string{"D19E-A", "D19E-B"} {
			id := c.create("sys_limitvalue_group", map[string]any{"name": name})
			c.create("sys_limitvalue", map[string]any{"sys_limitvalue_group_id": id, "value": "one", "description": name})
			ids = append(ids, id)
		}
		p := c.plan("sys_limitvalue_group", "copy", listops.PrepareRequest{Query: listops.Query{IDs: ids}})
		rows := []map[string]any{p.Rows[0].Draft, p.Rows[1].Draft}
		rows[0]["name"], rows[1]["name"] = "D19E-new-A", "D19E-new-B"
		c.app.MutationHook = func(_ context.Context, _ pgx.Tx, event MutationEvent) error {
			if event.Stage == "AC" && event.Table == "sys_limitvalue" {
				return fail(422, "明细新增失败")
			}
			return nil
		}
		defer func() { c.app.MutationHook = nil }()
		req := listops.ExecuteRequest{Key: "d19e-detail-first", Rows: rows, DetailRows: []int{2}}
		out := c.execute(p, req)
		if out.Succeeded != 1 || out.Failed != 1 || !out.Rows[0].Success || out.Rows[1].Error == "" {
			t.Fatal(out)
		}
		c.app.MutationHook = nil
		req.Key = "d19e-detail-retry"
		out = c.execute(p, req)
		if out.Succeeded != 2 || out.Failed != 0 {
			t.Fatal(out)
		}
		for _, row := range out.Rows {
			var children int
			if err := c.db.QueryRow(ctx, "select count(*) from sys_limitvalue where sys_limitvalue_group_id=$1", row.ID).Scan(&children); err != nil || children != row.Index-1 {
				t.Fatal("row detail choice", row.Index, children, err)
			}
		}
	})
	t.Run("SelectedIndependentAtomicRollbackAndVersionConflict", func(t *testing.T) {
		first := c.create("sys_listuiconf", config("AOps-select-one"))
		second := c.create("sys_listuiconf", config("AOps-select-two"))
		p := c.plan("sys_listuiconf", "selected", listops.PrepareRequest{Query: listops.Query{IDs: []string{first, second}}})
		rows := []map[string]any{{"name": "AOps-duplicate", "pagesize": 11}, {"name": "AOps-duplicate", "pagesize": 12}}
		out := c.execute(p, listops.ExecuteRequest{Key: "selected-atomic-1", Rows: rows})
		if !out.RolledBack || out.Succeeded != 0 {
			t.Fatal(out)
		}
		var page int
		_ = c.db.QueryRow(ctx, "select pagesize from sys_listuiconf where id=$1", first).Scan(&page)
		if page != 10 {
			t.Fatal("atomic failure retained first update")
		}
		rows[1]["name"] = "AOps-independent"
		out = c.execute(p, listops.ExecuteRequest{Key: "selected-atomic-2", Rows: rows})
		if out.Succeeded != 2 {
			t.Fatal(out)
		}
		stale := c.plan("sys_listuiconf", "selected", listops.PrepareRequest{Query: listops.Query{IDs: []string{first, second}}})
		c.json("PATCH", "/data/sys_listuiconf/"+second, map[string]any{"pagesize": 99}, 200, nil)
		conflict := c.execute(stale, listops.ExecuteRequest{Key: "stale-selected-001", Rows: []map[string]any{{"pagesize": 20}, {"pagesize": 30}}})
		if !conflict.RolledBack || conflict.Succeeded != 0 {
			t.Fatal(conflict)
		}
		c.json("POST",
			"/a/operations/"+stale.ID+"/execute",
			listops.ExecuteRequest{Key: "hidden-write-001",
				Rows: []map[string]any{{"ownerid": 99},
					{"pagesize": 30}}},
			422,
			nil)
	})
	t.Run("ResultFrozenMembershipFormulaNullEmptyIdempotency", func(t *testing.T) {
		ids := []string{}
		for i := 0; i < 23; i++ {
			ids = append(ids, c.create("sys_listuiconf", config(fmt.Sprintf("AOps-result-%02d", i))))
		}
		p := c.plan("sys_listuiconf",
			"result",
			listops.PrepareRequest{Query: listops.Query{Filter: map[string]any{"name": "AOps-result-"}},
				Assignments: map[string]listops.Assignment{
					"pagesize": {Mode: "formula",
						Value: "${OLD*2}"},
					"description": {Mode: "value",
						Value: "NULL"},
					"moreurl":  {Mode: "null"},
					"cssclass": {Mode: "empty"},
				}})
		extra := c.create("sys_listuiconf", config("AOps-result-extra"))
		c.json("PATCH", "/data/sys_listuiconf/"+ids[0], map[string]any{"pagesize": 77}, 200, nil)
		out := c.execute(p, listops.ExecuteRequest{Key: "result-formula-001"})
		if out.Found != 23 || out.Succeeded != 22 || out.Failed != 1 {
			t.Fatal(out)
		}
		var pages int
		var description, css string
		var more *string
		if err := c.db.QueryRow(ctx,
			"select pagesize,description,cssclass,moreurl from sys_listuiconf where id=$1",
			ids[1]).Scan(&pages,
			&description,
			&css,
			&more); err != nil {
			t.Fatal(err)
		}
		if pages != 20 || description != "NULL" || css != "" || more != nil {
			t.Fatal(pages, description, css, more)
		}
		_ = c.db.QueryRow(ctx, "select pagesize from sys_listuiconf where id=$1", extra).Scan(&pages)
		if pages != 10 {
			t.Fatal("post-preview member was modified")
		}
		again := c.execute(p, listops.ExecuteRequest{Key: "result-formula-001"})
		if again.Succeeded != 22 {
			t.Fatal(again)
		}
		c.json("POST", "/a/operations/"+p.ID+"/execute", listops.ExecuteRequest{Key: "result-formula-001", SkipInvalid: true}, 409, nil)
		c.json("POST",
			"/a/lists/sys_listuiconf/plans/result",
			listops.PrepareRequest{Assignments: map[string]listops.Assignment{"pagesize": {Mode: "formula",
				Value: "${select(1)}"}}},
			422,
			nil)
	})
	t.Run("ConcurrentCopySingleWinnerAndChildRollbackCopyFlag", func(t *testing.T) {
		group := c.create("sys_limitvalue_group", map[string]any{"name": "AOps-bundled"})
		c.create("sys_limitvalue", map[string]any{"sys_limitvalue_group_id": group, "value": "CHILD", "description": "child"})
		// SYS_LIMITVALUE_GROUP → 字段选项值 (SYS_REFBYTABLE 40) copies its rows with the master.
		defer c.db.Exec(ctx, "update sys_refbytable set is_bundled_when_copy='N' where id=40")
		_, err := c.db.Exec(ctx, "update sys_refbytable set is_bundled_when_copy='Y' where id=40")
		if err != nil {
			t.Fatal(err)
		}
		p := c.plan("sys_limitvalue_group", "copy", listops.PrepareRequest{Query: listops.Query{IDs: []string{group}}})
		for _, payload := range []map[string]any{{"key": "bundled-default"}, {"key": "bundled-false", "include_details": false}} {
			plainPlan := c.plan("sys_limitvalue_group", "copy", listops.PrepareRequest{Query: listops.Query{IDs: []string{group}}})
			var plain listops.Outcome
			c.json("POST", "/a/operations/"+plainPlan.ID+"/execute", payload, 200, &plain)
			var children int
			if plain.Succeeded != 1 {
				t.Fatal(plain)
			}
			if err := c.db.QueryRow(ctx, "select count(*) from sys_limitvalue where sys_limitvalue_group_id=$1", plain.Rows[0].ID).Scan(&children); err != nil ||
				children != 0 {
				t.Fatal("unchecked bundled copy", children, err)
			}
		}
		stages := []string{}
		// Hook executes AC before bundled children; child error must roll back the newly created parent.
		c.app.MutationHook = func(_ context.Context, _ pgx.Tx, event MutationEvent) error {
			stages = append(stages, event.Stage+":"+event.Table)
			if event.Stage == "AC" && event.Table == "sys_limitvalue" {
				return fail(422, "child callback rejected")
			}
			return nil
		}
		var beforeFailure, afterFailure int
		_ = c.db.QueryRow(ctx, "select count(*) from sys_limitvalue_group where name='AOps-bundled'").Scan(&beforeFailure)
		failed := c.execute(p, listops.ExecuteRequest{Key: "copy-child-failure-1", IncludeDetails: true})
		if failed.Succeeded != 0 || failed.Failed != 1 {
			t.Fatal(failed)
		}
		_ = c.db.QueryRow(ctx, "select count(*) from sys_limitvalue_group where name='AOps-bundled'").Scan(&afterFailure)
		if afterFailure != beforeFailure {
			t.Fatal("child callback failure retained copied parent")
		}
		if len(stages) < 3 || stages[1] != "AC:sys_limitvalue_group" {
			t.Fatal("parent AC did not precede children", stages)
		}
		c.app.MutationHook = nil
		var wg sync.WaitGroup
		results := make(chan *httptest.ResponseRecorder, 8)
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				results <- c.send("POST", "/a/operations/"+p.ID+"/execute", listops.ExecuteRequest{Key: "copy-concurrent-01", IncludeDetails: true})
			}()
		}
		wg.Wait()
		close(results)
		created := ""
		for response := range results {
			if response.Code != 200 {
				t.Fatal(response.Body.String())
			}
			var out listops.Outcome
			_ = decodeTest(response.Body.Bytes(), &out)
			if out.Succeeded != 1 {
				t.Fatal(out)
			}
			if created != "" && created != out.Rows[0].ID {
				t.Fatal("concurrent retry created twice")
			}
			created = out.Rows[0].ID
		}
		var children int
		_ = c.db.QueryRow(ctx, "select count(*) from sys_limitvalue where sys_limitvalue_group_id=$1", created).Scan(&children)
		if children != 1 {
			t.Fatal(children)
		}
		t.Cleanup(func() {
			_, _ = c.db.Exec(ctx, "delete from sys_limitvalue where sys_limitvalue_group_id=$1", created)
			_, _ = c.db.Exec(ctx, "delete from sys_limitvalue_group where id=$1", created)
		})
		// A hidden create field must use its default, rather than an unread source or an explicit nil.
		var oldMask string
		var oldDefault *string
		fieldSQL := "select mask,defaultvalue from sys_column where sys_table_id=10004 and dbname='VALUE'"
		if err := c.db.QueryRow(ctx, fieldSQL).Scan(&oldMask, &oldDefault); err != nil {
			t.Fatal(err)
		}
		defer c.db.Exec(ctx, "update sys_column set mask=$1,defaultvalue=$2 where sys_table_id=10004 and dbname='VALUE'", oldMask, oldDefault)
		_, err = c.db.Exec(ctx, "update sys_column set mask='0100000000',defaultvalue='DEFAULT' where sys_table_id=10004 and dbname='VALUE'")
		if err != nil {
			t.Fatal(err)
		}
		defaultPlan := c.plan("sys_limitvalue_group", "copy", listops.PrepareRequest{Query: listops.Query{IDs: []string{group}}})
		stages = nil
		c.app.MutationHook = func(_ context.Context, _ pgx.Tx, event MutationEvent) error {
			stages = append(stages, event.Stage+":"+event.Table)
			return nil
		}
		defer func() { c.app.MutationHook = nil }()
		defaultCopy := c.execute(defaultPlan, listops.ExecuteRequest{Key: "copy-hidden-default-1", IncludeDetails: true})
		c.app.MutationHook = nil
		if defaultCopy.Succeeded != 1 {
			t.Fatal(defaultCopy)
		}
		defaultID := defaultCopy.Rows[0].ID
		t.Cleanup(func() {
			_, _ = c.db.Exec(ctx, "delete from sys_limitvalue where sys_limitvalue_group_id=$1", defaultID)
		})
		var copiedValue string
		if err := c.db.QueryRow(ctx, "select value from sys_limitvalue where sys_limitvalue_group_id=$1", defaultID).Scan(&copiedValue); err != nil {
			t.Fatal(err)
		}
		if copiedValue != "DEFAULT" {
			t.Fatal("hidden source value bypassed create default", copiedValue)
		}
		positions := map[string]int{}
		for i, stage := range stages {
			positions[stage] = i + 1
		}
		if positions["AC:sys_limitvalue_group"] == 0 || positions["AC:sys_limitvalue"] <= positions["AC:sys_limitvalue_group"] ||
			positions["ParentAM:sys_limitvalue_group"] <= positions["AC:sys_limitvalue"] {
			t.Fatal("copy callback order", stages)
		}
		// Without the copy flag the rows are not copied.
		_, err = c.db.Exec(ctx, "update sys_refbytable set is_bundled_when_copy='N' where id=40")
		if err != nil {
			t.Fatal(err)
		}
		unbundled := c.plan("sys_limitvalue_group", "copy", listops.PrepareRequest{Query: listops.Query{IDs: []string{group}}})
		plain := c.execute(unbundled, listops.ExecuteRequest{Key: "copy-distinct-flag-1"})
		if plain.Succeeded != 1 {
			t.Fatal(plain)
		}
		_ = c.db.QueryRow(ctx, "select count(*) from sys_limitvalue where sys_limitvalue_group_id=$1", plain.Rows[0].ID).Scan(&children)
		if children != 0 {
			t.Fatal("creation flag caused child copy")
		}
	})
}

func TestImportExportPrintPortal(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	r := httptest.NewRequest("GET", "/api/a", nil)
	r = r.WithContext(context.WithValue(ctx, userKey, identity{ID: 1, Name: "admin"}))
	engine := c.app.listopsEngine(r)
	id := c.create("sys_listuiconf", config("AOps-io-existing"))
	t.Run("ImportValidationZeroWritesPartialAtomicAndUpdates", func(t *testing.T) {
		csv := []byte("name,liststyle,morestyle,columncount,pagesize\nAOps-io-new,TABLE,NONE,2,10\nAOps-io-bad,TABLE,NONE,0,10\nAOps-io-existing,TABLE,NONE,2,10\n")
		sheet, err := listops.ParseFile("input.csv", csv, ',')
		if err != nil {
			t.Fatal(err)
		}
		p, err := engine.PrepareImport(ctx, "sys_listuiconf", sheet, listops.ImportOptions{Mode: "create", Strategy: "per-row"})
		if err != nil {
			t.Fatal(err)
		}
		var before int
		_ = c.db.QueryRow(ctx, "select count(*) from sys_listuiconf where name='AOps-io-new'").Scan(&before)
		if before != 0 {
			t.Fatal("validation wrote business rows")
		}
		if p.Rows[0].Error != "" || p.Rows[1].Error == "" || p.Rows[2].Error == "" {
			t.Fatal(p.Rows)
		}
		c.json("POST", "/a/operations/"+p.ID+"/execute", listops.ExecuteRequest{Key: "import-no-consent"}, 422, nil)
		out := c.execute(p, listops.ExecuteRequest{Key: "import-partial-01", SkipInvalid: true})
		if out.Succeeded != 1 || out.Skipped != 2 {
			t.Fatal(out)
		}
		report := listops.ErrorReport(p, out.Rows)
		if len(report) != 3 || report[1][len(report[1])-2] != "3" || report[2][len(report[2])-2] != "4" {
			t.Fatal(report)
		}
		updates, err := listops.ParseFile("update.csv", []byte("id,pagesize\n"+id+",25\n"), ',')
		if err != nil {
			t.Fatal(err)
		}
		updated, err := engine.PrepareImport(ctx, "sys_listuiconf", updates, listops.ImportOptions{Mode: "update"})
		if err != nil {
			t.Fatal(err)
		}
		out = c.execute(updated, listops.ExecuteRequest{Key: "import-update-001"})
		if out.Succeeded != 1 {
			t.Fatal(out)
		}
		var pages int
		_ = c.db.QueryRow(ctx, "select pagesize from sys_listuiconf where id=$1", id).Scan(&pages)
		if pages != 25 {
			t.Fatal(pages)
		}
		upsert, err := listops.ParseFile("upsert.csv", []byte("name,pagesize\nAOps-io-existing,26\n"), ',')
		if err != nil {
			t.Fatal(err)
		}
		up, err := engine.PrepareImport(ctx, "sys_listuiconf", upsert, listops.ImportOptions{Mode: "upsert"})
		if err != nil {
			t.Fatal(err)
		}
		out = c.execute(up, listops.ExecuteRequest{Key: "import-upsert-001"})
		if out.Succeeded != 1 || out.Rows[0].ID != id {
			t.Fatal(out)
		}
		atomicSheet,
			_ := listops.ParseFile("atomic.csv",
			[]byte("name,liststyle,morestyle,columncount,pagesize\nAOps-io-atomic,TABLE,NONE,2,10\nAOps-io-atomicbad,TABLE,NONE,0,10"),
			',')
		atomic, err := engine.PrepareImport(ctx, "sys_listuiconf", atomicSheet, listops.ImportOptions{Mode: "create", Strategy: "atomic"})
		if err != nil {
			t.Fatal(err)
		}
		c.json("POST", "/a/operations/"+atomic.ID+"/execute", listops.ExecuteRequest{Key: "atomic-invalid-01", SkipInvalid: true}, 422, nil)
		_ = c.db.QueryRow(ctx, "select count(*) from sys_listuiconf where name='AOps-io-atomic'").Scan(&before)
		if before != 0 {
			t.Fatal("invalid atomic import wrote a row")
		}
	})
	t.Run("ExportOrderFormatsScopeAndRevocation", func(t *testing.T) {
		// As the original 更多 → 导出: the whole result (selected IDs are ignored), into the export directory.
		query := listops.Query{Scope: "selected", IDs: []string{id}}
		name := "AOPS_" + listops.NewID()[:8]
		csv, err := engine.Export(ctx, "sys_listuiconf",
			listops.ExportRequest{Query: query, Format: "csv", Columns: []string{"id", "pagesize", "name"}, Filename: name})
		if err != nil {
			t.Fatal(err)
		}
		_, content, err := engine.Download(ctx, csv.ID)
		if err != nil {
			t.Fatal(err)
		}
		sheet, err := listops.ParseFile("out.csv", content, ',')
		if err != nil || len(sheet.Rows[0]) != 2 || sheet.Rows[0][0] != "每页行数" || csv.Rows < 1 ||
			!strings.Contains(string(content), ",AOps-io-existing\r\n") {
			t.Fatal(sheet, err)
		}
		if _, err = engine.Export(ctx, "sys_listuiconf",
			listops.ExportRequest{Query: query, Format: "csv", Columns: []string{"name"}, Filename: name}); err == nil {
			t.Fatal("duplicate file name accepted")
		}
		xlsx, err := engine.Export(ctx, "sys_listuiconf",
			listops.ExportRequest{Query: query, Format: "xlsx", Columns: []string{"name"}, Filename: name})
		if err != nil {
			t.Fatal(err)
		}
		_, content, err = engine.Download(ctx, xlsx.ID)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.HasPrefix(content, []byte("PK")) {
			t.Fatal("XLSX is not a ZIP workbook")
		}
		dir, err := engine.ExportDirectory(ctx)
		if err != nil || len(dir.Files) < 2 || dir.Quota != listops.ExportQuotaBytes {
			t.Fatal(dir, err)
		}
		defer c.db.Exec(ctx, "update b_groupperm set permission=19 where group_id=1 and sys_directory_id=150201")
		_, err = c.db.Exec(ctx, "update b_groupperm set permission=3 where group_id=1 and sys_directory_id=150201")
		if err != nil {
			t.Fatal(err)
		}
		publishFixtureChanges(t, c)
		if _, err = engine.Export(ctx, "sys_listuiconf",
			listops.ExportRequest{Query: query, Format: "xls", Columns: []string{"name"}, Filename: name + "_X"}); err == nil {
			t.Fatal("export ignored revoked export permission")
		}
		if _, _, err = engine.Download(ctx, csv.ID); err == nil {
			t.Fatal("export directory download ignored revoked export permission")
		}
		_, _ = c.db.Exec(ctx, "update b_groupperm set permission=19 where group_id=1 and sys_directory_id=150201")
		if err = engine.DeleteExports(ctx, []string{csv.ID, xlsx.ID}); err != nil {
			t.Fatal(err)
		}
		if _, _, err = engine.Download(ctx, csv.ID); err == nil {
			t.Fatal("deleted export still downloadable")
		}
	})
	t.Run("PrintTemplateBelongsToTableAndAutoUpdateDoesNotPrint", func(t *testing.T) {
		var created map[string]any
		c.json("POST", "/a/lists/sys_listuiconf/templates", map[string]any{}, 201, &created)
		templateID := fmt.Sprint(created["id"])
		c.cleanup("re_print_template", templateID)
		publishFixtureChanges(t, c)
		artifact,
			err := engine.Print(ctx,
			"sys_listuiconf",
			listops.PrintRequest{Query: listops.Query{Scope: "selected",
				IDs: []string{id}},
				TemplateID: templateID})
		if err != nil {
			t.Fatal(err)
		}
		_, content, err := engine.Download(ctx, artifact.ID)
		if err != nil || !bytes.Contains(content, []byte("AOps-io-existing")) {
			t.Fatal(string(content), err)
		}
		if _, err = engine.Print(ctx, "sys_dw_tools", listops.PrintRequest{Query: listops.Query{Scope: "result"}, TemplateID: templateID}); err == nil {
			t.Fatal("cross-table print template accepted")
		}
	})
	t.Run("PortalThreeConfigurationsConsumeMasksFilterSortUIAndCache", func(t *testing.T) {
		var schemaID string
		_ = c.db.QueryRow(ctx, "select id::text from sys_table where lower(name)='sys_listuiconf'").Scan(&schemaID)
		data := c.create("sys_listdataconf",
			map[string]any{"name": "AOps-portal-data",
				"sys_table_id": schemaID,
				"mainurl":      "/object?table=sys_listuiconf&id=@ID@",
				"maintarget":   "_self",
				"columnmasks":  "8",
				"filter":       "SYS_LISTUICONF.NAME='AOps-io-existing'"})
		ui := c.create("sys_listuiconf", config("AOps-portal-ui"))
		object := c.create("sys_objuiconf",
			map[string]any{"name": "AOps-portal-object",
				"tableparamname": "table",
				"pkparamname":    "id",
				"cols":           2,
				"defaultaction":  "VIEW"})
		portal := c.create("sys_portal",
			map[string]any{"name": "AOps-portal",
				"title":         "门户测试",
				"dataconf_id":   data,
				"listuiconf_id": ui,
				"objuiconf_id":  object})
		publishFixtureChanges(t, c)
		result, err := engine.Portal(ctx, portal, listops.PortalRequest{})
		if err != nil {
			t.Fatal(err)
		}
		if result.Total != 1 || result.Rows[0].ID != id || result.UI["liststyle"] != "TABLE" || listops.CellText(result.ObjectUI["cols"]) != "2" {
			t.Fatal(result)
		}
		c.json("PATCH",
			"/data/sys_listuiconf/"+ui,
			map[string]any{"liststyle": "UL",
				"showtitle":     "Y",
				"searchbox":     "BOTH",
				"columncount":   1,
				"columnlengths": "3"},
			200,
			nil)
		publishFixtureChanges(t, c)
		revision, err := engine.ClearConfig(ctx, "sys_listuiconf", ui)
		if err != nil || revision < 1 {
			t.Fatal(revision, err)
		}
		result, err = engine.Portal(ctx, portal, listops.PortalRequest{})
		if err != nil || result.UI["liststyle"] != "UL" || result.UI["searchbox"] != "BOTH" {
			t.Fatal(result, err)
		}
		c.json("PATCH", "/data/sys_listdataconf/"+data, map[string]any{"filter": "1=1 OR true"}, 200, nil)
		if _, err = published.Publish(ctx, c.db, nil, "invalid portal fixture"); err == nil {
			t.Fatal("unsupported filter was published")
		}
		if _, err = engine.Portal(ctx, portal, listops.PortalRequest{}); err != nil {
			t.Fatal("invalid draft broke published portal", err)
		}
	})
}

func TestJobsPermissionsAndArtifactSources(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	request := httptest.NewRequest("GET", "/api/a", nil)
	request = request.WithContext(context.WithValue(ctx, userKey, identity{ID: 1}))
	engine := c.app.listopsEngine(request)
	t.Run("BackgroundStateResumeUsesPerRowReceipts", func(t *testing.T) {
		prefix := fmt.Sprintf("AOps-job-%d-", time.Now().UnixNano())
		rows := [][]string{{"name", "sys_dw_link"}}
		for i := 0; i < 101; i++ {
			rows = append(rows, []string{fmt.Sprintf("%s%03d", prefix, i), "https://example.invalid"})
		}
		p, err := engine.PrepareImport(ctx, "sys_dw_tools", listops.Sheet{Name: "test", Rows: rows}, listops.ImportOptions{Mode: "create"})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_, _ = c.db.Exec(ctx, "delete from sys_dw_tools where name like $1", prefix+"%")
			_, _ = c.db.Exec(ctx, "delete from a_list_operation where id=$1", p.ID)
		})
		var out listops.Outcome
		c.json("POST", "/a/operations/"+p.ID+"/execute", listops.ExecuteRequest{Key: "background-test-01", Background: true}, 200, &out)
		if out.State != "queued" {
			t.Fatal(out)
		}

		var count int
		_ = c.db.QueryRow(ctx, "select count(*) from sys_dw_tools where name like $1", prefix+"%").Scan(&count)
		if count != 0 {
			t.Fatal("queue acknowledgement performed writes")
		}
		assertUnrelated := seedUnrelatedOperationQueue(t, c, p.ID)
		claim, err := c.app.System.ClaimOperation(ctx, "A-test", p.ID)
		if err != nil || claim == nil {
			t.Fatal("durable import not claimed", err)
		}
		var params struct {
			OperationID string `json:"operation_id"`
		}
		if err = json.Unmarshal(claim.Params, &params); err != nil || params.OperationID != p.ID {
			t.Fatal("claimed an unrelated operation", params, err)
		}
		if err = c.app.System.Execute(ctx, "A-test", *claim); err != nil {
			t.Fatal(err)
		}

		assertUnrelated()
		out, err = engine.Status(ctx, p.ID)
		if err != nil || out.Succeeded != 101 || out.State != "succeeded" {
			t.Fatal(out, err)
		}
		_, err = engine.Execute(ctx, p.ID, listops.ExecuteRequest{Key: "background-retry-02"})
		if err != nil {
			t.Fatal(err)
		}
		_ = c.db.QueryRow(ctx, "select count(*) from sys_dw_tools where name like $1", prefix+"%").Scan(&count)
		if count != 101 {
			t.Fatal("retry duplicated background rows", count)
		}

		failedPlan, err := engine.StorePlan(ctx, p)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_, _ = c.db.Exec(ctx, "update sys_process set isactive='Y' where id=120281")
			_, _ = c.db.Exec(ctx, "delete from a_list_operation where id=$1", failedPlan.ID)
		})
		c.json("POST", "/a/operations/"+failedPlan.ID+"/execute", listops.ExecuteRequest{Key: "background-failure-01", Background: true}, 200, nil)
		if _, err = c.db.Exec(ctx, "update sys_process set isactive='N' where id=120281"); err != nil {
			t.Fatal(err)
		}
		publishMetadata(t, c)
		claim, err = c.app.System.ClaimOperation(ctx, "A-test-failure", failedPlan.ID)
		if err != nil || claim == nil {
			t.Fatal("failed import not claimed", err)
		}
		if err = c.app.System.Execute(ctx, "A-test-failure", *claim); err != nil {
			t.Fatal(err)
		}
		out, err = engine.Status(ctx, failedPlan.ID)
		if err != nil || out.State != "failed" || out.Message == "" || out.Succeeded != 0 {
			t.Fatal("C worker failure left A operation queued", out, err)
		}
	})
	t.Run("ImportUpdateCannotBorrowCreatePermission", func(t *testing.T) {
		id := c.create("sys_listuiconf", config("AOps-permission-existing"))
		_ = id
		_, err := c.db.Exec(ctx, "update sys_table set mask='AQ' where name='SYS_LISTUICONF'")
		if err != nil {
			t.Fatal(err)
		}
		defer c.db.Exec(ctx, "update sys_table set mask='AMDQ' where name='SYS_LISTUICONF'")
		publishMetadata(t, c)
		sheet := listops.Sheet{Rows: [][]string{{"name", "pagesize"}, {"AOps-permission-existing", "99"}}}
		p, err := engine.PrepareImport(ctx, "sys_listuiconf", sheet, listops.ImportOptions{Mode: "upsert"})
		if err != nil {
			t.Fatal(err)
		}
		if p.Rows[0].Error == "" {
			t.Fatal("upsert borrowed create permission for update")
		}
		if _, err = engine.PrepareImport(ctx, "sys_listuiconf", sheet, listops.ImportOptions{Mode: "update", UniqueKey: []string{"name"}}); err == nil {
			t.Fatal("update import ignored denied modify permission")
		}
	})
	t.Run("ExportDirectoryFilesStayWithTheirOwner", func(t *testing.T) {
		id := c.create("sys_dw_tools", map[string]any{"name": "AOps-artifact", "sys_dw_link": "x"})
		request := listops.ExportRequest{Query: listops.Query{Scope: "selected", IDs: []string{id}}, Format: "csv",
			Columns: []string{"sys_dw_link"}, Filename: "AOPS_ARTIFACT_" + listops.NewID()[:8]}
		artifact, err := engine.Export(ctx, "sys_dw_tools", request)
		if err != nil {
			t.Fatal(err)
		}
		var mask string
		_ = c.db.QueryRow(ctx, "select mask from sys_column where sys_table_id=150004 and dbname='SYS_DW_LINK'").Scan(&mask)
		defer c.db.Exec(ctx, "update sys_column set mask=$1 where sys_table_id=150004 and dbname='SYS_DW_LINK'", mask)
		_, err = c.db.Exec(ctx, "update sys_column set mask='0000000000' where sys_table_id=150004 and dbname='SYS_DW_LINK'")
		if err != nil {
			t.Fatal(err)
		}
		publishFixtureChanges(t, c)
		request.Filename += "_2"
		if _, err = engine.Export(ctx, "sys_dw_tools", request); err == nil {
			t.Fatal("export ignored field mask revocation")
		}
		if _, _, err = engine.Download(ctx, artifact.ID); err == nil {
			t.Fatal("historical export ignored field mask revocation")
		}
		_, _ = c.db.Exec(ctx, "update sys_column set mask=$1 where sys_table_id=150004 and dbname='SYS_DW_LINK'", mask)
		publishFixtureChanges(t, c)
		if _, _, err = engine.Download(ctx, artifact.ID); err != nil {
			t.Fatal("export directory file not downloadable", err)
		}
		_, _ = c.db.Exec(ctx, "update a_list_artifact set expires_at=now()-interval '1 second' where id=$1", artifact.ID)
		if _, _, err = engine.Download(ctx, artifact.ID); err != nil {
			t.Fatal("export directory file expired", err)
		}
		engine.Actor = 999
		if _, _, err = engine.Download(ctx, artifact.ID); err == nil {
			t.Fatal("artifact crossed owner boundary")
		}
		if err = engine.DeleteExports(ctx, []string{artifact.ID}); err != nil {
			t.Fatal(err)
		}
		engine.Actor = 1
		if _, _, err = engine.Download(ctx, artifact.ID); err != nil {
			t.Fatal("another user deleted the owner's export", err)
		}
		c.json("DELETE", "/data/sys_dw_tools/"+id, nil, 200, nil)
		if _, _, err = engine.Download(ctx, artifact.ID); err == nil {
			t.Fatal("historical export returned a deleted source row")
		}
		_ = engine.DeleteExports(ctx, []string{artifact.ID})
	})
}
