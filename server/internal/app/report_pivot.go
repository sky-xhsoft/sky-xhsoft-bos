package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/listops"
	"xh-sky/server/internal/report"
)

type reportPivotField struct {
	ID       int64  `json:"id"`
	Label    string `json:"label"`
	Position string `json:"position,omitempty"`
	CanGroup bool   `json:"can_group,omitempty"`
}

type reportPivotFilter struct {
	ID    int64   `json:"id"`
	Value *string `json:"value"`
}

type reportPivotLayout struct {
	Rows         []int64             `json:"rows"`
	Columns      []int64             `json:"columns"`
	Pages        []int64             `json:"pages"`
	Measures     []int64             `json:"measures"`
	Filters      []reportPivotFilter `json:"filters"`
	RowTotals    bool                `json:"row_totals"`
	ColumnTotals bool                `json:"column_totals"`
	RowsDesc     bool                `json:"rows_desc"`
	ColumnsDesc  bool                `json:"columns_desc"`
	View         *reportPivotView    `json:"view"`
	Format       string              `json:"format"`
}

func (a *App) reportLoadCube(r *http.Request, export bool) (report.Cube, bool, error) {
	var cube report.Cube
	source, id, args, err := a.reportResultAccess(r)
	if err != nil {
		return cube, false, err
	}
	var snapshot []byte
	var facts *reportSnapshotSource
	err = a.db(r.Context()).QueryRow(r.Context(), "select pivot,source_facts from xhsky_ba_report_result"+reportOwnReportFile+" and pivot is not null", args...).
		Scan(&snapshot, &facts)
	if errors.Is(err, pgx.ErrNoRows) {
		return cube, false, fail(404, "透视结果不存在")
	}
	if err != nil {
		return cube, false, err
	}
	allowed, err := a.reportSnapshotRowsAllowed(r, source.Name, "Q", facts)
	if err != nil {
		return cube, false, err
	}
	if !allowed {
		return cube, false, fail(403, "历史结果的来源记录当前不可读取，请重新查询")
	}
	canExport := a.reportDownloadAllowed(r, id, source.Name)
	if canExport {
		canExport, err = a.reportSnapshotRowsAllowed(r, source.Name, "X", facts)
		if err != nil {
			return cube, false, err
		}
	}
	if export && !canExport {
		return cube, false, fail(403, "没有导出此报表结果的权限")
	}
	cube, err = report.ReadCube(snapshot)
	if err != nil {
		return cube, false, err
	}
	if err = a.reportSnapshotFieldsAllowed(r, id, source, facts, cube); err != nil {
		return cube, false, err
	}
	cube.NumericMembers = map[int64]bool{}
	for _, field := range source.Fields {
		if field.Type == "number" && field.Physical && field.Expr != "" && readableScene(field) {
			cube.NumericMembers[field.ID] = true
		}
	}
	return cube, canExport, nil
}

func (a *App) reportPivotMetadata(w http.ResponseWriter, r *http.Request) error {
	r = reportPublishedRequest(r)
	cube, canExport, err := a.reportLoadCube(r, false)
	if err != nil {
		return err
	}
	dimensions, measures := []reportPivotField{}, []reportPivotField{}
	for _, d := range cube.Dimensions {
		dimensions = append(dimensions, reportPivotField{ID: d.ID, Label: d.Description, Position: d.Position})
	}
	for _, f := range cube.Facts {
		_, _, canGroup := reportPivotAxisField(cube, -f.ID)
		measures = append(measures, reportPivotField{ID: f.ID, Label: f.Description, CanGroup: canGroup})
	}
	w.Header().Set("Cache-Control", "private, no-store")
	write(w, 200, map[string]any{"name": cube.Name, "dimensions": dimensions, "measures": measures, "can_export": canExport})
	return nil
}

