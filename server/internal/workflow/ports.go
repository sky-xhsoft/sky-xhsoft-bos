package workflow

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"xh-sky/server/internal/security"
)

type TimeoutTask struct {
	PhaseID  int64
	Deadline time.Time
	RunAs    int64
}

// TaskPort maps to C JobsPort.EnqueueTx at the application root. It records only; never
// starts work before commit. C supplies the scheduler, retry policy and fencing.
type TaskPort interface {
	EnqueueTx(context.Context, pgx.Tx, TimeoutTask) error
}
type Notice struct {
	ExecutionMessage           string
	Key, Kind, Table           string
	DocumentID, PhaseID, Actor int64
	Recipients                 []int64
}
type NoticePort interface {
	RecordTx(context.Context, pgx.Tx, Notice) error
}

func (s *Runtime) notice(ctx context.Context, tx pgx.Tx, actor int64, table string, id, round, phase int64, kind, suffix, receipt string) error {
	ids := []int64{}
	if kind == "AUDITING" {
		rows, err := tx.Query(ctx, `select distinct b.id from au_pi_user u
 join xhsky_user b on b.id=coalesce(u.assignee_id,u.sys_user_id) and b.sys_client_id=u.sys_client_id
 where u.au_pi_id=$1 and u.state='W'`, phase)
		if err != nil {
			return err
		}
		for rows.Next() {
			var uid int64
			if err = rows.Scan(&uid); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, uid)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
	} else {
		var uid int64
		if err := tx.QueryRow(ctx, "select initiator_id from d_workflow_round where id=$1", round).Scan(&uid); err != nil {
			return err
		}
		ids = append(ids, uid)
	}
	key := fmt.Sprintf("%d:%d:%s:%s", round, phase, kind, suffix)
	if s.StateOutcome != nil {
		event := map[string]string{"AUDITING": "pending", "BUSINESS_SUBMITTED": "approve", "REJECT": "reject", "WITHDRAW": "withdraw", "UNSUBMIT": "unsubmit"}[kind]
		if event != "" {
			if err := s.StateOutcome(ctx, tx, actor, table, id, event, key); err != nil {
				return err
			}
		}
	}
	if s.ManagedEvent != nil {
		if kind == "UNSUBMIT" {
			if err := s.ManagedEvent(ctx, tx, actor, table, id, "unsubmit", key); err != nil {
				return err
			}
		}
		if err := s.ManagedEvent(ctx, tx, actor, table, id, "notify", key); err != nil {
			return err
		}
	}
	return s.Notices.RecordTx(ctx, tx, Notice{Key: key, Kind: kind, ExecutionMessage: receipt,
		Table: table, DocumentID: id, PhaseID: phase, Actor: actor, Recipients: ids})
}

type DocumentSubmitter interface {
	Execute(context.Context, pgx.Tx, map[string]any, int64, int64) (string, error)
	Reverse(context.Context, pgx.Tx, map[string]any, int64) error
}
type TemplateSubmitter struct{}

func (TemplateSubmitter) Execute(ctx context.Context, tx pgx.Tx, doc map[string]any, _ int64, actor int64) (string, error) {
	_, err := generateTemplateTx(ctx, tx, doc, actor)
	return GenerationMessage, err
}
func (TemplateSubmitter) Reverse(context.Context, pgx.Tx, map[string]any, int64) error {
	return conflict("模板不支持取消提交")
}

// GenericSubmitter runs a generic document's own submit program after approval: the
// program's failure keeps the approval and leaves a failed execution to retry.
type GenericSubmitter struct{ Runtime *Runtime }

