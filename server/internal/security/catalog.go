package security

import (
	"context"
)

// directoryGrants is shared by published tables and read-only non-table catalogs.
// An explicit matrix entry (including zero) overrides the legacy grant.
func (p Service) directoryGrants(ctx context.Context, s Subject, dir int64, table string,
	required Permission, op Operation) ([]Scope, error) {
	if snap := readSnapshot(ctx); snap != nil && snap.subject.UserID == s.UserID {
		return snap.grantsFor(dir, table, required, op)
	}
	rows, e := p.DB.Query(ctx, `select gp.permission,gp.sqlfilter,gp.fkfilters,gp.relation_policy from public.xhsky_group_user gu
 join public.xhsky_group g on g.id=gu.group_id join public.b_groupperm gp on gp.group_id=g.id and gp.sys_directory_id=$2
 where gu.user_id=$1 and g.isactive and coalesce(g.sys_client_id,0)=$4
 UNION ALL
 select case when position('A' in gp.mask)>0 or position('M' in gp.mask)>0 or position('D' in gp.mask)>0 then 3 else 1 end,
 '{"kind":"true"}'::jsonb,'[]'::jsonb,'{"enabled":false}'::jsonb from public.xhsky_group_user gu join public.xhsky_group g on g.id=gu.group_id
 join public.xhsky_group_permission gp on gp.group_id=g.id and gp.table_name=$3
 where gu.user_id=$1 and g.isactive and coalesce(g.sys_client_id,0)=$4
 and position($5 in gp.mask)>0 and not exists(select 1 from public.b_groupperm x where x.group_id=g.id and x.sys_directory_id=$2)`,
		s.UserID, dir, table, s.ClientID, legacyLetter(op))
	if e != nil {
		return nil, e
	}
	grants := []Scope{}
	for rows.Next() {
		var bits int
		var raw, fks, policy []byte
		if e = rows.Scan(&bits, &raw, &fks, &policy); e != nil {
			rows.Close()
			return nil, e
		}
		if !Permission(bits).Includes(required) {
			continue
		}
		scope, err := grantScope(raw, fks, policy, op)
		if err != nil {
			rows.Close()
			return nil, err
		}
		if scope != nil {
			grants = append(grants, *scope)
		}
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	return grants, nil
}

// AuthorizeCatalog checks an active directory using the same tenant, group and
// matrix rules as tables. Catalogs contain no business rows: field predicates
// are rejected rather than silently discarded or treated as unrestricted.
func (p Service) AuthorizeCatalog(ctx context.Context, subject Subject, directoryID int64, legacyKey string) error {
	s, err := LoadSubject(ctx, p.DB, subject.UserID)
	if err != nil {
		return err
	}
	var active bool
	err = p.DB.QueryRow(ctx, `select exists(select 1 from xhsky_meta_runtime.sys_directory d
 join xhsky_meta_runtime.sys_tablecategory c on c.id=d.sys_tablecategory_id
 join xhsky_meta_runtime.sys_subsystem s on s.id=c.sys_subsystem_id
 where d.id=$1 and d.is_inspection_catalog and d.isactive='Y' and c.isactive='Y' and s.isactive='Y')`, directoryID).
		Scan(&active)
	if err != nil {
		return err
	}
	if !active {
		return Deny("报表目录未启用")
	}
	grants, err := p.directoryGrants(ctx, s, directoryID, legacyKey, Read, Query)
	if err != nil {
		return err
	}
	if len(grants) == 0 {
		return Deny("没有报表目录查看权限")
	}
	sql, args, err := CompileScope(Scope{Kind: "or", Terms: grants}, "", "", s, 0)
	if err != nil {
		return Deny("静态目录不支持业务行范围")
	}
	var allowed bool
	if err = p.DB.QueryRow(ctx, "select "+sql, args...).Scan(&allowed); err != nil {
		return err
	}
	if !allowed {
		return Deny("没有报表目录查看权限")
	}
	return nil
}
