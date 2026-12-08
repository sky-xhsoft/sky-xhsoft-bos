package app

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

// legacyCallback runs the SYS_TABLE AC/AM/BD routine registered in xhsky_legacy.callback
// (migration 0801) inside the caller's transaction. Errors raised by a ported Oracle
// routine are shown with the original text and the whole transaction rolls back.
func (a *App) legacyCallback(r *http.Request, tx pgx.Tx, table, event string, id int64) error {
	// SYS_TABLESQL never dispatches executable legacy callbacks.
	var role string
	if err := tx.QueryRow(r.Context(), "select public.xhsky_form_role($1)", table).Scan(&role); err != nil {
		return err
	}
	if role == "catalog.table_sql" {
		if event == "AM" {
			return a.generateSavedTableSQL(r, tx, id)
		}
		return nil
	}
	if role == "catalog.grade" && (event == "AC" || event == "AM") {
		// Parent callbacks can reach this dispatcher without saving the grade directly.
		var global bool
		if err := tx.QueryRow(r.Context(), `select coalesce(sys_client_id,'0')='0' and coalesce(sys_org_id,'0')='0'
			from public.sys_columnsgrade where id=$1 for share`, id).Scan(&global); err != nil || !global {
			return err
		}
		if err := security.Capability(r.Context(), tx, security.Subject{UserID: current(r).ID}, "permission.manage"); err != nil {
			return err
		}
	}
	if meta.OrdinaryLogicalTarget(table) {
		var ok bool
		if err := tx.QueryRow(r.Context(), "select xhsky_legacy.lifecycle_callback_registered($1,$2)", table, event).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return fail(422, "旧程序未登记到本表的 "+event+" 事件")
		}
	}
	var name *string
	// A savepoint is not needed: any error aborts and rolls back the caller's transaction.
	err := tx.QueryRow(r.Context(), "select public.xhsky_form_callback($1,$2,$3)", table, event, id).Scan(&name)
	if err == nil {
		if role == "catalog.form" && event == "AC" {
			if name != nil && (*name == "SYS_TABLE_AC" || *name == "AD_TABLE_AC") {
				if err = a.applyFormProfile(r, tx, id); err != nil {
					return err
				}
			}
			// Route draft form default grants into sys_groupperm_draft when V2 is migrated.
			var hasDraftPerm bool
			if err = tx.QueryRow(r.Context(), `select to_regclass('public.sys_groupperm_draft') is not null`).Scan(&hasDraftPerm); err != nil {
				return err
			}
			if hasDraftPerm {
				_, err = tx.Exec(r.Context(), `insert into public.sys_groupperm_draft(
					subsystem_id, group_id, sys_directory_id, permission)
					select t.subsystem_id, g.id, d.id, 31
					from public.sys_table t
					join public.sys_directory d on d.id=t.sys_directory_id and d.sys_table_id=t.id
					join public.xhsky_user u on u.id=$2
					join public.xhsky_group_user gu on gu.user_id=u.id
					join public.xhsky_group g on g.id=gu.group_id and g.isactive
						and coalesce(g.sys_client_id,0)=coalesce(u.sys_client_id,0)
					where t.id=$1 on conflict(group_id, sys_directory_id) do nothing`, id, current(r).ID)
			} else {
				_, err = tx.Exec(r.Context(), `insert into public.b_groupperm(group_id,sys_directory_id,permission)
					select g.id,d.id,31 from public.sys_table t join public.sys_directory d on d.id=t.sys_directory_id and d.sys_table_id=t.id
					join public.xhsky_user u on u.id=$2 join public.xhsky_group_user gu on gu.user_id=u.id
					join public.xhsky_group g on g.id=gu.group_id and g.isactive and coalesce(g.sys_client_id,0)=coalesce(u.sys_client_id,0)
					where t.id=$1 on conflict(group_id,sys_directory_id) do nothing`, id, current(r).ID)
			}
		}
		return err
	}
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		switch pe.Code {
		case "P0001", "ZB001":
			status := 422
			if event == "BD" {
				status = 409
			}
			return fail(status, pe.Message)
		case "P0002":
			return fail(404, "记录不存在")
		}
	}
	return err
}
