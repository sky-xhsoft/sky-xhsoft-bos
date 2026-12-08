package app

import (
	"bytes"
	"context"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
	"xh-sky/server/internal/store"

	"github.com/jackc/pgx/v5/pgxpool"

	"xh-sky/server/internal/meta"
)

// A failed per-request version check is logged; the request goes on with the
// registry already loaded instead of failing with 500.
func TestRouteKeepsRegistryWhenVersionCheckFails(t *testing.T) {
	db, err := pgxpool.New(context.Background(), "postgres://xh-sky@127.0.0.1:1/xh-sky?connect_timeout=2")
	if err != nil {
		t.Fatal(err)
	}
	db.Close() // Make the version query fail deterministically without dialing.
	a := &App{DB: db, mux: http.NewServeMux()}
	a.route("GET /api/a1f-probe", false, func(w http.ResponseWriter, _ *http.Request) error {
		write(w, 200, map[string]any{"ok": true})
		return nil
	})
	before := meta.Current()
	meta.MarkStale()
	t.Cleanup(meta.MarkStale)
	var logs bytes.Buffer
	output := log.Writer()
	log.SetOutput(&logs)
	response := httptest.NewRecorder()
	func() {
		defer log.SetOutput(output)
		a.ServeHTTP(response, httptest.NewRequest("GET", "/api/a1f-probe", nil))
	}()
	if response.Code != 200 || !strings.Contains(response.Body.String(), `"ok":true`) || meta.Current() != before {
		t.Fatalf("status %d, body %s, registry replaced %t", response.Code, response.Body.String(), meta.Current() != before)
	}
	if !strings.Contains(logs.String(), "metadata version check:") {
		t.Fatal("route did not log the failed version check")
	}
}

// A1 review: an editor draft is published into the runtime schema without any
// physical field. Loading that publication must leave it out of the registry, so
// model() answers 404 and its tree structure can be configured before migration.
func TestDraftTableStaysOutOfRegistry(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	tx, err := c.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	t.Cleanup(func() {
		// The rolled-back publication must not stay in the process registry.
		if err := meta.Refresh(context.Background(), c.db); err != nil {
			t.Error(err)
		}
	})
	var yesno int64
	if err = tx.QueryRow(ctx, "select id from xhsky_meta_runtime.sys_limitvalue_group where id=238 or name='YESNO' order by id limit 1").Scan(&yesno); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		"insert into xhsky_meta_runtime.sys_table(id,name,istree) values(979951,'A1F_DRAFT_TREE','Y')",
		"insert into xhsky_meta_runtime.sys_column(id,sys_table_id,dbname,isactive) values(979951,979951,'ID','Y')",
		"insert into xhsky_meta_runtime.sys_column(id,sys_table_id,dbname,isactive,ref_column_id) values(979952,979951,'PARENT_ID','Y',979951)",
		"update xhsky_meta_runtime.sys_table set pk_column_id=979951,parent_column_id=979952 where id=979951",
	} {
		if _, err = tx.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = tx.Exec(ctx, "insert into xhsky_meta_runtime.sys_column(id,sys_table_id,dbname,isactive,sys_limitvalue_group_id) values(979953"+
		",979951,'ISSUMMARY','Y',$1)", yesno); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, "update xhsky_meta_runtime.sys_table set summary_column_id=979953 where id=979951"); err != nil {
		t.Fatal(err)
	}
	var version int64
	if err = tx.QueryRow(ctx, "insert into xhsky_meta_published(snapshot,publisher) values('{}','a1f draft test') returning version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if err = meta.Refresh(ctx, tx); err != nil {
		t.Fatal(err)
	}
	if r := meta.Current(); r.Source() != meta.SourceRuntime || r.Version() != version {
		t.Fatalf("registry %s version %d, want runtime %d", r.Source(), r.Version(), version)
	}
	if meta.HasTable("a1f_draft_tree") || meta.TableName(979951) != "" {
		t.Fatal("draft without physical fields entered the registry")
	}
	ctx = context.WithValue(ctx, transactionKey{}, tx)
	var missing *apiError
	if _, err = c.app.model(ctx, "a1f_draft_tree"); !errors.As(err, &missing) || missing.status != 404 {
		t.Fatalf("model of a draft: %v", err)
	}
	tree, err := c.app.treeDefinition(ctx, 979951)
	if err != nil || tree == nil || tree.Parent != "parent_id" || tree.Summary != "issummary" {
		t.Fatalf("draft tree configuration rejected: %+v %v", tree, err)
	}
}

