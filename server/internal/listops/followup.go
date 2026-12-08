package listops

// 开发计划 E（2026-11-23 用户确认第 2、3、4 项）：修改结果集后台执行完成后的消息与失败记录重试、
// “下载完整预览”、复制时“同时复制明细”。

import (
	"context"
	"fmt"
	"math/big"

	"slices"
	"strconv"
	"strings"
	"time"
)

// UnchangedMessage marks a result-set row whose assignment changes nothing; it is skipped.
const UnchangedMessage = "无变化，跳过"

// RetryWindow keeps a result-set plan with failed rows retryable after the run.
const RetryWindow = "24 hours"

// Detail is a selectable detail relationship of a copy source.
type Detail struct {
	CopyBlocked string `json:"copy_blocked,omitempty"`
	Table       string `json:"table"`
	Label       string `json:"label"`
	// Count is the number of detail rows the caller can read under the source record.
	Count int `json:"count"`
	// Bundled details (SYS_REFBYTABLE.IS_BUNDLED_WHEN_COPY) may also be followed recursively when include_details is enabled.
	Bundled   bool   `json:"bundled,omitempty"`
	Readable  bool   `json:"readable"`
	Creatable bool   `json:"creatable"`
	Reason    string `json:"reason,omitempty"`
}

// DetailKernel is implemented by kernels that can describe a record's detail tables.
type DetailKernel interface {
	Details(ctx context.Context, table, id string, requireCreate bool) ([]Detail, error)
}

// Unchanged reports whether applying patch to old changes no value. A field the caller
// cannot read counts as changed, so the row is never skipped on a guess.
func Unchanged(old, patch map[string]any, fields []FieldSpec) bool {
	if len(patch) == 0 {
		return false
	}
	for key, value := range patch {
		var field *FieldSpec
		for i := range fields {
			if fields[i].Key == key {
				field = &fields[i]
				break
			}
		}
		previous, readable := old[key]
		if field == nil || !field.Read || !readable || !sameValue(*field, previous, value) {
			return false
		}
	}
	return true
}

func sameValue(f FieldSpec, a, b any) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	x, y := CellText(a), CellText(b)
	if x == y {
		return true
	}
	switch f.Type {
	case "number":
		m, okM := new(big.Rat).SetString(x)
		n, okN := new(big.Rat).SetString(y)
		return okM && okN && m.Cmp(n) == 0
	case "date":
		m, okM := parseDate(x)
		n, okN := parseDate(y)
		if !okM || !okN {
			return false
		}
		if !f.DateTime {
			return m.Format("2006-01-02") == n.Format("2006-01-02")
		}
		return m.Equal(n)
	}
	if f.Reference > 0 {
		return strings.TrimSpace(x) == strings.TrimSpace(y)
	}
	return false
}