func (a *App) reportPivotResult(w http.ResponseWriter, r *http.Request) error {
	var layout reportPivotLayout
	if err := decode(w, r, &layout); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	r = reportPublishedRequest(r.WithContext(ctx))
	export := strings.HasSuffix(r.URL.Path, "/export")
	cube, _, err := a.reportLoadCube(r, export)
	if err != nil {
		return err
	}
	if layout.Format != "" && (!export || layout.Format != "xlsx" && layout.Format != "csv") {
		return fail(422, "不支持该导出格式")
	}
	prepared, keep, err := reportPlanPivot(cube, layout)
	if err != nil {
		return err
	}
	out, err := a.reportReadAggregate(r, cube.Name, 0, prepared, false)
	if err != nil {
		return err
	}
	if layout.View != nil {
		reportPivotVisible(&out, layout)
	}
	columns := []report.ResultColumn{}
	for _, c := range out.Columns {
		if c.Axis != "F" {
			columns = append(columns, c)
		}
	}
	for _, id := range layout.Measures {
		key := reportPivotMeasureKey(cube, layout.Measures, id)
		for _, c := range out.Columns {
			if c.Key == key {
				columns = append(columns, c)
			}
		}
	}
	out.Columns = columns
	for _, row := range out.Rows {
		for key := range row {
			if strings.HasPrefix(key, "f") && !keep[key] {
				delete(row, key)
			}
		}
	}
	if err = reportCheckPivotSize(out); err != nil {
		return err
	}
	if export {
		return reportWritePivotExport(w, out, layout)
	}
	w.Header().Set("Cache-Control", "private, no-store")
	if layout.View != nil && layout.View.Page != nil {
		write(w, 200, reportPagePivot(out, *layout.View.Page))
	} else {
		write(w, 200, out)
	}
	return nil
}

func reportWritePivotExport(w http.ResponseWriter, out report.Result, layout reportPivotLayout) error {
	var records [][]string
	if layout.View == nil {
		records = report.CubeRecords(out)
	} else {
		records = report.CubeViewRecords(out)
	}
	format, media := "xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	var data []byte
	var err error
	if layout.Format == "csv" {
		format, media = "csv", "text/csv; charset=utf-8"
		protectCSV(records)
		data, err = listops.CSV(records, ',')
		if err == nil {
			data = append([]byte("\xef\xbb\xbf"), data...)
		}
	} else {
		data, err = listops.XLSX(records)
	}
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", media)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": out.Name + "." + format}))
	w.Header().Set("Cache-Control", "private, no-store")
	_, err = w.Write(data)
	return err
}

