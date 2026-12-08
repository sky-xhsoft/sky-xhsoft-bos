package app

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"net/http"
	"time"
	"xh-sky/server/internal/listops"
	"xh-sky/server/internal/security"
	"xh-sky/server/internal/system"
	"xh-sky/server/internal/workflow"
)

type applicationJobs struct{ app *App }
type localJob func(context.Context, pgx.Tx, system.RunContext) (system.JobResult, error)

func (f localJob) Run(ctx context.Context, tx pgx.Tx, rc system.RunContext) (system.JobResult, error) {
	return f(ctx, tx, rc)
}
func (a *App) registerJobs() {
	if err := a.System.RegisterLocal(system.HandlerSpec{Key: "form.time_rules", PolicyWrite: true, Version: "1", Timeout: time.Minute, RetrySafe: true, MaxAttempts: 3}, timeRuleHandler{localJob(a.timeRuleJob)}); err != nil {
		panic(err)
	}
	if err := a.System.RegisterLocal(system.HandlerSpec{Key: "files.cleanup", Version: "1", PolicyWrite: true,
		Timeout: 30 * time.Second, RetrySafe: true, MaxAttempts: 1}, localJob(a.cleanupImageJob)); err != nil {
		panic(err)
	}
	if err := a.System.RegisterLocal(system.HandlerSpec{Key: reportHandler, Version: "1",
		Timeout: time.Minute, RetrySafe: true, MaxAttempts: 2}, reportJob{a}); err != nil {
		panic(err)
	}
	jobs := applicationJobs{a}
	a.Workflow.Tasks = jobs
	a.Workflow.Notices = jobs
	specs := []struct {
		key     string
		timeout time.Duration
		run     localJob
	}{
		{"workflow.timeout", 30 * time.Second, jobs.timeout},
		{"list.import", 5 * time.Minute, jobs.importRows},
	}
	if err := a.System.RegisterLocal(system.HandlerSpec{Key: "sms.report", Version: "1", Timeout: time.Minute, RetrySafe: true, MaxAttempts: 1}, smsJob{jobs.smsReport, jobs}); err != nil {
		panic(err)
	}
	for _, h := range specs {
		if err := a.System.RegisterLocal(system.HandlerSpec{PolicyWrite: h.key == "list.import", Key: h.key, Version: "1",
			Timeout: h.timeout, RetrySafe: true, MaxAttempts: 1}, domainJob{localJob: h.run, jobs: jobs, key: h.key}); err != nil {
			panic(err)
		}
	}
}
func taskSubject(ctx context.Context, tx pgx.Tx, actor int64) (system.Subject, error) {
	s, err := security.LoadSubject(ctx, tx, actor)
	return system.Subject{UserID: s.UserID, TenantID: s.ClientID, OrgID: s.OrgID}, err
}
func (j applicationJobs) EnqueueTx(ctx context.Context, tx pgx.Tx, task workflow.TimeoutTask) error {
	sub, err := taskSubject(ctx, tx, task.RunAs)
	if err != nil {
		return err
	}
	params, _ := json.Marshal(map[string]any{"phase_id": task.PhaseID})
	_, err = j.app.System.EnqueueTx(ctx, tx, system.EnqueueRequest{Subject: sub, QueueID: 120280, HandlerKey: "workflow.timeout", HandlerVersion: "1",
		Params: params, IdempotencyKey: fmt.Sprintf("workflow.timeout:%d", task.PhaseID), NotBefore: task.Deadline.Add(time.Microsecond)})
	return err
}
func (j applicationJobs) timeout(ctx context.Context, tx pgx.Tx, rc system.RunContext) (system.JobResult, error) {
	var params struct {
		Phase int64 `json:"phase_id"`
	}
	if err := json.Unmarshal(rc.Params, &params); err != nil {
		return system.JobResult{}, err
	}
	out, err := j.app.Workflow.HandleTimeoutTx(ctx, tx, params.Phase, rc.Subject.UserID)
	receipt, _ := json.Marshal(out)
	return system.JobResult{Message: out.Message, Receipt: receipt}, err
}
func (j applicationJobs) RecordTx(ctx context.Context, tx pgx.Tx, notice workflow.Notice) error {
	sub, err := taskSubject(ctx, tx, notice.Actor)
	if err != nil {
		return err
	}
	return j.app.System.RecordNotificationTx(ctx, tx, sub, system.Notification{Key: notice.Key, Kind: notice.Kind, Table: notice.Table,
		DocumentID: notice.DocumentID, PhaseID: notice.PhaseID, Recipients: notice.Recipients, ExecutionMessage: notice.ExecutionMessage})
}
func (j applicationJobs) Enqueue(ctx context.Context, tx pgx.Tx, actor int64, id string, request listops.ExecuteRequest) (listops.JobStatus, error) {
	sub, err := taskSubject(ctx, tx, actor)
	if err != nil {
		return listops.JobStatus{}, err
	}
	r, _ := http.NewRequestWithContext(ctx, "POST", "/api/a/operations/"+id+"/execute", nil)
	source, err := j.app.objectRequestJSON(r, tx)
	if err != nil {
		return listops.JobStatus{}, err
	}
	input := map[string]any{"operation_id": id, "request": request, "object_request": json.RawMessage(source)}
	if request.AutoBackground {
		input["automatic"] = true
	}
	params, _ := json.Marshal(input)
	run, err := j.app.System.EnqueueTx(ctx, tx, system.EnqueueRequest{Subject: sub, QueueID: 120281, HandlerKey: "list.import", HandlerVersion: "1",
		Params:         params,
		IdempotencyKey: "list.import:" + id + ":" + request.Key})
	return listops.JobStatus{RunID: run.RunID, State: run.Status}, err
}
func (j applicationJobs) importRows(ctx context.Context, tx pgx.Tx, rc system.RunContext) (system.JobResult, error) {
	return j.executeListJob(ctx, tx, rc, nil)
}

