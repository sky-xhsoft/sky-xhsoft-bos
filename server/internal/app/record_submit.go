package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"xh-sky/server/internal/formrules"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/workflow"
)

// genericSubmit is the original ListSubmit / DefaultWebEventHelper.submitObject for a table
// with S in its mask and a STATUS column: the record must be active and not yet submitted
// (status 1); MODIFIERID / MODIFIEDDATE are stamped; then the submit program runs —
// SYS_TABLE.PROC_SUBMIT, or <TABLE>SUBMIT when empty — as a ported routine or a database
// function public.<name>(bigint). A function returning (code, message) fails on code ≠ 0.
// Tables with an AU_PROCESS audit need the workflow runtime and are refused here.
func (a *App) genericSubmit(w http.ResponseWriter, r *http.Request) error {
	m, err := a.load(r, "Q")
	if err != nil {
		return err
	}
	id, err := rowID(r.PathValue("id"))
	if err != nil {
		return err
	}
	if m.SubmitCapability != "" {
		return fail(422, "此表使用专用的提交入口")
	}
	if !strings.Contains(m.Mask, "S") {
		return fail(403, "表读写规则不允许提交")
	}
	if err = a.authorizeRecord(r, m.Name, "S", id); err != nil {
		return err
	}
	if f := m.field(m.workflowColumn("status")); f == nil || !f.Physical {
		return fail(422, "表没有状态字段，不能提交")
	}
	tx, ok := a.db(r.Context()).(pgx.Tx)
	if !ok {
		return fail(500, "缺少事务")
	}
	message, err := a.submitRecord(r, tx, m, id)
	if err != nil {
		return err
	}
	write(w, 200, map[string]any{"message": message})
	return nil
}

// submitRecord checks the record's state and runs the submit program (after authorization).
func (a *App) submitRecord(r *http.Request, tx pgx.Tx, m *Model, id int64) (string, error) {
	ctx := r.Context()
	active := "'Y'"
	if f := m.field(m.workflowColumn("isactive")); f != nil && f.Physical {
		active = "coalesce(" + meta.Quote(f.Key) + ",'Y')"
	}
	revision := recordVersion(m)
	if k := m.WorkflowRoles["version"]; k != "" {
		revision = meta.Quote(k) + "::text"
	}
	var status int64
	var isActive, occurrence string
	err := tx.QueryRow(ctx, "select coalesce("+meta.Quote(m.workflowColumn("status"))+",1),"+active+","+revision+" from "+meta.Quote(m.Name)+" where id=$1 for update", id).
		Scan(&status, &isActive, &occurrence)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", fail(404, "记录不存在")
	}
	if err != nil {
		return "", err
	}
	if m.WorkflowRoles != nil && occurrence != r.Header.Get("X-XHSKY-Workflow-Version") {
		return "", fail(409, "审批版本已过期，请刷新")
	}
	if isActive != "Y" {
		return "", fail(409, "记录已作废，不能提交")
	}
	if status == 2 {
		return "", fail(409, "该记录已经提交过了")
	}
	if status != 1 {
		return "", fail(409, "记录不是未提交状态，不能提交")
	}
	var audited bool
	if err = tx.QueryRow(ctx, "select exists(select 1 from xhsky_meta_runtime.au_process where sys_table_id=$1 and isactive='Y')", m.ID).
		Scan(&audited); err != nil {
		return "", err
	}
	if audited || m.WorkflowRoles != nil {
		// Original AU_PROCESS: the submit starts the audit; the submit program runs after approval.
		if m.WorkflowRoles == nil {
			return "", fail(422, "此表配置了审核流程，但缺少审批状态字段（AU_STATE 等），不能提交")
		}
		return a.workflowCommand(r, m, id, "submit")
	}
	if err = formrules.Check(ctx, tx, current(r).ID, m.Name, id, "submit"); err != nil {
		return "", err
	}
	// PROPS before_submit / check_submit run before the audit check, as in the original.
	if err = a.submitChecks(r, tx, m, id); err != nil {
		return "", err
	}
	var name string
	if err = tx.QueryRow(ctx, "select upper(coalesce(nullif(btrim(proc_submit),''), name||'SUBMIT')) from xhsky_meta_runtime.sys_table where id=$1", m.ID).
		Scan(&name); err != nil {
		return "", err
	}
	if _, err = tx.Exec(ctx, "update "+meta.Quote(m.Name)+" set modifierid=$2, modifieddate=now() where id=$1", id, current(r).ID); err != nil {
		return "", err
	}
	if key := r.Header.Get("Idempotency-Key"); key != "" {
		occurrence = "request:" + key
	} else {
		occurrence = "version:" + occurrence
	}

	if err = a.RunManagedEvent(ctx, tx, current(r).ID, m.Name, id, "submit", occurrence); err != nil {
		return "", err
	}
	if meta.OrdinaryLogicalTarget(m.Name) {
		if err = registeredBusinessProgram(ctx, tx, m.Name, "submit", name); err != nil {
			return "", err
		}
	}
	message, err := a.runSubmitProgram(ctx, tx, name, id)
	if err != nil {
		return "", err
	}
	return message, a.RunManagedEvent(ctx, tx, current(r).ID, m.Name, id, "complete", occurrence)
}