func reportPlanPivot(cube report.Cube, layout reportPivotLayout) (reportPreparedReport, map[string]bool, error) {
	prepared := reportPreparedReport{args: []any{string(cube.Rows)}, maxRows: cube.SourceRows}
	d := report.Definition{Facts: cube.Facts, RowTotals: layout.RowTotals, ColumnTotals: layout.ColumnTotals}
	if layout.View == nil && len(layout.Rows)+len(layout.Columns)+len(layout.Pages) != len(cube.Dimensions) {
		return prepared, nil, fail(422, "每个维度都需要且仅能放在一个区域")
	}
	aliases := []string{}
	projection := []string{}
	seen := map[int64]bool{}
	for _, axis := range []struct {
		name string
		ids  []int64
	}{{"V", layout.Rows}, {"H", layout.Columns}, {"P", layout.Pages}} {
		for _, id := range axis.ids {
			dim, source, ok := reportPivotAxisField(cube, id)
			if !ok || seen[id] || layout.View == nil && id < 0 {
				return prepared, nil, fail(422, "透视布局包含重复或无效维度")
			}
			seen[id] = true
			dim.Position, dim.HideHTML, dim.MeasureOrder = axis.name, "N", ""
			d.Dimensions = append(d.Dimensions, dim)
			alias := fmt.Sprintf("d%d", len(aliases))
			aliases = append(aliases, alias)
			projection = append(projection, source+" as "+alias)
		}
	}
	factAliases := map[int64]string{}
	for i, id := range cube.ValueColumns {
		alias := fmt.Sprintf("v%d", i)
		factAliases[id] = alias
		projection = append(projection, alias)
	}
	keep := map[string]bool{}
	for _, id := range layout.Measures {
		key := reportPivotMeasureKey(cube, layout.Measures, id)
		if key == "" || keep[key] || layout.View == nil && id < 0 || layout.View != nil && seen[-id] {
			return prepared, nil, fail(422, "透视布局包含重复或无效度量")
		}
		keep[key] = true
		if id < 0 {
			dim, source, _ := reportPivotAxisField(cube, -id)
			projection = append(projection, source+" as "+source)
			factAliases[id] = source
			d.Facts = append(d.Facts, report.Fact{
				ID: id, ColumnID: id, Description: dim.Description + "（计数）",
				Function: "COUNT", ValueName: fmt.Sprintf("#%d", -id),
			})
		}
	}
	if len(keep) == 0 {
		return prepared, nil, fail(422, "请至少选择一项度量")
	}
	where := []string{}
	seen = map[int64]bool{}
	for _, filter := range layout.Filters {
		if seen[filter.ID] || !slices.Contains(layout.Pages, filter.ID) {
			return prepared, nil, fail(422, "筛选条件必须对应一个页维度")
		}
		seen[filter.ID] = true
		i := slices.IndexFunc(cube.Dimensions, func(dim report.Dimension) bool { return dim.ID == filter.ID })
		prepared.args = append(prepared.args, filter.Value)
		where = append(where, fmt.Sprintf("%s is not distinct from $%d::text", reportPivotDimension(i), len(prepared.args)))
	}
	if layout.View != nil {
		for _, filter := range layout.View.Members {
			_, source, ok := reportPivotAxisField(cube, filter.ID)
			if !ok || seen[filter.ID] || len(filter.Values) > 500 ||
				!slices.Contains(layout.Rows, filter.ID) && !slices.Contains(layout.Columns, filter.ID) && !slices.Contains(layout.Pages, filter.ID) {
				return prepared, nil, fail(422, "成员筛选必须对应一个活动维度，且至多选择 500 项")
			}
			seen[filter.ID] = true
			values, _ := json.Marshal(filter.Values)
			if filter.Values == nil {
				values = []byte("[]")
			}
			prepared.args = append(prepared.args, string(values))
			predicate := fmt.Sprintf("exists(select 1 from jsonb_array_elements($%d::jsonb) as selected(value) where "+
				"(selected.value #>> '{}') is not distinct from %s::text)", len(prepared.args), source)
			if filter.Exclude {
				predicate = "not " + predicate
			}
			where = append(where, predicate)
		}
	}
	if len(projection) == 0 {
		projection = append(projection, "1 as placeholder")
	}
	raw := "select " + strings.Join(projection, ",") + " from (" + reportPivotRaw(cube) + ") as members"
	if len(where) != 0 {
		raw += " where " + strings.Join(where, " and ")
	}
	var sql string
	var columns []report.ResultColumn
	var err error
	if layout.View != nil {
		sorts, sortErr := reportPivotSorts(cube, layout)
		if sortErr != nil {
			return prepared, nil, sortErr
		}
		d.RowTotals, d.ColumnTotals = true, true
		sql, columns, err = report.AggregateCubeSQL(d, raw, aliases, factAliases, sorts)
	} else {
		sql, columns, err = report.AggregateSortedSQL(d, raw, aliases, factAliases, layout.RowsDesc, layout.ColumnsDesc)
	}
	if err != nil {
		return prepared, nil, fail(422, err.Error())
	}
	prepared.sql, prepared.columns = sql, columns
	return prepared, keep, nil
}

func reportPivotDimension(index int) string {
	return fmt.Sprintf("p%d", index)
}

func reportPivotRaw(cube report.Cube) string {
	items := []string{}
	for i := range cube.Dimensions {
		items = append(items, fmt.Sprintf("item->>%d as %s", i, reportPivotDimension(i)))
	}
	for i := range cube.ValueColumns {
		items = append(items, fmt.Sprintf("(item->>%d)::numeric as v%d", len(cube.Dimensions)+i, i))
	}
	if len(items) == 0 {
		items = append(items, "1 as placeholder")
	}
	return "select " + strings.Join(items, ",") + " from jsonb_array_elements($1::jsonb) as entries(item)"
}

func (a *App) reportPivotMembers(w http.ResponseWriter, r *http.Request) error {
	r = reportPublishedRequest(r)
	id, err := strconv.ParseInt(r.PathValue("dimension"), 10, 64)
	if err != nil || id == 0 {
		return fail(400, "无效的透视字段")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	r = r.WithContext(ctx)
	cube, _, err := a.reportLoadCube(r, false)
	if err != nil {
		return err
	}
	_, source, ok := reportPivotAxisField(cube, id)
	if !ok {
		return fail(404, "透视字段不存在")
	}
	query := "select distinct value from (select " + source + "::text as value from (" + reportPivotRaw(cube) + ") as raw) as members" +
		" where $2='' or strpos(lower(value),lower($2))>0 order by value nulls first limit 201"
	rows, err := a.db(r.Context()).Query(r.Context(), query, string(cube.Rows), r.URL.Query().Get("q"))
	if err != nil {
		return err
	}
	items, err := pgx.CollectRows(rows, pgx.RowTo[*string])
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "private, no-store")
	write(w, 200, map[string]any{"items": items[:min(200, len(items))], "more": len(items) > 200})
	return nil
}
