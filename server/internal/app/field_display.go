package app

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
)

// FieldCondition is one term of SYS_COLUMN.VISIBLE_WHEN. It uses the G2 condition
// vocabulary (eq, ne, empty, present on the field's database text value) plus "in".
// All terms must hold for the field to be shown.
type FieldCondition struct {
	Field  string   `json:"field"`
	Op     string   `json:"op"`
	Value  string   `json:"value,omitempty"`
	Values []string `json:"values,omitempty"`
}

// applyDisplayConfig reads the published display parameters. Publication has
// validated both documents; anything unreadable is ignored like other PROPS.
func (f *Field) applyDisplayConfig(props, when string, registry *meta.Registry) {
	if raw := strings.TrimSpace(props); strings.HasPrefix(raw, "{") {
		var p map[string]any
		if json.Unmarshal([]byte(raw), &p) == nil && len(p) > 0 {
			// The client addresses references by table ID.
			if name, ok := p["reference_table"].(string); ok && registry != nil {
				for id, table := range registry.TableNames() {
					if strings.EqualFold(table, name) {
						p["reference_id"] = id
						break
					}
				}
			}
			f.DisplayProps = p
		}
	}
	if raw := strings.TrimSpace(when); strings.HasPrefix(raw, "[") {
		var conditions []FieldCondition
		if json.Unmarshal([]byte(raw), &conditions) == nil && len(conditions) > 0 {
			f.VisibleWhen = conditions
		}
	}
}

// targetPathSQL resolves one step of DISPLAY_PROPS.target_table_path: the table
// referenced by a field of the given table.
const targetPathSQL = `select lower(rt.name) from xhsky_meta_runtime.sys_column c
 join xhsky_meta_runtime.sys_table t on t.id=c.sys_table_id
 left join xhsky_meta_runtime.sys_column r on r.id=c.ref_column_id
 join xhsky_meta_runtime.sys_table rt on rt.id=coalesce(r.sys_table_id,nullif(c.xhsky_source->>'reference_table','')::bigint,c.reference_target_table_id)
 where lower(t.name)=$1 and c.isactive='Y' and (lower(c.dbname)=$2 or c.xhsky_source->>'key'=$2)
 order by c.id limit 1`

// resolveTargetPaths adds target_path_tables to DISPLAY_PROPS: the table each step
// of target_table_path reads from, so the client fetches the chain directly.
func (a *App) resolveTargetPaths(ctx context.Context, m *Model) error {
	for i := range m.Fields {
		f := &m.Fields[i]
		steps, _ := f.DisplayProps["target_table_path"].([]any)
		if len(steps) == 0 {
			continue
		}
		table := m.Name
		tables := make([]string, 0, len(steps))
		for i, step := range steps {
			key, _ := step.(string)
			if i == len(steps)-1 && table == "sys_table" && key == "id" {
				tables = append(tables, table)
				break
			}
			if err := a.db(ctx).QueryRow(ctx, targetPathSQL, table, strings.ToLower(key)).Scan(&table); err == pgx.ErrNoRows {
				tables = nil
				break
			} else if err != nil {
				return err
			}
			tables = append(tables, table)
		}
		f.DisplayProps["target_path_tables"] = tables
	}
	return nil
}

// conditionText is the database text of a value; ok is false for NULL.
func conditionText(v any) (string, bool) {
	if v == nil {
		return "", false
	}
	return str(v), true
}

// fieldVisible evaluates VISIBLE_WHEN against a record (values by field key).
func fieldVisible(conditions []FieldCondition, record map[string]any) bool {
	for _, c := range conditions {
		text, present := conditionText(record[c.Field])
		blank := !present || strings.TrimSpace(text) == ""
		var ok bool
		switch c.Op {
		case "eq":
			ok = present && text == c.Value
		case "ne":
			ok = present && text != c.Value
		case "empty":
			ok = blank
		case "present":
			ok = !blank
		case "in":
			ok = present && slices.Contains(c.Values, text)
		}
		if !ok {
			return false
		}
	}
	return true
}

