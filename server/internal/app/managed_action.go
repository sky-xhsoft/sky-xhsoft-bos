package app

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/managedaction"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
	"xh-sky/server/internal/system"
	"xh-sky/server/migrations"
)

type managedGrantKey struct{}
type managedGrant struct {
	table string
	id    int64
	op    security.Operation
}
type managedRow struct {
	table      string
	id         int64
	permission security.Operation
}

// managedExecution is the record API of one managed action script run for one
// source row (managedaction.Host). Every call runs as the caller inside the
// action transaction through the generic authorization, field, save and delete
// paths, and is audited as action.step.
type managedExecution struct {
	app             *App
	r               *http.Request
	tx              pgx.Tx
	actor, action   int64
	source          managedRow
	permission      security.Operation
	params          map[string]string
	parameterTables map[string]string
	declared        map[string]bool
	touched         []managedRow
	calls           int
}

func (a *App) runManagedAction(ctx context.Context, c catalog.ActionContext, id int64) (catalog.Effect, error) {
	tx, ok := c.DB.(pgx.Tx)
	if !ok {
		return catalog.Effect{}, fail(500, "受管动作需要事务")
	}
	options, script, err := managedaction.Load(ctx, tx, id)
	if err != nil {
		return catalog.Effect{}, err
	}
	effect := catalog.Effect{Code: 1, Message: "动作执行成功"}
	parameterTables, declared := map[string]string{}, map[string]bool{}
	for _, p := range options.Parameters {
		declared[p.Key] = true
		if p.Table != "" {
			parameterTables[p.Key] = p.Table
		}
	}
	var touched []managedRow
	for _, rid := range c.IDs {
		run := func(ctx context.Context, tx pgx.Tx) error {
			ctx, cancel := context.WithTimeout(ctx, managedaction.ScriptTimeout)
			defer cancel()
			if err := c.CheckSource(ctx, tx, rid); err != nil {
				return err
			}
			ctx = system.WithTx(context.WithValue(ctx, transactionKey{}, tx), tx)
			if currentActor, _ := ctx.Value(userKey).(identity); currentActor.ID != c.Subject.UserID {
				ctx = context.WithValue(ctx, userKey, identity{ID: c.Subject.UserID})
			}
			r := (&http.Request{URL: &url.URL{}}).WithContext(ctx)
			x := managedExecution{app: a, r: r, tx: tx, actor: c.Subject.UserID, action: id,
				source: managedRow{table: c.Table, id: rid, permission: security.Query}, permission: options.Operation(),
				params: c.Parameters, parameterTables: parameterTables, declared: declared}
			if err := a.authorizeRecord(x.requestFor(c.Table), c.Table, "Q", rid); err != nil {
				return err
			}
			result, err := managedaction.RunScript(ctx, script, managedaction.ScriptEnv{
				Record: managedaction.Ref{Table: c.Table, ID: rid}, IDs: c.IDs}, &x)
			if err != nil {
				return err
			}
			touched = append(touched, x.touched...)
			if result.Message != "" {
				effect.Message = result.Message
			}
			if result.Open != nil && len(c.IDs) == 1 {
				open := result.Open
				if err := x.form(open.Table); err != nil {
					return err
				}
				if err := a.authorizeRecord(x.requestFor(open.Table), open.Table, "Q", open.ID); err != nil {
					return err
				}
				effect.Code, effect.Target = catalog.EffectOpenRecord, fmt.Sprintf("%s/%d", open.Table, open.ID)
			}
			return nil
		}
		if options.Operation() == security.Modify {
			err = run(ctx, tx)
		} else {
			err = (security.Service{DB: tx}).ApplyRelationAction(managedaction.RowContext(ctx, c.Table), c.Subject, c.Table, rid, options.Operation(), func(_ context.Context, nested pgx.Tx) error { return run(ctx, nested) })
		}
		if err != nil {
			return catalog.Effect{}, err
		}
	}
	// A later selection or callback may invalidate an earlier target's grant.
	for _, row := range touched {
		op := row.permission
		decision, err := (security.Service{DB: tx}).Authorize(managedaction.RowContext(ctx, row.table), c.Subject, security.Resource{Table: row.table, ObjectID: &row.id}, op)
		if err != nil {
			return catalog.Effect{}, err
		}
		if !decision.Allowed {
			return catalog.Effect{}, security.Deny(decision.Reason)
		}
	}
	return effect, nil
}

func (x *managedExecution) requestFor(table string) *http.Request {
	return x.r.WithContext(managedaction.RowContext(x.r.Context(), table))
}
func (x *managedExecution) model(table, op string) (*Model, error) {
	r := x.r.Clone(managedaction.RowContext(x.r.Context(), table))
	r.SetPathValue("table", table)
	return x.app.load(r, op)
}

