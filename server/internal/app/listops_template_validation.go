package app

import (
	"github.com/jackc/pgx/v5"
	"net/http"
	"strings"
	"xh-sky/server/internal/meta"
)

func (a *App) validatePrintTemplate(r *http.Request, tx pgx.Tx, id int64, values, patch map[string]any) error {
	if master := values["master_template_id"]; master != nil && master != "" {
		current := str(master)
		seen := map[string]bool{}
		for current != "" {
			if current == str(id) || seen[current] {
				return fail(422, "打印主模板不能循环引用")
			}
			seen[current] = true
			if err := a.authorizeRecord(r, "re_print_template", "Q", number(current)); err != nil {
				return err
			}
			var next *int64
			var kind, ismaster string
			statement := "select master_template_id,reporttype,ismaster from re_print_template where id=$1 and isactive='Y' for key share"
			if err := tx.QueryRow(r.Context(), statement, current).Scan(&next, &kind, &ismaster); err == pgx.ErrNoRows {
				return fail(422, "打印主模板不存在或已停用")
			} else if err != nil {
				return err
			}
			if len(seen) == 1 && (ismaster != "Y" || kind != str(values["reporttype"])) {
				return fail(422, "请选择同类型的主模板")
			}
			if next == nil {
				break
			}
			current = str(*next)
			if len(seen) > 32 {
				return fail(422, "主模板关联超过32层")
			}
		}
	}
	if values["sys_table_id"] == nil || values["sys_table_id"] == "" {
		return nil
	}
	var table string
	if err := tx.QueryRow(r.Context(), "select lower(name) from sys_table where id=$1", values["sys_table_id"]).Scan(&table); err != nil {
		return err
	}
	if err := a.allow(r, table, "Q"); err != nil {
		return err
	}
	model, err := a.model(r.Context(), table)
	if err != nil {
		return err
	}
	if err = a.secureModel(r, model); err != nil {
		return err
	}
	raw := str(values["columns"])
	if raw == "" && str(values["auto_update"]) != "Y" {
		keys := []string{}
		for _, field := range model.Fields {
			if field.Expr != "" && field.Key != "id" && bit(field.Mask, 7) && (bit(field.Mask, 4) || bit(field.Mask, 6)) {
				keys = append(keys, field.Key)
			}
		}
		patch["columns"] = strings.Join(keys, ",")
		return nil
	}
	for _, key := range strings.Split(raw, ",") {
		if strings.TrimSpace(key) == "" {
			continue
		}
		field := model.field(strings.TrimSpace(key))
		if field == nil || field.Expr == "" || !bit(field.Mask, 7) {
			return fail(422, "打印字段未发布或MASK不允许打印："+key)
		}
		if field.Physical && meta.Check(table, field.Key) != nil {
			return fail(422, "打印字段未发布")
		}
	}
	return nil
}
