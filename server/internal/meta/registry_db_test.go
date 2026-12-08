package meta_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/store"
)

// publishedDB is the installed (migrated, seeded and published) test database.
func publishedDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("DATABASE_URL is not set; run through scripts/go-test.sh")
	}
	ctx := context.Background()
	db, err := store.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	var name string
	if err = db.QueryRow(ctx, "select current_database()").Scan(&name); err != nil || !store.IsTestDatabase(name) {
		t.Fatal("registry tests require an isolated xhsky_test database", err)
	}
	return db
}

func latestVersion(t *testing.T, db meta.Querier) int64 {
	t.Helper()
	var version int64
	if err := db.QueryRow(context.Background(), "select coalesce(max(version),0) from xhsky_meta_published").Scan(&version); err != nil {
		t.Fatal(err)
	}
	return version
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatal("timed out waiting for " + what)
}

func TestRegistryLoadsPublishedRuntime(t *testing.T) {
	db := publishedDB(t)
	s := meta.NewRegistryStore()
	if err := s.Load(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	r := s.Current()
	if r.Source() != meta.SourceRuntime || r.Version() != latestVersion(t, db) {
		t.Fatalf("loaded %s version %d", r.Source(), r.Version())
	}
	for id, table := range map[int64]string{10009: "sys_syscommand", 10010: "sys_table", 10003: "sys_column", 21967: "sys_v_param"} {
		if r.TableName(id) != table || !r.HasColumn(table, "id") {
			t.Errorf("missing installed table %d: %s", id, table)
		}
	}
	if r.RealTable("sys_syscommand") != "sys_directory" || r.RealTable("sys_v_param") != "sys_param" ||
		r.HasColumn("sys_users", "passwordhash") {
		t.Fatal("installed module mappings or credential whitelist changed")
	}
}

func TestRegistryStaysEmptyBeforeFirstPublication(t *testing.T) {
	db := publishedDB(t)
	ctx := context.Background()
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "delete from xhsky_meta_published"); err != nil {
		t.Fatal(err)
	}
	s := meta.NewRegistryStore()
	if err = s.Load(ctx, tx); err != nil {
		t.Fatal(err)
	}
	if err = s.Refresh(ctx, tx); err != nil {
		t.Fatal(err)
	}
	if s.Current().Source() != meta.SourceEmpty || s.Current().Version() != 0 || len(s.Current().Tables()) != 0 {
		t.Fatal("unpublished database must expose no identifiers")
	}
}

// Two stores with their own listening connections stand for the API and worker
// processes. A publication on a third connection reaches both only after commit.
func TestRegistryFollowsPublicationAcrossConnections(t *testing.T) {
	db := publishedDB(t)
	ctx, cancel := context.WithCancel(context.Background())
	var watchers sync.WaitGroup
	defer watchers.Wait()
	defer cancel()
	connect := func(ctx context.Context) (*pgx.Conn, error) { return pgx.Connect(ctx, os.Getenv("DATABASE_URL")) }
	api, worker := meta.NewRegistryStore(), meta.NewRegistryStore()
	for _, s := range []*meta.RegistryStore{api, worker} {
		watchers.Add(1)
		go func() {
			defer watchers.Done()
			s.Watch(ctx, connect, nil)
		}()
	}
	before := latestVersion(t, db)
	eventually(t, "listeners to load the current publication", func() bool {
		return api.Current().Version() == before && worker.Current().Version() == before
	})
	if api.Current().HasTable("a1_registry_probe") {
		t.Fatal("probe table already published")
	}

	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	if _, err = tx.Exec(ctx, "create table public.a1_registry_probe(id bigint,sys_client_id bigint,sys_org_id bigint)"); err != nil {
		t.Fatal(err)
	}
	var paramID int64
	if err = tx.QueryRow(ctx, "select id from xhsky_meta_runtime.sys_table where lower(name)='crm_product_category'").Scan(&paramID); err != nil {
		t.Fatal(err)
	}
	// A table known only to the runtime schema, mapped by REALTABLE_ID (A6).
	if _, err = tx.Exec(ctx, `insert into xhsky_meta_runtime.sys_table(id,name,realtable_id) values(979901,'A1_REGISTRY_PROBE',$1)`, paramID); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `insert into xhsky_meta_runtime.sys_column(id,sys_table_id,dbname,isactive,xhsky_source)
 values(979901,979901,'ID','Y','{"physical":true,"key":"id"}'),(979902,979901,'SYS_TABLE_ID;NAME','Y','{"physical":false,"key":"table_name"}'),
 (979905,979901,'SYS_CLIENT_ID','Y','{"physical":true,"key":"sys_client_id"}'),
 (979906,979901,'SYS_ORG_ID','Y','{"physical":true,"key":"sys_org_id"}')`); err != nil {
		t.Fatal(err)
	}
	// An editor draft awaiting its physical migration: published rows, no physical field.
	if _, err = tx.Exec(ctx, `insert into xhsky_meta_runtime.sys_table(id,name,realtable_id) values(979902,'A1_REGISTRY_DRAFT',$1)`, paramID); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `insert into xhsky_meta_runtime.sys_column(id,sys_table_id,dbname) values(979903,979902,'ID'),(979904,979902,'NAME')`); err != nil {
		t.Fatal(err)
	}
	var version int64
	if err = tx.QueryRow(ctx, `insert into xhsky_meta_published(snapshot,publisher) values('{}','registry test') returning version`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		for _, sql := range []string{"drop table public.a1_registry_probe", "delete from xhsky_meta_runtime.sys_column where sys_table_id in(979901,979902)",
			"delete from xhsky_meta_runtime.sys_table where id in(979901,979902)", "delete from xhsky_meta_published where publisher='registry test'"} {
			if _, err := db.Exec(ctx, sql); err != nil {
				t.Error(err)
			}
		}
	})
	if err = meta.Notify(ctx, tx, version); err != nil {
		t.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond)
	for _, s := range []*meta.RegistryStore{api, worker} {
		if s.Current().Version() != before || s.Current().HasTable("a1_registry_probe") {
			t.Fatal("an uncommitted publication reached a listener")
		}
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	for name, s := range map[string]*meta.RegistryStore{"api": api, "worker": worker} {
		eventually(t, name+" to reload", func() bool { return s.Current().Version() == version })
		r := s.Current()
		if !r.HasTable("a1_registry_probe") || !r.HasColumn("a1_registry_probe", "id") || r.HasColumn("a1_registry_probe", "table_name") ||
			r.TableName(979901) != "a1_registry_probe" || r.RealTable("a1_registry_probe") != "crm_product_category" {
			t.Fatalf("%s registry did not reload the publication", name)
		}
		if r.HasTable("a1_registry_draft") || r.TableName(979902) != "" || r.RealTable("a1_registry_draft") != "" {
			t.Fatalf("%s registry published a draft without physical fields", name)
		}
	}

	// Without a listener, the per-request version check reloads on its own.
	plain := meta.NewRegistryStore()
	if err = plain.Refresh(ctx, db); err != nil {
		t.Fatal(err)
	}
	if plain.Current().Version() != version || !plain.Current().HasTable("a1_registry_probe") {
		t.Fatal("version check did not reload")
	}
	loaded := plain.Current()
	if err = plain.Refresh(ctx, db); err != nil || plain.Current() != loaded {
		t.Fatal("an unchanged version must not reload", err)
	}
}

