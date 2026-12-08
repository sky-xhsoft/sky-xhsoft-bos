package listops

import (
	"context"
	"fmt"
	"slices"
	"time"
	"xh-sky/server/internal/formrules"

	"xh-sky/server/internal/meta"
)

type PrepareRequest struct {
	Query       Query                 `json:"query"`
	Strategy    string                `json:"strategy"`
	Assignments map[string]Assignment `json:"assignments,omitempty"`
}

func useCopyReadScene(fields []FieldSpec, kind string, parent *Parent) {
	if kind == "copy" && parent != nil {
		for i := range fields {
			fields[i].Read = fields[i].ChildRead
		}
	}
}

func (e *Engine) Prepare(ctx context.Context, table, kind string, request PrepareRequest) (Plan, error) {
	action := "M"
	if kind == "copy" {
		action = "A"
	}
	schema, err := e.require(ctx, table, action)
	if err != nil {
		return Plan{}, err
	}
	if kind != "copy" && kind != "selected" && kind != "result" {
		return Plan{}, Reject(400, "操作类型无效")
	}
	if kind == "copy" || kind == "selected" {
		request.Query.Scope = "selected"
		if len(request.Query.IDs) < 1 {
			return Plan{}, Reject(422, "请在要选择的行首打勾确认！")
		}
		if len(request.Query.IDs) > 20 {
			return Plan{}, Reject(422, "请选择不超过20行的数据，以保证客户端响应速度！")
		}
	}
	if kind == "result" {
		request.Query.Scope = "result"
		request.Query.IDs = nil
	}
	useCopyReadScene(schema.Fields, kind, request.Query.Parent)
	request.Query.CaptureLinks = true
	sourceQuery := request.Query
	sourceQuery.ReportMissingCopySources = kind == "copy" && len(sourceQuery.IDs) > 1
	records, err := e.Kernel.Query(ctx, table, sourceQuery)
	if err != nil {
		return Plan{}, err
	}
	if kind == "copy" && len(records) == 0 {
		return Plan{}, Reject(422, "源数据不存在或未找到！")
	}
	strategy := "per-row"
	if kind == "selected" {
		strategy = "atomic"
	}
	if request.Strategy != "" {
		strategy = request.Strategy
	}
	if kind == "selected" && strategy != "atomic" {
		return Plan{}, Reject(422, "修改选中行采用整批事务")
	}
	if strategy != "atomic" && strategy != "per-row" {
		return Plan{}, Reject(422, "事务策略无效")
	}
	p := Plan{Table: table,
		Kind:        kind,
		Revision:    schema.Revision,
		Query:       request.Query,
		Strategy:    strategy,
		Fields:      schema.Fields,
		Assignments: request.Assignments,
		Rows:        []PlanRow{}}
	multiCopy := kind == "copy" && len(request.Query.IDs) > 1
	if multiCopy {
		for _, keys := range schema.UniqueKeys {
			if len(keys) == 1 {
				if f := schema.Field(keys[0]); f != nil && f.Create && len(f.Mask) > 0 && f.Mask[0] == '1' && !slices.Contains(p.CopyUnique, f.Key) {
					p.CopyUnique = append(p.CopyUnique, f.Key)
				}
			}
		}
	}
	now := time.Now().UTC()
	for i, record := range records {
		draft := map[string]any{}
		for _, f := range schema.Fields {
			editable := f.Modify
			if kind == "copy" {
				editable = f.Create
			}
			if !editable {
				continue
			}
			if kind == "copy" && (f.CopyReset || f.Obtain == "sheetNo") {
				if f.Default != nil {
					draft[f.Key] = f.Default
				}
				continue
			}
			// Query already applied the source scene and reference permissions.
			value, projected := record.Values[f.Key]
			readable := f.Read
			if kind == "copy" {
				readable = projected
			}
			if readable {
				draft[f.Key] = value
			} else if f.Default != nil {
				draft[f.Key] = f.Default
			}
		}
		row := PlanRow{Index: i + 1, Record: record}
		if kind == "result" {
			var inputs map[string][]string
			if i == 0 {
				inputs = map[string][]string{}
				p.FormulaInputs = inputs
			}
			draft, err = assign(record.Values, p.Assignments, p.Fields, now, inputs)
			if err != nil {
				return p, err
			}
			if row.Unchanged = Unchanged(record.Values, draft, p.Fields); row.Unchanged {
				p.Unchanged++
			}
		}
		if kind == "copy" {
			if multiCopy {
				prepareMultiCopyDraft(draft, p)
			}
			if table == "sys_table" {
				if props, ok := draft["props"].(string); ok {
					clean, err := meta.WithFormSharing(props, false)
					if err != nil {
						return p, Reject(422, err.Error())
					}
					draft["props"] = clean
				}
			}
			if details, ok := e.Kernel.(DetailKernel); ok {
				if row.Details, err = details.Details(ctx, table, record.ID, false); err != nil {
					return p, err
				}
			}
		}
		row.Draft = draft
		row.Action = map[bool]string{true: "create", false: "update"}[kind == "copy"]
		p.Rows = append(p.Rows, row)
	}
	stored, err := e.StorePlan(ctx, p)
	for i := range stored.Rows {
		stored.Rows[i].Record.LinkSources = nil
	}
	stored.FormulaInputs = nil
	return stored, err
}
func (e *Engine) Status(ctx context.Context, id string) (Outcome, error) {
	p, err := e.LoadPlan(ctx, id)
	if err != nil {
		return Outcome{}, err
	}
	var raw []byte
	var message string
	err = e.DB.QueryRow(ctx, "select results,error_text from a_list_operation where id=$1 and actor_id=$2", id, e.Actor).Scan(&raw, &message)
	if err != nil {
		return Outcome{}, err
	}
	rows := []RowResult{}
	if err = decodeJSON(raw, &rows); err != nil {
		return Outcome{}, err
	}
	out := summarize(p, rows, p.State, false)
	out.Message = message
	if (out.State == "queued" || out.State == "running") && e.Jobs != nil {
		job, err := e.Jobs.Status(ctx, e.Actor, id, "")
		if err != nil {
			return Outcome{}, err
		}
		switch job.State {
		case "running":
			out.State = "running"
		case "failed", "timed_out", "cancelled", "unknown":
			out.State = "failed"
			if out.Succeeded > 0 {
				out.State = "partial"
			}
			out.Message = "后台任务：" + job.Message
		}
	}
	return out, nil
}
func summarize(p Plan, rows []RowResult, state string, rollback bool) Outcome {
	out := Outcome{OperationID: p.ID, State: state, Found: len(p.Rows), Rows: rows, RolledBack: rollback}
	for _, row := range rows {
		if row.Success {
			out.Succeeded++
		} else if row.Action == "skipped" {
			out.Skipped++
			if row.Error == UnchangedMessage {
				out.Unchanged++
			}
		} else {
			out.Failed++
		}
	}
	return out
}

