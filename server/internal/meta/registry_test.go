package meta

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// idColumns gives each table the physical id field a published table has.
func idColumns(tables ...int64) []registryColumn {
	out := make([]registryColumn, 0, len(tables))
	for _, table := range tables {
		out = append(out, registryColumn{table: table, dbname: "ID"})
	}
	return out
}

// useRegistry makes r the process registry for one test.
func useRegistry(t *testing.T, r *Registry) {
	t.Helper()
	previous := registry
	registry = NewRegistryStore()
	registry.set(r)
	t.Cleanup(func() { registry = previous })
}

func TestRegistryBuild(t *testing.T) {
	r := buildRegistry(3, SourceRuntime, []registryTable{{id: 1, name: "R_ONE"}, {id: 2, name: "R_TWO"}}, []registryColumn{
		{table: 1, dbname: "ID"},
		{table: 1, dbname: "NAME"},
		{table: 1, dbname: "SYS_TABLE_ID;NAME"},
		{table: 1, dbname: "NOTE"},
		{table: 2, dbname: "ID"},
		{table: 9, dbname: "ID"},
	})
	if r.Version() != 3 || r.Source() != SourceRuntime {
		t.Fatal("version and source")
	}
	if !r.HasTable("r_one") || r.HasTable("R_ONE") || r.HasTable("missing") {
		t.Fatal("tables are lower-case names")
	}
	if !r.HasColumn("r_one", "name") || r.HasColumn("r_one", "table_name") || !r.HasColumn("r_one", "note") || r.HasColumn("missing", "id") {
		t.Fatal("only physical fields are columns")
	}
	if !slices.Equal(r.Tables(), []string{"r_one", "r_two"}) || !slices.Equal(r.Columns("r_one"), []string{"id", "name", "note"}) {
		t.Fatal("sorted listings", r.Tables(), r.Columns("r_one"))
	}
	if r.TableName(2) != "r_two" || r.TableName(9) != "" || len(r.TableNames()) != 2 {
		t.Fatal("table ids")
	}
	names := r.TableNames()
	names[1] = "changed"
	if r.TableName(1) != "r_one" {
		t.Fatal("TableNames must return a copy")
	}
	if r.Check("r_one", "name") != nil || r.Check("r_one", "note") != nil || r.Check("r_one", "name;drop") == nil {
		t.Fatal("check")
	}
}

// Drafts without a physical id field and names outside the identifier rule never
// enter the registry, nor do their logical mappings.
func TestRegistrySkipsDraftsAndInvalidNames(t *testing.T) {

	r := buildRegistry(4, SourceRuntime, []registryTable{
		{id: 1, name: "R_BASE"}, {id: 2, name: "R_DRAFT", real: 1}, {id: 3, name: "R-BAD"}, {id: 4, name: "R_VIEW", real: 2},
	}, []registryColumn{
		{table: 1, dbname: "ID"},
		{table: 1, dbname: "BAD;DROP"},
		{table: 2, dbname: "NAME"},
		{table: 3, dbname: "ID"},
		{table: 4, dbname: "ID"},
	})
	if !r.HasTable("r_base") || r.HasTable("r_draft") || r.HasTable("r-bad") || !r.HasTable("r_view") {
		t.Fatal("tables", r.Tables())
	}
	if r.TableName(2) != "" || r.TableName(3) != "" || len(r.TableNames()) != 2 {
		t.Fatal("skipped tables must not resolve by id", r.TableNames())
	}
	if r.RealTable("r_draft") != "" || r.RealTable("r_view") != "" {
		t.Fatal("mappings from or to a draft must be skipped")
	}
	if !slices.Equal(r.Columns("r_base"), []string{"id"}) {
		t.Fatal("invalid column key kept", r.Columns("r_base"))
	}
}

