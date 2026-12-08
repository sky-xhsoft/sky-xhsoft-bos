package app

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5"
)

func tableSQLRelation(ctx context.Context, tx pgx.Tx) (int64, error) {
	var id int64
	err := tx.QueryRow(ctx, `select e.id from xhsky_meta_runtime.sys_form_role r
		join xhsky_meta_runtime.sys_refbytable e on e.id=r.relation_id and e.sys_refby_table_id=r.sys_table_id
		join xhsky_meta_runtime.sys_table p on p.id=e.sys_table_id
		join xhsky_meta_runtime.sys_table child on child.id=r.sys_table_id
		where r.enabled and r.role_key='catalog.table_sql' and lower(child.name)='sys_tablesql'
		and public.xhsky_form_role(lower(p.name))='catalog.form' and e.assoctype='1' and e.isactive='Y'`).Scan(&id)
	if err == pgx.ErrNoRows {
		return 0, fail(422, "缺少已发布的一对一表 SQL 伴随关系")
	}
	return id, err
}

// Legacy AD_TABLE_AC creates this MQ companion automatically. Existing installs
// have no exported SQL rows, so explicitly initialize a blank companion on demand.
// This endpoint accepts no SQL text and never calls the legacy DDL callbacks.
func (a *App) initializeTableSQL(w http.ResponseWriter, r *http.Request) error {
	m, err := a.load(r, "M")
	if err != nil {
		return err
	}
	if m.formRole != "catalog.table_sql" {
		return fail(404, "此表不支持初始化")
	}
	var bound bool
	if err = a.db(r.Context()).QueryRow(r.Context(), `select exists(select from xhsky_meta_runtime.sys_form_ui_binding b
   join xhsky_meta_runtime.sys_form_role role on role.sys_table_id=b.sys_table_id and b.props->>'relation_id'=role.relation_id::text
   where b.sys_table_id=$1 and b.slot='one-to-one' and b.component_key='table-sql' and b.isactive='Y')`, m.ID).Scan(&bound); err != nil {
		return err
	}
	if !bound {
		return fail(404, "表 SQL 初始化入口未启用")
	}
	if r.URL.Query().Get("parent_table") != "sys_table" {
		return fail(400, "请从表对象的表SQL页签初始化")
	}
	parent, pid, err := a.parent(r, m)
	if err != nil {
		return err
	}
	if parent == nil || parent.Key != "sys_table_id" {
		return fail(400, "表SQL关联字段无效")
	}
	id, created, err := a.ensureTableSQL(r, a.db(r.Context()).(pgx.Tx), m, pid)
	if err != nil {
		return err
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	write(w, status, map[string]any{"id": id})
	return nil
}

// Both explicit initialization and first generation use the same one-to-one
// relationship, row-scope checks and creation log in the caller's transaction.
func (a *App) ensureTableSQL(r *http.Request, tx pgx.Tx, m *Model, pid int64) (int64, bool, error) {
	if m.formRole != "catalog.table_sql" {
		return 0, false, fail(422, "缺少表 SQL 伴随角色")
	}
	pm, err := a.model(r.Context(), "sys_table")
	if err != nil {
		return 0, false, err
	}
	relationID, err := tableSQLRelation(r.Context(), tx)
	if err != nil {
		return 0, false, err
	}
	oneToOne := false
	for _, tab := range pm.Tabs {
		if tab.RelationID == relationID && tab.Table == m.Name && tab.ForeignKey == "sys_table_id" && tab.Assoc == "1" {
			oneToOne = true
		}
	}
	if !oneToOne {
		return 0, false, fail(400, "表SQL必须配置为一对一关联")
	}
	if err = a.authorizeRecord(r, "sys_table", "M", pid); err != nil {
		return 0, false, err
	}
	if _, err = a.lockOneToOne(r, tx, m); err != nil {
		return 0, false, err
	}
	var id int64
	if err = tx.QueryRow(r.Context(), "select id from sys_table where id=$1 for update", pid).Scan(&id); err != nil {
		return 0, false, err
	}
	err = tx.QueryRow(r.Context(), `insert into sys_tablesql(sys_table_id,ownerid,modifierid,creationdate,modifieddate,isactive)
 values($1,$2,$2,now(),now(),'Y') on conflict(sys_table_id) do nothing returning id`, pid, current(r).ID).Scan(&id)
	created := err == nil
	if err == pgx.ErrNoRows {
		err = tx.QueryRow(r.Context(), "select id from sys_tablesql where sys_table_id=$1", pid).Scan(&id)
	}
	if err != nil {
		return 0, false, err
	}
	// Includes child row scopes; a hidden existing companion is never disclosed.
	for _, action := range []string{"Q", "M"} {
		if err = a.authorizeRecord(r, m.Name, action, id); err != nil {
			return 0, false, err
		}
	}
	if created {
		if err = a.recordObjectLog(r, tx, m, id, "A"); err != nil {
			return 0, false, err
		}
	}
	return id, created, nil
}

func adaptTableSQLModel(m *Model) {
	if m.formRole != "catalog.table_sql" {
		return
	}
	for i := range m.Fields {
		f := &m.Fields[i]
		switch f.Key {
		case "sqlaction":
			f.Required = false
		case "sql_create", "sql_drop", "sql_log":
			if f.Key != "sql_drop" {
				f.Modifiable = false
				if len(f.Mask) == 10 {
					mask := []byte(f.Mask)
					mask[1], mask[3] = '0', '0'
					f.Mask = string(mask)
				}
			}
		}
	}
}