// VisibleOutcome removes execution receipts whose action would disclose a hidden comparison.
func (p Plan) VisibleOutcome(out Outcome) Outcome {
	hidden := map[int]bool{}
	for _, row := range p.Rows {
		if row.ComparisonHidden {
			hidden[row.Index] = true
		}
	}
	if len(hidden) == 0 {
		return out
	}
	rows := make([]RowResult, 0, len(out.Rows))
	for _, row := range out.Rows {
		if !hidden[row.Index] || (!row.Success && row.Action != "skipped") {
			rows = append(rows, row)
		}
	}
	safe := summarize(p, rows, out.State, out.RolledBack)
	safe.RunID = out.RunID
	return safe
}

func mutations(p Plan, request ExecuteRequest) ([]Mutation, error) {
	if (request.IncludeDetails || len(request.DetailRows) > 0) && p.Kind != "copy" {
		return nil, Reject(422, "只有复制可以同时复制明细")
	}
	for _, index := range request.DetailRows {
		if !perRowCopy(p) || index < 1 || index > len(p.Rows) {
			return nil, Reject(422, "复制明细的草稿行无效")
		}
	}
	if len(request.Rows) > 0 && len(request.Rows) != len(p.Rows) {
		return nil, Reject(422, "提交行数与准备的草稿不一致")
	}
	result := []Mutation{}
	for i, row := range p.Rows {
		values := row.Draft
		if len(request.Rows) > 0 {
			values = request.Rows[i]
		}
		if p.Kind == "result" && len(request.Rows) > 0 {
			return nil, Reject(422, "结果集赋值须重新预览，不能篡改已确认计划")
		}
		if values == nil {
			values = map[string]any{}
		}
		for key := range values {
			field := (*FieldSpec)(nil)
			for j := range p.Fields {
				if p.Fields[j].Key == key {
					field = &p.Fields[j]
					break
				}
			}
			if field == nil || (row.Action == "create" && !field.Create) || (row.Action != "create" && !field.Modify) {
				return nil, fieldError(key)
			}
		}
		mutation := Mutation{Values: values, Parent: p.Query.Parent, Version: row.Record.Version}
		if row.Action == "create" {
			if p.Kind == "copy" {
				mutation.CopyFrom = row.Record.ID
				mutation.IncludeDetails = request.IncludeDetails || slices.Contains(request.DetailRows, row.Index)
			}
		} else {
			mutation.ID = row.Record.ID
		}
		result = append(result, mutation)
	}
	return result, nil
}
func (e *Engine) checkPlan(ctx context.Context, p Plan) error {
	schema, err := e.require(ctx, p.Table, "Q")
	if err != nil {
		return err
	}
	if schema.Revision != p.Revision {
		return Reject(409, "元数据已变化，请重新校验或预览")
	}
	return nil
}
func rowFailure(row PlanRow, err error) RowResult {
	out := RowResult{Index: row.Index, ID: row.Record.ID, Action: row.Action, Error: PublicError(err)}
	if v := formrules.AsViolation(err); v != nil {
		out.Field = v.Field
	}
	return out
}
func (e *Engine) recheckMember(ctx context.Context, p Plan, row PlanRow) error {
	if row.Record.ID == "" {
		return nil
	}
	q := p.Query
	q.Scope = "selected"
	q.IDs = []string{row.Record.ID}
	rows, err := e.Kernel.Query(ctx, p.Table, q)
	if err != nil {
		return err
	}
	if len(rows) != 1 {
		return Reject(409, "记录已离开预览结果集，请重新预览")
	}
	if rows[0].Version != row.Record.Version {
		return Reject(409, "记录已被修改，请重新准备")
	}
	return nil
}
func retryKey(request ExecuteRequest) error {
	if len(request.Key) < 8 || len(request.Key) > 120 {
		return Reject(400, fmt.Sprint("请求标识须为8至120字符"))
	}
	return nil
}

