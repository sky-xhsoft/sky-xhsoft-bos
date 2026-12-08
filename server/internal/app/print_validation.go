package app

import (
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"net/http"
)

func (a *App) validateBCReport(r *http.Request, tx pgx.Tx, m *Model, id int64, patch map[string]any) error {
	if m.formRole != "print.report" {
		return nil
	}
	values := map[string]any{"ismaster": "N", "reporttype": "O"}
	if id > 0 {
		var raw []byte
		if err := tx.QueryRow(r.Context(), "select row_to_json(t) from "+m.Name+" t where id=$1", id).Scan(&raw); err != nil {
			return err
		}
		if err := json.Unmarshal(raw, &values); err != nil {
			return err
		}
	}
	for k, v := range patch {
		values[k] = v
	}
	tableID := str(values["sys_table_id"])
	masterID := str(values["master_template_id"])
	if m.Name == "re_report" {
		if str(values["ismaster"]) == "Y" {
			if tableID != "" || masterID != "" {
				return fail(422, "主模板不填写所属表或主模板引用")
			}
		} else if tableID == "" {
			return fail(422, "普通或派生模板必须填写所属表")
		}
		if masterID != "" {
			n, err := rowID(masterID)
			if err != nil {
				return err
			}
			if n == id {
				return fail(422, "不能引用自身为主模板")
			}
			c, err := a.printConfig(r, n)
			if err != nil {
				return err
			}
			if c.master != "Y" || c.tableID != 0 || c.masterID != 0 || c.kind != str(values["reporttype"]) {
				return fail(422, "主模板须为同类型、无所属表的启用主模板")
			}
		}
		if str(values["auto_update"]) == "Y" && masterID == "" {
			return fail(422, "自动更新需要指定主模板")
		}
		if id > 0 {
			var incompatible bool
			err := tx.QueryRow(r.Context(), `select exists(select 1 from re_report where master_template_id=$1
    and ($2<>'Y' or $3<>'' or reporttype<>$4))`, id, str(values["ismaster"]), tableID, str(values["reporttype"])).Scan(&incompatible)
			if err != nil {
				return err
			}
			if incompatible {
				return fail(422, "已有派生模板引用，不能更改主模板身份或类型")
			}
		}
	}
	if tableID != "" {
		n, err := rowID(tableID)
		if err != nil {
			return err
		}
		if err = a.authorizeRecord(r, "sys_table", "Q", n); err != nil {
			return err
		}
		var name string
		if err = tx.QueryRow(r.Context(), "select lower(name) from sys_table where id=$1", n).Scan(&name); err != nil {
			return err
		}
		request := r.Clone(r.Context())
		request.SetPathValue("table", name)
		if _, err = a.load(request, "Q"); err != nil {
			return err
		}
	}
	return nil
}
