package catalog

import (
	"context"

	"xh-sky/server/internal/security"
)

// Consult the published owner even when the corresponding draft binding was
// removed. Labels, placement and other presentation properties remain editable.
func guardRoleIdentity(ctx context.Context, db security.DB, table string, id int64, patch map[string]any) error {
	if id == 0 {
		return nil
	}
	var owner string
	var keyCondition string
	keys := []string{}
	switch table {
	case "sys_table":
		owner = "t.id in (select sys_table_id from xhsky_meta_runtime.sys_form_role)"
		keys = []string{"name", "realtable_id"}
	case "sys_refbytable":
		owner = "t.id in (select relation_id from xhsky_meta_runtime.sys_form_role)"
		keys = []string{"sys_table_id", "sys_refby_table_id", "sys_refby_column_id", "assoctype", "sys_client_id", "sys_org_id", "isactive"}
		keyCondition = " and (v.key <> 'assoctype' or exists(select from xhsky_meta_runtime.sys_form_role where relation_id=t.id and role_key='catalog.table_sql'))"
	case "sys_column":
		owner = "t.id in (select e.sys_refby_column_id from xhsky_meta_runtime.sys_refbytable e join xhsky_meta_runtime.sys_form_role r on r.relation_id=e.id)"
		keys = []string{"sys_table_id", "dbname", "isactive"}
	default:
		return nil
	}
	changes := map[string]any{}
	for _, k := range keys {
		if v, ok := patch[k]; ok {
			changes[k] = v
		}
	}
	if patch != nil && len(changes) == 0 {
		return nil
	}
	var blocked bool
	err := db.QueryRow(ctx, `select exists(select from public.`+table+` t where t.id=$1 and `+owner+`
  and ($2 or exists(select from jsonb_each($3::jsonb) v where nullif(to_jsonb(t)->>v.key,'') is distinct from nullif(v.value#>>'{}','')`+keyCondition+`)))`, id, patch == nil, changes).Scan(&blocked)
	if err != nil {
		return err
	}
	if blocked {
		return security.Conflict("受保护的系统能力仍引用此表单或关系定义")
	}
	return nil
}
