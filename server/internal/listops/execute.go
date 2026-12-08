package listops

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"time"
	"xh-sky/server/internal/formrules"
	"xh-sky/server/internal/security"
)

func (e *Engine) Execute(ctx context.Context, id string, request ExecuteRequest) (Outcome, error) {
	return e.execute(ctx, id, request, resultRun{})
}

type resultRun struct {
	id    string
	guard func(context.Context, pgx.Tx) error
}

func (e *Engine) ExecuteResultJob(ctx context.Context, id string, request ExecuteRequest, runID string, guard func(context.Context,
	pgx.Tx) error) (Outcome, error) {
	if runID == "" || guard == nil {
		return Outcome{}, Reject(500, "后台任务缺少运行凭据")
	}
	return e.execute(ctx, id, request, resultRun{runID, guard})
}

func (e *Engine) execute(ctx context.Context, id string, request ExecuteRequest, run resultRun) (Outcome, error) {
	if err := retryKey(request); err != nil {
		return Outcome{}, err
	}
	p, err := e.LoadPlan(ctx, id)
	if err != nil {
		return Outcome{}, err
	}
	if err = e.checkPlan(ctx, p); err != nil {
		return Outcome{}, err
	}
	if p.Kind != "result" {
		request.AutoBackground = false
	}
	if run.id != "" && p.Kind != "result" {
		return Outcome{}, Reject(409, "后台任务的操作类型已变化")
	}
	if p.Kind == "result" && run.id == "" {
		previous, err := e.replayResult(ctx, p, request)
		if err != nil {
			return Outcome{}, err
		}
		if previous != nil {
			return *previous, nil
		}
	}
	batch, err := mutations(p, request)
	if err != nil {
		return Outcome{}, err
	}
	for _, row := range p.Rows {
		if row.Error != "" && !request.SkipInvalid {
			return Outcome{}, Reject(422, "存在校验错误，请显式选择仅导入通过校验的行")
		}
	}
	if p.Strategy == "atomic" {
		for _, row := range p.Rows {
			if row.Error != "" {
				return Outcome{}, Reject(422, "整批事务须先修正全部校验错误")
			}
		}
	}
	var only map[int]bool
	if request.RetryFailed {
		if only, err = e.retryTargets(ctx, p, request); err != nil {
			return Outcome{}, err
		}
	} else if len(request.Indexes) > 0 {
		return Outcome{}, Reject(422, "只有重试失败记录时才能指定行")
	}
	if request.IncludeDetails && !perRowCopy(p) {
		if err = e.checkDetails(ctx, p); err != nil {
			return Outcome{}, err
		}
	}
	pending := len(p.Rows)
	if only != nil {
		pending = len(only)
	}
	queue := request.Background && (p.Kind == "result" || pending > 100)
	if request.AutoBackground && p.Kind == "result" {
		queue = pending > 100 && p.Strategy != "atomic"
	}
	if run.id == "" && queue {
		if p.Strategy == "atomic" && p.Kind != "result" {
			return Outcome{}, Reject(422, "整批事务请同步执行；大文件使用逐行处理")
		}
		if e.Jobs == nil {
			return Outcome{}, Reject(503, "后台任务服务未注册")
		}
		tx, ok := e.DB.(pgx.Tx)
		if !ok {
			return Outcome{}, Reject(500, "后台入队需要业务事务")
		}
		if p.Kind == "result" {
			// Serialize with synchronous writers even for callers without the HTTP
			// policy transaction. A winner may have committed after our first read.
			if _, err := e.lockOperation(ctx, tx, p); err != nil {
				return Outcome{}, err
			}
			previous, err := e.replayResult(ctx, p, request)
			if err != nil {
				return Outcome{}, err
			}
			if previous != nil {
				return *previous, nil
			}
		}
		// Plan E defines background result execution as per-row. Persist the
		// effective strategy with the queue entry so status and retries agree.
		_, err = tx.Exec(ctx, `update a_list_operation set state='queued',
 payload=case when kind='result' and payload->>'strategy'='atomic'
 then jsonb_set(payload,'{strategy}','"per-row"') else payload end
 where id=$1 and actor_id=$2 and (kind='result' or state in ('prepared','partial','failed'))`, id, e.Actor)
		if err != nil {
			return Outcome{}, err
		}
		if p.Kind != "result" {
			request.Background = false
		}
		job, err := e.Jobs.Enqueue(ctx, tx, e.Actor, p.ID, request)
		if err != nil {
			return Outcome{}, err
		}
		out := Outcome{OperationID: id, State: job.State, RunID: job.RunID, Found: len(p.Rows), Rows: []RowResult{}}
		if p.Kind == "result" && p.Strategy == "atomic" {
			out.Message = "结果集后台任务按行提交"
		}
		if p.Kind == "result" {
			_, err = tx.Exec(ctx, `insert into a_list_attempt(operation_id,request_key,payload_hash,result) values($1,$2,$3,$4)`, p.ID, request.Key,
				attemptHash(p, request), encode(out))
		}
		return out, err
	}
	return e.executeRows(ctx, p, request, batch, only, run)
}
func (e *Engine) replayResult(ctx context.Context, p Plan, request ExecuteRequest) (*Outcome, error) {
	previous, err := readAttempt(ctx, e.DB, p, request)
	if p.State != "prepared" && e.Jobs != nil && (previous == nil || previous.RunID == "") {
		legacy, lookupErr := e.Jobs.LegacyResult(ctx, e.Actor, p.ID, request)
		if lookupErr != nil {
			return nil, lookupErr
		}
		if legacy != nil {
			legacy.Found = len(p.Rows)
			return legacy, nil
		}
	}
	if err != nil && err != pgx.ErrNoRows {
		return nil, err
	}
	if previous != nil {
		if previous.RunID != "" {
			status, err := e.Jobs.Status(ctx, e.Actor, p.ID, previous.RunID)
			if err != nil {
				return nil, err
			}
			if status.State != "succeeded" {
				previous.State, previous.Message = status.State, status.Message
			}
		}
		return previous, nil
	}
	return nil, nil
}