func (g GenericSubmitter) Execute(ctx context.Context, tx pgx.Tx, doc map[string]any, _ int64, actor int64) (string, error) {
	table, id := textValue(doc["_table"]), intValue(doc["id"])
	if g.Runtime.Program == nil {
		return "", invalid("table", "提交程序未注册")
	}
	message, err := g.Runtime.Program(ctx, tx, table, id, actor, false)
	if err != nil {
		return "", err
	}
	err = writeDocument(ctx, tx, table, "{status}=2,modifierid=$2,modifieddate=now()", id, actor)
	return message, err
}
func (g GenericSubmitter) Reverse(ctx context.Context, tx pgx.Tx, doc map[string]any, actor int64) error {
	table, id := textValue(doc["_table"]), intValue(doc["id"])
	if g.Runtime.Program != nil {
		if _, err := g.Runtime.Program(ctx, tx, table, id, actor, true); err != nil {
			return err
		}
	}
	err := writeDocument(ctx, tx, table, "{status}=1,{au_state}=null,modifierid=$2,modifieddate=now()", id, actor)
	return err
}

func (s *Runtime) submitter(tx pgx.Tx, table string) DocumentSubmitter {
	if submitter := s.Submitters[table]; submitter != nil {
		return submitter
	}
	if genericDocument(boundRegistry(tx), table) {
		return GenericSubmitter{Runtime: s}
	}
	return nil
}