// An empty published version stays empty and is cached at its actual version.
func TestLoadWithoutRuntimeTablesKeepsVersion(t *testing.T) {
	db := &fakeQuerier{version: 7}
	r, err := loadRegistry(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	if r.Version() != 7 || r.Source() != SourceRuntime || r.HasTable("sys_table") {
		t.Fatalf("version %d source %s", r.Version(), r.Source())
	}
	s := NewRegistryStore()
	s.set(r)
	if err = s.Refresh(context.Background(), db); err != nil || s.Current() != r || db.loads != 1 {
		t.Fatal("unchanged version reloaded", err, db.loads)
	}
}

// fakeQuerier answers the version query and an empty runtime schema.
type fakeQuerier struct {
	mu       sync.Mutex
	version  int64
	err      error
	versions int
	loads    int
}

type fakeRow struct {
	scan func(...any) error
}

func (r fakeRow) Scan(dest ...any) error { return r.scan(dest...) }

func (q *fakeQuerier) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	q.mu.Lock()
	defer q.mu.Unlock()
	if strings.HasPrefix(sql, "select to_regclass('xhsky_meta_runtime.sys_workflow_binding')") {
		// loadRegistry probes whether the workflow binding table exists; answer "yes" so
		// the registry statement is sent unchanged.
		return fakeRow{func(dest ...any) error {
			*dest[0].(*bool) = true
			return nil
		}}
	}
	if sql == registrySQL {
		q.loads++
		return fakeRow{func(dest ...any) error {
			*dest[0].(*int64), *dest[1].(*[]byte), *dest[2].(*[]byte) = q.version, []byte("[]"), []byte("[]")
			return nil
		}}
	}
	q.versions++
	version, err := q.version, q.err
	return fakeRow{func(dest ...any) error {
		if err != nil {
			return err
		}
		*dest[0].(*int64) = version
		return nil
	}}
}

func (q *fakeQuerier) counts() (int, int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.versions, q.loads
}

// The per-request check queries the version at most once per interval, skips while
// a reload holds the lock, returns errors without touching the registry, and checks
// at once after MarkStale.
func TestPollThrottlesAndNeverWaits(t *testing.T) {
	s := NewRegistryStore()
	db := &fakeQuerier{version: 5}
	ctx := context.Background()
	if err := s.Poll(ctx, db); err != nil || s.Current().Version() != 5 {
		t.Fatal("first poll must load", err, s.Current().Version())
	}
	db.mu.Lock()
	db.version = 6
	db.mu.Unlock()
	for range 20 {
		if err := s.Poll(ctx, db); err != nil {
			t.Fatal(err)
		}
	}
	// The first poll: one check plus the version read of loadRegistry.
	if versions, _ := db.counts(); versions != 2 || s.Current().Version() != 5 {
		t.Fatalf("throttled polls queried %d times", versions)
	}

	s.MarkStale()
	s.loading.Lock()
	done := make(chan error, 1)
	go func() { done <- s.Poll(ctx, db) }()
	select {
	case err := <-done:
		if err != nil || s.Current().Version() != 5 {
			t.Fatal("poll during a reload must keep the current registry", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("poll waited for a reload in progress")
	}
	s.loading.Unlock()

	if err := s.Poll(ctx, db); err != nil || s.Current().Version() != 6 {
		t.Fatal("skipping a busy loader must leave the next check due", err, s.Current().Version())
	}

	// Simulate expiry and check that ordinary requests resume polling.
	s.polled.Store(time.Now().Add(-PollInterval).UnixNano())
	if err := s.Poll(ctx, db); err != nil {
		t.Fatal(err)
	}
	if versions, loads := db.counts(); versions != 5 || loads != 2 {
		t.Fatalf("after interval expiry: %d version queries, %d loads", versions, loads)
	}

	current := s.Current()
	db.mu.Lock()
	db.err = errors.New("database unavailable")
	db.mu.Unlock()
	s.MarkStale()
	if err := s.Poll(ctx, db); err == nil || s.Current() != current {
		t.Fatal("failed check must report the error and keep the registry")
	}
}

func TestPhysicalColumnRule(t *testing.T) {
	for _, field := range []string{"ID", "OwnerID", "MODIFIERID", "CREATIONDATE", "MODIFIEDDATE", "ISACTIVE", "A_1"} {
		if key, ok := PhysicalColumn(field); !ok || key != strings.ToLower(field) {
			t.Errorf("physical %q: %q %v", field, key, ok)
		}
	}
	for _, field := range []string{"(T.ID+100)", "ID+1", "SYS_TABLE_ID;NAME", "_id", "1id", "", "ID ", "a.b"} {
		if _, ok := PhysicalColumn(field); ok {
			t.Errorf("nonphysical %q", field)
		}
	}
}

// Package accessors read the swapped registry; concurrent swaps are race free.
func TestRegistrySwapIsRaceFree(t *testing.T) {
	first := buildRegistry(1, SourceRuntime, []registryTable{{id: 1, name: "S_ONE"}}, []registryColumn{
		{table: 1, dbname: "ID"}})
	second := buildRegistry(2, SourceRuntime, []registryTable{{id: 2, name: "S_TWO"}}, []registryColumn{
		{table: 2, dbname: "ID"}})
	useRegistry(t, first)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range 500 {
				if i == 0 {
					if j%2 == 0 {
						registry.set(second)
					} else {
						registry.set(first)
					}
					continue
				}
				r := Current()
				if r.HasTable("s_one") == r.HasTable("s_two") || r.Check(r.Tables()[0], "id") != nil {
					t.Error("inconsistent registry view")
					return
				}
				_ = TableName(1) + RealTable("s_one") + Storage("s_two")
			}
		}()
	}
	wg.Wait()
}