// ReadPlan rechecks current field projection and row visibility before returning stored source values.
// Execution uses the private plan and reauthorizes per row so one conflict can still produce partial results.
func (e *Engine) ReadPlan(ctx context.Context, id string) (Plan, error) {
	p, err := e.LoadPlan(ctx, id)
	if err != nil {
		return p, err
	}
	schema, err := e.require(ctx, p.Table, "Q")
	if err != nil {
		return Plan{}, err
	}
	if schema.Revision != p.Revision {
		return Plan{}, Reject(409, "元数据已变化，请重新校验或预览")
	}
	if p.Kind == "import" {
		return p, nil
	}
	useCopyReadScene(schema.Fields, p.Kind, p.Query.Parent)
	if p.Kind == "copy" && p.Query.Parent != nil {
		for i := range p.Fields {
			if current := schema.Field(p.Fields[i].Key); current != nil {
				p.Fields[i].Read = current.Read
			}
		}
	}
	current := map[string]Record{}
	ids := []string{}
	for _, row := range p.Rows {
		if row.Record.ID != "" {
			ids = append(ids, row.Record.ID)
		}
	}
	for begin := 0; begin < len(ids); begin += 100 {
		end := begin + 100
		if end > len(ids) {
			end = len(ids)
		}
		records, err := e.Kernel.Query(ctx, p.Table, Query{
			Scope: "accessible", IDs: ids[begin:end], Parent: p.Query.Parent, PublishedConfig: p.Query.PublishedConfig, CaptureLinks: true,
		})
		if err != nil {
			return Plan{}, err
		}
		for _, record := range records {
			current[record.ID] = record
		}
	}
	const incompleteResume = "当前权限下无法完整恢复赋值，请关闭并重新设置修改条件。"
	type projection struct {
		value any
		err   error
	}
	verified := map[string]projection{}
	project := func(f FieldSpec, value any) (any, error) {
		if !f.Read {
			return nil, previewAccessError()
		}
		if value == nil || f.Reference == 0 {
			return value, nil
		}
		key := Digest([]any{f.Key, f.Reference, value})
		if cached, ok := verified[key]; ok {
			return cached.value, cached.err
		}
		next, err := e.projectReferenceProposal(ctx, p.Table, p.Query.PublishedConfig, f, value)
		verified[key] = projection{next, err}
		return next, err
	}
	// Older plans stored the expression and frozen inputs but no dependency list.
	if p.Kind == "result" && p.FormulaInputs == nil && len(p.Rows) > 0 {
		p.FormulaInputs = map[string][]string{}
		for key, a := range p.Assignments {
			if a.Mode != "formula" {
				continue
			}
			_, err := assign(p.Rows[0].Record.Values, map[string]Assignment{key: a}, p.Fields, p.Created, p.FormulaInputs)
			if err != nil {
				delete(p.FormulaInputs, key)
			}
		}
	}
	if p.Kind == "result" && len(p.Assignments) == 0 {
		p.ResumeError = incompleteResume
	}
	for key, a := range p.Assignments {
		field := schema.Field(key)
		if field != nil && field.Reference != 0 && a.Mode == "value" {
			projected, err := project(*field, a.Value)
			if err != nil {
				delete(p.Assignments, key)
				p.ResumeError = PublicError(err) + "。" + incompleteResume
			} else {
				a.Value = projected
				p.Assignments[key] = a
			}
		}
	}
	p.Unchanged = 0
	for i := range p.Rows {
		row := &p.Rows[i]
		live, visible := current[row.Record.ID]
		if row.Record.ID != "" && !visible {
			row.Record.LinkSources = nil
			row.Record.Values = map[string]any{}
			row.Draft = map[string]any{}
			row.ComparisonHidden = p.Kind == "result"
			row.Unchanged = false
			row.Error = "记录不存在或无权访问"
			row.Details = nil
			continue
		}
		projectPlanRow(row, live, schema.Fields, project)
		for key, assignment := range p.Assignments {
			if assignment.Mode != "formula" {
				continue
			}
			inputs, known := p.FormulaInputs[key]
			if !known {
				row.ComparisonHidden = true
				row.Draft[key] = nil
			}
			for _, input := range inputs {
				f := schema.Field(input)
				if f == nil || !f.Read || row.Record.Values[input] == nil || live.Values[input] == nil {
					row.ComparisonHidden = true
					row.Draft[key] = nil
					break
				}
			}
		}
		row.Unchanged = row.Unchanged && !row.ComparisonHidden
		if row.Unchanged {
			p.Unchanged++
		}
		row.Record.LinkSources = nil
		if p.Kind == "copy" {
			if kernel, ok := e.Kernel.(DetailKernel); ok {
				if row.Details, err = kernel.Details(ctx, p.Table, row.Record.ID, false); err != nil {
					return Plan{}, err
				}
			}
		}
	}
	p.FormulaInputs = nil
	return p, nil
}