func (e *Engine) lockOperation(ctx context.Context, tx pgx.Tx, p Plan) ([]RowResult, error) {
	var raw []byte
	var expires time.Time
	err := tx.QueryRow(ctx, `select results,expires_at from a_list_operation where id=$1 and actor_id=$2 for update`, p.ID, e.Actor).Scan(&raw, &expires)
	if err != nil {
		return nil, err
	}
	if time.Now().After(expires) {
		return nil, Reject(409, "操作计划已过期")
	}
	rows := []RowResult{}
	err = decodeJSON(raw, &rows)
	return rows, err
}

// An omitted execution mode has its own stable identity even when a retry's
// remaining row count changes after it completes.
func attemptHash(p Plan, request ExecuteRequest) string {
	if p.Kind != "result" {
		return Digest(request)
	}
	return Digest(struct {
		ExecuteRequest
		Automatic bool `json:"automatic"`
	}{request, request.AutoBackground})
}

func readAttempt(ctx context.Context, db security.DB, p Plan, request ExecuteRequest) (*Outcome, error) {
	var hash string
	var raw []byte
	err := db.QueryRow(ctx, "select payload_hash,result from a_list_attempt where operation_id=$1 and request_key=$2",
		p.ID, request.Key).Scan(&hash, &raw)
	if err != nil {
		return nil, err
	}
	// Earlier result attempts hashed the request with an omitted background flag decoded as false.
	if hash != attemptHash(p, request) && hash != Digest(request) {
		return nil, Reject(409, "相同请求标识不能用于不同输入")
	}
	var out Outcome
	err = decodeJSON(raw, &out)
	return &out, err
}

func priorAttempt(ctx context.Context, tx pgx.Tx, p Plan, request ExecuteRequest, run resultRun) (*Outcome, error) {
	out, err := readAttempt(ctx, tx, p, request)
	if err == pgx.ErrNoRows {
		_, err = tx.Exec(ctx, "insert into a_list_attempt(operation_id,request_key,payload_hash,result) values($1,$2,$3,$4)",
			p.ID, request.Key, attemptHash(p, request), encode(Outcome{OperationID: p.ID, State: "running", RunID: run.id}))
		return nil, err
	}
	if err == nil && run.id != "" && out.RunID != "" && run.id != out.RunID {
		return nil, Reject(409, "请求标识已绑定其他运行")
	}
	if err == nil && out.RunID == run.id && (out.State == "running" || out.State == "queued") {
		return nil, nil
	}
	return out, err
}
func persistAttempt(ctx context.Context, tx pgx.Tx, p Plan, request ExecuteRequest, out Outcome) error {
	_, err := tx.Exec(ctx, `insert into a_list_attempt(operation_id,request_key,payload_hash,result) values($1,$2,$3,$4)
 on conflict(operation_id,request_key) do update set result=excluded.result`, p.ID, request.Key, attemptHash(p, request), encode(out))
	return err
}