func parseDate(s string) (time.Time, bool) {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// retryTargets selects only recorded failures. A row never reached has no failure receipt.
func (e *Engine) retryTargets(ctx context.Context, p Plan, request ExecuteRequest) (map[int]bool, error) {
	if p.Kind != "result" {
		return nil, Reject(422, "只有修改结果集可以单独重试失败记录")
	}
	if p.Strategy == "atomic" {
		return nil, Reject(422, "整批事务不能只重试失败记录，请重新执行")
	}
	if p.State == "prepared" {
		return nil, Reject(409, "操作尚未执行，没有失败记录可重试")
	}
	var raw []byte
	if err := e.DB.QueryRow(ctx, "select results from a_list_operation where id=$1 and actor_id=$2", p.ID, e.Actor).Scan(&raw); err != nil {
		return nil, err
	}
	results := []RowResult{}
	if err := decodeJSON(raw, &results); err != nil {
		return nil, err
	}
	failed := map[int]bool{}
	for _, result := range results {
		if !result.Success && result.Action != "skipped" {
			failed[result.Index] = true
		}
	}
	if len(request.Indexes) == 0 {
		if len(failed) == 0 {
			return nil, Reject(422, "没有失败的记录可重试")
		}
		return failed, nil
	}
	only := map[int]bool{}
	for _, index := range request.Indexes {
		if !failed[index] {
			return nil, Reject(422, fmt.Sprintf("第 %d 行不是失败记录，不能重试", index))
		}
		only[index] = true
	}
	return only, nil
}

// checkDetails verifies all selected masters before the first copy writes anything.
func (e *Engine) checkDetails(ctx context.Context, p Plan) error {
	kernel, ok := e.Kernel.(DetailKernel)
	if !ok {
		return Reject(501, "当前服务不支持同时复制明细")
	}
	for _, row := range p.Rows {
		if _, err := kernel.Details(ctx, p.Table, row.Record.ID, true); err != nil {
			return err
		}
	}
	return nil
}

// PreviewExportRequest asks for the full preview of a result-set plan as a file.
type PreviewExportRequest struct {
	Format string `json:"format"`
}

// PreviewExport writes every row of a result-set preview (old value → new value, unchanged
// marked) to a downloadable file, under the same export right (X) and field rules as 导出.
func (e *Engine) PreviewExport(ctx context.Context, id string, request PreviewExportRequest) (Artifact, error) {
	if request.Format == "" {
		request.Format = "xlsx"
	}
	var kind string
	switch request.Format {
	case "xlsx":
		kind = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	case "xls":
		kind = "application/vnd.ms-excel"
	case "csv":
		kind = "text/csv; charset=utf-8"
	default:
		return Artifact{}, Reject(422, "文件类型无效")
	}
	p, err := e.LoadPlan(ctx, id)
	if err != nil {
		return Artifact{}, err
	}
	if p.Kind != "result" {
		return Artifact{}, Reject(422, "只有修改结果集可以下载完整预览")
	}
	if request.Format == "xls" && len(p.Rows) > xlsMaxRows {
		return Artifact{}, Reject(422, fmt.Sprintf("文件行数大于%d,请改用 xlsx", xlsMaxRows))
	}
	schema, err := e.require(ctx, p.Table, "X")
	if err != nil {
		return Artifact{}, err
	}
	if schema.Revision != p.Revision {
		return Artifact{}, Reject(409, "元数据已变化，请重新生成预览文件")
	}
	source := artifactSource{Query: Query{Scope: "selected", Parent: p.Query.Parent, PublishedConfig: p.Query.PublishedConfig, Operation: "X"}}
	for _, row := range p.Rows {
		source.IDs = append(source.IDs, row.Record.ID)
	}

	header := []string{"序号"}
	var columns []string
	var listed, changed []FieldSpec
	for _, f := range schema.Fields {
		if _, assigned := p.Assignments[f.Key]; assigned {
			if !f.Read || !f.Export {
				return Artifact{}, Reject(403, "预览包含不可导出字段："+f.Label+"，请重新生成预览文件")
			}
			changed = append(changed, f)
		} else if f.Read && f.Export && f.Key != "id" {
			listed = append(listed, f)
			header = append(header, f.Label)
		} else {
			continue
		}
		columns = append(columns, f.Key)
	}
	for _, f := range changed {
		header = append(header, f.Label+"（原值）", f.Label+"（新值）")
	}
	header = append(header, "结果")
	if request.Format == "xls" && len(header) > 256 {
		return Artifact{}, Reject(422, "预览超过 XLS 的 256 列限制，请改用 xlsx")
	}
	source.Preview, err = frozenPreviewChecks(p, schema, columns)
	if err != nil {
		return Artifact{}, err
	}
	if _, err = e.checkArtifactRows(ctx, p.Table, source); err != nil {
		return Artifact{}, err
	}
	cells := make([][]ExportCell, 0, len(p.Rows))
	for _, row := range p.Rows {
		line := []ExportCell{{Kind: KindNumber, Number: float64(row.Index)}}
		for _, f := range listed {
			label, hasLabel := row.Record.Values[f.Key+"__label"]
			line = append(line, previewValue(f, row.Record.Values[f.Key], label, hasLabel))
		}
		for _, f := range changed {
			label, hasLabel := row.Record.Values[f.Key+"__label"]
			old := previewValue(f, row.Record.Values[f.Key], label, hasLabel)
			value := row.Draft[f.Key]
			next := previewValue(f, value, nil, false)
			if sameValue(f, row.Record.Values[f.Key], value) {
				next = old
			} else if set, ok := value.(map[string]any); f.Reference > 0 && ok {
				_, text, err := previewReferenceSet(set)
				if err != nil {
					return Artifact{}, err
				}
				next = ExportCell{Kind: KindText, Text: text}
			}
			line = append(line, old, next)
		}
		result := "待修改"
		switch {
		case row.Error != "":
			result = row.Error
		case row.Unchanged:
			result = UnchangedMessage
		}
		line = append(line, ExportCell{Kind: KindText, Text: result})
		cells = append(cells, line)
	}
	var content []byte
	switch request.Format {
	case "xlsx":
		content, err = ExportXLSX(header, cells)
	case "xls":
		content = XLS(header, cells)
	default:
		content, err = previewCSV(header, cells)
	}
	if err != nil {
		return Artifact{}, err
	}
	name := fmt.Sprintf("%s-修改预览-%s.%s", strings.ToUpper(p.Table), p.ID[:8], request.Format)
	artifact, err := e.publishArtifact(ctx, p.Table, columns, name, kind, content, true, source)
	artifact.Rows = len(cells)
	return artifact, err
}

// Keep the linked projection digest and the exact target IDs used by the file.
// Plain frozen text and numbers may still be exported after unrelated edits.
type previewChecks struct {
	Links      []string                   `json:"links,omitempty"`
	Revision   string                     `json:"revision"`
	Keys       []string                   `json:"keys"`
	Projection string                     `json:"projection"`
	References map[int64]map[int64]string `json:"references,omitempty"`
}

func previewAccessError() error {
	return Reject(403, "预览引用或关联字段已变化或无权读取，请重新生成预览文件")
}

func frozenPreviewChecks(p Plan, schema Schema, columns []string) (*previewChecks, error) {
	checks := &previewChecks{Revision: schema.Revision, References: map[int64]map[int64]string{}}
	records := make([]Record, len(p.Rows))
	for i, row := range p.Rows {
		records[i] = row.Record
	}
	for _, key := range columns {
		f := schema.Field(key)
		if f.Reference == 0 && !f.Linked {
			continue
		}
		if f.Linked {
			checks.Keys = append(checks.Keys, key, key+"__label")
			checks.Links = append(checks.Links, key)
			for _, row := range records {
				if row.Values[key] != nil && row.LinkSources[key] == "" {
					return nil, previewAccessError()
				}
			}
		}
		if f.Reference == 0 {
			continue
		}
		targets := checks.References[f.Reference]
		if targets == nil {
			targets = map[int64]string{}
			checks.References[f.Reference] = targets
		}
		for _, row := range p.Rows {
			old := row.Record.Values[key]
			label, shown := row.Record.Values[key+"__label"]
			if _, multiple := old.(map[string]any); multiple {
				// Multi-select projections also contain the visible member set and labels.
				if !slices.Contains(checks.Keys, key) {
					checks.Keys = append(checks.Keys, key, key+"__label")
				}
			} else if old != nil || shown {
				id, err := strconv.ParseInt(CellText(old), 10, 64)
				if err != nil || id <= 0 {
					return nil, previewAccessError()
				}
				if _, exists := targets[id]; !exists {
					targets[id] = ""
				}
				if shown {
					valueHash := Digest(CellText(label))
					if targets[id] != "" && targets[id] != valueHash {
						return nil, previewAccessError()
					}
					targets[id] = valueHash
				}
			}
			v := row.Draft[key]
			if v == nil || sameValue(*f, row.Record.Values[key], v) {
				continue
			}
			ids, err := previewReferenceIDs(v)
			if err != nil {
				return nil, err
			}
			for _, id := range ids {
				if _, exists := targets[id]; !exists {
					targets[id] = ""
				}
			}
		}
	}
	checks.Projection = checks.digest(records)
	return checks, nil
}

func previewReferenceIDs(value any) ([]int64, error) {
	if set, ok := value.(map[string]any); ok {
		ids, _, err := previewReferenceSet(set)
		return ids, err
	}
	id, err := strconv.ParseInt(CellText(value), 10, 64)
	if err != nil || id <= 0 {
		return nil, previewAccessError()
	}
	return []int64{id}, nil
}

// Render the frozen IDs themselves. Display labels submitted by the client
// cannot establish current permission to read a target's display fields.
func previewReferenceSet(set map[string]any) ([]int64, string, error) {
	var ids []int64
	var terms []string
	appendIDs := func(v any, exclude bool) error {
		items, ok := v.([]any)
		if !ok {
			return previewAccessError()
		}
		labels := make([]string, 0, len(items))
		for _, item := range items {
			n, err := strconv.ParseInt(CellText(item), 10, 64)
			if err != nil || n <= 0 {
				return previewAccessError()
			}
			ids = append(ids, n)
			labels = append(labels, strconv.FormatInt(n, 10))
		}
		label := "包含"
		if exclude {
			label = "排除"
		}
		terms = append(terms, label+" ["+strings.Join(labels, "、")+"]")
		return nil
	}
	if raw, has := set["rules"]; has {
		rules, ok := raw.([]any)
		if !ok || len(rules) == 0 {
			return nil, "", previewAccessError()
		}
		for _, item := range rules {
			rule, ok := item.(map[string]any)
			if !ok || rule["filter"] != nil {
				return nil, "", previewAccessError()
			}
			if err := appendIDs(rule["ids"], rule["exclude"] == true); err != nil {
				return nil, "", err
			}
		}
	} else {
		if err := appendIDs(set["ids"], set["exclude"] == true); err != nil {
			return nil, "", err
		}
		if excluded, ok := set["excluded_ids"]; ok {
			if err := appendIDs(excluded, true); err != nil {
				return nil, "", err
			}
		}
	}
	return ids, strings.Join(terms, "，"), nil
}

func (p *previewChecks) digest(records []Record) string {
	values := make(map[string][]any, len(records))
	for _, row := range records {
		for _, key := range p.Links {
			values[row.ID] = append(values[row.ID], row.LinkSources[key])
		}
		for _, key := range p.Keys {
			values[row.ID] = append(values[row.ID], row.Values[key])
		}
	}
	return Digest(values)
}

func (p *previewChecks) check(ctx context.Context, e *Engine, table string, published bool, current []Record) error {
	if p.digest(current) != p.Projection {
		return previewAccessError()
	}
	return p.checkReferences(ctx, e, table, published)
}

func (p *previewChecks) checkReferences(ctx context.Context, e *Engine, table string, published bool) error {
	for target, expected := range p.References {
		if len(expected) == 0 {
			continue
		}
		k, ok := e.Kernel.(interface {
			PreviewReferenceLabels(context.Context, string, bool, int64, []int64) (map[int64]string, error)
		})
		if !ok {
			return previewAccessError()
		}
		ids := make([]int64, 0, len(expected))
		for id := range expected {
			ids = append(ids, id)
		}
		for len(ids) > 0 {
			n := min(100, len(ids))
			labels, err := k.PreviewReferenceLabels(ctx, table, published, target, ids[:n])
			if err != nil {
				return previewAccessError()
			}
			for _, id := range ids[:n] {
				label, visible := labels[id]
				if !visible || (expected[id] != "" && expected[id] != Digest(label)) {
					return previewAccessError()
				}
			}
			ids = ids[n:]
		}
	}
	return nil
}

// Keep exact decimal text when an Excel number cannot represent the preview value.
func previewValue(f FieldSpec, value, label any, hasLabel bool) ExportCell {
	cell := ExportValue(f, value, label, hasLabel)
	if cell.Kind == KindNumber && !sameValue(f, value, strconv.FormatFloat(cell.Number, 'g', -1, 64)) {
		return ExportCell{Kind: KindText, Text: CellText(value)}
	}
	return cell
}

func previewCSV(header []string, cells [][]ExportCell) ([]byte, error) {
	records := [][]string{header}
	for _, line := range cells {
		record := make([]string, len(line))
		for i, cell := range line {
			switch cell.Kind {
			case KindNumber:
				record[i] = strconv.FormatFloat(cell.Number, 'g', -1, 64)
			case KindDate:
				record[i] = cell.Time.Format("2006-01-02")
			case KindDateTime:
				record[i] = cell.Time.Format(time.RFC3339Nano)
			default:
				record[i] = protectFormula(cell.Text)
			}
		}
		records = append(records, record)
	}
	return CSV(records, ',')
}

// OperationSummary is one of the caller's recent list operations on a table.
type OperationSummary struct {
	Outcome
	Kind    string    `json:"kind"`
	Created time.Time `json:"created"`
	Expires time.Time `json:"expires"`
}

// Recent lists the caller's unexpired operations of one kind on a table, newest first; it is the
// entry the completion message points to (重新打开结果、重试失败记录).
func (e *Engine) Recent(ctx context.Context, table, kind string) ([]OperationSummary, error) {
	if kind == "" {
		kind = "result"
	}
	if kind != "result" && kind != "selected" && kind != "copy" && kind != "import" {
		return nil, Reject(400, "操作类型无效")
	}
	if _, err := e.require(ctx, table, "Q"); err != nil {
		return nil, err
	}
	rows, err := e.DB.Query(ctx, `select id,created_at,expires_at,
 exists(select 1 from jsonb_each(payload->'assignments') a where a.value->>'mode'='formula')
 from a_list_operation
 where actor_id=$1 and table_name=$2 and kind=$3 and state<>'prepared' and expires_at>now()
 order by created_at desc limit 10`, e.Actor, table, kind)
	if err != nil {
		return nil, err
	}
	type item struct {
		id               string
		formula          bool
		created, expires time.Time
	}
	items := []item{}
	for rows.Next() {
		var it item
		if err = rows.Scan(&it.id, &it.created, &it.expires, &it.formula); err != nil {
			rows.Close()
			return nil, err
		}
		items = append(items, it)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	out := []OperationSummary{}
	for _, it := range items {
		status, err := e.Status(ctx, it.id)
		if err != nil {
			return nil, err
		}
		if it.formula && len(status.Rows) > 0 {
			p, err := e.ReadPlan(ctx, it.id)
			if err != nil {
				// A stale plan cannot disclose comparison counts or prevent newer results being listed.
				if failure, ok := err.(*Failure); !ok || failure.Status != 409 {
					return nil, err
				}
				status = Outcome{OperationID: status.OperationID, State: status.State, Found: status.Found}
			} else {
				status = p.VisibleOutcome(status)
			}
		}
		status.Rows = []RowResult{}
		out = append(out, OperationSummary{Outcome: status, Kind: kind, Created: it.created, Expires: it.expires})
	}
	return out, nil
}

// CompletionMessage is the text of the message sent to the operator when a background
// execution ends (shown in 消息 → 后台任务).
func CompletionMessage(p Plan, label string, out Outcome) string {
	if p.Kind != "result" {
		return fmt.Sprintf("导入完成：成功%d，失败%d", out.Succeeded, out.Failed)
	}
	if label == "" {
		label = p.Table
	}
	text := fmt.Sprintf("修改结果集「%s」已完成：成功 %d 条，失败 %d 条，跳过 %d 条", label, out.Succeeded, out.Failed, out.Skipped)
	if out.Failed > 0 {
		text += fmt.Sprintf("。失败的记录可在「%s」列表 → 更多 → 修改结果集中单独重试", label)
	} else {
		text += fmt.Sprintf("。可在「%s」列表 → 更多 → 修改结果集中查看结果", label)
	}
	return text
}