// form rejects names that cannot be a form a script may address.
func (x *managedExecution) form(table string) error {
	if !meta.ValidIdentifier(table) || migrations.ForbiddenTable(table) {
		return fail(422, "无效的表名："+table)
	}
	return nil
}

func (x *managedExecution) audit(operation string, row managedRow, affected int) error {
	x.calls++
	details := map[string]any{"source": x.source.id, "step": x.calls, "table": row.table, "record": row.id, "operation": operation}
	if operation == "query" {
		details["affected"] = affected
	}
	return security.AuditEvent(x.r.Context(), x.tx, x.actor, "action.step", x.action, details)
}

func (x *managedExecution) ref(row managedRow) managedaction.Ref {
	return managedaction.Ref{Table: row.table, ID: row.id}
}

// Param is a declared parameter's value; a reference parameter is an object
// the caller can read.
func (x *managedExecution) Param(key string) (any, error) {
	if !x.declared[key] {
		return nil, fail(422, "动作未声明参数："+key)
	}
	v := x.params[key]
	if table := x.parameterTables[key]; table != "" && v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil || id < 1 {
			return nil, fail(422, "引用参数必须为有效对象 ID")
		}
		if err = x.app.authorizeRecord(x.requestFor(table), table, "Q", id); err != nil {
			return nil, err
		}
	}
	return v, nil
}

// Get reads a field the caller may read on a readable record, in its text form.
func (x *managedExecution) Get(ref managedaction.Ref, key string) (any, error) {
	if err := x.form(ref.Table); err != nil {
		return nil, err
	}
	return x.readField(managedRow{table: ref.Table, id: ref.ID}, key)
}

func (x *managedExecution) readField(row managedRow, key string) (any, error) {
	if err := x.app.authorizeRecord(x.requestFor(row.table), row.table, "Q", row.id); err != nil {
		return nil, err
	}
	if key == "id" {
		return row.id, nil
	}
	m, err := x.model(row.table, "Q")
	if err != nil {
		return nil, err
	}
	if !managedReadable(m.field(key)) {
		return nil, fail(403, "来源字段不可读："+key)
	}
	var v *string
	err = x.tx.QueryRow(x.r.Context(), "select to_jsonb("+meta.Quote(key)+") #>> '{}' from "+meta.Quote(row.table)+" where id=$1", row.id).Scan(&v)
	if err != nil || v == nil {
		return nil, err
	}
	return *v, nil
}

func managedReadable(f *Field) bool {
	return f != nil && f.Physical && !f.Password && f.Obtain != "password" && (f.Key == "id" || readableScene(*f))
}

// Select is a record the caller can read.
func (x *managedExecution) Select(table string, id int64) (managedaction.Ref, error) {
	if err := x.form(table); err != nil {
		return managedaction.Ref{}, err
	}
	row := managedRow{table: table, id: id, permission: security.Query}
	if err := x.app.authorizeRecord(x.requestFor(table), table, "Q", id); err != nil {
		return managedaction.Ref{}, err
	}
	x.touched = append(x.touched, row)
	return x.ref(row), x.audit("select", row, 0)
}

// visible selects the IDs of the caller's visible rows of table matching where
// (readable fields only), ordered by ID, at most limit rows.
func (x *managedExecution) visible(table string, where []managedaction.Filter, limit int) ([]int64, error) {
	if err := x.form(table); err != nil {
		return nil, err
	}
	m, err := x.model(table, "Q")
	if err != nil {
		return nil, err
	}
	clause, args, err := x.app.scope(x.requestFor(table), table, "Q", 0)
	if err != nil {
		return nil, err
	}
	clause = "(" + clause + ")"
	for _, w := range where {
		if !managedReadable(m.field(w.Field)) {
			return nil, fail(403, "查询字段不可读："+w.Field)
		}
		op := "IS NOT DISTINCT FROM"
		if w.Op == "ne" {
			op = "IS DISTINCT FROM"
		}
		args = append(args, w.Value)
		clause += fmt.Sprintf(" AND %s %s $%d", meta.Quote(w.Field), op, len(args))
	}
	var ids []int64
	err = x.tx.QueryRow(managedaction.RowContext(x.r.Context(), table), "select coalesce(array_agg(id::bigint order by id),'{}') from (select id from "+meta.Quote(table)+" where "+clause+
		fmt.Sprintf(" order by id limit %d", limit)+") matches", args...).Scan(&ids)
	return ids, err
}

