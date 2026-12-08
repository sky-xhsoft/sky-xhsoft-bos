package app

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
)

// SYS_TABLE.PROPS (扩展属性) keys read as the original does:
//   - allow_embed_edit: false turns off editing the table as an embedded (child) list
//   - orderby [{column, asc}]: the default list order (QueryListConfigManager: else ORDERNO).
//   - ak2: a second input key, shown in the list query (AjaxUtils: addSelection(AK2)).
//   - isFold: "Y" folds the object page's groups (JSP consumer not in the captured source;
//     inferred from the key and its use on large forms).
//   - before_submit: a procedure(id) called before submitting; check_submit: a procedure
//     (id, message) whose code ≠ 0 stops the submit with its message
//     (DefaultWebEventHelper.auditOrSubmitObject).
//   - printcnt_column: the column counting prints, +1 for each printed record (PrintJasper).
//   - autocomplete: FK input with suggestions — the new system's reference input always
//     suggests (第6项), so nothing changes here.
//   - list_defaults {field key: value}: the initial list conditions of the table. Every
//     layout, including personal and newly created views, starts with them; they take
//     precedence over a layout's own default for the same field (LST-01).
func (m *Model) applyTableProps(raw string) {
	raw = strings.TrimSpace(raw)
	if raw == "" || !strings.HasPrefix(raw, "{") {
		return
	}
	var props map[string]any
	if json.Unmarshal([]byte(raw), &props) != nil {
		return // the original also ignores a PROPS it cannot read
	}
	if v, ok := props["allow_embed_edit"].(bool); ok {
		m.EmbeddedEdit = &v
	}
	switch v := props["isFold"].(type) {
	case string:
		m.Fold = strings.EqualFold(v, "Y") || strings.EqualFold(v, "true")
	case bool:
		m.Fold = v
	}
	for key, target := range map[string]*string{"before_submit": &m.beforeSubmit, "check_submit": &m.checkSubmit,
		"printcnt_column": &m.printCountColumn} {
		if v, ok := props[key].(string); ok {
			*target = strings.TrimSpace(v)
		}
	}
	m.fastSave, _ = props["fast_save"].(bool)
	m.embedObjHide, _ = props["embed_obj_hide"].(bool)
	if v, ok := props["list_defaults"].(map[string]any); ok {
		m.listDefaults = map[string]any{}
		for key, value := range v {
			m.listDefaults[strings.ToLower(strings.TrimSpace(key))] = value
		}
	}
	if v, ok := props["ak2"].(string); ok {
		m.ak2 = strings.TrimSpace(v)
	}
	if list, ok := props["orderby"].([]any); ok {
		for _, item := range list {
			o, ok := item.(map[string]any)
			if !ok {
				continue
			}
			column, _ := o["column"].(string)
			if strings.TrimSpace(column) == "" {
				continue
			}
			asc := true
			if v, ok := o["asc"].(bool); ok {
				asc = v
			}
			m.propsOrder = append(m.propsOrder, layoutOrder{C: strings.ToUpper(m.Name) + "." + strings.ToUpper(column), T: asc})
		}
	}
}

var procedureName = regexp.MustCompile(`^[a-z_][a-z0-9_]*(\.[a-z_][a-z0-9_]*)?$`)

// procedure splits [schema.]name into quoted parts (public by default).
func procedure(name string) (string, bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	if !procedureName.MatchString(name) {
		return "", false
	}
	schema, fn := "public", name
	if i := strings.IndexByte(name, '.'); i > 0 {
		schema, fn = name[:i], name[i+1:]
	}
	return meta.Quote(schema) + "." + meta.Quote(fn), true
}