func (j applicationJobs) executeListJob(ctx context.Context, tx pgx.Tx, rc system.RunContext, guard func(context.Context,
	pgx.Tx) error) (system.JobResult, error) {
	var params struct {
		ID        string                 `json:"operation_id"`
		Request   listops.ExecuteRequest `json:"request"`
		Automatic bool                   `json:"automatic"`
		Source    *objectRequest         `json:"object_request"`
	}
	if err := json.Unmarshal(rc.Params, &params); err != nil {
		return system.JobResult{}, err
	}
	ctx = context.WithValue(ctx, userKey, identity{ID: rc.Subject.UserID})
	if tx != nil {
		ctx = system.WithTx(context.WithValue(ctx, transactionKey{}, tx), tx)
	}
	if params.Source != nil {
		ctx = context.WithValue(ctx, objectRequestKey{}, params.Source)
	}
	r, _ := http.NewRequestWithContext(ctx, "POST", "http://localhost/api/a/worker", nil)
	engine := j.app.listopsEngine(r)
	var out listops.Outcome
	var err error
	if guard != nil {
		params.Request.AutoBackground = params.Automatic
		params.Request.Background = !params.Automatic
		out, err = engine.ExecuteResultJob(ctx, params.ID, params.Request, rc.RunID, guard)
	} else {
		out, err = engine.Execute(ctx, params.ID, params.Request)
	}
	receipt, _ := json.Marshal(out)
	message := fmt.Sprintf("导入完成：成功%d，失败%d", out.Succeeded, out.Failed)
	if err != nil {
		return system.JobResult{Message: message, Receipt: receipt}, err
	}
	// The finished run is the operator's message (消息 → 后台任务): counts and where to retry.
	if plan, planErr := engine.LoadPlan(ctx, params.ID); planErr == nil {
		label := plan.Table
		if schema, describeErr := engine.Kernel.Describe(ctx, plan.Table, "Q"); describeErr == nil && schema.Label != "" {
			label = schema.Label
		}
		message = listops.CompletionMessage(plan, label, out)
		receipt, _ = json.Marshal(struct {
			listops.Outcome
			Table string `json:"table"`
			Kind  string `json:"kind"`
			Entry string `json:"entry"`
		}{out, plan.Table, plan.Kind, "/api/a/operations/" + params.ID})
	}
	return system.JobResult{Message: message, Receipt: receipt}, nil
}

type domainJob struct {
	localJob
	jobs applicationJobs
	key  string
}

func (h domainJob) IsResultJob(ctx context.Context, tx pgx.Tx, rc system.RunContext) (bool, error) {
	var result bool
	err := tx.QueryRow(ctx, `select exists(select 1 from a_list_operation where id=($1::jsonb->>'operation_id') and actor_id=$2 and kind='result')`,
		rc.Params, rc.Subject.UserID).Scan(&result)
	return result, err
}

func (h domainJob) RunResultJob(ctx context.Context, rc system.RunContext, guard func(context.Context, pgx.Tx) error) (system.JobResult, error) {
	return h.jobs.executeListJob(ctx, nil, rc, guard)
}

