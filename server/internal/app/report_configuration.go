package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/report"
)

const reportTemplate = "re_v_cxtab"
const reportCategory = "re_v_cxtab_category"

func reportChild(table string) bool {
	switch table {
	case "re_cxtab_dimension", "re_cxtab_fact", "re_cxtab_jpara", "re_cxtab_reftable", "re_cxtab_dexp", "re_cxtab_sql":
		return true
	}
	return false
}
func reportDesignerChild(table string) bool {
	return table == "re_cxtab_dimension" || table == "re_cxtab_fact"
}

// Called by every generic save, including batch/import. No dynamic callback is executed.
func (a *App) validateBAConfiguration(r *http.Request, tx pgx.Tx, m *Model, id int64, patch map[string]any) error {
	if !strings.HasPrefix(m.formRole, "report.") {
		return nil
	}
	if _, supplied := patch["attr2"]; m.Name == reportTemplate && supplied {
		return fail(422, "定制报表模板由 JRXML 附件维护")
	}
	values := map[string]any{}
	if id != 0 {
		var raw []byte
		if err := tx.QueryRow(r.Context(), "select to_jsonb(t) from "+meta.Quote(m.Name)+" t where id=$1", id).Scan(&raw); err != nil {
			return err
		}
		if err := json.Unmarshal(raw, &values); err != nil {
			return err
		}
	}
	for k, v := range patch {
		values[k] = v
	}
	if m.formRole == "report.category" {
		// Serialize hierarchy changes before reading ancestors, including two concurrent reparentings.
		if _, err := tx.Exec(r.Context(), "select pg_advisory_xact_lock(170000,1)"); err != nil {
			return err
		}
		parent := number(values["parent_id"])
		seen := map[int64]bool{}
		for parent != 0 {
			if parent == id || seen[parent] {
				return fail(422, "报表类别不能循环引用")
			}
			seen[parent] = true
			if len(seen) > 64 {
				return fail(422, "报表类别最多64层")
			}
			if err := a.authorizeRecord(r, reportCategory, "Q", parent); err != nil {
				return err
			}
			var next *int64
			if err := tx.QueryRow(r.Context(), "select parent_id from re_v_cxtab_category where id=$1", parent).Scan(&next); err != nil {
				return err
			}
			parent = 0
			if next != nil {
				parent = *next
			}
		}
		return nil
	}
	if m.formRole == "report.query" {
		return a.reportValidateQuery(r, tx, id, values)
	}
	if m.formRole == "report.child" {
		if !reportDesignerChild(m.Name) {
			return a.reportValidateChild(r, tx, m.Name, id, values)
		}
		if id == 0 {
			parent := number(values["re_cxtab_id"])
			if parent == 0 {
				return fail(422, "所属交叉表为必填项")
			}
			if err := a.reportLockTemplateForChange(r, tx, parent); err != nil {
				return err
			}
			return a.reportValidateNewDefinitionRow(r, m.Name, values, patch)
		}
		if err := a.reportAuthorizeParent(r, tx, m.Name, id); err != nil {
			return err
		}
		if m.Name == "re_cxtab_fact" && str(values["userfact"]) == "" &&
			(number(values["sys_column_id"]) == 0 || str(values["function_"]) == "") {
			return fail(422, "必须设置汇总字段及统计函数")
		}
		return nil
	}
	table := meta.TableName(number(values["sys_table_id"]))
	if table == "" {
		return fail(422, "事实表尚未发布")
	}
	if err := a.allow(r, table, "Q"); err != nil {
		return err
	}
	for _, key := range []string{"maxrows", "user_dims"} {
		if values[key] == nil {
			continue
		}
		value, err := strconv.ParseInt(str(values[key]), 10, 64)
		if err != nil || value < 0 || key == "maxrows" && value == 0 || key == "user_dims" && value > 999 {
			return fail(422, "最大数据行须为正整数，透视维度限制须为0至999的整数")
		}
	}
	if column := number(values["sys_pi_column_id"]); column > 0 {
		var valid bool
		err := tx.QueryRow(r.Context(), `select exists(select 1 from sys_column
   where id=$1 and sys_table_id=$2 and upper(coltype)='NUMBER(10)' and isactive='Y')`, column, values["sys_table_id"]).Scan(&valid)
		if err != nil {
			return err
		}
		if !valid {
			return fail(422, "预计算标识须为事实表的NUMBER(10)字段")
		}
	}
	if id != 0 {
		var changed bool
		err := tx.QueryRow(r.Context(), `select sys_table_id<>$2 and
   (exists(select 1 from re_cxtab_dimension where re_cxtab_id=$1) or exists(select 1 from re_cxtab_fact where re_cxtab_id=$1))
   from re_v_cxtab where id=$1`, id, values["sys_table_id"]).Scan(&changed)
		if err != nil {
			return err
		}
		if changed {
			return fail(422, "请先在设计器清空维度和度量，再更换事实表")
		}
	}
	return nil
}

