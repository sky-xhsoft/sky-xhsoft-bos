package listops

import (
	"context"
	"fmt"
	"strings"
	"xh-sky/server/internal/security"
)

type ImportOptions struct {
	Mode        string   `json:"mode"`
	Strategy    string   `json:"strategy"`
	Mapping     []string `json:"mapping"`
	UniqueKey   []string `json:"unique_key"`
	StartRow    int      `json:"start_row"`
	StartColumn int      `json:"start_column"`
	SkipRows    int      `json:"skip_rows"`
	Parent      *Parent  `json:"parent,omitempty"`
	IgnoreEmpty bool     `json:"ignore_empty"`
}

// ImportTemplate is the header row of 更多 → 导入's template, named after the fields as the
// original system did (its ExcelTemplateManager wrote the column descriptions), with required
// fields flagged. Uploads match these names back to fields (headerMapping).
func ImportTemplate(schema Schema, mode string) ([]string, []bool, error) {
	type column struct {
		key      string
		label    string
		required bool
	}
	columns := []column{}
	if mode != "create" {
		columns = append(columns, column{key: "id", label: "ID", required: true})
	}
	for _, field := range schema.Fields {
		if (mode == "create" && field.Create) || (mode != "create" && field.Modify) {
			columns = append(columns, column{key: field.Key, label: field.Label, required: field.Required})
		}
	}
	if len(columns) == 0 {
		return nil, nil, Reject(422, "没有可导入字段")
	}
	// Two fields can share a name; the header then carries the field name as well so the
	// upload still maps to exactly one field (see headerMapping).
	count := map[string]int{}
	for _, c := range columns {
		count[c.label]++
	}
	headers := []string{}
	required := []bool{}
	for _, c := range columns {
		name := c.label
		if count[c.label] > 1 {
			name = headerWithKey(c.label, c.key)
		}
		headers = append(headers, name)
		required = append(required, c.required)
	}
	return headers, required, nil
}
func headerMapping(schema Schema, header []string, options ImportOptions) ([]string, error) {
	if len(options.Mapping) > 0 {
		return options.Mapping, nil
	}
	mapping := []string{}
	for _, name := range header {
		key := strings.TrimSpace(strings.TrimPrefix(name, "\ufeff"))
		matches := []string{}
		for _, f := range schema.Fields {
			if strings.EqualFold(key, f.Key) || key == f.Label || key == headerWithKey(f.Label, f.Key) {
				matches = append(matches, f.Key)
			}
		}
		if len(matches) > 1 {
			// Only the fields this import can write count: a label shared with a field outside
			// the mode (the template never names that one) must not make the header ambiguous.
			inScope := []string{}
			for _, key := range matches {
				f := schema.Field(key)
				if (options.Mode == "create" && f.Create) || (options.Mode != "create" && (f.Modify || key == "id")) {
					inScope = append(inScope, key)
				}
			}
			matches = inScope
		}
		if len(matches) != 1 {
			return nil, Reject(422, "表头无法唯一映射："+key)
		}
		mapping = append(mapping, matches[0])
	}
	return mapping, nil
}
func sameKeys(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
func (e *Engine) PrepareImport(ctx context.Context, table string, sheet Sheet, options ImportOptions) (Plan, error) {
	if options.Mode != "create" && options.Mode != "update" && options.Mode != "upsert" {
		return Plan{}, Reject(422, "导入模式无效")
	}
	action := "A"
	if options.Mode == "update" {
		action = "M"
	}
	schema, err := e.require(ctx, table, action)
	if err != nil {
		return Plan{}, err
	}
	if len(sheet.Rows) == 0 {
		return Plan{}, Reject(422, "文件没有表头")
	}
	if options.StartRow == 0 {
		options.StartRow = 2
	}
	if options.StartColumn == 0 {
		options.StartColumn = 1
	}
	if options.StartRow < 2 || options.StartColumn < 1 || options.SkipRows < 0 {
		return Plan{}, Reject(422, "开始行须从2起、开始列从1起，跳过行数不能为负")
	}
	if options.Strategy == "" {
		options.Strategy = "per-row"
	}
	if options.Strategy != "per-row" && options.Strategy != "atomic" {
		return Plan{}, Reject(422, "导入事务策略无效")
	}
	if options.StartColumn > len(sheet.Rows[0]) {
		return Plan{}, Reject(422, "开始列超出表头")
	}
	mappingOptions := options
	if len(options.Mapping) == len(sheet.Rows[0]) {
		mappingOptions.Mapping = options.Mapping[options.StartColumn-1:]
	}
	mapping, err := headerMapping(schema, sheet.Rows[0][options.StartColumn-1:], mappingOptions)
	if err != nil {
		return Plan{}, err
	}
	identityFields := map[string]bool{}
	for _, key := range schema.UniqueKeys {
		for _, name := range key {
			identityFields[name] = true
		}
	}
	seen := map[string]bool{}
	headerRow := sheet.Rows[0][options.StartColumn-1:]
	for i, key := range mapping {
		if key == "" {
			// A named column that matches no field would be dropped silently; refuse instead.
			if i < len(headerRow) && strings.TrimSpace(headerRow[i]) != "" {
				return Plan{}, Reject(422, "表头「"+strings.TrimSpace(headerRow[i])+"」没有对应字段，请把表头改为字段名称或删除该列")
			}
			continue
		}
		f := schema.Field(key)
		if f == nil || seen[key] {
			return Plan{}, Reject(422, "表头字段未发布或重复："+key)
		}
		seen[key] = true
		if key == "id" && options.Mode != "create" {
			continue
		}
		cannotCreate := options.Mode == "create" && !f.Create
		cannotUpdate := options.Mode == "update" && !f.Modify && !identityFields[key]
		cannotUpsert := options.Mode == "upsert" && !f.Create && !f.Modify && !identityFields[key]
		if cannotCreate || cannotUpdate || cannotUpsert {
			return Plan{}, fieldError(key)
		}
	}
	keys := schema.UniqueKeys
	if options.Mode == "update" {
		if len(options.UniqueKey) == 0 {
			options.UniqueKey = []string{"id"}
		}
		valid := false
		for _, key := range schema.UniqueKeys {
			if sameKeys(key, options.UniqueKey) {
				valid = true
			}
		}
		if !valid {
			return Plan{}, Reject(422, "更新键必须为已发布的主键或唯一键")
		}
		keys = [][]string{options.UniqueKey}
	}
	p := Plan{Headers: sheet.Rows[0],
		Table:    table,
		Kind:     "import",
		Revision: schema.Revision,
		Strategy: options.Strategy,
		Fields:   schema.Fields,
		Query:    Query{Parent: options.Parent},
		Rows:     []PlanRow{}}
	fileKeys := map[string]bool{}
	for i := options.StartRow - 1 + options.SkipRows; i < len(sheet.Rows); i++ {
		source := sheet.Rows[i]
		blank := true
		for _, value := range source {
			if value != "" {
				blank = false
				break
			}
		}
		if blank {
			continue
		}
		values := map[string]any{}
		for col, key := range mapping {
			pos := options.StartColumn - 1 + col
			if key == "" || pos >= len(source) {
				continue
			}
			value := source[pos]
			if options.IgnoreEmpty && value == "" && options.Mode != "create" {
				continue
			}
			if value == "#NULL#" {
				values[key] = nil
			} else {
				values[key] = value
			}
		}
		row := PlanRow{Index: i + 1, Action: "create", Draft: values, Record: Record{Values: map[string]any{}}}
		if len(sheet.LineNumbers) > i {
			row.Index = sheet.LineNumbers[i]
		}
		if options.Mode != "create" {
			match, matchErr := e.Kernel.Match(ctx, table, values, keys)
			if matchErr != nil {
				row.Error = PublicError(matchErr)
			} else if match != nil {
				row.Record = *match
				row.Action = "update"
				if _, err = e.require(ctx, table, "M"); err != nil {
					row.Error = PublicError(err)
				}
			} else if options.Mode == "update" {
				row.Error = "更新键未匹配到可访问记录"
			}
		}
		if row.Error == "" && options.Mode == "create" {
			match, matchErr := e.Kernel.Match(ctx, table, values, schema.UniqueKeys)
			if matchErr != nil {
				row.Error = PublicError(matchErr)
			} else if match != nil {
				row.Error = "唯一键已存在，请改用更新或唯一键冲突更新模式"
			}
		}
		for _, key := range schema.UniqueKeys {
			parts := []any{}
			valid := true
			for _, field := range key {
				value, ok := values[field]
				if !ok || value == nil || value == "" {
					valid = false
					break
				}
				parts = append(parts, value)
			}
			if valid {
				signature := Digest([]any{key, parts})
				if fileKeys[signature] {
					row.Error = "文件内存在重复的唯一键"
				}
				fileKeys[signature] = true
			}
		}
		if row.Action == "update" {
			for key := range values {
				field := schema.Field(key)
				if field != nil && !field.Modify {
					if identityFields[key] {
						delete(values, key)
					} else {
						row.Error = "字段不可修改：" + key
					}
				}
			}
		}
		delete(values, "id")
		if row.Error == "" {
			for key, value := range values {
				resolved, resolveErr := e.Kernel.Resolve(ctx, table, key, value)
				if resolveErr != nil {
					row.Error = fmt.Sprintf("%s：%s", key, PublicError(resolveErr))
					break
				}
				values[key] = resolved
			}
		}
		if row.Error == "" {
			tx, beginErr := security.BeginPolicy(ctx, e.DB, true)
			if beginErr != nil {
				return p, beginErr
			}
			mutation := Mutation{Values: values, Parent: options.Parent}
			if row.Action == "update" {
				mutation.ID = row.Record.ID
				mutation.Version = row.Record.Version
			}
			validateErr := e.Kernel.Validate(ctx, tx, table, mutation)
			_ = tx.Rollback(ctx)
			if validateErr != nil {
				row.Error = PublicError(validateErr)
			}
		}
		// Preserve submitted columns separately so the error report can be repaired without exposing stored values.
		row.Record.Values = map[string]any{}
		for col, value := range source {
			row.Record.Values[fmt.Sprintf("column_%d", col+1)] = value
		}
		p.Rows = append(p.Rows, row)
		if len(p.Rows) > MaxImportRows {
			return p, Reject(413, "导入超过5000条")
		}
	}
	return e.StorePlan(ctx, p)
}
func ErrorReport(p Plan, results []RowResult) [][]string {
	errors := map[int]string{}
	for _, row := range p.Rows {
		if row.Error != "" {
			errors[row.Index] = row.Error
		}
	}
	for _, row := range results {
		if !row.Success && row.Error != "" {
			errors[row.Index] = row.Error
		}
	}
	max := 0
	for _, row := range p.Rows {
		if n := len(row.Record.Values); n > max {
			max = n
		}
	}
	header := []string{}
	for i := 1; i <= max; i++ {
		if i <= len(p.Headers) {
			header = append(header, protectFormula(p.Headers[i-1]))
		} else {
			header = append(header, fmt.Sprintf("原始列%d", i))
		}
	}
	header = append(header, "文件行号", "原因")
	records := [][]string{header}
	for _, row := range p.Rows {
		message, has := errors[row.Index]
		if !has {
			continue
		}
		values := []string{}
		for i := 1; i <= max; i++ {
			values = append(values, protectFormula(CellText(row.Record.Values[fmt.Sprintf("column_%d", i)])))
		}
		values = append(values, fmt.Sprint(row.Index), message)
		records = append(records, values)
	}
	return records
}

// headerWithKey is a header naming a field with its key, for labels shared by several fields.
func headerWithKey(label, key string) string { return label + "（" + key + "）" }