func (h domainJob) QueueID() int64 {
	switch h.key {
	case "workflow.timeout":
		return 120280

	}
	return 120281
}
func (h domainJob) AuthorizeJob(ctx context.Context, tx pgx.Tx, sub system.Subject, params json.RawMessage) error {
	if h.key == "workflow.timeout" {
		var input struct {
			Phase int64 `json:"phase_id"`
		}
		if err := json.Unmarshal(params, &input); err != nil {
			return err
		}
		var table string
		var id int64
		if err := tx.QueryRow(ctx, `select r.document_table,r.document_id from d_workflow_round r
 join au_phaseinstance p on p.round_id=r.id where p.id=$1`, input.Phase).Scan(&table, &id); err != nil {
			return err
		}
		d, err := (security.Service{DB: tx}).Authorize(ctx, security.Subject{UserID: sub.UserID}, security.Resource{Table: table, ObjectID: &id}, security.Post)
		if err != nil {
			return err
		}
		if !d.Allowed {
			return security.Deny(d.Reason)
		}
		return nil
	}
	var input struct {
		ID string `json:"operation_id"`
	}
	if err := json.Unmarshal(params, &input); err != nil {
		return err
	}
	ctx = system.WithTx(context.WithValue(context.WithValue(ctx, transactionKey{}, tx), userKey, identity{ID: sub.UserID}), tx)
	r, _ := http.NewRequestWithContext(ctx, "POST", "http://localhost/api/a/worker", nil)
	engine := h.jobs.app.listopsEngine(r)
	var resultTable string
	err := tx.QueryRow(ctx, `select table_name from a_list_operation where id=$1 and actor_id=$2 and kind='result' and expires_at>now()`,
		input.ID, sub.UserID).Scan(&resultTable)
	if err == nil {
		for _, action := range []string{"Q", "M"} {
			if err := h.jobs.app.allow(r, resultTable, action); err != nil {
				return err
			}
		}
		return nil
	}
	if err != pgx.ErrNoRows {
		return err
	}
	plan, err := engine.LoadPlan(ctx, input.ID)
	if err != nil {
		return err
	}
	actions := map[string]bool{}
	for _, row := range plan.Rows {
		action := "M"
		if plan.Kind == "copy" || row.Action == "create" {
			action = "A"
		}
		actions[action] = true
	}
	for action := range actions {
		if _, err = engine.Kernel.Describe(ctx, plan.Table, action); err != nil {
			return err
		}
	}
	return nil
}

func (j applicationJobs) Status(ctx context.Context, actor int64, id, runID string) (listops.JobStatus, error) {
	sub, err := j.app.System.ResolveSubject(ctx, actor)
	if err != nil {
		return listops.JobStatus{}, err
	}
	if runID != "" {
		var out listops.JobStatus
		err = j.app.db(ctx).QueryRow(ctx, `select id::text,status,coalesce(message,'') from xhsky_c_job_run
where id=$1 and tenant_id=$2 and org_id=$3 and actor_id=$4 and handler_key='list.import' and params->>'operation_id'=$5`,
			runID, sub.TenantID, sub.OrgID, sub.UserID, id).Scan(&out.RunID, &out.State, &out.Message)
		return out, err
	}
	params, _ := json.Marshal(map[string]any{"operation_id": id})
	out, err := j.app.System.LatestOwnRun(ctx, sub, "list.import", params)
	return listops.JobStatus{State: out.State, Message: out.Message}, err
}

// Jobs queued before request-key reservations stored a synchronous worker payload.
// Read their exact request and receipt so a rolling upgrade cannot start them twice.
func (j applicationJobs) LegacyResult(ctx context.Context, actor int64, id string, request listops.ExecuteRequest) (*listops.Outcome, error) {
	var stored, receipt []byte
	var out listops.Outcome
	var state string
	err := j.app.db(ctx).QueryRow(ctx, `select id::text,status,coalesce(message,''),params->'request',receipt
from xhsky_c_job_run where actor_id=$1 and request_key=$2 and handler_key='list.import' and params->>'operation_id'=$3
and params->'request'->>'background'='false' and not (params ? 'automatic')
and exists(select 1 from xhsky_user u where u.id=$1 and u.isactive
and coalesce(u.sys_org_id,0)=org_id and coalesce(u.sys_client_id,0)=tenant_id)`,
		actor, "list.import:"+id+":"+request.Key, id).Scan(&out.RunID, &state, &out.Message, &stored, &receipt)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var original listops.ExecuteRequest
	if err = json.Unmarshal(stored, &original); err != nil {
		return nil, err
	}
	original.Background = true
	if request.AutoBackground || listops.Digest(original) != listops.Digest(request) {
		return nil, listops.Reject(409, "相同请求标识不能用于不同输入")
	}
	out.OperationID, out.State, out.Rows = id, state, []listops.RowResult{}
	if state == "succeeded" && len(receipt) > 0 {
		if err = json.Unmarshal(receipt, &out); err != nil {
			return nil, err
		}
	}
	return &out, nil
}