// submitChecks runs PROPS before_submit(id) and check_submit(id, message) → (code, message).
func (a *App) submitChecks(r *http.Request, tx pgx.Tx, m *Model, id int64) error {
	if meta.OrdinaryLogicalTarget(m.Name) {
		for _, item := range []struct{ event, program string }{{"before_submit", m.beforeSubmit}, {"check_submit", m.checkSubmit}} {
			if item.program != "" {
				if err := registeredBusinessProgram(r.Context(), tx, m.Name, item.event, item.program); err != nil {
					return err
				}
			}
		}
	}
	if m.beforeSubmit != "" {
		fn, ok := procedure(m.beforeSubmit)
		if !ok {
			return fail(422, "提交前程序名称无效："+m.beforeSubmit)
		}
		if _, err := tx.Exec(r.Context(), "select "+fn+"($1::bigint)", id); err != nil {
			return fail(422, "提交前程序执行失败："+err.Error())
		}
	}
	if m.checkSubmit != "" {
		fn, ok := procedure(m.checkSubmit)
		if !ok {
			return fail(422, "提交检查程序名称无效："+m.checkSubmit)
		}
		var code int
		var message *string
		if err := tx.QueryRow(r.Context(), "select code, message from "+fn+"($1::bigint, $2::text)", id, "").Scan(&code, &message); err != nil {
			return fail(422, "提交检查程序执行失败："+err.Error())
		}
		if code != 0 {
			text := "提交检查未通过"
			if message != nil && *message != "" {
				text = *message
			}
			return fail(422, text)
		}
	}
	return nil
}

// countPrints adds one to PROPS printcnt_column of each printed record.
func (a *App) countPrints(r *http.Request, m *Model, ids []int64) error {
	column := strings.ToLower(m.printCountColumn)
	if column == "" || len(ids) == 0 {
		return nil
	}
	registry, err := meta.TransactionRegistry(r.Context(), a.db(r.Context()))
	if err != nil {
		return err
	}
	if registry.Check(m.Name, column) != nil {
		return nil
	}
	_, err = a.db(r.Context()).Exec(r.Context(), "update "+meta.Quote(registry.Storage(m.Name))+" set "+meta.Quote(column)+
		"=coalesce("+meta.Quote(column)+",0)+1 where id=any($1)", ids)
	return err
}

// SYS_COLUMN.PROPS keys the column itself uses: ispassword shows the value masked. sgrade
// (字段安全级别) is read by the security catalog; the rest belong to business modules
// (attribute definitions, product conversion, Excel templates) not in the new system.
func (f *Field) applyColumnProps(raw string) {
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(raw, "{") {
		return
	}
	var props map[string]any
	if json.Unmarshal([]byte(raw), &props) != nil {
		return
	}
	switch v := props["ispassword"].(type) {
	case bool:
		f.Password = v
	case string:
		f.Password = strings.EqualFold(v, "Y") || strings.EqualFold(v, "true")
	}
	// copy_reset: a copy starts from the field's default (listops_kernel.go copyResetFields).
	switch v := props["copy_reset"].(type) {
	case bool:
		f.copyReset = v
	case string:
		f.copyReset = strings.EqualFold(v, "Y") || strings.EqualFold(v, "true")
	}
	if dv, ok := props["fast_save_dv"].(map[string]any); ok {
		f.fastSaveDV = dv
	}
	if rl, ok := props["reflable"].(map[string]any); ok {
		id, _ := rl["ref_id"].(float64)
		table, _ := rl["tabid"].(float64)
		f.refLabel = [2]int64{int64(id), int64(table)}
	}
}