func TestRoutePollTimeoutPreservesHandlerBudget(t *testing.T) {
	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig(os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal("test database configuration unavailable")
	}
	if !store.IsTestDatabase(cfg.ConnConfig.Database) {
		t.Fatal("isolated test database required")
	}
	cfg.MaxConns = 1
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	held, err := db.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Release()
	a := &App{DB: db, mux: http.NewServeMux()}
	var remaining time.Duration
	a.route("GET /api/a2-poll", false, func(w http.ResponseWriter, r *http.Request) error {
		deadline, _ := r.Context().Deadline()
		remaining = time.Until(deadline)
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
	meta.MarkStale()
	t.Cleanup(meta.MarkStale)
	start := time.Now()
	out := httptest.NewRecorder()
	a.ServeHTTP(out, httptest.NewRequest("GET", "/api/a2-poll", nil))
	if time.Since(start) < meta.PollTimeout || out.Code != http.StatusNoContent || remaining < 15*time.Second-meta.PollTimeout/2 {
		t.Fatalf("elapsed=%v status=%d remaining handler time=%v", time.Since(start), out.Code, remaining)
	}
}

func TestPublicationPollAfterOuterCommit(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	if err := meta.Load(ctx, c.db); err != nil {
		t.Fatal(err)
	}
	for _, commit := range []bool{false, true} {
		old := meta.Current().Version()
		r := httptest.NewRequest("POST", "/api/b/commands/RELOAD_SCHEMA", strings.NewReader(`{"confirmed":true}`))
		r.SetPathValue("command", "RELOAD_SCHEMA")
		r.Header.Set("Content-Type", "application/json")
		r.AddCookie(c.cookie)
		r = r.WithContext(context.WithValue(r.Context(), userKey, identity{ID: 1, Name: "a2"}))
		out := httptest.NewRecorder()
		rollback := errors.New("test rollback")
		err := c.app.withSnapshot(out, r, func(w http.ResponseWriter, r *http.Request) error {
			if err := c.app.systemCommand(w, r); err != nil {
				return err
			}
			// A different request uses up the poll opportunity after the command
			// savepoint is released, while the outer transaction is still open.
			meta.MarkStale()
			if err := meta.Poll(ctx, c.db); err != nil {
				return err
			}
			if meta.Current().Version() != old {
				t.Fatal("uncommitted version visible")
			}
			if !commit {
				return rollback
			}
			return nil
		})
		if !commit && !errors.Is(err, rollback) || commit && err != nil {
			t.Fatal(err)
		}
		if err = meta.Poll(ctx, c.db); err != nil {
			t.Fatal(err)
		}
		if (meta.Current().Version() > old) != commit || commit && out.Code != 200 {
			t.Fatalf("commit=%t version %d -> %d, response %d %s", commit, old, meta.Current().Version(), out.Code, out.Body.String())
		}
	}
}

func TestRefByDefinitionsRespectTenant(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	tx, err := c.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	ctx = context.WithValue(context.WithValue(ctx, transactionKey{}, tx), userKey, identity{ID: 1})
	_, err = tx.Exec(ctx, `insert into xhsky_meta_runtime.sys_refbytable
		(id,description,sys_table_id,sys_refby_table_id,sys_refby_column_id,isactive,assoctype,displaymode,sys_client_id)
		select 989710+i,'A2-'||i,971000,971000,field,'Y','1','T',tenant
		from (select sys_client_id from xhsky_user where id=1) u,
		lateral (values(1,971003,null::bigint),(2,971007,u.sys_client_id),(3,971008,u.sys_client_id+1)) v(i,field,tenant)`)
	if err != nil {
		t.Fatal(err)
	}
	m, err := c.app.model(ctx, "q4_test_tree_node")
	if err != nil {
		t.Fatal(err)
	}
	tabs := map[string]bool{}
	for _, tab := range m.Tabs {
		tabs[tab.Label] = true
	}
	if !tabs["A2-1"] || !tabs["A2-2"] || tabs["A2-3"] {
		t.Fatalf("visible tabs %v", tabs)
	}
	r := httptest.NewRequestWithContext(ctx, "POST", "/api/data/q4_test_tree_node", nil)
	keys, err := c.app.lockOneToOne(r, tx, m)
	if err != nil || !slices.Contains(keys, "parent_id") || !slices.Contains(keys, "region") || slices.Contains(keys, "private_note") {
		t.Fatalf("one-to-one keys %v: %v", keys, err)
	}
}

func TestExistingSensitiveFieldsStayPrivate(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	for table, keys := range map[string][]string{"sys_users": {"password", "passwordhash", "emailverify", "login_ip_rule"}} {
		var model Model
		c.json("GET", "/meta/"+table, nil, 200, &model)
		var id int64
		if err := c.db.QueryRow(context.Background(), "select min(id) from "+meta.Quote(table)).Scan(&id); err != nil {
			t.Fatal(err)
		}
		path := "/data/" + table + "/" + str(id)
		var row map[string]any
		c.json("GET", path, nil, 200, &row)
		for _, key := range keys {
			if _, leaked := row[key]; leaked || model.field(key) != nil {
				t.Fatalf("%s.%s exposed", table, key)
			}
			out := c.send("PATCH", path, map[string]any{key: "a2-test"})
			if out.Code != 403 && out.Code != 422 {
				t.Fatalf("%s.%s write status %d", table, key, out.Code)
			}
		}
	}
}
