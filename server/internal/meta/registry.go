package meta

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"xh-sky/server/migrations"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Registry is one immutable view of the published physical tables and fields.
// A process swaps whole registries under a lock, so readers never observe a
// half-loaded publication and never race with a reload.
type Registry struct {
	workflow    map[string]map[string]string
	stateFields map[string]string
	version     int64
	source      string
	columns     map[string]map[string]bool
	ids         map[int64]string
	shared      map[string]bool
	real        map[string]string
}

// Registry sources.
const (
	SourceEmpty   = "empty"
	SourceRuntime = "runtime"
)

// NotifyChannel carries the published version. Publish sends it inside the
// publication transaction, so PostgreSQL delivers it only after commit.
const NotifyChannel = "xhsky_meta_published"

// Querier is the read side shared by pools, connections and transactions.
type Querier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

// Execer sends the publication notification within the caller's transaction.
type Execer interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

type registryTable struct {
	shared bool
	id     int64
	name   string
	real   int64
}

type registryColumn struct {
	table  int64
	dbname string
}

var physicalIdentifier = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)

// FirstUserTableID begins the table ID range allocated after the installed catalog.
const FirstUserTableID int64 = 1000000

// IsIsolationColumn identifies the two physical columns supplied by the server.
func IsIsolationColumn(key string) bool { return key == "sys_client_id" || key == "sys_org_id" }

// PhysicalColumn classifies the published DBNAME before looking in pg_attribute.
func PhysicalColumn(dbname string) (string, bool) {
	if !physicalIdentifier.MatchString(dbname) {
		return "", false
	}
	return strings.ToLower(dbname), true
}

func buildRegistry(version int64, source string, tables []registryTable, columns []registryColumn) *Registry {
	r := &Registry{version: version, source: source, columns: map[string]map[string]bool{}, ids: map[int64]string{}, shared: map[string]bool{},
		real: map[string]string{}}
	physical := map[int64]map[string]bool{}
	for _, c := range columns {
		// Names outside the identifier rule could never be quoted; skip them.
		if key, ok := PhysicalColumn(c.dbname); ok && !migrations.SensitiveColumn(key) {
			if physical[c.table] == nil {
				physical[c.table] = map[string]bool{}
			}
			physical[c.table][key] = true
		}
	}
	// Only tables with a physical id field are published storage. Editor drafts
	// without migrated storage never enter the registry.
	for _, t := range tables {
		name := strings.ToLower(t.name)
		if !ident.MatchString(name) || migrations.ForbiddenTable(name) || !physical[t.id]["id"] {
			continue
		}
		if t.shared {
			r.shared[name] = true
		}
		r.ids[t.id] = name
		r.columns[name] = physical[t.id]
	}
	// A logical table stores its rows in the table named by SYS_TABLE.REALTABLE_ID.
	for _, t := range tables {
		name := r.ids[t.id]
		if name == "" || t.real == 0 || t.real == t.id {
			continue
		}
		if real := r.ids[t.real]; real != "" && real != name {
			r.real[name] = real
		}
	}
	return r
}

// Version is the xhsky_meta_published version, or zero before the first publication.
func (r *Registry) Version() int64 { return r.version }

// CrossTenantShared reports the explicit policy of the published form.
func (r *Registry) CrossTenantShared(table string) bool { return r.shared[table] }

// Source reports whether the registry came from the empty state or the runtime schema.
func (r *Registry) Source() string { return r.source }

// HasTable reports whether the table is published with physical storage.
func (r *Registry) HasTable(table string) bool { return r.columns[table] != nil }

// HasColumn reports whether the published table has the physical column.
func (r *Registry) HasColumn(table, key string) bool { return r.columns[table][key] }