// Find is the one visible record matching where.
func (x *managedExecution) Find(table string, where []managedaction.Filter) (managedaction.Ref, error) {
	ids, err := x.visible(table, where, 2)
	if err != nil {
		return managedaction.Ref{}, err
	}
	if len(ids) != 1 {
		return managedaction.Ref{}, fail(422, "查询须恰好匹配一个可见对象")
	}
	row := managedRow{table: table, id: ids[0], permission: security.Query}
	if err = x.app.authorizeRecord(x.requestFor(table), table, "Q", row.id); err != nil {
		return managedaction.Ref{}, err
	}
	x.touched = append(x.touched, row)
	return x.ref(row), x.audit("query", row, 1)
}

// Query is the visible records matching where. More matches than limit fail
// the action instead of processing only part of them.
func (x *managedExecution) Query(table string, where []managedaction.Filter, limit int) ([]managedaction.Ref, error) {
	if limit < 1 || limit > managedaction.MaxQueryRows {
		return nil, fail(422, "查询行数上限无效")
	}
	ids, err := x.visible(table, where, limit+1)
	if err != nil {
		return nil, err
	}
	if len(ids) > limit {
		return nil, fail(422, fmt.Sprintf("查询匹配的行数超过上限 %d，动作已整体回滚", limit))
	}
	refs := make([]managedaction.Ref, len(ids))
	for i, id := range ids {
		if err = x.app.authorizeRecord(x.requestFor(table), table, "Q", id); err != nil {
			return nil, err
		}
		refs[i] = managedaction.Ref{Table: table, ID: id}
	}
	return refs, x.audit("query", managedRow{table: table}, len(ids))
}

// Create saves a new record through the generic form save path.
func (x *managedExecution) Create(table string, values map[string]any, controlled []string) (managedaction.Ref, error) {
	if err := x.form(table); err != nil {
		return managedaction.Ref{}, err
	}
	row, err := x.write(managedRow{table: table}, values, controlled)
	if err != nil {
		return managedaction.Ref{}, err
	}
	return x.ref(row), x.audit("create", row, 0)
}

// Update saves fields of a readable record through the generic form save path.
func (x *managedExecution) Update(ref managedaction.Ref, values map[string]any, controlled []string) (managedaction.Ref, error) {
	if err := x.form(ref.Table); err != nil {
		return managedaction.Ref{}, err
	}
	if err := x.app.authorizeRecord(x.requestFor(ref.Table), ref.Table, "Q", ref.ID); err != nil {
		return managedaction.Ref{}, err
	}
	row, err := x.write(managedRow{table: ref.Table, id: ref.ID}, values, controlled)
	if err != nil {
		return managedaction.Ref{}, err
	}
	return x.ref(row), x.audit("update", row, 0)
}

// Remove deletes a record through the generic delete path.
func (x *managedExecution) Remove(ref managedaction.Ref) error {
	if err := x.form(ref.Table); err != nil {
		return err
	}
	m, err := x.model(ref.Table, "D")
	if err != nil {
		return err
	}
	if m.Configuration || m.RealTable != "" || m.workflowDefinition() {
		return fail(403, "受管动作不能删除配置表、逻辑表和流程定义的记录")
	}
	if err = x.app.authorizeRecord(x.requestFor(ref.Table), ref.Table, "Q", ref.ID); err != nil {
		return err
	}
	if err = x.app.authorizeRecord(x.requestFor(ref.Table), ref.Table, "D", ref.ID); err != nil {
		return err
	}
	if err = x.app.removeInTx(x.r, x.tx, m, ref.ID); err != nil {
		return err
	}
	return x.audit("delete", managedRow{table: ref.Table, id: ref.ID}, 0)
}

