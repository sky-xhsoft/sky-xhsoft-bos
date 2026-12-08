package app

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"xh-sky/server/internal/listops"
	"xh-sky/server/internal/meta"
)

func (a *App) listScope(w http.ResponseWriter, r *http.Request) error {
	m, err := a.load(r, "Q")
	if err != nil {
		return err
	}
	query, err := a.prepareListQuery(r, m)
	if err != nil {
		return err
	}
	// A scope is a read-only, ordered snapshot, not a saved operation plan.
	args := append(query.args, listops.MaxScopeRows+1)
	sql := "select id from (select " + project(m) + " from " + meta.Quote(m.Name) + " where " + query.where +
		" order by " + query.order + " limit $" + strconv.Itoa(len(args)) + ") scope_q"
	rows, err := a.db(r.Context()).Query(r.Context(), sql, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, strconv.FormatInt(id, 10))
	}
	if err = rows.Err(); err != nil {
		return err
	}
	requested := []string{}
	if raw := r.URL.Query().Get("ids"); raw != "" {
		requested = strings.Split(raw, ",")
	}
	result, err := listops.ResolveScope(listops.ScopeRequest{Scope: r.URL.Query().Get("scope"), IDs: requested}, ids)
	if err != nil {
		return fail(422, err.Error())
	}
	write(w, 200, result)
	return nil
}

// portalHasBlocks reports whether the draft portal has an enabled block.
func portalHasBlocks(r *http.Request, tx pgx.Tx, id int64) bool {
	if id == 0 {
		return false
	}
	var found bool
	err := tx.QueryRow(r.Context(), `select exists(select from public.sys_portal_block where portal_id=$1 and isactive='Y')`, id).Scan(&found)
	return err == nil && found
}

func (a *App) validateListopsMaintenance(r *http.Request, tx pgx.Tx, m *Model, id int64, patch map[string]any) error {
	switch m.formRole {
	case "layout.data", "layout.list", "layout.object", "layout.portal", "print.template":
	default:
		return nil
	}
	values := map[string]any{}
	if id != 0 {
		var raw []byte
		err := tx.QueryRow(r.Context(), "select row_to_json(t) from "+meta.Quote(m.Name)+" t where id=$1 for update", id).Scan(&raw)
		if err == pgx.ErrNoRows {
			return fail(404, "记录不存在")
		}
		if err != nil {
			return err
		}
		decoder := json.NewDecoder(strings.NewReader(string(raw)))
		decoder.UseNumber()
		if err = decoder.Decode(&values); err != nil {
			return err
		}
	}
	for key, value := range patch {
		values[key] = value
	}
	if m.formRole == "layout.portal" {
		for _, ref := range []struct{ key, table string }{{"dataconf_id", "sys_listdataconf"}, {"listuiconf_id", "sys_listuiconf"}, {"objuiconf_id", "sys_objuiconf"}} {
			target := number(values[ref.key])
			if target == 0 && ref.key == "objuiconf_id" {
				continue
			}
			// A portal made of blocks (X3) has no list of its own. A new portal
			// may be saved before its blocks are attached; publication then
			// requires either a list or an enabled block.
			if target == 0 && (ref.key != "objuiconf_id" && id == 0 || portalHasBlocks(r, tx, id)) {
				continue
			}
			if target <= 0 {
				return fail(422, ref.key+"：需要有效的布局引用")
			}
			if err := a.authorizeRecord(r, ref.table, "Q", target); err != nil {
				return err
			}
			var active bool
			if err := tx.QueryRow(r.Context(), "select exists(select from public."+meta.Quote(ref.table)+" where id=$1 and isactive='Y')", target).Scan(&active); err != nil {
				return err
			}
			if !active {
				return fail(422, ref.key+"：布局配置不存在或已停用")
			}
		}
	}
	if m.formRole == "print.template" {
		return a.validatePrintTemplate(r, tx, id, values, patch)
	}
	if err := listops.Validate(m.Name, values); err != nil {
		return fail(422, err.Error())
	}
	if m.formRole == "layout.data" && values["orderbycolumn_id"] != nil && values["orderbycolumn_id"] != "" {
		var valid bool
		err := tx.QueryRow(r.Context(), "select exists(select 1 from xhsky_meta_runtime.sys_column where id=$1 and sys_table_id=$2)",
			values["orderbycolumn_id"], values["sys_table_id"]).Scan(&valid)
		if err != nil {
			return err
		}
		if !valid {
			return fail(422, "排序字段须属于所选表")
		}
	}
	return nil
}