// Tables lists the published tables in name order.
func (r *Registry) Tables() []string {
	out := make([]string, 0, len(r.columns))
	for name := range r.columns {
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}

// Columns lists the physical columns of a published table in key order.
func (r *Registry) Columns(table string) []string {
	out := make([]string, 0, len(r.columns[table]))
	for key := range r.columns[table] {
		out = append(out, key)
	}
	slices.Sort(out)
	return out
}

// TableName resolves a published SYS_TABLE id to its lower-case name ("" when unknown).
func (r *Registry) TableName(id int64) string { return r.ids[id] }

// TableNames copies the published SYS_TABLE id to name map.
func (r *Registry) TableNames() map[int64]string {
	out := make(map[int64]string, len(r.ids))
	for id, name := range r.ids {
		out[id] = name
	}
	return out
}

// RealTable returns the table holding a logical table's rows ("" for ordinary tables).
func (r *Registry) RealTable(table string) string { return r.real[table] }

// Check accepts only published identifiers; metadata never becomes free SQL.
func (r *Registry) Check(table, key string) error {
	if !ident.MatchString(table) || !ident.MatchString(key) || !r.columns[table][key] {
		return fmt.Errorf("unpublished table or column")
	}
	return nil
}

// RegistryStore holds the current registry of one process. Tests create separate
// stores to stand for separate API and worker processes.
type RegistryStore struct {
	mu      sync.RWMutex
	current *Registry
	loading sync.Mutex
	polled  atomic.Int64 // UnixNano of the last per-request version check
}

// PollInterval is the minimum time between two per-request version checks.
const PollInterval = time.Second
const PollTimeout = 350 * time.Millisecond
const listenerTimeout = 5 * time.Second

// NewRegistryStore exposes no fields until a publication is loaded.
func NewRegistryStore() *RegistryStore {
	return &RegistryStore{current: buildRegistry(0, SourceEmpty, nil, nil)}
}

// Current returns the registry in use; it stays valid after later reloads.
func (s *RegistryStore) Current() *Registry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.current
}

func (s *RegistryStore) set(r *Registry) {
	s.mu.Lock()
	// A background query can finish after a transaction has installed a newer publication.
	if s.current == nil || r.version >= s.current.version {
		s.current = r
	}
	s.mu.Unlock()
}

// Load reads the latest publication. A database without a publication exposes no fields.
func (s *RegistryStore) Load(ctx context.Context, db Querier) error {
	s.loading.Lock()
	defer s.loading.Unlock()
	r, err := loadRegistry(ctx, db)
	if err != nil {
		return err
	}
	s.set(r)
	return nil
}

// Refresh checks the version immediately and waits for any necessary reload.
func (s *RegistryStore) Refresh(ctx context.Context, db Querier) error {
	version, err := publishedVersion(ctx, db)
	if err != nil {
		return err
	}
	if version <= s.Current().version {
		return nil
	}
	s.loading.Lock()
	defer s.loading.Unlock()
	if s.Current().version >= version {
		return nil // another request already reloaded
	}
	r, err := loadRegistry(ctx, db)
	if err != nil {
		return err
	}
	s.set(r)
	return nil
}

// Poll is the per-request fallback for a missed notification. It checks the
// version at most once per PollInterval and never waits for a reload already in
// progress: the request keeps the current registry instead.
func (s *RegistryStore) Poll(ctx context.Context, db Querier) error {
	if !s.loading.TryLock() {
		return nil
	}
	defer s.loading.Unlock()
	now := time.Now().UnixNano()
	if now-s.polled.Load() < int64(PollInterval) {
		return nil
	}
	s.polled.Store(now)
	version, err := publishedVersion(ctx, db)
	if err != nil || version <= s.Current().version {
		return err
	}
	r, err := loadRegistry(ctx, db)
	if err != nil {
		return err
	}
	s.set(r)
	return nil
}

// MarkStale lets the next Poll check the version at once; a process calls it
// after publishing so its own following requests see the new publication.
func (s *RegistryStore) MarkStale() { s.polled.Store(0) }