// An unsafe version must never replace an already usable registry. The prior
// snapshot still protects a tenant column even after the physical column is lost.
func TestRegistryRetainsVersionOnMissingBoundary(t *testing.T) {
	ctx := context.Background()
	db := publishedDB(t)
	s := meta.NewRegistryStore()
	if err := s.Load(ctx, db); err != nil {
		t.Fatal(err)
	}
	good := s.Current()
	for _, tc := range []struct{ name, setup, missing string }{
		{"inactive", "update xhsky_meta_runtime.sys_column set isactive='N' where id=187901", "sys_option.sys_client_id"},
		{"deleted", "delete from xhsky_meta_runtime.sys_column where id=187902", "sys_option.sys_org_id"},
		{"previous", `create table public.a2_old_boundary(id bigint);
		 insert into xhsky_meta_runtime.sys_table(id,name) values (989701,'A2_OLD_BOUNDARY');
		 insert into xhsky_meta_runtime.sys_column(id,sys_table_id,dbname,isactive) values(989702,989701,'ID','Y');
		 insert into xhsky_meta_published(snapshot,publisher) values
		 ('{"sys_table":[{"id":989701,"name":"A2_OLD_BOUNDARY"}],"sys_column":[{"sys_table_id":989701,"dbname":"SYS_ORG_ID","isactive":"Y"}]}','prior')`,
			"a2_old_boundary.sys_org_id"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, err := db.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(ctx)
			if _, err = tx.Exec(ctx, tc.setup); err != nil {
				t.Fatal(err)
			}
			if _, err = tx.Exec(ctx, `insert into xhsky_meta_published(snapshot,publisher) values('{}','unsafe test')`); err != nil {
				t.Fatal(err)
			}
			err = s.Refresh(ctx, tx)
			if err == nil || !strings.Contains(err.Error(), tc.missing) || s.Current() != good {
				t.Fatalf("reload: %v, registry replaced: %t", err, s.Current() != good)
			}
		})
	}
}

type listenDeadline chan time.Duration

func (d listenDeadline) TraceQueryStart(ctx context.Context, _ *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	if strings.HasPrefix(q.SQL, "listen ") {
		deadline, _ := ctx.Deadline()
		select {
		case d <- time.Until(deadline):
		default:
		}
	}
	return ctx
}
func (listenDeadline) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func TestWatchReconnectsAfterRefreshTimeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 18*time.Second)
	defer cancel()
	db := publishedDB(t)
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	if _, err = tx.Exec(ctx, "lock table xhsky_meta_published in access exclusive mode"); err != nil {
		t.Fatal(err)
	}
	s := meta.NewRegistryStore()
	events := make(chan string, 1)
	done := make(chan struct{})
	deadlines := make(listenDeadline, 1)
	config := db.Config().ConnConfig
	config.Tracer = deadlines
	go func() {
		defer close(done)
		s.Watch(ctx, func(ctx context.Context) (*pgx.Conn, error) { return pgx.ConnectConfig(ctx, config) }, func(f string, args ...any) {
			select {
			case events <- fmt.Sprintf(f, args...):
			default:
			}
		})
	}()
	defer func() { cancel(); <-done }()
	select {
	case msg := <-events:
		select {
		case remaining := <-deadlines:
			if remaining <= 0 || remaining > 6*time.Second {
				t.Fatalf("LISTEN deadline %v", remaining)
			}
		default:
			t.Fatal("missing LISTEN")
		}
		if !strings.Contains(msg, "timeout") && !strings.Contains(msg, "deadline exceeded") {
			t.Fatal(msg)
		}
	case <-ctx.Done():
		t.Fatal("listener did not time out while refreshing")
	}
	if err = tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	eventually(t, "listener recovery", func() bool { return s.Current().Source() == meta.SourceRuntime })
}