// clearHiddenFields stores NULL in writable fields whose VISIBLE_WHEN hides them
// and that are configured with CLEAR_WHEN_HIDDEN. An update is only examined when
// the request supplies the field or one of its condition fields.
func (a *App) clearHiddenFields(r *http.Request, tx pgx.Tx, m *Model, storage string, id int64, vals map[string]any) error {
	update := id != 0
	var targets []Field
	needed := map[string]bool{}
	for _, f := range m.Fields {
		if !f.ClearWhenHidden || len(f.VisibleWhen) == 0 || !f.Physical || f.Key == "id" ||
			f.Obtain == "trigger" || f.Obtain == "operate" || f.Obtain == "sysdate" ||
			!update && !bit(f.Mask, 1) || update && (!bit(f.Mask, 3) || !f.Modifiable) {
			continue
		}
		_, touched := vals[f.Key]
		for _, c := range f.VisibleWhen {
			_, supplied := vals[c.Field]
			touched = touched || supplied
		}
		if update && !touched {
			continue
		}
		targets = append(targets, f)
		for _, key := range append([]string{f.Key}, conditionFields(f.VisibleWhen)...) {
			if _, supplied := vals[key]; !supplied {
				needed[key] = true
			}
		}
	}
	if len(targets) == 0 {
		return nil
	}
	record := map[string]any{}
	if update && len(needed) > 0 {
		var keys, exprs []string
		for key := range needed {
			if f := m.field(key); f != nil && f.Physical {
				keys = append(keys, key)
				exprs = append(exprs, meta.Quote(key)+"::text")
			}
		}
		if len(keys) > 0 {
			values := make([]any, len(keys))
			dest := make([]any, len(keys))
			for i := range values {
				dest[i] = &values[i]
			}
			if err := tx.QueryRow(r.Context(), "select "+strings.Join(exprs, ",")+" from "+meta.Quote(storage)+" where id=$1", id).Scan(dest...); err != nil && err != pgx.ErrNoRows {
				return err
			}
			for i, key := range keys {
				record[key] = values[i]
			}
		}
	}
	for key, value := range vals {
		record[key] = value
	}
	for _, f := range targets {
		if fieldVisible(f.VisibleWhen, record) {
			continue
		}
		if _, present := conditionText(record[f.Key]); present {
			vals[f.Key] = nil
		}
	}
	return nil
}

func conditionFields(conditions []FieldCondition) []string {
	keys := make([]string, 0, len(conditions))
	for _, c := range conditions {
		keys = append(keys, c.Field)
	}
	return keys
}

// resolveDisplaySetting follows DisplaySetting.checkOnColumn for missing sizes,
// then applies the SYS_COLUMN dimensions used by DBSchemaLoader. Options and
// references keep their own controls, even when their underlying column is long.
// scope-condition replaced the long-text filter fields (I5) and its original-text
// mode is a textarea, so it keeps the same defaults; structured controls such as
// json-form only use the sizes configured on the column.
func (f *Field) resolveDisplaySetting() {
	rows, cols := 1, 1
	if f.Type == "text" && f.Reference == 0 && f.OptionGroup == 0 &&
		(f.DisplayType == "" || f.DisplayType == "text" || f.DisplayType == "textarea" ||
			f.DisplayType == "clob" || f.DisplayType == "xml" || f.DisplayType == "scope-condition") {
		if f.MaxLength > 128 {
			cols = 2
		}
		if f.MaxLength > 256 {
			rows = 6
		}
	}
	if f.DisplayRows <= 0 {
		f.DisplayRows = rows
	}
	if f.DisplayCols <= 0 {
		f.DisplayCols = cols
	}
	if f.DisplayWidth <= 0 {
		f.DisplayWidth = 20
		if f.DisplayCols > 1 {
			f.DisplayWidth = 80
			if f.DisplayRows > 1 {
				f.DisplayWidth = 60
			}
		}
	}
}