func publishedVersion(ctx context.Context, db Querier) (int64, error) {
	var version int64
	err := db.QueryRow(ctx, "select coalesce(max(version),0) from xhsky_meta_published").Scan(&version)
	return version, err
}

// One statement reads the version with its tables and fields, so a concurrent
// publication can never mix two versions into one registry.
const registrySQL = `with forms as (
 select t.id,lower(t.name) as name,t.realtable_id as real,t.props,to_regclass('public.'||quote_ident(lower(t.name))) as rel
 from xhsky_meta_runtime.sys_table t
),
 bindings as (select sys_table_id id,definition->'roles' roles from xhsky_meta_runtime.sys_workflow_binding),
 models as (select sys_table_id id,definition->>'field' field from xhsky_meta_runtime.sys_state_model),
 previous as (
 select snapshot from xhsky_meta_published order by version desc limit 1 offset 1
), prior_boundary as materialized (
 select (c->>'sys_table_id')::bigint as id,lower(c->>'dbname') as key,lower(t->>'name') as name
 from previous, lateral jsonb_array_elements(snapshot->'sys_column') c
 join lateral jsonb_array_elements(snapshot->'sys_table') t on t->>'id'=c->>'sys_table_id'
 where c->>'isactive'='Y' and lower(c->>'dbname') in ('sys_client_id','sys_org_id')
 and ((t->>'id')::bigint<1000000 or coalesce((c->>'xhsky_physical')::boolean,
      (c->'xhsky_unbuilt_boundary') is distinct from 'true'::jsonb and (t->>'isactive'='Y' or exists (
       select from pg_attribute a where a.attrelid=to_regclass('public.'||quote_ident(lower(t->>'name')))
       and a.attname=lower(c->>'dbname') and a.attnum>0 and not a.attisdropped))))
), fields as (
 select f.id,c.dbname from forms f join xhsky_meta_runtime.sys_column c on c.sys_table_id=f.id
 join pg_attribute a on a.attrelid=f.rel and a.attname=lower(c.dbname) and a.attnum>0 and not a.attisdropped
 where c.isactive='Y'
)
select coalesce((select max(version) from xhsky_meta_published),0),
 coalesce((select jsonb_agg(jsonb_build_object('id',f.id,'name',f.name,'real',f.real,'props',f.props,'roles',b.roles,'stateField',m.field,'base',c.relkind in ('r','p'))) from forms f left join bindings b on b.id=f.id left join models m on m.id=f.id left` +
	` join pg_class c on c.oid=f.rel),'[]'),
 coalesce((select jsonb_agg(jsonb_build_object('id',id,'dbname',dbname)) from fields),'[]'),
 array(select f.name||'.'||k from forms f cross join unnest(array['sys_client_id','sys_org_id']) k
 where (exists(select from pg_attribute a where a.attrelid=f.rel and a.attname=k and a.attnum>0 and not a.attisdropped)
 or exists(select from prior_boundary b where (b.id=f.id or b.name=f.name) and b.key=k))
 and not exists(select from fields c where c.id=f.id and lower(c.dbname)=k) order by 1)`

