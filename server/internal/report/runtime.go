package report

import (
	"fmt"
	"strings"
)

type Filter struct {
	Field  string   `json:"field"`
	Op     string   `json:"op"`
	Values []string `json:"values"`
}
type RunInput struct {
	Layout     string              `json:"layout,omitempty"`
	Parameters map[string][]string `json:"parameters,omitempty"`
	Revision   int64               `json:"revision"`
	Filters    []Filter            `json:"filters"`
	Format     string              `json:"format,omitempty"`
}
type ResultColumn struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Axis   string `json:"axis"`
	Format string `json:"format,omitempty"`
	Hidden bool   `json:"hidden,omitempty"`
}
type Result struct {
	Name       string           `json:"name"`
	Revision   int64            `json:"revision"`
	SourceRows int64            `json:"source_rows"`
	Columns    []ResultColumn   `json:"columns"`
	Rows       []map[string]any `json:"rows"`
}

// AggregateSQL consumes a bounded, authorized projection. GROUPING flags distinguish
// actual NULL members from totals. Every subtotal recalculates aggregate/formula.
func AggregateSQL(d Definition, raw string, dimExpr []string, factExpr map[int64]string) (string, []ResultColumn, error) {
	return aggregateSQL(d, raw, dimExpr, factExpr, false, false, false, nil)
}

func AggregateSortedSQL(d Definition, raw string, dimExpr []string, factExpr map[int64]string,
	rowsDescending, columnsDescending bool,
) (string, []ResultColumn, error) {
	return aggregateSQL(d, raw, dimExpr, factExpr, rowsDescending, columnsDescending, true, nil)
}

// CubeSort refers to a fact expression by its index. A negative index sorts by member.
type CubeSort struct {
	Fact int
	Desc bool
}

func AggregateCubeSQL(d Definition, raw string, dimExpr []string, factExpr map[int64]string, sorts map[int64]CubeSort) (string, []ResultColumn, error) {
	return aggregateSQL(d, raw, dimExpr, factExpr, false, false, true, sorts)
}

