package report

import (
	"fmt"
	"regexp"
	"strings"
)

// Definitions contain only field identities and reviewed aggregation names, never SQL.
// The kernel resolves candidates under the caller's current field and record permissions.
type DefinitionField struct {
	ID    int64  `json:"id"`
	Key   string `json:"key"`
	Label string `json:"label"`
	Type  string `json:"type"`
}
type Dimension struct {
	ID           int64  `json:"id,omitempty"`
	Bucket       string `json:"ba_bucket,omitempty"`
	ColumnLink   string `json:"columnlink"`
	Description  string `json:"description"`
	Position     string `json:"position_"`
	Order        int64  `json:"orderno"`
	HideHTML     string `json:"hidehtml"`
	MeasureOrder string `json:"measure_order"`
	Active       string `json:"isactive"`
}
type Fact struct {
	ID          int64  `json:"id,omitempty"`
	ColumnID    int64  `json:"sys_column_id"`
	Description string `json:"description"`
	Function    string `json:"function_"`
	ValueName   string `json:"valuename"`
	UserFact    string `json:"userfact"`
	Format      string `json:"valueformat"`
	Grade       int64  `json:"sgrade"`
	Order       int64  `json:"orderno"`
	Active      string `json:"isactive"`
}
type Definition struct {
	Filters      []Filter    `json:"filters"`
	RowTotals    bool        `json:"row_totals"`
	ColumnTotals bool        `json:"column_totals"`
	Revision     int64       `json:"revision"`
	Dimensions   []Dimension `json:"dimensions"`
	Facts        []Fact      `json:"facts"`
}
type DefinitionView struct {
	Definition
	UsesPreprocess bool              `json:"-"`
	CanExport      bool              `json:"can_export"`
	CanModify      bool              `json:"can_modify"`
	Parameters     []Parameter       `json:"parameters"`
	Name           string            `json:"name"`
	SourceTable    string            `json:"source_table"`
	Fields         []DefinitionField `json:"fields"`
	Warnings       []string          `json:"warnings"`
	RuntimeStatus  string            `json:"runtime_status"`
}

var definitionName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,19}$`)
var formats = map[string]bool{"": true, "#0": true, "#0.00": true, "#0.0000": true,
	"###,###,###": true, "###,###,##0.00": true, "0%": true, "0.00%": true}

func ValidateDefinition(d Definition, table string, fields []DefinitionField) error {
	if d.Dimensions == nil || d.Facts == nil {
		return fmt.Errorf("须明确提供维度和度量列表；清空时请提交空列表")
	}
	if len(d.Dimensions) > 32 || len(d.Facts) > 32 {
		return fmt.Errorf("维度和度量各最多32项")
	}
	byKey := map[string]DefinitionField{}
	byID := map[int64]DefinitionField{}
	for _, f := range fields {
		byKey[strings.ToUpper(table)+"."+strings.ToUpper(f.Key)] = f
		byID[f.ID] = f
	}
	seen := map[string]bool{}
	for _, dim := range d.Dimensions {
		key := strings.ToUpper(dim.ColumnLink)
		if _, ok := byKey[key]; !ok {
			return fmt.Errorf("维度字段未发布、无权限或不属于事实表：%s", dim.ColumnLink)
		}
		if seen[key] {
			return fmt.Errorf("维度字段不能重复")
		}
		seen[key] = true
		if dim.Position != "V" && dim.Position != "H" && dim.Position != "P" {
			return fmt.Errorf("维度位置必须为V/H/P")
		}
		if dim.HideHTML != "Y" && dim.HideHTML != "N" || dim.Active != "Y" && dim.Active != "N" {
			return fmt.Errorf("维度可用/隐藏必须为Y或N")
		}
		if dim.MeasureOrder != "" && dim.MeasureOrder != "A" && dim.MeasureOrder != "D" {
			return fmt.Errorf("汇总排序必须为A或D")
		}
		if dim.Bucket != "" && dim.Bucket != "year" && dim.Bucket != "month" && dim.Bucket != "day" {
			return fmt.Errorf("日期粒度无效")
		}
		if dim.Bucket != "" && byKey[key].Type != "date" {
			return fmt.Errorf("日期粒度仅用于日期字段")
		}
		if len([]rune(dim.Description)) > 80 || dim.Order < 0 {
			return fmt.Errorf("维度描述超过80字或序号小于0")
		}
	}
	seen = map[string]bool{}
	for _, fact := range d.Facts {
		if strings.TrimSpace(fact.UserFact) == "" {
			if fact.ColumnID == 0 || fact.Function == "" {
				return fmt.Errorf("必须设置汇总字段及统计函数")
			}
			field, ok := byID[fact.ColumnID]
			if !ok {
				return fmt.Errorf("汇总字段未发布、无权限或不属于事实表")
			}
			switch fact.Function {
			case "SUM", "AVG", "MIN", "MAX", "VAR", "STDEV", "MEDIAN":
				if field.Type != "number" {
					return fmt.Errorf("%s必须选择数值字段", fact.Function)
				}
			case "COUNT":
			default:
				return fmt.Errorf("未迁移的统计函数：%s", fact.Function)
			}
		}
		if !definitionName.MatchString(fact.ValueName) || seen[strings.ToUpper(fact.ValueName)] {
			return fmt.Errorf("变量名须为不重复的字母/下划线开头标识符，最多20字符")
		}
		seen[strings.ToUpper(fact.ValueName)] = true
		if strings.TrimSpace(fact.Description) == "" || len([]rune(fact.Description)) > 80 {
			return fmt.Errorf("度量描述为必填项且最多80字")
		}
		if !formats[fact.Format] || fact.Grade < 0 || fact.Grade > 999 || fact.Order < 0 {
			return fmt.Errorf("度量格式、安全级别或序号无效")
		}
		if fact.Active != "Y" && fact.Active != "N" {
			return fmt.Errorf("度量可用必须为Y或N")
		}
	}
	fieldsSQL := map[int64]string{}
	for _, f := range fields {
		fieldsSQL[f.ID] = "0"
	}
	if _, err := FactExpressions(d.Facts, fieldsSQL); err != nil {
		return err
	}
	if len(d.Filters) > 32 {
		return fmt.Errorf("过滤条件最多32项")
	}
	return nil
}
