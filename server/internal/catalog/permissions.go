package catalog

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"time"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

type Grant struct {
	DirectoryID    int64                    `json:"directory_id"`
	RelationPolicy *security.RelationPolicy `json:"relation_policy,omitempty"`
	Permission     int                      `json:"permission"`
	Scope          *security.Scope          `json:"scope,omitempty"`
	Filters        []security.Scope         `json:"fkfilters,omitempty"`
	Description    string                   `json:"filterdesc"`
}
type MatrixRow struct {
	Grant
	Label       string `json:"label"`
	Table       string `json:"table"`
	CategoryID  int64  `json:"category_id"`
	Category    string `json:"category"`
	SubsystemID int64  `json:"subsystem_id"`
	Subsystem   string `json:"subsystem"`
}
type Matrix struct {
	GroupID     int64       `json:"group_id"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Version     int64       `json:"version"`
	Rows        []MatrixRow `json:"rows"`
	// LastModified is the newest "permissions" audit of the group; null when none.
	LastModified *LastModified `json:"last_modified"`
}
type LastModified struct {
	At    string `json:"at"`
	Actor string `json:"actor"`
}

func requireManagement(ctx context.Context, db security.DB, actor, group int64) (security.Subject, error) {
	s, e := security.LoadSubject(ctx, db, actor)
	if e != nil {
		return s, e
	}
	if e = security.Capability(ctx, db, s, "permission.manage"); e != nil {
		return s, e
	}
	d, e := (security.Service{DB: db}).Authorize(ctx, s, security.Resource{Table: "sys_groups", ObjectID: &group}, security.Modify)
	if e != nil {
		return s, e
	}
	if !d.Allowed {
		return s, security.Deny(d.Reason)
	}
	return s, nil
}
func PermissionMatrix(ctx context.Context, db security.DB, actor, group int64) (Matrix, error) {
	result := Matrix{GroupID: group, Rows: []MatrixRow{}}
	if _, e := requireManagement(ctx, db, actor, group); e != nil {
		return result, e
	}
	e := db.QueryRow(ctx, "select name,coalesce(description,'') from xhsky_group where id=$1", group).Scan(&result.Name, &result.Description)
	if e != nil {
		return result, e
	}
	v, e := security.Version(ctx, db)
	if e != nil {
		return result, e
	}
	result.Version = v.Policy
	registry, e := meta.TransactionRegistry(ctx, db)
	if e != nil {
		return result, e
	}
	rows, e := db.Query(ctx, `select d.id,coalesce(d.description,d.name),coalesce(d.sys_table_id,0),c.id,c.name,s.id,s.name,
 coalesce(p.permission,(select bit_or(case when lp.mask ~ '[AMD]' then 3 else 1 end)
 from xhsky_group_permission lp join xhsky_meta_runtime.sys_table lt on lower(lt.name)=lp.table_name
 where lp.group_id=$1 and lt.sys_directory_id=d.id),0),
 coalesce(p.sqlfilter,'{"kind":"true"}'::jsonb),coalesce(p.fkfilters,'[]'::jsonb),coalesce(p.filterdesc,''),coalesce(p.relation_policy,'{"enabled":false}'::jsonb)
 from xhsky_meta_runtime.sys_directory d join xhsky_meta_runtime.sys_tablecategory c on c.id=d.sys_tablecategory_id
 join xhsky_meta_runtime.sys_subsystem s on s.id=c.sys_subsystem_id
 left join b_groupperm p on p.sys_directory_id=d.id and p.group_id=$1
 where d.isactive='Y' and c.isactive='Y' and s.isactive='Y'
 order by s.orderno nulls last,s.id,c.orderno nulls last,c.id,d.id`, group)
	if e != nil {
		return result, e
	}
	defer rows.Close()
	for rows.Next() {
		var row MatrixRow
		var tableID int64
		var scope, filters []byte
		if e = rows.Scan(&row.DirectoryID, &row.Label, &tableID, &row.CategoryID, &row.Category, &row.SubsystemID, &row.Subsystem,
			&row.Permission, &scope, &filters, &row.Description, &row.RelationPolicy); e != nil {
			return result, e
		}
		if e = json.Unmarshal(scope, &row.Scope); e != nil {
			return result, e
		}
		if e = json.Unmarshal(filters, &row.Filters); e != nil {
			return result, e
		}
		row.Table = registry.TableName(tableID)
		result.Rows = append(result.Rows, row)
	}
	if e = rows.Err(); e != nil {
		return result, e
	}
	rows.Close()
	var at time.Time
	var who string
	e = db.QueryRow(ctx, `select a.created_at,coalesce(u.display_name,'') from b_audit a
 left join xhsky_user u on u.id=a.actor_id where a.operation='permissions' and a.target_id=$1
 order by a.created_at desc,a.id desc limit 1`, group).Scan(&at, &who)
	if e == nil {
		result.LastModified = &LastModified{At: at.UTC().Format(time.RFC3339), Actor: who}
	} else if e != pgx.ErrNoRows {
		return result, e
	}
	return result, nil
}

type permissionState struct {
	Permission     int
	Scope          json.RawMessage
	RelationPolicy json.RawMessage
	Filters        json.RawMessage
	Description    string
}

func readPermissionState(ctx context.Context, db security.DB, group, directory int64) (permissionState, error) {
	st := permissionState{RelationPolicy: json.RawMessage(`{"enabled":false}`), Scope: json.RawMessage(`{"kind":"true"}`), Filters: json.RawMessage(`[]`)}
	e := db.QueryRow(ctx, `select permission,coalesce(sqlfilter,'{"kind":"true"}'::jsonb),coalesce(fkfilters,'[]'::jsonb),coalesce(filterdesc,''),relation_policy
 from b_groupperm where group_id=$1 and sys_directory_id=$2`, group, directory).Scan(&st.Permission, &st.Scope, &st.Filters, &st.Description, &st.RelationPolicy)
	if e == pgx.ErrNoRows {
		return st, nil
	}
	return st, e
}

// SavePermissions saves grants and writes the audit in the caller's transaction.
// copiedFrom (optional) is the source group id recorded when the draft was copied
// from another group; it must belong to the same tenant and never changes the saved data.
func SavePermissions(ctx context.Context, db security.DB, actor, group, version int64, changes []Grant, copiedFrom *int64) error {
	s, e := requireManagement(ctx, db, actor, group)
	if e != nil {
		return e
	}
	v, e := security.Version(ctx, db)
	if e != nil {
		return e
	}
	if version != v.Policy {
		return security.Conflict("权限已被其他操作修改，请刷新后重试")
	}
	if len(changes) > 500 {
		return security.Invalid("一次最多提交500个目录")
	}
	if copiedFrom != nil {
		var same bool
		e = db.QueryRow(ctx, `select coalesce(s.sys_client_id,0)=coalesce(g.sys_client_id,0) from xhsky_group g, xhsky_group s
 where g.id=$1 and s.id=$2`, group, *copiedFrom).Scan(&same)
		if e == pgx.ErrNoRows {
			return security.Invalid("复制来源权限组不存在")
		}
		if e != nil {
			return e
		}
		if !same {
			return security.Deny("不能复制其他租户权限组的权限")
		}
	}
	registry, e := meta.TransactionRegistry(ctx, db)
	if e != nil {
		return e
	}
	seen := map[int64]bool{}
	details := make([]map[string]any, 0, len(changes))
	for _, grant := range changes {
		if seen[grant.DirectoryID] {
			return security.Invalid("目录重复")
		}
		seen[grant.DirectoryID] = true
		if _, e = security.ParsePermission(grant.Permission); e != nil {
			return security.Invalid("目录权限位无效")
		}
		var tid int64
		var name string
		e = db.QueryRow(ctx, "select coalesce(sys_table_id,0),coalesce(description,name) from xhsky_meta_runtime.sys_directory where id=$1 and isactive='Y'",
			grant.DirectoryID).Scan(&tid, &name)
		if e != nil {
			return security.Invalid("授权目录不存在或已停用")
		}
		table := registry.TableName(tid)
		before, e := readPermissionState(ctx, db, group, grant.DirectoryID)
		if e != nil {
			return e
		}
		if grant.Scope != nil {
			for _, scope := range append([]security.Scope{*grant.Scope}, grant.Filters...) {
				if _, _, e = security.CompileScope(scope, table, "", s, 0); e != nil {
					return e
				}
				if e = validateScopeTypes(ctx, db, table, scope); e != nil {
					return e
				}
				if e = validateScopeGrade(ctx, db, s, table, scope); e != nil {
					return e
				}
			}
		} else if len(grant.Filters) > 0 {
			return security.Invalid("关联范围必须随主范围提交")
		}
		if grant.RelationPolicy != nil {
			if err := validateRelationSave(ctx, db, s, table, *grant.RelationPolicy); err != nil {
				return err
			}
		}
		// Omitted scope preserves existing range; toggling permission never erases it.
		if grant.Scope == nil {
			_, e = db.Exec(ctx, `insert into b_groupperm(group_id,sys_directory_id,permission) values($1,$2,$3)
    on conflict(group_id,sys_directory_id) do update set permission=excluded.permission`, group, grant.DirectoryID, grant.Permission)
		} else {
			filters := grant.Filters
			if filters == nil {
				filters = []security.Scope{}
			}
			_, e = db.Exec(ctx, `insert into b_groupperm(group_id,sys_directory_id,permission,sqlfilter,fkfilters,filterdesc) values($1,$2,$3,$4,$5,$6)
    on conflict(group_id,sys_directory_id) do update set permission=excluded.permission,sqlfilter=excluded.sqlfilter,
    fkfilters=excluded.fkfilters,filterdesc=excluded.filterdesc`, group, grant.DirectoryID, grant.Permission, grant.Scope, filters, grant.Description)
		}
		if e != nil {
			return e
		}
		if grant.RelationPolicy != nil {
			if _, err := db.Exec(ctx, "update b_groupperm set relation_policy=$3 where group_id=$1 and sys_directory_id=$2", group, grant.DirectoryID, grant.RelationPolicy); err != nil {
				return err
			}
		}
		after, e := readPermissionState(ctx, db, group, grant.DirectoryID)
		if e != nil {
			return e
		}
		details = append(details, map[string]any{
			"directory_id": grant.DirectoryID, "directory": name, "table": table,
			"relation_policy_before": before.RelationPolicy, "relation_policy_after": after.RelationPolicy,
			"permission_before": before.Permission, "permission_after": after.Permission,
			"scope_before": before.Scope, "scope_after": after.Scope,
			"fkfilters_before": before.Filters, "fkfilters_after": after.Filters,
			"filterdesc_before": before.Description, "filterdesc_after": after.Description,
		})
	}
	audit := map[string]any{"directories": len(changes), "changes": details}
	if copiedFrom != nil {
		audit["copied_from"] = *copiedFrom
	}
	if e = security.AuditEvent(ctx, db, actor, "permissions", group, audit); e != nil {
		return e
	}
	return security.Bump(ctx, db)
}
func validateScopeGrade(ctx context.Context, db security.DB, s security.Subject, table string, scope security.Scope) error {
	fields, e := (security.Service{DB: db}).Fields(ctx, s, table)
	if e != nil {
		return e
	}
	var visit func(security.Scope) error
	visit = func(node security.Scope) error {
		if node.Kind == "predicate" && !fields[node.Field].Allowed {
			return security.Deny("范围字段不可见：" + node.Field)
		}
		for _, term := range node.Terms {
			if e := visit(term); e != nil {
				return e
			}
		}
		return nil
	}
	return visit(scope)
}

func validateScopeTypes(ctx context.Context, db security.DB, table string, scope security.Scope) error {
	return security.ValidateScopeTypes(scope, func(field string) (string, error) {
		var coltype string
		err := db.QueryRow(ctx, `select c.coltype from xhsky_meta_runtime.sys_column c join xhsky_meta_runtime.sys_table t on t.id=c.sys_table_id
			where lower(t.name)=$1 and lower(c.dbname)=$2 and c.isactive='Y'`, table, field).Scan(&coltype)
		if err == pgx.ErrNoRows {
			return "", security.Invalid("范围字段未启用：" + field)
		}
		return meta.Type(coltype), err
	})
}