// resolveFieldProps applies the PROPS that need other tables: reflable (the field's title is
// the AK of record ref_id in table tabid, ExportExcel / ExcelTemplateManager) and the
// referenced table's embed_obj_hide (EditableGridMetadata.setHideInEditMode).
func (a *App) resolveFieldProps(ctx context.Context, m *Model) error {
	registry, err := meta.TransactionRegistry(ctx, a.db(ctx))
	if err != nil {
		return err
	}
	for i := range m.Fields {
		f := &m.Fields[i]
		if f.refLabel[0] > 0 && f.refLabel[1] > 0 {
			table := registry.TableName(f.refLabel[1])
			var ak string
			if table != "" && a.db(ctx).QueryRow(ctx, `select coalesce(lower(c.dbname),'') from xhsky_meta_runtime.sys_table t
 join xhsky_meta_runtime.sys_column c on c.id=t.ak_column_id where t.id=$1`, f.refLabel[1]).Scan(&ak) == nil && ak != "" && registry.Check(table, ak) == nil {
				var label *string
				if a.db(ctx).QueryRow(ctx, "select "+meta.Quote(ak)+"::text from "+meta.Quote(registry.Storage(table))+" where id=$1",
					f.refLabel[0]).Scan(&label) == nil && label != nil && *label != "" {
					f.Label = *label
					f.refLabelResolved = true
				}
			}
		}
	}
	for i := range m.Layouts {
		m.applyRefLabels(&m.Layouts[i])
	}
	// embed_obj_hide of the referenced tables, read in one query.
	ids := []int64{}
	for _, f := range m.Fields {
		if f.Reference != 0 {
			ids = append(ids, referenceTargetID(f.Reference))
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := a.db(ctx).Query(ctx, `select id from xhsky_meta_runtime.sys_table where id=any($1)
 and coalesce(props,'') like '{%' and props::jsonb->>'embed_obj_hide'='true'`, ids)
	if err != nil {
		return nil // a PROPS that is not JSON is ignored, as the original does
	}
	hidden := map[int64]bool{}
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			hidden[id] = true
		}
	}
	rows.Close()
	for i := range m.Fields {
		if m.Fields[i].Reference != 0 && hidden[referenceTargetID(m.Fields[i].Reference)] {
			m.Fields[i].EmbedHide = true
		}
	}
	return nil
}

// applyRefLabels keeps saved layout titles aligned with successfully resolved field PROPS.
// Revisions remain tied to the stored snapshot, before this display normalization.
func (m *Model) applyRefLabels(layout *Layout) {
	for _, items := range [][]Selection{layout.Selections, layout.Conditions} {
		for i := range items {
			for _, f := range m.Fields {
				if f.refLabelResolved && (items[i].Key == f.Key || items[i].C == f.Original ||
					items[i].C == strings.ToUpper(m.Name)+"."+f.Original) {
					items[i].D = f.Label
					break
				}
			}
		}
	}
}

// fastSaveReference creates the referenced record for a typed AK that does not exist yet, when
// the referenced table has PROPS fast_save (ObjectColumnObtain.getFastSaveSQL): the AK plus
// the referencing column's fast_save_dv defaults ("@column@" takes the current record's
// value). It goes through the ordinary save, so the table's create right, defaults and AC
// program apply.
func (a *App) fastSaveReference(r *http.Request, f Field, target, ak string, record map[string]any) (int64, bool, error) {
	tx, ok := r.Context().Value(transactionKey{}).(pgx.Tx)
	if !ok {
		return 0, false, nil
	}
	request := r.Clone(r.Context())
	request.SetPathValue("table", target)
	tm, err := a.load(request, "A")
	if err != nil || !tm.fastSave || tm.AK == "" {
		return 0, false, nil
	}
	body := map[string]any{tm.AK: ak}
	// The display key takes the typed value too unless a default is configured for it
	// (fast_save tables in the original mostly show the input key).
	if tm.DK != "" && tm.DK != tm.AK {
		body[tm.DK] = ak
	}
	for key, value := range f.fastSaveDV {
		if text, ok := value.(string); ok && strings.HasPrefix(text, "@") && strings.HasSuffix(text, "@") && len(text) > 2 {
			value = record[strings.ToLower(strings.Trim(text, "@"))]
		}
		body[strings.ToLower(key)] = value
	}
	id, err := a.saveWithinTx(request, tx, tm, 0, body, nil, 0, mutationOptions{})
	if err != nil {
		return 0, false, err
	}
	return id, true, nil
}
