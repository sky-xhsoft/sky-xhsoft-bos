package app

import (
	"net/http"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
)

var reportParameterName = regexp.MustCompile(`^[\p{L}_][\p{L}\p{N}_]{0,79}$`)

func (a *App) reportValidateQuery(r *http.Request, tx pgx.Tx, id int64, values map[string]any) error {
	template := number(values["re_cxtab_id"])
	if template != 0 {
		if err := a.authorizeRecord(r, reportTemplate, "Q", template); err != nil {
			return err
		}
	}
	if id != 0 {
		var changed bool
		if err := tx.QueryRow(r.Context(),
			"select ba_definition is not null and re_cxtab_id is distinct from $2 from public.re_query where id=$1",
			id,
			template).Scan(&changed); err != nil {
			return err
		}
		if changed {
			return fail(422, "已有独立定义的查询不可更换模板，请新增查询")
		}
	}
	return nil
}

func (a *App) reportValidateChild(r *http.Request, tx pgx.Tx, table string, id int64, values map[string]any) error {
	parent := number(values["re_cxtab_id"])
	if parent == 0 {
		return fail(422, "所属报表为必填项")
	}
	if err := a.authorizeRecord(r, reportTemplate, "M", parent); err != nil {
		return err
	}
	var source int64
	if err := tx.QueryRow(r.Context(), "select sys_table_id from public.re_v_cxtab where id=$1 for update", parent).Scan(&source); err != nil {
		return err
	}
	if table == "re_cxtab_reftable" {
		target := meta.TableName(number(values["sys_table_id"]))
		if target == "" {
			return fail(422, "引用表尚未发布")
		}
		return a.allow(r, target, "Q")
	}
	if table != "re_cxtab_jpara" {
		return nil
	}
	if !reportParameterName.MatchString(str(values["name"])) {
		return fail(422, "参数名须为字母/下划线开头的标识符")
	}
	var exists bool
	if err := tx.QueryRow(r.Context(), "select exists(select 1 from public.re_cxtab_jpara where re_cxtab_id=$1 and upper(name)=upper($2) and id<>$3)",
		parent, values["name"], id).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return fail(422, "同一报表的参数名不能重复")
	}
	if column := number(values["sys_column_id"]); column != 0 {
		m, err := a.reportModel(r, meta.TableName(source), "Q")
		if err != nil {
			return err
		}
		found := false
		for _, f := range m.Fields {
			if f.ID == column && f.Physical && f.Expr != "" {
				found = true
			}
		}
		if !found {
			return fail(422, "参数字段必须属于可访问的事实表")
		}
	}
	if v := strings.TrimSpace(str(values["defaultvalue"])); v != "" && str(values["paratype"]) == "N" && !reportNumber.MatchString(v) {
		return fail(422, "数值参数的缺省值无效")
	}
	return nil
}
