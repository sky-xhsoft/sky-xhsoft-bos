package app

import (
	"fmt"
	"slices"

	"xh-sky/server/internal/report"
)

type reportPivotMemberSelection struct {
	ID      int64     `json:"id"`
	Exclude bool      `json:"exclude"`
	Values  []*string `json:"values"`
}

type reportPivotSort struct {
	ID      int64 `json:"id"`
	Measure int64 `json:"measure"`
	Desc    bool  `json:"desc"`
}

type reportPivotPage struct {
	Row    int `json:"row"`
	Column int `json:"column"`
}

type reportPivotView struct {
	Members          []reportPivotMemberSelection `json:"members"`
	Sorts            []reportPivotSort            `json:"sorts"`
	Footers          []int64                      `json:"footers"`
	CollapsedRows    [][]*string                  `json:"collapsed_rows"`
	CollapsedColumns [][]*string                  `json:"collapsed_columns"`
	CollapseAll      bool                         `json:"collapse_all"`
	ExpandedRows     [][]*string                  `json:"expanded_rows"`
	ExpandedColumns  [][]*string                  `json:"expanded_columns"`
	Page             *reportPivotPage             `json:"page"`
}

func reportPivotAxisField(cube report.Cube, id int64) (report.Dimension, string, bool) {
	if id > 0 {
		for i, dim := range cube.Dimensions {
			if dim.ID == id {
				return dim, reportPivotDimension(i), true
			}
		}
	} else if id < 0 {
		for _, fact := range cube.Facts {
			if fact.ID == -id && fact.UserFact == "" && cube.NumericMembers[fact.ColumnID] {
				index := slices.Index(cube.ValueColumns, fact.ColumnID)
				if index >= 0 {
					return report.Dimension{ID: id, Description: fact.Description, Active: "Y"}, fmt.Sprintf("v%d", index), true
				}
			}
		}
	}
	return report.Dimension{}, "", false
}

// The fact expression indexes remain stable so hidden formula dependencies are still available.
func reportPivotMeasureKey(cube report.Cube, measures []int64, id int64) string {
	if id > 0 {
		for i, fact := range cube.Facts {
			if fact.ID == id {
				return fmt.Sprintf("f%d", i)
			}
		}
	} else if dim, _, ok := reportPivotAxisField(cube, -id); ok && dim.ID > 0 {
		index := len(cube.Facts)
		for _, measure := range measures {
			if measure == id {
				return fmt.Sprintf("f%d", index)
			}
			if measure < 0 {
				index++
			}
		}
	}
	return ""
}

func reportPivotSorts(cube report.Cube, layout reportPivotLayout) (map[int64]report.CubeSort, error) {
	sorts := map[int64]report.CubeSort{}
	for _, rule := range layout.View.Sorts {
		_, duplicate := sorts[rule.ID]
		if duplicate || !slices.Contains(layout.Rows, rule.ID) && !slices.Contains(layout.Columns, rule.ID) {
			return nil, fail(422, "排序必须对应一个行或列字段")
		}
		index := -1
		if rule.Measure != 0 {
			key := reportPivotMeasureKey(cube, layout.Measures, rule.Measure)
			if key == "" || (!slices.Contains(layout.Measures, rule.Measure) && (rule.Measure < 0 ||
				slices.Contains(layout.Rows, -rule.Measure) || slices.Contains(layout.Columns, -rule.Measure) ||
				slices.Contains(layout.Pages, -rule.Measure))) {
				return nil, fail(422, "排序度量不可用")
			}
			if _, err := fmt.Sscanf(key, "f%d", &index); err != nil {
				return nil, err
			}
		}
		sorts[rule.ID] = report.CubeSort{Fact: index, Desc: rule.Desc}
	}
	for _, axis := range []struct {
		fields []int64
		paths  [][]*string
	}{
		{layout.Rows, layout.View.CollapsedRows}, {layout.Columns, layout.View.CollapsedColumns},
		{layout.Rows, layout.View.ExpandedRows}, {layout.Columns, layout.View.ExpandedColumns},
	} {
		if len(axis.paths) > 500 {
			return nil, fail(422, "每个区域最多设置 500 个单独展开或折叠的分组")
		}
		for _, path := range axis.paths {
			if len(path) == 0 || len(path) >= len(axis.fields) {
				return nil, fail(422, "无效的展开或折叠分组")
			}
		}
	}
	return sorts, nil
}

func reportPivotVisible(out *report.Result, layout reportPivotLayout) {
	rowKeys, columnKeys := []string{}, []string{}
	for _, column := range out.Columns {
		switch column.Axis {
		case "V":
			rowKeys = append(rowKeys, column.Key)
		case "H":
			columnKeys = append(columnKeys, column.Key)
		}
	}
	view := layout.View
	rowPaths, columnPaths := view.CollapsedRows, view.CollapsedColumns
	if view.CollapseAll {
		rowPaths, columnPaths = view.ExpandedRows, view.ExpandedColumns
	}
	out.Rows = slices.DeleteFunc(out.Rows, func(row map[string]any) bool {
		rv, rc := reportPivotHeading(row, rowKeys, layout.Rows, view.Footers, rowPaths, view.CollapseAll, layout.RowTotals)
		cv, cc := reportPivotHeading(row, columnKeys, layout.Columns, view.Footers, columnPaths, view.CollapseAll, layout.ColumnTotals)
		if rc {
			row["pivot_row_collapsed"] = true
		}
		if cc {
			row["pivot_column_collapsed"] = true
		}
		return !rv || !cv
	})
}