// workflowCommand runs a workflow command for a generic document at its current version.
func (a *App) workflowCommand(r *http.Request, m *Model, id int64, action string) (string, error) {
	table := m.Name
	var version int64
	if m.WorkflowRoles != nil && action != "submit" {
		v, e := strconv.ParseInt(r.Header.Get("X-XHSKY-Workflow-Version"), 10, 64)
		if e != nil || v < 1 {
			return "", fail(409, "缺少有效的审批版本，请刷新")
		}
		version = v
	} else if err := a.db(r.Context()).QueryRow(r.Context(), "select "+meta.Quote(m.workflowColumn("version"))+" from "+meta.Quote(table)+" where id=$1", id).Scan(&version); err != nil {
		return "", err
	}
	key := r.Header.Get("Idempotency-Key")
	if key == "" {
		random := make([]byte, 12)
		if _, err := rand.Read(random); err != nil {
			return "", err
		}
		key = action + ":" + hex.EncodeToString(random)
	}
	out, err := a.workflowFor(r).Execute(r.Context(), current(r).ID,
		workflow.Command{Action: action, Table: table, ID: id, Version: version}, key)
	if err != nil {
		return "", err
	}
	return out.Message, nil
}

// genericUnsubmit is 取消提交 of an approved generic document: the cancel program
// <TABLE>UNSUBMIT (when configured) undoes the submit program, the record returns to draft.
func (a *App) genericUnsubmit(w http.ResponseWriter, r *http.Request) error {
	m, err := a.load(r, "Q")
	if err != nil {
		return err
	}
	id, err := rowID(r.PathValue("id"))
	if err != nil {
		return err
	}
	if m.WorkflowRoles == nil {
		return fail(422, "此表不支持取消提交")
	}
	message, err := a.workflowCommand(r, m, id, "unsubmit")
	if err != nil {
		return err
	}
	write(w, 200, map[string]any{"message": message})
	return nil
}

// workflowProgram is the workflow runtime's hook for a generic document's submit / cancel program.
func (a *App) workflowProgram(ctx context.Context, tx pgx.Tx, table string, id, _ int64, undo bool) (string, error) {
	event := "submit"
	if undo {
		event = "unsubmit"
	}
	var program, explicit string
	var managed bool
	err := tx.QueryRow(ctx, `select coalesce(b.definition->>'managed_submit','false')::boolean,coalesce(trim(t.proc_submit),''),
        coalesce((select l.program from public.xhsky_lifecycle_legacy l where l.form_id=t.id and l.form_name=lower(t.name) and l.event=$2 and l.output<>'未安装'
        and ($2='unsubmit' or l.program=upper(coalesce(nullif(trim(t.proc_submit),''),t.name||'SUBMIT')))
        order by (l.program=upper(t.name||'_UNSUBMIT')) desc limit 1),'')
        from xhsky_meta_runtime.sys_table t left join xhsky_meta_runtime.sys_workflow_binding b on b.sys_table_id=t.id where lower(t.name)=$1`, table, event).Scan(&managed, &explicit, &program)
	if err != nil {
		return "", err
	}
	if managed {
		return "提交成功", nil
	}
	if program == "" {
		if !undo && explicit != "" {
			return "", fail(422, "提交程序未登记为本表的旧绑定，请配置受管动作")
		}
		return "提交成功", nil
	}
	return a.runSubmitProgram(ctx, tx, program, id)
}

func (a *App) runSubmitProgram(ctx context.Context, tx pgx.Tx, name string, id int64) (string, error) {
	var call string
	var fn string
	if err := tx.QueryRow(ctx, "select fn from xhsky_legacy.callback where name=$1", name).Scan(&fn); err == nil {
		call = "select * from xhsky_legacy." + meta.Quote(fn) + "($1)"
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	} else {
		var configured *string
		if err = tx.QueryRow(ctx, "select xhsky_legacy.configured_callback($1)", name).Scan(&configured); err != nil {
			return "", err
		}
		if configured == nil {
			return "", fail(422, "提交程序 "+name+" 尚未移植，也没有同名数据库函数 "+strings.ToLower(name)+"(bigint)")
		}
		call = "select * from public." + meta.Quote(*configured) + "($1)"
	}
	rows, err := tx.Query(ctx, call, id)
	if err != nil {
		return "", submitError(err)
	}
	defer rows.Close()
	message := "提交成功"
	fields := rows.FieldDescriptions()
	for rows.Next() {
		values, err := rows.Values()
		if err != nil {
			return "", submitError(err)
		}
		code, text := int64(0), ""
		for i, f := range fields {
			switch strings.ToLower(f.Name) {
			case "code", "r_code":
				code = submitCode(values[i])
			case "message", "r_message":
				if values[i] != nil {
					text = str(values[i])
				}
			}
		}
		if code != 0 {
			if text == "" {
				text = "提交程序返回失败"
			}
			return "", fail(422, text)
		}
		if text != "" {
			message = text
		}
	}
	if err = rows.Err(); err != nil {
		return "", submitError(err)
	}
	return message, nil
}

func submitError(err error) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "P0001" {
		return fail(422, pe.Message)
	}
	return err
}

// submitCode reads a program's return code (any integer type, numeric text).
func submitCode(v any) int64 {
	switch n := v.(type) {
	case int16:
		return int64(n)
	case int32:
		return int64(n)
	case int64:
		return n
	case float64:
		return int64(n)
	case nil:
		return 0
	}
	return number(v)
}

func registeredBusinessProgram(ctx context.Context, tx pgx.Tx, table, event, program string) error {
	var ok bool
	if err := tx.QueryRow(ctx, `select exists(select from public.xhsky_lifecycle_legacy l join xhsky_meta_runtime.sys_table t on t.id=l.form_id
        where lower(t.name)=$1 and l.form_name=$1 and l.event=$2 and l.output<>'未安装' and l.program=upper(trim($3)))`, table, event, program).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return fail(422, "程序未登记到本表的旧绑定："+event+" "+program)
	}
	return nil
}
