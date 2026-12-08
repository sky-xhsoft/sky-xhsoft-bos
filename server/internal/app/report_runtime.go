package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"xh-sky/server/internal/listops"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/report"
	"xh-sky/server/internal/security"
)

func (a *App) registerBARuntime() {
	a.route("POST /api/e/config/templates/{id}/run", true, a.reportRun)
	a.route("POST /api/e/config/templates/{id}/export", true, a.reportRun)
	a.route("POST /api/e/config/templates/{id}/plan", true, a.reportRun)
	a.registerBAQueries()
	a.registerBAActions()
	a.registerBAReportQuery()
}

func (a *App) reportRun(w http.ResponseWriter, r *http.Request) error {
	id, err := rowID(r.PathValue("id"))
	if err != nil {
		return err
	}
	var input report.RunInput
	if err = decode(w, r, &input); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	r = r.WithContext(context.WithValue(ctx, reportPublishedKey{}, true))
	tx, err := a.db(ctx).Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	r = r.WithContext(context.WithValue(r.Context(), transactionKey{}, tx))
	if err = a.reportDefinitionAccess(r, id, "Q"); err != nil {
		return err
	}
	var locked int64
	if err = tx.QueryRow(ctx, "select id from xhsky_meta_runtime.re_v_cxtab where id=$1 for share", id).Scan(&locked); err != nil {
		return err
	}
	v, err := a.reportReadDefinition(r, id)
	if err != nil {
		return err
	}
	return a.reportExecute(w, r, id, v, input)
}

func (a *App) reportExecute(w http.ResponseWriter, r *http.Request, id int64, v report.DefinitionView, input report.RunInput) error {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	r = r.WithContext(ctx)
	export, plan := strings.HasSuffix(r.URL.Path, "/export"), strings.HasSuffix(r.URL.Path, "/plan")
	if export {
		if input.Layout != "" && input.Layout != "pivot" && input.Layout != "flat" {
			return fail(422, "导出布局无效")
		}
		if input.Format != "csv" && input.Format != "xlsx" {
			return fail(422, "请选择CSV或XLSX")
		}
	}
	prepared, err := a.reportPrepareReport(r, id, v, input, nil, reportMode{export: export, plan: plan})
	if err != nil {
		return err
	}
	if plan {
		write(w, 200, map[string]any{"sql": prepared.sql, "parameter_count": len(prepared.args), "notice": "仅显示受控编译计划，绑定值不显示；此接口不执行查询。"})
		return nil
	}
	out, err := a.reportReadReport(r, v, prepared)
	if err != nil {
		return err
	}
	if export {
		return reportWriteExport(w, input.Format, out, input.Layout == "flat")
	}
	write(w, 200, out)
	return nil
}

type reportPreparedReport struct {
	sql      string
	args     []any
	columns  []report.ResultColumn
	maxRows  int64
	cube     report.Cube
	snapshot reportSnapshotProjection
	grade    int
	source   string
}

type reportMode struct {
	export, plan, quick, cube bool
}