// write saves one row through the generic mutation path (field masks, validation,
// version lock, callbacks, audit): creating it when row.id is 0, otherwise
// updating it. Controlled fields are written although read-only for the form.
func (x *managedExecution) write(row managedRow, body map[string]any, controlled []string) (managedRow, error) {
	ctx := managedaction.RowContext(x.r.Context(), row.table)
	var err error
	op := "A"
	row.permission = security.Create
	r := x.r.Clone(ctx)
	r.SetPathValue("table", row.table)
	if row.id > 0 {
		op = "M"
		row.permission = security.Modify
		if x.permission != security.Modify && row.table == x.source.table && row.id == x.source.id {
			row.permission = x.permission
			r = r.WithContext(context.WithValue(ctx, managedGrantKey{}, managedGrant{row.table, row.id, x.permission}))
		}
	}
	m, e := x.app.load(r, op)
	if e != nil {
		return row, e
	}
	for key := range body {
		if managedaction.Protected(key) {
			return row, fail(422, "目标字段受保护："+key)
		}
	}
	controlled = slices.Compact(slices.Sorted(slices.Values(controlled)))
	for _, key := range controlled {
		if _, ok := body[key]; !ok {
			return row, fail(422, "受控写入的字段须同时给出值："+key)
		}
		f := m.field(key)
		if !managedReadable(f) || f.Modifiable || m.Configuration || m.RealTable != "" || !managedaction.ControlledObtain(f.Obtain) || len(f.Mask) != 10 {
			return row, fail(403, "目标字段不允许受控写入："+key)
		}
		mask := []byte(f.Mask)
		if op == "A" {
			mask[1] = '1'
		} else {
			mask[3] = '1'
		}
		f.Mask = string(mask)
		f.Modifiable = true
	}
	var options mutationOptions
	if row.id > 0 {
		if e = x.tx.QueryRow(ctx, "select "+recordVersion(m)+" from "+meta.Quote(m.Name)+" where id=$1 for update", row.id).Scan(&options.Version); e != nil {
			return row, e
		}
	}
	// Controlled (system-maintained) fields of an already submitted document may be
	// written back by the action; xhsky_state.guard_row honors this only for the exact
	// row, the listed columns and status 2 (submitted), never while approval is pending.
	if row.id > 0 && len(controlled) > 0 {
		if _, err = x.tx.Exec(ctx, "select set_config('xhsky_state.controlled',jsonb_build_array($1::text,$2::text,$3::text[])::text,true)", row.table, strconv.FormatInt(row.id, 10), controlled); err != nil {
			return row, err
		}
	}
	row.id, err = x.app.saveWithinTx(r, x.tx, m, row.id, body, nil, 0, options)
	if len(controlled) > 0 {
		if _, resetErr := x.tx.Exec(ctx, "select set_config('xhsky_state.controlled','',true)"); err == nil {
			err = resetErr
		}
	}
	if err != nil {
		return row, err
	}
	x.touched = append(x.touched, row)
	return row, nil
}

// ExecuteManagedAction is the server entry point for a transition or a scheduled
// task bound to a specific managed action in the caller's policy transaction.
func (a *App) ExecuteManagedAction(ctx context.Context, tx pgx.Tx, actor int64, table string, id int64, input catalog.ActionInput) (catalog.Effect, error) {
	var managed bool
	err := tx.QueryRow(ctx, "select exists(select from xhsky_meta_runtime.sys_action where id=$1 and actiontype='managed' and isactive='Y')", id).Scan(&managed)
	if err != nil {
		return catalog.Effect{}, err
	}
	if !managed {
		return catalog.Effect{}, security.Deny("受管动作未发布或已停用")
	}
	return catalog.ExecuteActionWithRunner(ctx, tx, actor, table, id, input, a.runManagedAction)
}

// RunManagedEvent runs the published bindings inside the producer's transaction.
// occurrence identifies one delivery, including its submit round or notification identity.
func (a *App) RunManagedEvent(ctx context.Context, tx pgx.Tx, actor int64, table string, id int64, event, occurrence string) error {
	if occurrence == "" || (event != "submit" && event != "unsubmit" && event != "complete" && event != "notify") {
		return fail(422, "动作事件或发生键无效")
	}
	return pgx.BeginFunc(ctx, tx, func(eventTx pgx.Tx) error {
		if err := a.runEventActions(ctx, eventTx, actor, table, id, event, occurrence); err != nil {
			return err
		}
		return a.runEventRules(ctx, eventTx, actor, table, id, event, occurrence)
	})
}
func (a *App) runEventActions(ctx context.Context, tx pgx.Tx, actor int64, table string, id int64, event, occurrence string) error {
	rows, err := tx.Query(ctx, `select a.id from xhsky_meta_runtime.sys_action a join xhsky_meta_runtime.sys_table t on t.id=a.sys_table_id where lower(t.name)=$1 and a.actiontype='managed' and a.isactive='Y' and (a.managed_options->'events') ? $2 order by a.priority nulls last,a.id`, table, event)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil || len(ids) == 0 {
		return err
	}
	for _, action := range ids {
		key := fmt.Sprintf("event-%x", sha256.Sum256([]byte(fmt.Sprintf("%s/%d/%s/%d/%s", table, id, event, action, occurrence))))
		_, err = a.ExecuteManagedAction(ctx, tx, actor, table, action, catalog.ActionInput{IDs: []int64{id}, RequestKey: key, Confirmed: true})
		if err != nil {
			return err
		}
	}
	return nil
}

var _ managedaction.Host = (*managedExecution)(nil)