// applyRow checks the frozen membership and version before deciding whether to
// write or report an unchanged row. Both transaction strategies use the same check.
func (e *Engine) applyRow(ctx context.Context, tx pgx.Tx, p Plan, row PlanRow, mutation Mutation) (RowResult, error) {
	if row.Error != "" {
		return RowResult{Index: row.Index, Action: "skipped", Error: row.Error}, nil
	}
	ctx = e.Kernel.WithTx(ctx, tx)
	if err := e.checkPlan(ctx, p); err != nil {
		return rowFailure(row, err), err
	}
	if _, err := e.require(ctx, p.Table, expectedAction(p, row)); err != nil {
		return rowFailure(row, err), err
	}
	if err := e.recheckMember(ctx, p, row); err != nil {
		return rowFailure(row, err), err
	}
	if perRowCopy(p) {
		if err := e.validateMultiCopyRow(ctx, p, row, mutation); err != nil {
			return rowFailure(row, err), err
		}
	}
	if row.Unchanged {
		if err := e.Kernel.Validate(ctx, tx, p.Table, mutation); err != nil {
			return rowFailure(row, err), err
		}
		return RowResult{Index: row.Index, ID: row.Record.ID, Action: "skipped", Error: UnchangedMessage}, nil
	}
	id, err := e.Kernel.Write(ctx, tx, p.Table, mutation)
	if err != nil {
		return rowFailure(row, err), err
	}
	return RowResult{Index: row.Index, ID: id, Action: row.Action, Success: true}, nil
}

// executeRows runs the per-row plan; only (when not nil) limits it to the rows being retried.
func (e *Engine) executeRows(ctx context.Context, p Plan, request ExecuteRequest, batch []Mutation, only map[int]bool, run resultRun) (Outcome, error) {
	if p.Strategy == "atomic" {
		return e.executeAtomic(ctx, p, request, batch)
	}
	for i, row := range p.Rows {
		if only != nil && !only[row.Index] {
			continue
		}
		if err := ctx.Err(); err != nil {
			if run.id == "" {
				_, _ = e.DB.Exec(context.WithoutCancel(ctx), "update a_list_operation set state='partial' where id=$1", p.ID)
			}
			return Outcome{}, err
		}
		prior, err := e.executeRow(ctx, p, request, run, row, batch[i])
		if err != nil {
			return Outcome{}, err
		}
		if prior != nil {
			return *prior, nil
		}
	}
	tx, err := security.BeginPolicy(ctx, e.DB, true)
	if err != nil {
		return Outcome{}, err
	}
	defer tx.Rollback(ctx)
	results, err := e.lockOperation(ctx, tx, p)
	if err != nil {
		return Outcome{}, err
	}
	prior, err := priorAttempt(ctx, tx, p, request, run)
	if err != nil {
		return Outcome{}, err
	}
	if prior != nil {
		return *prior, nil
	}
	out := summarize(p, results, "succeeded", false)
	if out.Failed > 0 || out.Skipped > out.Unchanged || len(results) < len(p.Rows) {
		out.State = "partial"
	}
	if out.Succeeded == 0 && len(p.Rows) > out.Unchanged {
		out.State = "failed"
	}
	// A result-set run that left failures keeps its plan for RetryWindow so the failed rows can
	// be retried from the completion message; each retried row is still rechecked (version, scope, rights).
	extend := p.Kind == "result" && out.Failed > 0
	if _, err = tx.Exec(ctx, `update a_list_operation set state=$2,
 expires_at=case when $3 then greatest(expires_at,now()+$4::interval) else expires_at end where id=$1`,
		p.ID, out.State, extend, RetryWindow); err != nil {
		return out, err
	}
	if run.guard != nil {
		if err = run.guard(ctx, tx); err != nil {
			return out, err
		}
		out.RunID = run.id
	}
	if err = persistAttempt(ctx, tx, p, request, out); err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}