func loadRegistry(ctx context.Context, db Querier) (*Registry, error) {
	version, err := publishedVersion(ctx, db)
	if err != nil {
		return nil, err
	}
	if version == 0 {
		return buildRegistry(0, SourceEmpty, nil, nil), nil
	}
	var rawTables, rawColumns []byte
	var missing []string
	query := registrySQL
	var bindingReady bool
	if err = db.QueryRow(ctx, "select to_regclass('xhsky_meta_runtime.sys_workflow_binding') is not null").Scan(&bindingReady); err != nil {
		return nil, err
	}
	if !bindingReady {
		query = strings.Replace(query, "select sys_table_id id,definition->>'field' field from xhsky_meta_runtime.sys_state_model", "select null::bigint id,null::text field where false", 1)
		query = strings.Replace(query, "select sys_table_id id,definition->'roles' roles from xhsky_meta_runtime.sys_workflow_binding", "select null::bigint id,null::jsonb roles where false", 1)
	}
	if err = db.QueryRow(ctx, query).Scan(&version, &rawTables, &rawColumns, &missing); err != nil {
		return nil, err
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("元数据版本 %d 缺少启用的物理隔离字段：%s", version, strings.Join(missing, ", "))
	}
	var forms []struct {
		ID         int64
		Name       string
		Real       int64
		Base       bool
		Props      string
		Roles      map[string]string
		StateField string
	}
	var fields []struct {
		ID     int64
		DBName string
	}
	if err = json.Unmarshal(rawTables, &forms); err != nil {
		return nil, err
	}
	if err = json.Unmarshal(rawColumns, &fields); err != nil {
		return nil, err
	}
	tables := make([]registryTable, 0, len(forms))
	for _, f := range forms {
		shared, err := CrossTenantShared(f.Props)
		if err != nil {
			return nil, err
		}
		tables = append(tables, registryTable{id: f.ID, name: f.Name, real: f.Real, shared: shared})
	}
	columns := make([]registryColumn, 0, len(fields))
	for _, f := range fields {
		columns = append(columns, registryColumn{table: f.ID, dbname: f.DBName})
	}
	r := buildRegistry(version, SourceRuntime, tables, columns)
	r.workflow = map[string]map[string]string{}
	r.stateFields = map[string]string{}
	for _, f := range forms {
		if len(f.Roles) > 0 {
			r.workflow[f.Name] = f.Roles
		}
		if f.StateField != "" {
			r.stateFields[f.Name] = f.StateField
		}
	}
	baseTables := make(map[int64]bool, len(forms))
	for _, f := range forms {
		baseTables[f.ID] = f.Base && f.Real == 0
	}
	for _, f := range forms {
		name, real := r.TableName(f.ID), r.TableName(f.Real)
		if name != "" && f.ID >= FirstUserTableID && !r.CrossTenantShared(name) {
			for _, key := range []string{"sys_client_id", "sys_org_id"} {
				if !r.HasColumn(name, key) {
					return nil, fmt.Errorf("元数据版本 %d 缺少启用的物理隔离字段：%s.%s", version, name, key)
				}
			}
		}
		if name == "" || f.Real == 0 {
			continue
		}
		if !AllowedLogicalMapping(f.ID, f.Real, name, real, baseTables[f.Real]) || r.RealTable(real) != "" {
			return nil, fmt.Errorf("元数据版本 %d 的逻辑表 %s 实际表映射无效", version, name)
		}
		for _, key := range []string{"sys_client_id", "sys_org_id"} {
			if r.HasColumn(name, key) != r.HasColumn(real, key) {
				return nil, fmt.Errorf("元数据版本 %d 的逻辑表 %s 与实际表 %s 的物理隔离字段不一致：%s", version, name, real, key)
			}
		}
	}
	return r, nil
}

