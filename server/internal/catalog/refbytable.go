package catalog

import (
	"context"
	"strings"

	"xh-sky/server/internal/security"
)

// validateRefByTable checks an SYS_REFBYTABLE (关联表) row as DBSchemaLoader would load it:
// the child key must be a column of the related table, ASSOCTYPE is 1 / n, and FILTER —
// which decides whether the tab shows for a master record — must compile on the master.
func validateRefByTable(ctx context.Context, db security.DB, s security.Subject, id int64, vals map[string]any) error {
	var master, child, column int64
	var filter, assoc string
	if id > 0 {
		if e := db.QueryRow(ctx, `select sys_table_id,sys_refby_table_id,coalesce(sys_refby_column_id,0),
 coalesce(filter,''),assoctype from sys_refbytable where id=$1`, id).Scan(&master, &child, &column, &filter, &assoc); e != nil {
			return e
		}
	}
	if v, ok := vals["sys_table_id"]; ok {
		master = integer(v)
	}
	if v, ok := vals["sys_refby_table_id"]; ok {
		child = integer(v)
	}
	if v, ok := vals["sys_refby_column_id"]; ok {
		column = integer(v)
	}
	if v, ok := vals["filter"]; ok {
		filter = value(v)
	}
	if v, ok := vals["assoctype"]; ok {
		assoc = value(v)
	}
	if assoc != "" && assoc != "1" && assoc != "n" {
		return security.Invalid("关联方式只能是一对一或一对多")
	}
	if column > 0 {
		var ok bool
		if e := db.QueryRow(ctx, "select exists(select 1 from sys_column where id=$1 and sys_table_id=$2)", column, child).
			Scan(&ok); e != nil {
			return e
		}
		if !ok {
			return security.Invalid("关联字段不属于关联表")
		}
	}
	if strings.TrimSpace(filter) == "" || master == 0 {
		return nil
	}
	var name string
	if e := db.QueryRow(ctx, "select lower(name) from sys_table where id=$1", master).Scan(&name); e != nil {
		return e
	}
	scope, e := security.ParseTableScope(name, filter)
	if e != nil {
		return e
	}
	_, _, e = security.CompileScope(scope, name, "", s, 0)
	return e
}