func reportPivotHeading(
	row map[string]any, keys []string, fields, footers []int64, paths [][]*string, collapseAll, totals bool,
) (visible, folded bool) {
	depth := 0
	for _, key := range keys {
		if row["g_"+key] == float64(1) {
			break
		}
		depth++
	}
	collapseDepth := len(keys)
	if collapseAll {
		// Find the first ancestor without an explicit expansion, for both details and rollups.
		for level := 1; level <= depth && level < len(keys); level++ {
			if !slices.ContainsFunc(paths, func(path []*string) bool {
				return len(path) == level && reportPivotPathMatches(row, keys, path)
			}) {
				collapseDepth = level
				break
			}
		}
	} else {
		for _, path := range paths {
			if len(path) <= depth && len(path) < collapseDepth && reportPivotPathMatches(row, keys, path) {
				collapseDepth = len(path)
			}
		}
	}
	if collapseDepth < len(keys) {
		return depth == collapseDepth, depth == collapseDepth
	}
	if depth == len(keys) {
		return true, false
	}
	return totals && (depth == 0 || slices.Contains(footers, fields[depth-1])), false
}

func reportPivotPathMatches(row map[string]any, keys []string, path []*string) bool {
	for i, member := range path {
		value := row[keys[i]]
		if member == nil && value != nil || member != nil && value != *member {
			return false
		}
	}
	return true
}

type reportPivotPageResult struct {
	report.Result
	RowPage      int `json:"row_page"`
	ColumnPage   int `json:"column_page"`
	RowPages     int `json:"row_pages"`
	ColumnPages  int `json:"column_pages"`
	RowGroups    int `json:"row_groups"`
	ColumnGroups int `json:"column_groups"`
}

func reportPagePivot(out report.Result, page reportPivotPage) reportPivotPageResult {
	selected := func(key string, requested, size int) ([]float64, map[float64]map[string]any, int, int) {
		representatives := map[float64]map[string]any{}
		for _, row := range out.Rows {
			representatives[row[key].(float64)] = row
		}
		ranks := make([]float64, 0, len(representatives))
		for rank := range representatives {
			ranks = append(ranks, rank)
		}
		slices.Sort(ranks)
		pages := max(1, (len(ranks)+size-1)/size)
		index := min(max(0, requested), pages-1)
		return ranks[index*size : min((index+1)*size, len(ranks))], representatives, index, pages
	}
	facts := 0
	for _, column := range out.Columns {
		if column.Axis == "F" {
			facts++
		}
	}
	rows, rowRep, rp, rps := selected("pivot_row_order", page.Row, 50)
	cols, colRep, cp, cps := selected("pivot_column_order", page.Column, min(12, max(1, 24/max(1, facts))))
	const rowRank, colRank = "pivot_row_order", "pivot_column_order"
	seenRows, seenCols := map[float64]bool{}, map[float64]bool{}
	out.Rows = slices.DeleteFunc(out.Rows, func(row map[string]any) bool {
		rr, cr := row[rowRank].(float64), row[colRank].(float64)
		_, rf := slices.BinarySearch(rows, rr)
		_, cf := slices.BinarySearch(cols, cr)
		if rf && cf {
			seenRows[rr], seenCols[cr] = true, true
		}
		return !rf || !cf
	})
	// A sparse page may have headings with no intersection. Preserve them with empty cells.
	addHeading := func(rr, cr float64) {
		if seenRows[rr] && seenCols[cr] {
			return
		}
		row := map[string]any{rowRank: rr, colRank: cr,
			"pivot_row_collapsed": rowRep[rr]["pivot_row_collapsed"], "pivot_column_collapsed": colRep[cr]["pivot_column_collapsed"]}
		for _, column := range out.Columns {
			switch column.Axis {
			case "V":
				row[column.Key], row["g_"+column.Key] = rowRep[rr][column.Key], rowRep[rr]["g_"+column.Key]
			case "H":
				row[column.Key], row["g_"+column.Key] = colRep[cr][column.Key], colRep[cr]["g_"+column.Key]
			}
		}
		out.Rows = append(out.Rows, row)
		seenRows[rr], seenCols[cr] = true, true
	}
	if len(rows) > 0 && len(cols) > 0 {
		for _, rr := range rows {
			if !seenRows[rr] {
				addHeading(rr, cols[0])
			}
		}
		for _, cr := range cols {
			if !seenCols[cr] {
				addHeading(rows[0], cr)
			}
		}
	}
	return reportPivotPageResult{Result: out, RowPage: rp, ColumnPage: cp, RowPages: rps, ColumnPages: cps, RowGroups: len(rowRep), ColumnGroups: len(colRep)}
}