// Watch listens for publications on a dedicated connection and reloads on each
// notification. Listening resumes after connection failures; every minute
// without a notification it falls back to a version check.
func (s *RegistryStore) Watch(ctx context.Context, connect func(context.Context) (*pgx.Conn, error), logf func(string, ...any)) {
	for ctx.Err() == nil {
		err := s.listen(ctx, connect)
		if ctx.Err() != nil {
			return
		}
		if logf != nil {
			logf("metadata listener: %v", err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(5 * time.Second):
		}
	}
}

func (s *RegistryStore) listen(ctx context.Context, connect func(context.Context) (*pgx.Conn, error)) error {
	setup, cancel := context.WithTimeout(ctx, listenerTimeout)
	conn, err := connect(setup)
	cancel()
	if err != nil {
		return err
	}
	defer func() {
		// A dead network must not block the listener on closing.
		closing, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = conn.Close(closing)
	}()
	setup, cancel = context.WithTimeout(ctx, listenerTimeout)
	_, err = conn.Exec(setup, "listen "+Quote(NotifyChannel))
	cancel()
	if err != nil {
		return err
	}
	refresh := func() error {
		query, cancel := context.WithTimeout(ctx, listenerTimeout)
		defer cancel()
		return s.Refresh(query, conn)
	}
	// Catch up on publications committed before LISTEN took effect.
	if err = refresh(); err != nil {
		return err
	}
	for {
		wait, cancel := context.WithTimeout(ctx, time.Minute)
		_, err = conn.WaitForNotification(wait)
		cancel()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil && !errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		if err = refresh(); err != nil {
			return err
		}
	}
}

// Notify announces a publication; call it inside the publishing transaction.
func Notify(ctx context.Context, tx Execer, version int64) error {
	_, err := tx.Exec(ctx, "select pg_notify($1,$2)", NotifyChannel, strconv.FormatInt(version, 10))
	return err
}

var registry = NewRegistryStore()

// Current returns the registry this process uses now.
func Current() *Registry { return registry.Current() }

// Load replaces the process registry with the latest publication.
func Load(ctx context.Context, db Querier) error { return registry.Load(ctx, db) }

// TransactionRegistry reads the publication protected by the caller's policy lock.
// A savepoint inherits its outer transaction's immutable registry.
func TransactionRegistry(ctx context.Context, db Querier) (*Registry, error) {
	if pinned, ok := db.(interface{ MetadataRegistry() *Registry }); ok {
		return pinned.MetadataRegistry(), nil
	}
	version, err := publishedVersion(ctx, db)
	if err != nil {
		return nil, err
	}
	if version == 0 {
		return nil, fmt.Errorf("尚无已提交的元数据发布版本")
	}
	if current := Current(); current.version == version && current.source == SourceRuntime {
		return current, nil
	}
	r, err := loadRegistry(ctx, db)
	if err != nil {
		return nil, err
	}
	if r.version != version || r.source != SourceRuntime {
		return nil, fmt.Errorf("元数据发布版本不一致")
	}
	return r, nil
}

// CommittedRegistry is called immediately after acquiring the outer policy lock,
// before any business writes. Only this committed view may update the process cache.
func CommittedRegistry(ctx context.Context, db Querier) (*Registry, error) {
	r, err := TransactionRegistry(ctx, db)
	if err == nil && Current() != r {
		registry.set(r)
	}
	return r, err
}

// Refresh reloads the process registry when the published version changed.
func Refresh(ctx context.Context, db Querier) error { return registry.Refresh(ctx, db) }

// Poll is the throttled, non-blocking per-request check; see RegistryStore.Poll.
func Poll(ctx context.Context, db Querier) error { return registry.Poll(ctx, db) }

// MarkStale makes the next Poll of this process check the version at once.
func MarkStale() { registry.MarkStale() }

// Watch listens for publications for this process; see RegistryStore.Watch.
func Watch(ctx context.Context, connect func(context.Context) (*pgx.Conn, error), logf func(string, ...any)) {
	registry.Watch(ctx, connect, logf)
}

// HasTable reports whether the table is published with physical storage.
func HasTable(table string) bool { return Current().HasTable(table) }

// HasColumn reports whether the published table has the physical column.
func HasColumn(table, key string) bool { return Current().HasColumn(table, key) }

// Tables lists the published tables in name order.
func Tables() []string { return Current().Tables() }

// Columns lists the physical columns of a published table in key order.
func Columns(table string) []string { return Current().Columns(table) }

// TableName resolves a published SYS_TABLE id to its lower-case name.
func TableName(id int64) string { return Current().TableName(id) }

// TableNames copies the published SYS_TABLE id to name map.
func TableNames() map[int64]string { return Current().TableNames() }

// WorkflowRoles returns an independent map of role to published physical column.
func (r *Registry) WorkflowRoles(table string) map[string]string {
	return maps.Clone(r.workflow[table])
}
func (r *Registry) StateField(table string) string { return r.stateFields[table] }