func (a *App) reportPrepareReport(r *http.Request, id int64, v report.DefinitionView, input report.RunInput,
	conditions map[string]any, mode reportMode) (reportPreparedReport, error) {
	var prepared reportPreparedReport
	if input.Revision <= 0 || input.Revision != v.Revision {
		return prepared, fail(409, "报表定义已修改，请重新加载")
	}
	if v.RuntimeStatus == "unmigrated" {
		return prepared, fail(422, strings.Join(v.Warnings, "；"))
	}
	var active, kind string
	var maxRows int64
	if err := a.db(r.Context()).QueryRow(r.Context(),
		"select isactive,reporttype,least(coalesce(maxrows,100000),100000) from xhsky_meta_runtime.re_v_cxtab where id=$1",
		id).
		Scan(&active, &kind, &maxRows); err != nil {
		return prepared, err
	}
	if active != "Y" {
		return prepared, fail(422, "报表模板不可用")
	}
	if kind != "S" {
		return prepared, fail(422, "未迁移：当前用途不是统计报表，不能交给多维执行器")
	}
	if mode.plan {
		if err := a.authorizeRecord(r, reportTemplate, "M", id); err != nil {
			return prepared, err
		}
	}
	if mode.export {
		if err := a.authorizeRecord(r, reportTemplate, "X", id); err != nil {
			return prepared, err
		}
	}
	m, err := a.reportModel(r, v.SourceTable, "Q")
	if err != nil {
		return prepared, err
	}
	where, args := "true", []any{}
	if conditions != nil {
		where, args, err = a.reportCompileConditions(r, m, v, conditions)
		if err != nil {
			return prepared, err
		}
	}
	scope, more, err := a.scope(r, m.Name, "Q", len(args))
	if err != nil {
		return prepared, err
	}
	where = "(" + where + ") AND (" + scope + ")"
	args = append(args, more...)
	if mode.export {
		scope, more, err := a.scope(r, m.Name, "X", len(args))
		if err != nil {
			return prepared, err
		}
		where = "(" + where + ") AND (" + scope + ")"
		args = append(args, more...)
	}
	filters := append([]report.Filter{}, v.Filters...)
	if conditions == nil {
		parameterFilters, err := a.reportParameterFilters(v, input)
		if err != nil {
			return prepared, err
		}
		filters = append(append(filters, parameterFilters...), input.Filters...)
	}
	filter, err := a.reportCompileFilters(r, m, filters, &args)
	if err != nil {
		return prepared, err
	}
	where += " AND (" + filter + ")"
	subject, err := security.LoadSubject(r.Context(), a.db(r.Context()), current(r).ID)
	if err != nil {
		return prepared, err
	}
	d := v.Definition
	d.Facts = []report.Fact{}
	for _, f := range v.Facts {
		if f.Active == "Y" && f.Grade <= int64(subject.Grade) {
			d.Facts = append(d.Facts, f)
		}
	}
	if len(d.Facts) == 0 {
		return prepared, fail(422, "没有可运行且可见的度量，请先定义度量")
	}
	if err = a.reportResolveDimensions(r, m, d, &v.Fields); err != nil {
		return prepared, err
	}
	if err = report.ValidateDefinition(d, v.SourceTable, v.Fields); err != nil {
		return prepared, fail(422, err.Error())
	}
	if mode.quick {
		d.Dimensions = []report.Dimension{}
		for _, dim := range v.Dimensions {
			if dim.Active == "Y" && dim.Position == "V" {
				d.Dimensions = append(d.Dimensions, dim)
			}
		}
		if len(d.Dimensions) == 0 {
			return prepared, fail(422, "快速导出至少需要一个行定义字段")
		}
		d.RowTotals, d.ColumnTotals = false, false
	}
	projection, dimAliases := []string{}, make([]string, len(d.Dimensions))
	for i, dim := range d.Dimensions {
		if dim.Active != "Y" || !mode.cube && dim.Position == "P" {
			continue
		}
		f, err := a.reportField(r, m, dim.ColumnLink, &args)
		if err != nil {
			return prepared, err
		}
		expr := f.Expr
		if dim.Bucket != "" {
			expr = "date_trunc('" + dim.Bucket + "'," + expr + ")::date"
		}
		dimAliases[i] = fmt.Sprintf("d%d", i)
		if mode.cube {
			expr = "(" + expr + ")::text"
			if dim.Description == "" {
				d.Dimensions[i].Description = f.Label
			}
		}
		projection = append(projection, expr+" as "+dimAliases[i])
	}
	factAliases := map[int64]string{}
	valueColumns := []int64{}
	for _, f := range d.Facts {
		if f.UserFact != "" {
			continue
		}
		if _, ok := factAliases[f.ColumnID]; ok {
			continue
		}
		var field *Field
		for i := range m.Fields {
			if m.Fields[i].ID == f.ColumnID {
				field = &m.Fields[i]
				break
			}
		}
		if field == nil || !field.Physical || field.Expr == "" || !readableScene(*field) {
			return prepared, fail(403, "度量字段不可访问")
		}
		alias := fmt.Sprintf("v%d", len(factAliases))
		factAliases[f.ColumnID] = alias
		valueColumns = append(valueColumns, f.ColumnID)
		expr := field.Expr
		if mode.cube {
			if field.Type != "number" {
				expr = "(case when " + expr + " is not null then 1 end)"
			}
			expr = "(" + expr + ")::text"
		}
		projection = append(projection, expr+" as "+alias)
	}
	if len(projection) == 0 {
		placeholder := "1 as placeholder"
		if mode.cube {
			placeholder = "'1'::text as placeholder"
		}
		projection = append(projection, placeholder)
	}
	cube := report.Cube{Name: v.Name, Dimensions: d.Dimensions, Facts: d.Facts, ValueColumns: valueColumns}
	var snapshot reportSnapshotProjection
	if mode.cube {
		snapshot, err = a.reportSnapshotProjection(r, m, cube, &args)
		if err != nil {
			return prepared, err
		}
		projection = append(projection, meta.Quote(m.Name)+".id", snapshot.sql)
	}
	raw := "select " + strings.Join(projection, ",") + " from " + meta.DataRelation(r.Context(), m.Name) +
		" where " + where + " limit " + strconv.FormatInt(maxRows+1, 10)
	if mode.cube {
		return reportPreparedReport{sql: raw, args: args, maxRows: maxRows, grade: subject.Grade, source: m.Name,
			cube: cube, snapshot: snapshot}, nil
	}
	sql, columns, err := report.AggregateSQL(d, raw, dimAliases, factAliases)
	if err != nil {
		return prepared, fail(422, err.Error())
	}
	return reportPreparedReport{sql: sql, args: args, columns: columns, maxRows: maxRows}, nil
}

