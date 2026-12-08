package app

import (
	"fmt"
	"net/http"
	"strings"
	"xh-sky/server/internal/jrxml"
	"xh-sky/server/internal/listops"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

func (a *App) printSubreports(r *http.Request, parentTable string, export bool, chain []string) jrxml.SubreportLoader {
	return func(ref string, parent map[string]any, params map[string]any) (*jrxml.Report, []map[string]any, error) {
		if !strings.HasPrefix(ref, "t") || len(chain) >= 5 {
			return nil, nil, fmt.Errorf("子报表只允许 t<ID>；最多4层")
		}
		for _, v := range chain {
			if v == ref {
				return nil, nil, fmt.Errorf("子报表循环引用：%s", ref)
			}
		}
		id, err := rowID(strings.TrimPrefix(ref, "t"))
		if err != nil {
			return nil, nil, err
		}
		c, err := a.printConfig(r, id)
		if err != nil {
			return nil, nil, err
		}
		if c.kind != "S" || c.master == "Y" {
			return nil, nil, fmt.Errorf("子报表必须是所属关联表的 S 模板")
		}
		parentID, err := rowID(str(parent["id"]))
		if err != nil {
			return nil, nil, fmt.Errorf("子报表需要可读的父记录ID")
		}
		if err = a.authorizeRecord(r, parentTable, "Q", parentID); err != nil {
			return nil, nil, err
		}
		request := r.Clone(r.Context())
		request.SetPathValue("table", parentTable)
		model, err := a.load(request, "Q")
		if err != nil {
			return nil, nil, err
		}
		subject, err := security.LoadSubject(r.Context(), a.db(r.Context()), current(r).ID)
		if err != nil {
			return nil, nil, err
		}
		bindings, err := a.publishedPrintBindings(r, model.ID)
		if err != nil {
			return nil, nil, err
		}
		visible := false
		var binding printBinding
		var relation int64
		for _, tab := range model.Tabs {
			if tab.Table != c.table {
				continue
			}
			candidate, ok := bindings.choice("child", "report", id, tab.RelationID)
			if !ok {
				continue
			}
			if relation != 0 {
				return nil, nil, fmt.Errorf("子模板存在多个可用关联，请指定唯一关系")
			}
			binding = candidate
			relation = tab.RelationID
			visible = true
			if tab.Filter != "" {
				scope, err := security.ParseTableScope(model.Name, tab.Filter)
				if err != nil {
					return nil, nil, fmt.Errorf("关联页签条件无效")
				}
				filter, args, err := security.CompileScope(scope, model.Name, "", subject, 1)
				if err != nil {
					return nil, nil, err
				}
				err = a.db(r.Context()).QueryRow(r.Context(), "select exists(select 1 from "+meta.Quote(model.Name)+" where id=$1 AND "+filter+")",
					append([]any{parentID}, args...)...).Scan(&visible)
				if err != nil {
					return nil, nil, err
				}
			}
		}
		if !visible {
			return nil, nil, fmt.Errorf("子模板所属表不是当前对象可见的关联页签")
		}
		operation := "Q"
		if export {
			operation = "X"
		}
		records, err := (listopsKernel{app: a, request: r}).Query(r.Context(), c.table,
			listops.Query{Scope: "result", Scene: 8, Operation: operation, Parent: &listops.Parent{Table: parentTable,
				ID: str(parentID), RelationID: relation}})
		if err != nil {
			return nil, nil, err
		}
		if len(records) > jrxml.MaxRows {
			return nil, nil, fmt.Errorf("单个关联表最多100条，请缩小授权查询范围或拆分打印")
		}
		report, err := a.printLoadBoundTemplate(r, ref, binding.Style)
		if err != nil {
			return nil, nil, err
		}
		next := append(append([]string{}, chain...), ref)
		report.LoadSubreport = a.printSubreports(r, c.table, export, next)
		rows := []map[string]any{}
		for _, record := range records {
			rows = append(rows, record.Values)
		}
		// System parameters cannot be overridden by a child expression.
		params["objectid"] = str(parentID)
		params["user"] = current(r).Username
		params["userid"] = str(current(r).ID)
		params["sys_client_id"] = str(subject.ClientID)
		return report, rows, nil
	}
}