func (s *Runtime) executeBusiness(ctx context.Context, tx pgx.Tx, actor int64, table string, id, round int64, retry bool) error {
	submitter := s.submitter(tx, table)
	if submitter == nil {
		return invalid("table", "提交程序未注册")
	}
	var execution, attempt int64
	if _, err := tx.Exec(ctx, "insert into d_business_execution(round_id,state) values($1,'ready') on conflict do nothing", round); err != nil {
		return err
	}
	var state string
	err := tx.QueryRow(ctx, "select id,state,attempts from d_business_execution where round_id=$1 for update", round).Scan(&execution, &state, &attempt)
	if err != nil {
		return err
	}
	if state == "succeeded" || state == "reversed" {
		return conflict("提交程序已经执行，不能重复处理")
	}
	if retry && state != "failed" {
		return conflict("没有失败的提交程序可重试")
	}
	doc, err := document(ctx, tx, table, id, false)
	if err != nil {
		return err
	}
	doc["_table"] = table
	sub, err := tx.Begin(ctx)
	if err != nil {
		return err
	}
	// A registered submitter may maintain the lifecycle fields of its own locked document.
	permit := fmt.Sprintf("%s/%d", table, id)
	if _, err = sub.Exec(ctx, "select set_config('xhsky_state.workflow',$1,true)", permit); err != nil {
		return err
	}
	message, businessErr := submitter.Execute(ctx, sub, doc, execution, actor)
	if businessErr == nil {
		_, businessErr = sub.Exec(ctx, "select set_config('xhsky_state.workflow','',true)")
	}
	if businessErr == nil && s.ManagedEvent != nil {
		if err := s.ManagedEvent(ctx, sub, actor, table, id, "complete", fmt.Sprint(execution)); err != nil {
			if rollbackErr := sub.Rollback(ctx); rollbackErr != nil {
				return rollbackErr
			}
			return err
		}
	}
	if businessErr != nil {
		if err = sub.Rollback(ctx); err != nil {
			return err
		}
		state = "failed"
		message = businessErr.Error()
	} else {
		if err = sub.Commit(ctx); err != nil {
			return err
		}
		state = "succeeded"
	}
	_, err = tx.Exec(ctx, `update d_business_execution set state=$2,attempts=attempts+1,message=$3,version=version+1,modified_at=now() where id=$1`,
		execution, state, message)
	if err != nil {
		return err
	}
	err = writeDocument(ctx, tx, table, "{execution_id}=$2,{version}={version}+1,modifierid=$3,modifieddate=now()", id, execution, actor)
	if err != nil {
		return err
	}
	kind := "BUSINESS_SUBMITTED"
	if state == "failed" {
		kind = "BUSINESS_SUBMIT_FAILED"
	}
	return s.notice(ctx, tx, actor, table, id, round, intValue(doc["au_pi_id"]), kind, fmt.Sprint(attempt+1), message)
}
func (s *Runtime) documentCommand(ctx context.Context, tx pgx.Tx, actor int64, c Command) (Result, error) {
	doc, err := document(ctx, tx, c.Table, c.ID, true)
	if err != nil {
		return Result{}, err
	}
	if err = checkVersion(doc, c.Version); err != nil {
		return Result{}, err
	}
	var round int64
	if c.Action == "retry" || c.Action == "unsubmit" {
		err = tx.QueryRow(ctx, `select w.id from d_workflow_round w join d_business_execution e on e.round_id=w.id
 join xhsky_user u on u.id=$1 and u.sys_client_id=w.tenant_id where w.document_table=$2 and w.document_id=$3
 and w.round_no=$4 and e.id=$5`, actor, c.Table, c.ID, intValue(doc["round_no"]), intValue(doc["execution_id"])).Scan(&round)
		if err == pgx.ErrNoRows {
			return Result{}, conflict("没有可操作的提交结果")
		}
		if err != nil {
			return Result{}, err
		}
	}
	message := ""
	switch c.Action {
	case "retry":
		if textValue(doc["au_state"]) != "A" || intValue(doc["status"]) != 1 {
			return Result{}, conflict("只有审批通过但提交失败的单据可重试")
		}
		err = s.executeBusiness(ctx, tx, actor, c.Table, c.ID, round, true)
		message = "提交程序重试完成"
	case "withdraw":
		if intValue(doc["status"]) != 3 {
			return Result{}, conflict("仅待审批单据可撤回")
		}
		phase := intValue(doc["au_pi_id"])
		err = tx.QueryRow(ctx, `update d_workflow_round r set state='C' from au_phaseinstance i,xhsky_user u where i.id=$1 and i.round_id=r.id and r.state='W' and r.initiator_id=$2 and u.id=$2 and u.sys_client_id=r.tenant_id and r.document_table=$3 and r.document_id=$4 returning r.id`, phase, actor, c.Table, c.ID).Scan(&round)
		if err == pgx.ErrNoRows {
			return Result{}, conflict("仅发起人可撤回当前审批轮次")
		}
		if err == nil {
			_, err = tx.Exec(ctx, "update au_phaseinstance set state='C',version=version+1 where id=$1 and state='W'", phase)
		}
		if err == nil {
			err = syncDocument(ctx, tx, c.Table, c.ID, phase, actor, "C")
		}
		if err == nil {
			err = s.notice(ctx, tx, actor, c.Table, c.ID, round, phase, "WITHDRAW", "", "")
		}
		message = "已撤回待审批单据"
	case "unsubmit":
		if intValue(doc["status"]) != 2 {
			return Result{}, conflict("仅已提交单据可取消提交，不能撤回待审批单据")
		}
		doc["_table"] = c.Table
		if _, err = tx.Exec(ctx, "select set_config('xhsky_state.workflow',$1,true)", fmt.Sprintf("%s/%d", c.Table, c.ID)); err != nil {
			return Result{}, err
		}
		err = s.submitter(tx, c.Table).Reverse(ctx, tx, doc, actor)
		if err == nil {
			_, err = tx.Exec(ctx, "select set_config('xhsky_state.workflow','',true)")
		}
		if err == nil {
			_, err = tx.Exec(ctx, "update d_business_execution set state='reversed',version=version+1 where id=$1", intValue(doc["execution_id"]))
		}
		if err == nil {
			err = s.notice(ctx, tx, actor, c.Table, c.ID, round, intValue(doc["au_pi_id"]), "UNSUBMIT", "", "")
		}
		message = "已取消提交，审批历史已保留"
	case "void", "unvoid":
		if intValue(doc["status"]) != 1 {
			return Result{}, conflict("仅未提交单据可作废或恢复")
		}
		active := "N"
		message = "已作废"
		if c.Action == "unvoid" {
			active = "Y"
			message = "已恢复可用"
		}
		if textValue(doc["isactive"]) == active {
			return Result{}, conflict("单据可用状态已变更")
		}
		if textValue(doc["au_state"]) == "A" && intValue(doc["execution_id"]) > 0 {
			return Result{}, conflict("请先处理已通过审批的提交结果")
		}
		err = writeDocument(ctx, tx, c.Table, "{isactive}=$2", c.ID, active)
	}
	if err != nil {
		return Result{}, err
	}
	if c.Action != "retry" && c.Action != "withdraw" {
		err = writeDocument(ctx, tx, c.Table, "{version}={version}+1,modifierid=$2,modifieddate=now()", c.ID, actor)
		if err != nil {
			return Result{}, err
		}
	}
	return s.result(ctx, tx, actor, c.Table, c.ID, round, message)
}