func (a *App) reportReadReport(r *http.Request, v report.DefinitionView, prepared reportPreparedReport) (report.Result, error) {
	return a.reportReadAggregate(r, v.Name, v.Revision, prepared, true)
}

func (a *App) reportReadAggregate(r *http.Request, name string, revision int64, prepared reportPreparedReport, checkSize bool) (report.Result, error) {
	out := report.Result{Name: name, Revision: revision, Columns: prepared.columns, Rows: []map[string]any{}}

	rows, err := a.db(r.Context()).Query(r.Context(), prepared.sql, prepared.args...)
	if err != nil {
		return out, err
	}
	defer rows.Close()

	for rows.Next() {
		var data []byte
		if err = rows.Scan(&out.SourceRows, &data); err != nil {
			return out, err
		}
		if out.SourceRows > prepared.maxRows {
			return out, fail(422, fmt.Sprintf("事实数据超过%d行，请缩小过滤范围", prepared.maxRows))
		}
		var row map[string]any
		if err = json.Unmarshal(data, &row); err != nil {
			return out, err
		}
		out.Rows = append(out.Rows, row)
		if len(out.Rows) > 10000 {
			return out, fail(422, "汇总单元超过10000项，请减少维度或缩小过滤范围")
		}
	}
	if err = rows.Err(); err != nil {
		return out, err
	}
	rows.Close()
	if checkSize {
		if err = reportCheckPivotSize(out); err != nil {
			return out, err
		}
	}
	return out, nil
}

func reportWriteExport(w http.ResponseWriter, format string, result report.Result, flat bool) error {
	records := report.ExportRecords(result, flat)
	if format == "csv" {
		protectCSV(records)
	}
	var data []byte
	var err error
	if format == "xlsx" {
		data, err = listops.XLSX(records)
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	} else {
		data, err = listops.CSV(records, ',')
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	}
	if err != nil {
		return err
	}
	w.Header().Set("Content-Disposition", "attachment; filename=report."+format)
	w.Header().Set("Cache-Control", "no-store")
	_, err = w.Write(data)
	return err
}

func protectCSV(records [][]string) {
	for i, record := range records {
		for j, value := range record {
			trim := strings.TrimLeft(value, " \t\r\n")
			if len(trim) > 0 && strings.ContainsRune("=+-@", rune(trim[0])) {
				records[i][j] = "'" + value
			}
		}
	}
}

func reportCheckPivotSize(out report.Result) error {
	rows, cols := map[string]bool{}, map[string]bool{}
	facts := 0
	for _, c := range out.Columns {
		if c.Axis == "F" {
			facts++
		}
	}
	for _, r := range out.Rows {
		rk, ck := []any{}, []any{}
		for _, c := range out.Columns {
			switch c.Axis {
			case "V":
				rk = append(rk, r[c.Key], r["g_"+c.Key])
			case "H":
				ck = append(ck, r[c.Key], r["g_"+c.Key])
			}
		}
		rb, _ := json.Marshal(rk)
		cb, _ := json.Marshal(ck)
		rows[string(rb)] = true
		cols[string(cb)] = true
	}
	if len(rows)*len(cols)*facts > 10000 {
		return fail(422, "透视结果超过10000个单元，请减少维度或缩小范围")
	}
	return nil
}
