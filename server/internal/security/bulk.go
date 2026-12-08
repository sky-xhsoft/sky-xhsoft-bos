package security

import (
	"context"

	"strings"
)

// QueryableTables answers Authorize(table, Query, no object).Allowed for many tables at once
// with a fixed number of queries (P2: the menu used to authorize ~100 tables one by one,
// about seven queries each). The rules are the same as Authorize: active table and parents,
// table MASK contains Q, the security directory resolved through parent tables, an active
// directory, a matrix or legacy grant that includes Read for the subject's tenant, and a
// valid logical filter. Field capabilities and related-read (object only) do not affect it.
func (p Service) QueryableTables(ctx context.Context, subject Subject, tables []string) (map[string]bool, error) {
	allowed := map[string]bool{}
	s, e := LoadSubject(ctx, p.DB, subject.UserID)
	if e != nil {
		return nil, e
	}
	type tableInfo struct {
		mask, filter      string
		active            bool
		directory, parent int64
		real              string
	}
	info := map[string]tableInfo{}
	rows, e := p.DB.Query(ctx, `select lower(t.name), coalesce(t.mask,''), coalesce(t.filter,''),
 t.isactive='Y' and c.isactive='Y' and s.isactive='Y', coalesce(t.sys_directory_id,0), coalesce(t.parent_table_id,0),
 coalesce((select lower(r.name) from xhsky_meta_runtime.sys_table r where r.id=t.realtable_id),'')
 from xhsky_meta_runtime.sys_table t left join xhsky_meta_runtime.sys_tablecategory c on c.id=t.sys_tablecategory_id
 left join xhsky_meta_runtime.sys_subsystem s on s.id=c.sys_subsystem_id`)
	if e != nil {
		return nil, e
	}
	for rows.Next() {
		var name string
		var t tableInfo
		var active *bool
		if e = rows.Scan(&name, &t.mask, &t.filter, &active, &t.directory, &t.parent, &t.real); e != nil {
			rows.Close()
			return nil, e
		}
		t.active = active != nil && *active
		info[name] = t
	}
	rows.Close()
	if e = rows.Err(); e != nil {
		return nil, e
	}
	// ResolveDirectory: first directory up the parent chain (cycles and gaps deny).
	resolve := func(table string) int64 {
		seen := map[string]bool{}
		for table != "" && !seen[table] {
			seen[table] = true
			t, ok := info[table]
			if !ok {
				return 0
			}
			if t.directory > 0 {
				return t.directory
			}
			table = s.registry.TableName(t.parent)
		}
		return 0
	}
	directories := map[string]int64{}
	dirIDs := []int64{}
	names := []string{}
	for _, table := range tables {
		t, ok := info[table]
		if !s.registry.HasTable(table) || !ok || !t.active || !strings.Contains(t.mask, "Q") || t.real != s.registry.RealTable(table) {
			continue
		}
		if _, err := ParseTableScope(table, t.filter); err != nil {
			continue
		}
		if dir := resolve(table); dir > 0 {
			directories[table] = dir
			dirIDs = append(dirIDs, dir)
			names = append(names, table)
		}
	}
	if len(names) == 0 {
		return allowed, nil
	}
	activeDir := map[int64]bool{}
	rows, e = p.DB.Query(ctx, "select id from xhsky_meta_runtime.sys_directory where id = ANY($1) and isactive='Y'", dirIDs)
	if e != nil {
		return nil, e
	}
	for rows.Next() {
		var id int64
		if e = rows.Scan(&id); e != nil {
			rows.Close()
			return nil, e
		}
		activeDir[id] = true
	}
	rows.Close()
	if e = rows.Err(); e != nil {
		return nil, e
	}
	// directoryGrants for every (directory, table) pair at once.
	type key struct {
		dir   int64
		table string
	}
	readable := map[key]bool{}
	rows, e = p.DB.Query(ctx, `select gp.sys_directory_id, ''::text, gp.permission, gp.sqlfilter, gp.fkfilters, gp.relation_policy
 from public.xhsky_group_user gu join public.xhsky_group g on g.id=gu.group_id join public.b_groupperm gp on gp.group_id=g.id
 where gu.user_id=$1 and g.isactive and coalesce(g.sys_client_id,0)=$3 and gp.sys_directory_id = ANY($2)
 UNION ALL
 select d.dir, gp.table_name, case when position('A' in gp.mask)>0 or position('M' in gp.mask)>0 or position('D' in gp.mask)>0 then 3 else 1 end,
 '{"kind":"true"}'::jsonb, '[]'::jsonb,'{"enabled":false}'::jsonb
 from public.xhsky_group_user gu join public.xhsky_group g on g.id=gu.group_id
 join public.xhsky_group_permission gp on gp.group_id=g.id
 join unnest($2::bigint[], $4::text[]) as d(dir, tbl) on d.tbl=gp.table_name
 where gu.user_id=$1 and g.isactive and coalesce(g.sys_client_id,0)=$3 and position('Q' in gp.mask)>0
 and not exists(select 1 from public.b_groupperm x where x.group_id=g.id and x.sys_directory_id=d.dir)`,
		s.UserID, dirIDs, s.ClientID, names)
	if e != nil {
		return nil, e
	}
	for rows.Next() {
		var dir int64
		var table string
		var bits int
		var raw, fks, policy []byte
		if e = rows.Scan(&dir, &table, &bits, &raw, &fks, &policy); e != nil {
			rows.Close()
			return nil, e
		}
		scope, err := grantScope(raw, fks, policy, Query)
		if !Permission(bits).Includes(Read) || err != nil || scope == nil {
			continue
		}
		readable[key{dir, table}] = true
	}
	rows.Close()
	if e = rows.Err(); e != nil {
		return nil, e
	}
	for _, table := range names {
		dir := directories[table]
		if activeDir[dir] && (readable[key{dir, ""}] || readable[key{dir, table}]) {
			allowed[table] = true
		}
	}
	// Logical menu entries must also satisfy the real table's current authorization.
	for table := range allowed {
		if s.registry.RealTable(table) != "" {
			d, err := p.Authorize(ctx, s, Resource{Table: table}, Query)
			if err != nil || !d.Allowed {
				delete(allowed, table)
			}
		}
	}
	return allowed, nil
}
