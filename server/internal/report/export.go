package report

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

func resultText(row map[string]any, c ResultColumn) string {
	if fmt.Sprint(row["g_"+c.Key]) == "1" {
		return "合计"
	}
	if row[c.Key] == nil {
		if c.Axis == "F" {
			return ""
		}
		return "(空)"
	}
	return fmt.Sprint(row[c.Key])
}

// ExportRecords shares the exact grouped cells with the on-screen pivot. Tuple
// identities include grouping flags, so NULL and a literal “合计” never merge.
// Hidden-HTML dimensions remain in exports, matching HIDEHTML's display-only role.
func ExportRecords(out Result, flat bool) [][]string {
	return pivotRecords(out, flat, false, false)
}

func CubeRecords(out Result) [][]string {
	return pivotRecords(out, false, true, false)
}

func CubeViewRecords(out Result) [][]string {
	return pivotRecords(out, false, true, true)
}

func pivotRecords(out Result, flat, cube, view bool) [][]string {
	if flat {
		records := [][]string{{}}
		for _, c := range out.Columns {
			records[0] = append(records[0], c.Label)
		}
		for _, row := range out.Rows {
			record := []string{}
			for _, c := range out.Columns {
				record = append(record, resultText(row, c))
			}
			records = append(records, record)
		}
		return records
	}
	rowDims, colDims, facts := []ResultColumn{}, []ResultColumn{}, []ResultColumn{}
	for _, c := range out.Columns {
		switch c.Axis {
		case "V":
			rowDims = append(rowDims, c)
		case "H":
			colDims = append(colDims, c)
		case "F":
			facts = append(facts, c)
		}
	}
	identity := func(row map[string]any, cols []ResultColumn) string {
		values := []any{}
		for _, c := range cols {
			values = append(values, row[c.Key], row["g_"+c.Key])
		}
		data, _ := json.Marshal(values)
		return string(data)
	}
	rowKeys, colKeys := []string{}, []string{}
	rowLabels, colLabels := map[string][]string{}, map[string][]string{}
	rowOrder, colOrder := map[string]float64{}, map[string]float64{}
	cells := map[string]map[string]map[string]any{}
	labels := func(row map[string]any, dims []ResultColumn) []string {
		values := make([]string, len(dims))
		grouped := false
		for i, c := range dims {
			if grouped {
				break
			}
			values[i] = resultText(row, c)
			if view && row[c.Key] == "" {
				values[i] = "(空字符串)"
			}
			if cube && fmt.Sprint(row["g_"+c.Key]) == "1" {
				if i > 0 {
					if view {
						axis := "row"
						if c.Axis == "H" {
							axis = "column"
						}
						if row["pivot_"+axis+"_collapsed"] == true {
							values[i] = ""
						}
					} else {
						values[i] = "小计"
					}
				}
				grouped = true
			}
		}
		return values
	}
	for _, row := range out.Rows {
		rk, ck := identity(row, rowDims), identity(row, colDims)
		if _, ok := rowLabels[rk]; !ok {
			rowKeys = append(rowKeys, rk)
			rowLabels[rk] = labels(row, rowDims)
			rowOrder[rk], _ = row["pivot_row_order"].(float64)
			cells[rk] = map[string]map[string]any{}
		}
		if _, ok := colLabels[ck]; !ok {
			colKeys = append(colKeys, ck)
			colLabels[ck] = labels(row, colDims)
			colOrder[ck], _ = row["pivot_column_order"].(float64)
		}
		cells[rk][ck] = row
	}
	level := func(key string) int {
		var values []any
		_ = json.Unmarshal([]byte(key), &values)
		total := 0
		for i := 1; i < len(values); i += 2 {
			if fmt.Sprint(values[i]) == "1" {
				total++
			}
		}
		return total
	}
	sortAxis := func(keys []string, order map[string]float64) {
		sort.SliceStable(keys, func(i, j int) bool {
			if !view {
				l, r := level(keys[i]), level(keys[j])
				if l != r {
					return l < r
				}
			}
			return cube && order[keys[i]] < order[keys[j]]
		})
	}
	sortAxis(rowKeys, rowOrder)
	sortAxis(colKeys, colOrder)
	if len(colKeys) == 0 {
		colKeys = append(colKeys, "[]")
	}
	header := []string{}
	if view && len(rowDims) == 0 {
		header = append(header, "项目")
	}
	for _, c := range rowDims {
		header = append(header, c.Label)
	}
	for _, ck := range colKeys {
		axisLabels := colLabels[ck]
		if view {
			axisLabels = []string{}
			for _, value := range colLabels[ck] {
				if value != "" {
					axisLabels = append(axisLabels, value)
				}
			}
		}
		label := strings.Join(axisLabels, " / ")
		if cube && !view {
			label = strings.TrimRight(label, " /")
		}
		for _, f := range facts {
			if label != "" {
				header = append(header, label+" / "+f.Label)
			} else {
				header = append(header, f.Label)
			}
		}
	}
	records := [][]string{header}
	for _, rk := range rowKeys {
		record := append([]string{}, rowLabels[rk]...)
		if view && len(rowDims) == 0 {
			record = append(record, "汇总")
		}
		for _, ck := range colKeys {
			for _, f := range facts {
				record = append(record, resultText(cells[rk][ck], f))
			}
		}
		records = append(records, record)
	}
	return records
}
