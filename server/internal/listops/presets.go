package listops

import (
	"context"
	"slices"
	"strings"
	"time"
)

// ExportPreset is a saved export: the fields in order and the file settings, kept per user
// and table. Applying one re-checks every field against the MASK rules.
type ExportPreset struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Columns    []string  `json:"columns"`
	FieldOrder []string  `json:"field_order,omitempty"`
	Format     string    `json:"format"`
	Separator  string    `json:"separator"`
	CreatedAt  time.Time `json:"created_at"`
}

func (e *Engine) ExportPresets(ctx context.Context, table string) ([]ExportPreset, error) {
	rows, err := e.DB.Query(ctx, `select id,name,columns,format,separator,created_at from a_export_preset
 where actor_id=$1 and table_name=$2 order by name`, e.Actor, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ExportPreset{}
	for rows.Next() {
		var p ExportPreset
		var raw []byte
		if err = rows.Scan(&p.ID, &p.Name, &raw, &p.Format, &p.Separator, &p.CreatedAt); err != nil {
			return nil, err
		}
		// Older presets store the enabled columns directly as an array.
		if len(raw) > 0 && raw[0] == '{' {
			var fields presetFields
			err = decodeJSON(raw, &fields)
			p.Columns, p.FieldOrder = fields.Columns, fields.FieldOrder
		} else {
			err = decodeJSON(raw, &p.Columns)
		}
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

type presetFields struct {
	Columns    []string `json:"columns"`
	FieldOrder []string `json:"field_order"`
}

// SaveExportPreset stores a preset after checking that every field is exportable now.
func (e *Engine) SaveExportPreset(ctx context.Context, table string, p ExportPreset, parent *Parent) (ExportPreset, error) {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" || len([]rune(p.Name)) > 60 {
		return ExportPreset{}, Reject(422, "方案名称须为 1–60 个字符")
	}
	switch p.Format {
	case "xls", "xlsx", "csv", "txt":
	default:
		return ExportPreset{}, Reject(422, "文件类型无效")
	}
	if len(p.Columns) == 0 {
		return ExportPreset{}, Reject(422, "请选择要保存的导出字段")
	}
	schema, err := e.require(ctx, table, "X")
	if err != nil {
		return ExportPreset{}, err
	}
	seen := map[string]bool{}
	order := p.FieldOrder
	if order == nil {
		order = p.Columns
	}
	for _, key := range order {
		f := schema.Field(key)
		if f == nil || seen[key] {
			return ExportPreset{}, Reject(422, "导出字段无效或重复："+key)
		}
		seen[key] = true
		if reason := f.ExportBlockReason(parent != nil); reason != "" {
			return ExportPreset{}, Reject(422, "字段「"+f.Label+"」不可导出："+reason)
		}
	}
	// Enabled columns must be an ordered subsequence of all displayed fields.
	enabled := 0
	for _, key := range order {
		if enabled < len(p.Columns) && p.Columns[enabled] == key {
			enabled++
		}
	}
	if enabled != len(p.Columns) {
		return ExportPreset{}, Reject(422, "启用字段须按方案中的字段顺序排列")
	}
	p.ID = NewID()
	p.CreatedAt = time.Now()
	raw := encode(p.Columns)
	if p.FieldOrder != nil && !slices.Equal(p.FieldOrder, p.Columns) {
		raw = encode(presetFields{p.Columns, p.FieldOrder})
	}
	_, err = e.DB.Exec(ctx, `insert into a_export_preset(id,actor_id,table_name,name,columns,format,separator)
 values($1,$2,$3,$4,$5,$6,$7)`, p.ID, e.Actor, table, p.Name, raw, p.Format, p.Separator)
	if err != nil {
		if strings.Contains(err.Error(), "a_export_preset_actor_id_table_name_name_key") {
			return ExportPreset{}, Reject(409, "已有同名导出方案："+p.Name)
		}
		return ExportPreset{}, err
	}
	return p, nil
}

func (e *Engine) DeleteExportPreset(ctx context.Context, table, id string) error {
	_, err := e.DB.Exec(ctx, "delete from a_export_preset where actor_id=$1 and table_name=$2 and id=$3", e.Actor, table, id)
	return err
}