func (e *Engine) executeRow(ctx context.Context, p Plan, request ExecuteRequest, run resultRun, row PlanRow, mutation Mutation) (*Outcome, error) {
	tx, err := security.BeginPolicy(ctx, e.DB, true)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	results, err := e.lockOperation(ctx, tx, p)
	if err != nil {
		return nil, err
	}
	prior, err := priorAttempt(ctx, tx, p, request, run)
	if err != nil {
		return nil, err
	}
	if prior != nil {
		return prior, nil
	}
	completed := false
	for _, result := range results {
		if result.Index == row.Index && result.Success {
			completed = true
			break
		}
	}
	if completed {
		return nil, nil
	}
	_, err = tx.Exec(ctx, "savepoint a_row")
	if err != nil {
		return nil, err
	}
	if _, err = formrules.TrackReferences(ctx, tx); err != nil {
		return nil, err
	}
	outcome, rowErr := e.applyRow(ctx, tx, p, row, mutation)
	if rowErr == nil {
		rowErr = e.finishWrites(ctx, tx)
		if rowErr != nil {
			if formrules.AsViolation(rowErr) == nil {
				return nil, rowErr
			}
			outcome = rowFailure(row, rowErr)
		}
	}
	if rowErr != nil {
		if _, err = tx.Exec(ctx, "rollback to savepoint a_row"); err != nil {
			return nil, err
		}
	}
	next := []RowResult{}
	for _, old := range results {
		if old.Index != row.Index {
			next = append(next, old)
		}
	}
	next = append(next, outcome)
	if _, err = tx.Exec(ctx, "update a_list_operation set results=$2,state='running' where id=$1", p.ID, encode(next)); err != nil {
		return nil, err
	}
	if run.guard != nil {
		progress := summarize(p, next, "running", false)
		progress.RunID = run.id
		if err = persistAttempt(ctx, tx, p, request, progress); err == nil {
			err = run.guard(ctx, tx)
		}
		if err != nil {
			return nil, err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return nil, nil
}

func (e *Engine) executeAtomic(ctx context.Context, p Plan, request ExecuteRequest, batch []Mutation) (Outcome, error) {
	tx, err := security.BeginPolicy(ctx, e.DB, true)
	if err != nil {
		return Outcome{}, err
	}
	defer tx.Rollback(ctx)
	previous, err := e.lockOperation(ctx, tx, p)
	if err != nil {
		return Outcome{}, err
	}
	prior, err := priorAttempt(ctx, tx, p, request, resultRun{})
	if err != nil {
		return Outcome{}, err
	}
	if prior != nil {
		return *prior, nil
	}
	if len(previous) > 0 {
		success := 0
		for _, row := range previous {
			if row.Success || row.Error == UnchangedMessage {
				success++
			}
		}
		if success == len(p.Rows) {
			out := summarize(p, previous, "succeeded", false)
			if err = persistAttempt(ctx, tx, p, request, out); err != nil {
				return out, err
			}
			return out, tx.Commit(ctx)
		}
	}
	if _, err = tx.Exec(ctx, "savepoint a_batch"); err != nil {
		return Outcome{}, err
	}
	if _, err = formrules.TrackReferences(ctx, tx); err != nil {
		return Outcome{}, err
	}
	results := []RowResult{}
	failed := false
	for i, row := range p.Rows {
		outcome, err := e.applyRow(ctx, tx, p, row, batch[i])
		results = append(results, outcome)
		if err != nil {
			failed = true
			break
		}
	}
	if !failed && len(results) > 0 {
		if err = e.finishWrites(ctx, tx); err != nil {
			v := formrules.AsViolation(err)
			if v == nil {
				return Outcome{}, err
			}
			failed = true
			index := 0
			for i, row := range results {
				if v.Form == p.Table && row.ID == fmt.Sprint(v.RowID) {
					index = i
					break
				}
			}
			results[index] = rowFailure(p.Rows[index], err)
		}
	}
	state := "succeeded"
	if failed {
		if _, err = tx.Exec(ctx, "rollback to savepoint a_batch"); err != nil {
			return Outcome{}, err
		}
		state = "failed"
		for i := range results {
			if results[i].Success {
				results[i].Success = false
				results[i].ID = ""
				results[i].Error = "整批事务已回滚"
			}
		}
		for len(results) < len(p.Rows) {
			row := p.Rows[len(results)]
			results = append(results, RowResult{Index: row.Index, Action: "skipped", Error: "整批事务未提交"})
		}
	}
	out := summarize(p, results, state, failed)
	if _, err = tx.Exec(ctx, "update a_list_operation set results=$2,state=$3 where id=$1", p.ID, encode(results), state); err != nil {
		return out, err
	}
	if err = persistAttempt(ctx, tx, p, request, out); err != nil {
		return out, err
	}
	if err = tx.Commit(ctx); err != nil {
		return out, fmt.Errorf("commit operation: %w", err)
	}
	return out, nil
}

func (e *Engine) finishWrites(ctx context.Context, tx pgx.Tx) error {
	if err := formrules.CheckChangedReferences(ctx, tx, e.Actor); err != nil {
		return err
	}
	return formrules.FlushSaves(ctx, tx)
}