func aggregateSQL(d Definition, raw string, dimExpr []string, factExpr map[int64]string,
	rowsDescending, columnsDescending, ranks bool, cubeSorts map[int64]CubeSort,
) (string, []ResultColumn, error) {
	columns, projection, keys := []ResultColumn{}, []string{}, []string{}
	dimensions := map[string]Dimension{}
	rowKeys, colKeys := []string{}, []string{}
	for i, dim := range d.Dimensions {
		if dim.Active != "Y" || dim.Position == "P" {
			continue
		}
		key := fmt.Sprintf("d%d", i)
		dimensions[key] = dim
		projection = append(projection, dimExpr[i]+"::text as "+key)
		keys = append(keys, key)
		if dim.Position == "V" {
			rowKeys = append(rowKeys, key)
		} else {
			colKeys = append(colKeys, key)
		}
		columns = append(columns, ResultColumn{Key: key, Label: dim.Description, Axis: dim.Position, Hidden: dim.HideHTML == "Y"})
	}
	expressions, err := FactExpressions(d.Facts, factExpr)
	if err != nil {
		return "", nil, err
	}
	for i, f := range d.Facts {
		key := fmt.Sprintf("f%d", i)
		projection = append(projection, "("+expressions[i]+")::text as "+key)
		columns = append(columns, ResultColumn{Key: key, Label: f.Description, Axis: "F", Format: f.Format})
	}
	// dimExpr are projection aliases in raw. Output expressions must use the same
	// aliases in GROUP BY, avoiding grouping by user-provided syntax.
	groups, seen := []string{}, map[string]bool{}
	rStart, cStart := len(rowKeys), len(colKeys)
	if d.RowTotals {
		rStart = 0
	}
	if d.ColumnTotals {
		cStart = 0
	}
	for ri := rStart; ri <= len(rowKeys); ri++ {
		for ci := cStart; ci <= len(colKeys); ci++ {
			group := "(" + strings.Join(append(append([]string{}, rowKeys[:ri]...), colKeys[:ci]...), ",") + ")"
			if len(groups) >= 64 {
				return "", nil, fmt.Errorf("汇总层级组合超过64项，请减少维度或关闭部分汇总")
			}
			if !seen[group] {
				groups = append(groups, group)
				seen[group] = true
			}
		}
	}
	for _, key := range keys {
		projection = append(projection, "grouping("+key+") as g_"+key)
	}
	order := []string{}
	axisOrder := map[string][]string{}
	for _, key := range keys {
		order = append(order, "g_"+key)
		dim := dimensions[key]
		if dim.MeasureOrder != "" && len(d.Facts) > 0 {
			direction := "asc"
			if dim.MeasureOrder == "D" {
				direction = "desc"
			}
			order = append(order, "f0::numeric "+direction+" nulls last")
		}
		direction := ""
		if dim.Position == "V" && rowsDescending || dim.Position == "H" && columnsDescending {
			direction = " desc"
		}
		valueOrder := key + direction + " nulls first"
		order = append(order, valueOrder)
		axisOrder[dim.Position] = append(axisOrder[dim.Position], "g_"+key, valueOrder)
	}
	query := "with raw as materialized (" + raw + "), aggregated as (select " + strings.Join(projection, ",") + " from raw group by grouping sets (" +
		strings.Join(groups, ",") + "))"
	source := "aggregated"
	if cubeSorts != nil {
		axisOrder = map[string][]string{}
		scores := []string{}
		for _, axis := range []struct {
			name          string
			own, opposite []string
		}{{"V", rowKeys, colKeys}, {"H", colKeys, rowKeys}} {
			prefix := []string{}
			for i, key := range axis.own {
				flag := "g_" + key
				prefix = append(prefix, flag, key)
				axisOrder[axis.name] = append(axisOrder[axis.name], flag)
				rule, configured := cubeSorts[dimensions[key].ID]
				direction := " asc"
				if configured && rule.Desc {
					direction = " desc"
				}
				if configured && rule.Fact >= 0 {
					conditions := []string{flag + "=0"}
					if i+1 < len(axis.own) {
						conditions = append(conditions, "g_"+axis.own[i+1]+"=1")
					}
					if len(axis.opposite) > 0 {
						conditions = append(conditions, "g_"+axis.opposite[0]+"=1")
					}
					score := "score_" + key
					scores = append(scores, fmt.Sprintf("max(case when %s then f%d::numeric end) over (partition by %s) as %s",
						strings.Join(conditions, " and "), rule.Fact, strings.Join(prefix, ","), score))
					axisOrder[axis.name] = append(axisOrder[axis.name], score+direction+" nulls last")
				}
				axisOrder[axis.name] = append(axisOrder[axis.name], key+direction+" nulls first")
			}
		}
		if len(scores) > 0 {
			query += ", scored as (select aggregated.*," + strings.Join(scores, ",") + " from aggregated)"
			source = "scored"
		}
	}
	if ranks {
		rank := func(axis string) string {
			parts := axisOrder[axis]
			if len(parts) == 0 {
				return "1"
			}
			return "dense_rank() over (order by " + strings.Join(parts, ",") + ")"
		}
		query += ", ranked as (select " + source + ".*," + rank("V") + " as pivot_row_order," + rank("H") +
			" as pivot_column_order from " + source + ")"
		source = "ranked"
	}
	result := "to_jsonb(" + source + ")"
	if cubeSorts != nil {
		for _, key := range keys {
			rule, ok := cubeSorts[dimensions[key].ID]
			if ok && rule.Fact >= 0 {
				result += " - 'score_" + key + "'"
			}
		}
	}
	query += " select (select count(*) from raw)," + result + " from " + source
	if len(order) > 0 {
		query += " order by " + strings.Join(order, ",")
	}
	return query + " limit 10001", columns, nil
}