func TestUnpublishedRegistryRejectsDraftAccess(t *testing.T) {
	ctx := context.Background()
	db := &fakeQuerier{}
	s := NewRegistryStore()
	if err := s.Load(ctx, db); err != nil {
		t.Fatal(err)
	}
	if r := s.Current(); r.Source() != SourceEmpty || r.Version() != 0 || len(r.Tables()) != 0 ||
		r.Check("sys_table", "id") == nil || db.loads != 0 {
		t.Fatal("an unpublished database exposed draft fields")
	}
	if _, err := TransactionRegistry(ctx, db); err == nil {
		t.Fatal("a business transaction must require a publication")
	}
}

type delayedRegistryQuery struct {
	*fakeQuerier
	read    chan struct{}
	release chan struct{}
}

func (q delayedRegistryQuery) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	row := q.fakeQuerier.QueryRow(ctx, sql, args...)
	if sql != registrySQL {
		return row
	}
	return fakeRow{func(dest ...any) error {
		err := row.Scan(dest...)
		close(q.read)
		<-q.release
		return err
	}}
}

func TestOlderRefreshCannotReplaceCommittedRegistry(t *testing.T) {
	for _, name := range []string{"Poll", "Refresh"} {
		t.Run(name, func(t *testing.T) {
			store := NewRegistryStore()
			db := delayedRegistryQuery{&fakeQuerier{version: 2}, make(chan struct{}), make(chan struct{})}
			refresh := store.Refresh
			if name == "Poll" {
				refresh = store.Poll
			}
			done := make(chan error, 1)
			go func() { done <- refresh(context.Background(), db) }()
			select {
			case <-db.read:
			case err := <-done:
				t.Fatalf("refresh completed before reading the registry: %v", err)
			case <-time.After(5 * time.Second):
				close(db.release)
				t.Fatal("refresh never read the registry")
			}
			// Equivalent to the cache installation after the business transaction
			// obtained its policy lock, while the listener still holds its old row.
			newer := buildRegistry(3, SourceRuntime, nil, nil)
			store.set(newer)
			close(db.release)
			if err := <-done; err != nil || store.Current() != newer {
				t.Fatalf("registry version %d, err %v", store.Current().Version(), err)
			}
		})
	}
}