func projectPlanRow(row *PlanRow, live Record, fields []FieldSpec, project func(FieldSpec, any) (any, error)) {
	for _, f := range fields {
		if !f.Linked && f.Reference == 0 {
			continue
		}
		key := f.Key
		old, draft := row.Record.Values[key], row.Draft[key]
		// The secured query includes the current target labels and the path
		// to linked values. Do not substitute a newly linked record as history.
		visible := f.Read && Digest(old) == Digest(live.Values[key])
		if f.Linked && old != nil {
			visible = visible && row.Record.LinkSources[key] != "" && row.Record.LinkSources[key] == live.LinkSources[key]
		}
		for _, suffix := range []string{"", "_label", "__label", "_ak"} {
			name := key + suffix
			if _, had := row.Record.Values[name]; !had {
				continue
			}
			if visible {
				row.Record.Values[name] = live.Values[name]
			} else {
				row.Record.Values[name] = nil
			}
		}
		if draft != nil {
			switch {
			case Digest(draft) == Digest(old):
				row.Draft[key] = row.Record.Values[key]
			case f.Linked:
				row.Draft[key] = nil
			default:
				row.Draft[key], _ = project(f, draft)
			}
		}
	}
}

func (e *Engine) projectReferenceProposal(ctx context.Context, table string, published bool, f FieldSpec, value any) (any, error) {
	ids, err := previewReferenceIDs(value)
	if err != nil {
		kernel, ok := e.Kernel.(interface {
			ProjectReferenceRules(context.Context, string, bool, string, []any) ([]any, error)
		})
		set, _ := value.(map[string]any)
		rules, _ := set["rules"].([]any)
		if !ok || len(rules) == 0 {
			return nil, err
		}
		projected, err := kernel.ProjectReferenceRules(ctx, table, published, f.Key, rules)
		if err != nil {
			return nil, err
		}
		result := map[string]any{"rules": projected}
		if rev, ok := set["_revision"]; ok {
			result["_revision"] = rev
		}
		return result, nil
	}
	targets := make(map[int64]string, len(ids))
	for _, id := range ids {
		targets[id] = ""
	}
	checks := previewChecks{References: map[int64]map[int64]string{f.Reference: targets}}
	if err := checks.checkReferences(ctx, e, table, published); err != nil {
		return nil, err
	}
	return withoutReferenceLabels(value), nil
}

// A proposed set contains client-supplied labels. Only return its verified selection.
func withoutReferenceLabels(value any) any {
	set, multiple := value.(map[string]any)
	if !multiple {
		return value
	}
	// Preserve the verified rules in order, omitting their cached members and labels.
	if rules, ok := set["rules"].([]any); ok {
		projected := make([]map[string]any, 0, len(rules))
		for _, raw := range rules {
			rule := raw.(map[string]any) // validated by the rule or ID checks
			item := map[string]any{"exclude": rule["exclude"] == true}
			item["ids"] = rule["ids"]
			projected = append(projected, item)
		}
		result := map[string]any{"rules": projected}
		if revision, ok := set["_revision"]; ok {
			result["_revision"] = revision
		}
		return result
	}
	projected := map[string]any{}
	for _, key := range []string{"ids", "exclude", "excluded_ids", "_revision"} {
		if v, ok := set[key]; ok {
			projected[key] = v
		}
	}
	return projected
}