// HandleTimeout executes the same transaction handler used by C's fenced worker.
func (s *Runtime) HandleTimeout(ctx context.Context, phase int64) (Result, error) {
	tx, err := security.BeginPolicy(ctx, s.DB, true)
	if err != nil {
		return Result{}, err
	}
	defer tx.Rollback(ctx)
	var actor int64
	if err = tx.QueryRow(ctx, `select r.initiator_id from d_workflow_round r
 join au_phaseinstance p on p.round_id=r.id where p.id=$1`, phase).Scan(&actor); err != nil {
		return Result{}, err
	}
	out, err := s.HandleTimeoutTx(ctx, tx, phase, actor)
	if err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}

// C owns scheduling and receipts. D rechecks the pinned phase, actor and document state.
func (s *Runtime) HandleTimeoutTx(ctx context.Context, tx pgx.Tx, phase, actor int64) (Result, error) {
	var out Result
	r, doc, p, err := lockedPhase(ctx, tx, phase)
	if err != nil {
		return out, err
	}
	subject, err := workflowTenantSubject(ctx, tx, actor)
	if err != nil {
		return out, err
	}
	if intValue(r["tenant_id"]) != subject.ClientID {
		return out, security.Deny("不能处理其他租户的审批超时任务")
	}
	if err = authorize(ctx, tx, actor, textValue(r["document_table"]), "S", intValue(r["document_id"])); err != nil {
		return out, err
	}
	deadline, err := time.Parse(time.RFC3339Nano, textValue(p["deadline"]))
	if err != nil {
		return out, err
	}
	if !s.Now().After(deadline) {
		return out, conflict("尚未到达超时时刻")
	}
	message := "待办已结束，超时任务无需处理"
	if textValue(p["state"]) == "W" && intValue(doc["status"]) == 3 && intValue(doc["au_pi_id"]) == phase {
		// The original run-as user may have moved to another tenant since submission.
		var ownsPhase bool
		if err := tx.QueryRow(ctx, "select exists(select from au_pi_user where au_pi_id=$1 and sys_client_id=$2)", phase, subject.ClientID).
			Scan(&ownsPhase); err != nil {
			return out, err
		}
		if !ownsPhase {
			return out, security.Deny("不能处理其他租户的审批超时任务")
		}
		h := p["definition"].(map[string]any)
		state, e := s.phaseAction(ctx, tx, actor, phase, h, "timeout")
		if e != nil {
			return out, e
		}
		if state == "W" {
			return Result{Message: "超时动作仍为待批，不改变投票"}, nil
		}
		message, err = s.finishPhase(ctx, tx, actor, r, doc, p, state)
		if err != nil {
			return out, err
		}
		if _, err = tx.Exec(ctx, `update au_phaseinstance set version=version+1,last_comments='Timeout',
 modifierid=$2,modifieddate=now() where id=$1`, phase, actor); err != nil {
			return out, err
		}
	}
	return s.result(ctx, tx, actor, textValue(r["document_table"]), intValue(doc["id"]), intValue(r["id"]), message)
}
