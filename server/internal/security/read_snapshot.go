package security

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
)

// WithReadSnapshot preloads authorization facts in a fixed number of queries.
// Call only inside a read transaction holding the policy lock. It is request-local,
// immutable, subject-specific, and still runs Authorize/Where for every resource.
func WithReadSnapshot(ctx context.Context, db DB, userID int64) (context.Context, error) {
	if snap := readSnapshot(ctx); snap != nil && snap.subject.UserID == userID {
		return ctx, nil
	}
	snap := &authorizationSnapshot{
		tables: map[string]tableFacts{}, directories: map[int64]int64{},
		fields: map[string][]fieldFacts{}, graph: map[string][]DirectoryEdge{},
	}
	var err error
	if snap.subject, err = LoadSubject(ctx, db, userID); err != nil {
		return nil, err
	}
	if snap.version, err = Version(ctx, db); err != nil {
		return nil, err
	}
	rows, err := db.Query(ctx, `select lower(t.name), coalesce(t.mask,''), coalesce(t.filter,''),
 coalesce(t.isactive='Y' and c.isactive='Y' and s.isactive='Y',false), t.isactive='Y',
 coalesce(t.sys_directory_id,0), coalesce(t.parent_table_id,0), coalesce(lower(r.name),'')
 from xhsky_meta_runtime.sys_table t left join xhsky_meta_runtime.sys_tablecategory c on c.id=t.sys_tablecategory_id
 left join xhsky_meta_runtime.sys_subsystem s on s.id=c.sys_subsystem_id
 left join xhsky_meta_runtime.sys_table r on r.id=t.realtable_id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var name string
		var facts tableFacts
		if err = rows.Scan(&name, &facts.mask, &facts.filter, &facts.active, &facts.tableActive, &facts.directory, &facts.parent, &facts.real); err != nil {
			rows.Close()
			return nil, err
		}
		snap.tables[name] = facts
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return nil, err
	}
	rows, err = db.Query(ctx, "select id,coalesce(sys_table_id,0) from xhsky_meta_runtime.sys_directory where isactive='Y'")
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id, master int64
		if err = rows.Scan(&id, &master); err != nil {
			rows.Close()
			return nil, err
		}
		snap.directories[id] = master
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return nil, err
	}
	rows, err = db.Query(ctx, `select gp.group_id,gp.sys_directory_id,''::text,''::text,gp.permission,gp.sqlfilter,gp.fkfilters,gp.relation_policy
 from public.xhsky_group_user gu join public.xhsky_group g on g.id=gu.group_id
 join public.b_groupperm gp on gp.group_id=g.id
 where gu.user_id=$1 and g.isactive and coalesce(g.sys_client_id,0)=$2
 UNION ALL
 select gp.group_id,0,gp.table_name,gp.mask,0,'null'::jsonb,'null'::jsonb,'null'::jsonb
 from public.xhsky_group_user gu join public.xhsky_group g on g.id=gu.group_id
 join public.xhsky_group_permission gp on gp.group_id=g.id
 where gu.user_id=$1 and g.isactive and coalesce(g.sys_client_id,0)=$2`, userID, snap.subject.ClientID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var g grantFacts
		if err = rows.Scan(&g.group, &g.directory, &g.table, &g.mask, &g.bits, &g.scope, &g.linked, &g.policy); err != nil {
			rows.Close()
			return nil, err
		}
		snap.grants = append(snap.grants, g)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return nil, err
	}
	rows, err = db.Query(ctx, `select lower(t.name),c.dbname,coalesce(c.mask,''),case when live.id is null then '{"sgrade":1000}' else coalesce(live.props,'') end,
 coalesce(c.obtainmanner,'byPage'),coalesce(c.modifiable,'N')
 from xhsky_meta_runtime.sys_column c left join public.sys_column live on live.id=c.id
 join xhsky_meta_runtime.sys_table t on t.id=c.sys_table_id where c.isactive='Y'`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var table string
		var f fieldFacts
		if err = rows.Scan(&table, &f.name, &f.mask, &f.props, &f.obtain, &f.mod); err != nil {
			rows.Close()
			return nil, err
		}
		snap.fields[table] = append(snap.fields[table], f)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return nil, err
	}
	rows, err = db.Query(ctx, directoryGraphSQL, snap.subject.ClientID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var table string
		var raw []byte
		if err = rows.Scan(&table, &raw); err != nil {
			rows.Close()
			return nil, err
		}
		if !snap.subject.registry.HasTable(table) {
			continue
		}
		var edges []DirectoryEdge
		if err = json.Unmarshal(raw, &edges); err != nil {
			rows.Close()
			return nil, Invalid("目录主从映射无效")
		}
		snap.graph[table] = edges
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return nil, err
	}
	ctx = context.WithValue(ctx, authorizationSnapshotKey{}, snap)
	if VariableLoader != nil {
		var once sync.Once
		var values map[string]string
		snap.subject.variable = func(name string) (string, bool) {
			once.Do(func() { values, _ = VariableLoader(ctx, db, userID) })
			value, ok := values[name]
			return value, ok
		}
	}
	return ctx, nil
}

type authorizationSnapshotKey struct{}
type tableFacts struct {
	mask, filter, real  string
	active, tableActive bool
	directory, parent   int64
}
type fieldFacts struct{ name, mask, props, obtain, mod string }
type grantFacts struct {
	group, directory      int64
	table, mask           string
	bits                  Permission
	scope, linked, policy []byte
}
type authorizationSnapshot struct {
	subject     Subject
	version     Versions
	tables      map[string]tableFacts
	directories map[int64]int64
	fields      map[string][]fieldFacts
	grants      []grantFacts
	graph       map[string][]DirectoryEdge
}

func readSnapshot(ctx context.Context) *authorizationSnapshot {
	snap, _ := ctx.Value(authorizationSnapshotKey{}).(*authorizationSnapshot)
	return snap
}
func (s *authorizationSnapshot) resolveDirectory(table string) (int64, error) {
	seen := map[string]bool{}
	for table != "" {
		if seen[table] {
			return 0, Invalid("表安全目录继承存在循环")
		}
		seen[table] = true
		t, ok := s.tables[table]
		if !ok {
			return 0, Invalid("表安全目录定义不存在")
		}
		if t.directory > 0 {
			return t.directory, nil
		}
		table = s.subject.registry.TableName(t.parent)
	}
	return 0, Invalid("表未设置安全目录或父表")
}
func (s *authorizationSnapshot) grantsFor(dir int64, table string, required Permission, op Operation) ([]Scope, error) {
	configured := map[int64]bool{}
	for _, g := range s.grants {
		if g.directory == dir {
			configured[g.group] = true
		}
	}
	grants := []Scope{}
	for _, g := range s.grants {
		if g.directory != 0 {
			if g.directory != dir || !g.bits.Includes(required) {
				continue
			}
			scope, err := grantScope(g.scope, g.linked, g.policy, op)
			if err != nil {
				return nil, err
			}
			if scope != nil {
				grants = append(grants, *scope)
			}
		} else if !actionOnly(op) && g.table == table && !configured[g.group] && strings.Contains(g.mask, legacyLetter(op)) {
			bits := Read
			if strings.ContainsAny(g.mask, "AMD") {
				bits = Read | Write
			}
			if bits.Includes(required) {
				grants = append(grants, Scope{Kind: "and", Terms: []Scope{{Kind: "true"}}})
			}
		}
	}
	return grants, nil
}