func (a *App) reportValidateNewDefinitionRow(r *http.Request, table string, values, patch map[string]any) error {
	parent := number(values["re_cxtab_id"])
	definition, err := a.reportReadDefinition(r, parent)
	if err != nil {
		return err
	}
	source, err := a.reportModel(r, definition.SourceTable, "Q")
	if err != nil {
		return err
	}
	if table == "re_cxtab_dimension" {
		link := strings.ToUpper(strings.TrimSpace(str(values["columnlink"])))
		root, _, _ := strings.Cut(link, ";")
		if !strings.Contains(root, ".") {
			link = strings.ToUpper(definition.SourceTable) + "." + link
		}
		position := str(values["position_"])
		if position == "" {
			position = "V"
		}
		patch["columnlink"], patch["position_"] = link, position
		definition.Dimensions = append(definition.Dimensions, report.Dimension{
			ColumnLink: link, Position: position, Description: str(values["description"]),
			HideHTML: str(values["hidehtml"]), Order: number(values["orderno"]),
			MeasureOrder: str(values["measure_order"]), Active: str(values["isactive"]),
		})
	} else {
		name := strings.TrimSpace(str(values["valuename"]))
		if name == "" {
			used := map[string]bool{}
			for _, fact := range definition.Facts {
				used[strings.ToUpper(fact.ValueName)] = true
			}
			for n := 1; ; n++ {
				name = fmt.Sprintf("MEASURE_%d", n)
				if !used[name] {
					break
				}
			}
		}
		patch["valuename"] = name
		definition.Facts = append(definition.Facts, report.Fact{
			ColumnID: number(values["sys_column_id"]), Description: str(values["description"]),
			Function: str(values["function_"]), ValueName: name, UserFact: str(values["userfact"]),
			Format: str(values["valueformat"]), Grade: number(values["sgrade"]),
			Order: number(values["orderno"]), Active: str(values["isactive"]),
		})
	}
	if err := a.reportResolveDimensions(r, source, definition.Definition, &definition.Fields); err != nil {
		return err
	}
	if err := report.ValidateDefinition(definition.Definition, definition.SourceTable, definition.Fields); err != nil {
		return fail(422, err.Error())
	}
	return nil
}

func (a *App) reportAuthorizeParent(r *http.Request, tx pgx.Tx, table string, id int64) error {
	if !reportChild(table) {
		return nil
	}
	var parent int64
	if err := tx.QueryRow(r.Context(), "select re_cxtab_id from "+meta.Quote(table)+" where id=$1", id).Scan(&parent); err != nil {
		return err
	}
	return a.reportLockTemplateForChange(r, tx, parent)
}

func (a *App) reportLockTemplateForChange(r *http.Request, tx pgx.Tx, parent int64) error {
	if err := a.authorizeRecord(r, reportTemplate, "M", parent); err != nil {
		return err
	}
	return tx.QueryRow(r.Context(), "select id from re_v_cxtab where id=$1 for update", parent).Scan(&parent)
}
