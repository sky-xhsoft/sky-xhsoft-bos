package system

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"regexp"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/security"
)

type RetryableError struct{ Message string }

func (e RetryableError) Error() string { return e.Message }

type UnknownError struct{ Message string }

func (e UnknownError) Error() string { return e.Message }

type Claim struct {
	CycleID        string
	Spec           HandlerSpec
	ID             int64
	QueueID        int64
	InstanceID     int64
	AttemptID      int64
	Fence          int64
	Attempts       int
	Handler        string
	HandlerVersion string
	Params         json.RawMessage
	Subject        Subject
	Deadline       *time.Time
}
type bufferedLog struct {
	mu    sync.Mutex
	items [][2]string
}

func (l *bufferedLog) Append(_ context.Context, level, message string) error {
	if level != "info" && level != "warn" && level != "error" {
		return problem(422, "日志级别无效")
	}
	message = redactLog(message)
	if len([]rune(message)) > 2000 {
		message = string([]rune(message)[:2000])
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.items = append(l.items, [2]string{level, message})
	return nil
}
func (s *Service) Claim(ctx context.Context, worker string) (*Claim, error) {
	return s.claim(ctx, worker, "")
}

// ClaimOperation scopes an explicit operation runner to its own queued job.
// Queue leases, fencing and the normal execution checks still apply.
func (s *Service) ClaimOperation(ctx context.Context, worker, operationID string) (*Claim, error) {
	if operationID == "" {
		return nil, problem(422, "操作ID不能为空")
	}
	return s.claim(ctx, worker, operationID)
}

func (s *Service) claim(ctx context.Context, worker, operationID string) (*Claim, error) {
	var c *Claim
	err := s.transact(ctx, func(tx pgx.Tx) error {
		var queue int64
		err := tx.QueryRow(ctx, `select q.id from xhsky_meta_state.sys_processqueue q join xhsky_meta_runtime.sys_processqueue cfg on cfg.id=q.id
 where (q.lease_until is null or q.lease_until<now())
 and (coalesce(cfg.svrs,'')='' or $1=any(regexp_split_to_array(cfg.svrs,'[,; ]+')))
 and (select r.next_attempt_at<=now() from xhsky_c_job_run r where r.queue_id=q.id
 and r.status in('queued','retry_wait','running') and ($2='' or r.params->>'operation_id'=$2)
 order by (r.status in('running','retry_wait')) desc,r.next_attempt_at,r.id limit 1)
 and exists(select 1 from xhsky_c_job_run r where r.queue_id=q.id and r.status in('queued','retry_wait','running') and ($2='' or r.params->>'operation_id'=$2))
 and ($2='' or not exists(select 1 from xhsky_c_job_run r where r.queue_id=q.id and r.status='running' and r.params->>'operation_id' is distinct from $2))
 and not exists(select 1 from xhsky_c_job_run r where r.queue_id=q.id and r.status='unknown')
 order by q.id for update of q skip locked limit 1`, s.WorkerTag, operationID).Scan(&queue)
		if err == pgx.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		c = &Claim{QueueID: queue}
		var status string
		var spec []byte
		err = tx.QueryRow(ctx, `select id,instance_id,handler_key,handler_version,params,tenant_id,org_id,actor_id,
 attempt_count,status,deadline_at,spec_snapshot,coalesce(cycle_id::text,'') from xhsky_c_job_run
 where queue_id=$1 and status in('queued','retry_wait','running') and ($2='' or params->>'operation_id'=$2)
 order by (status in('running','retry_wait')) desc,next_attempt_at,id for update limit 1`, queue, operationID).
			Scan(&c.ID, &c.InstanceID, &c.Handler, &c.HandlerVersion, &c.Params, &c.Subject.TenantID,
				&c.Subject.OrgID, &c.Subject.UserID, &c.Attempts, &status, &c.Deadline, &spec, &c.CycleID)
		if err != nil {
			return err
		}
		if err = json.Unmarshal(spec, &c.Spec); err != nil {
			return err
		}
		var due bool
		if err = tx.QueryRow(ctx, "select next_attempt_at<=now() from xhsky_c_job_run where id=$1", c.ID).Scan(&due); err != nil {
			return err
		}
		if !due {
			c = nil
			return nil
		}
		if status == "running" {
			_, e := s.resolve(c.Handler, c.HandlerVersion)
			target := "unknown"
			if e == nil && c.Spec.RetrySafe {
				target = "failed"
				if c.Attempts < c.Spec.MaxAttempts {
					target = "retry_wait"
				}
			}
			_, err = tx.Exec(ctx, `update xhsky_c_job_run set status=$2,message='原执行者租约过期',result=case when $2='retry_wait' then null else 1 end,
 finished_at=case when $2='retry_wait' then null else now() end,version=version+1 where id=$1`, c.ID, target)
			if err != nil {
				return err
			}
			_, err = tx.Exec(ctx, "update xhsky_c_job_attempt set status='lost',finished_at=now() where run_id=$1 and status='running'", c.ID)
			if err != nil {
				return err
			}
			_, err = tx.Exec(ctx, "update xhsky_meta_state.sys_processqueue set fence=fence+1,lease_owner=null,lease_until=null where id=$1", queue)
			if _, err = tx.Exec(ctx, `insert into xhsky_c_job_log(run_id,attempt_id,level,message)
 select $1,id,'error','原执行者租约过期' from xhsky_c_job_attempt where run_id=$1 order by attempt_no desc limit 1`, c.ID); err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, `update sys_process p set tot_count=coalesce(tot_count,0)+1
 from sys_pinstance i where i.id=$1 and p.id=i.sys_process_id`, c.InstanceID); err != nil {
				return err
			}
			if target != "retry_wait" {
				_, err = tx.Exec(ctx, "update sys_pinstance set state='M',result=1,errormsg='结果待核对',version=version+1 where id=$1", c.InstanceID)
			}
			c = nil
			return err
		}
		if c.Deadline != nil && time.Now().After(*c.Deadline) {
			_, err = tx.Exec(ctx, "update xhsky_c_job_run set status='cancelled',result=1,message='队列执行窗口截止',finished_at=now() where id=$1", c.ID)
			if err == nil {
				_, err = tx.Exec(ctx, "update sys_pinstance set state='M',result=1,errormsg='队列执行窗口截止',version=version+1 where id=$1", c.InstanceID)
			}
			c = nil
			return err
		}
		err = tx.QueryRow(ctx, `update xhsky_meta_state.sys_processqueue set fence=fence+1,lease_owner=$2,
 lease_until=now()+$3*interval '1 millisecond' where id=$1 returning fence`, queue, worker, s.Lease.Milliseconds()).Scan(&c.Fence)
		if err != nil {
			return err
		}
		c.Attempts++
		_, err = tx.Exec(ctx, `update xhsky_c_job_run set status='running',attempt_count=$2,fence=$3,
 started_at=coalesce(started_at,now()),version=version+1 where id=$1`, c.ID, c.Attempts, c.Fence)
		if err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `insert into xhsky_c_job_attempt(run_id,attempt_no,worker_id,fence,status)
 values($1,$2,$3,$4,'running') returning id`, c.ID, c.Attempts, worker, c.Fence).Scan(&c.AttemptID)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "update sys_pinstance set state='I',result=null,errormsg=null,version=version+1 where id=$1", c.InstanceID)
		return err
	})
	return c, err
}
func (s *Service) RunOnce(ctx context.Context, worker string) (bool, error) {
	claim, err := s.Claim(ctx, worker)
	if err != nil || claim == nil {
		return false, err
	}
	return true, s.Execute(ctx, worker, *claim)
}
func (s *Service) Execute(parent context.Context, worker string, c Claim) error {
	h, resolveErr := s.resolve(c.Handler, c.HandlerVersion)
	if resolveErr == nil && h.spec != c.Spec {
		resolveErr = problem(422, "处理器版本策略与运行快照不一致")
	}
	if resolveErr != nil {
		return s.finishFailure(parent, c, h, resolveErr, nil)
	}
	ctx, cancel := context.WithTimeout(parent, h.spec.Timeout)
	defer cancel()
	logs := &bufferedLog{}
	_ = logs.Append(ctx, "info", "任务开始")
	done := make(chan struct{})
	defer close(done)
	// Lease renewal never shares the business transaction or waits for its locks.
	go func() {
		tick := time.NewTicker(max(20*time.Millisecond, s.Lease/4))
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				return
			case <-tick.C:
				var stop bool
				e := s.DB.QueryRow(ctx, `select cancel_requested from xhsky_c_job_run where id=$1 and fence=$2 and status='running'`, c.ID, c.Fence).Scan(&stop)
				if e != nil || stop {
					cancel()
					return
				}
				tag, e := s.DB.Exec(ctx, `update xhsky_meta_state.sys_processqueue set lease_until=now()+$4*interval '1 millisecond'
 where id=$1 and fence=$2 and lease_owner=$3 and lease_until>now()`, c.QueueID, c.Fence, worker, s.Lease.Milliseconds())
				if e != nil || tag.RowsAffected() != 1 {
					cancel()
					return
				}
			}
		}
	}()
	tx, err := security.BeginPolicy(ctx, s.DB, h.spec.PolicyWrite)
	if err != nil {
		return s.finishFailure(parent, c, h, err, logs)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(parent)) }()
	err = s.authorizeExecution(ctx, tx, c)
	var result JobResult
	started := time.Now()
	if err == nil {
		func() {
			defer func() {
				if recover() != nil {
					err = errors.New("处理器异常")
				}
			}()
			rc := RunContext{Subject: c.Subject, RunID: fmt.Sprint(c.ID), AttemptID: fmt.Sprint(c.AttemptID),
				CycleID: c.CycleID, Fence: c.Fence, Params: c.Params, Logger: logs, Deadline: started.Add(h.spec.Timeout)}
			if rows, ok := h.handler.(resultJobHandler); ok && c.Handler == "list.import" {
				var separate bool
				separate, err = rows.IsResultJob(ctx, tx, rc)
				if err != nil {
					return
				}
				if separate {
					if err = tx.Commit(ctx); err != nil {
						return
					}
					result, err = rows.RunResultJob(ctx, rc, func(ctx context.Context, rowTx pgx.Tx) error {
						if err := s.authorizeExecution(ctx, rowTx, c); err != nil {
							return err
						}
						return checkResultJobFence(ctx, rowTx, c)
					})
					if ctx.Err() != nil {
						err = ctx.Err()
					}
					if err == nil {
						var finish pgx.Tx
						finish, err = security.BeginPolicy(ctx, s.DB, h.spec.PolicyWrite)
						if err == nil {
							tx = finish
						}
					}
					return
				}
			}
			result, err = h.handler.Run(ctx, tx, rc)
		}()
	}
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		_ = tx.Rollback(context.WithoutCancel(parent))
		return s.finishFailure(parent, c, h, err, logs)
	}
	if err = s.authorizeExecution(ctx, tx, c); err != nil {
		_ = tx.Rollback(context.WithoutCancel(parent))
		return s.finishFailure(parent, c, h, err, logs)
	}
	// Fence, lease, cancel flag and business writes are checked in the same final transaction.
	var valid bool
	err = tx.QueryRow(ctx, `select q.fence=$2 and q.lease_until>now() and r.fence=$2 and not r.cancel_requested
 from xhsky_meta_state.sys_processqueue q join xhsky_c_job_run r on r.id=$3 where q.id=$1 for update of q,r`, c.QueueID, c.Fence, c.ID).Scan(&valid)
	if err != nil || !valid {
		_ = tx.Rollback(context.WithoutCancel(parent))
		if err != nil {
			return err
		}
		return s.finishFailure(parent, c, h, context.Canceled, logs)
	}
	if err = s.finishTx(ctx, tx, c, "succeeded", result.Message, result, logs, started); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Only the registered list handler can opt a result operation into row transactions.
type resultJobHandler interface {
	IsResultJob(context.Context, pgx.Tx, RunContext) (bool, error)
	RunResultJob(context.Context, RunContext, func(context.Context, pgx.Tx) error) (JobResult, error)
}

func checkResultJobFence(ctx context.Context, tx pgx.Tx, c Claim) error {
	var valid bool
	err := tx.QueryRow(ctx, `select q.fence=$2 and q.lease_until>clock_timestamp() and r.fence=$2 and r.status='running' and not r.cancel_requested
 from xhsky_meta_state.sys_processqueue q join xhsky_c_job_run r on r.id=$3 where q.id=$1 for update of q,r`, c.QueueID, c.Fence, c.ID).Scan(&valid)
	if err != nil {
		return err
	}
	if !valid {
		return context.Canceled
	}
	return ctx.Err()
}
func (s *Service) finishFailure(parent context.Context, c Claim, h registered, cause error, logs *bufferedLog) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), 5*time.Second)
	defer cancel()
	return s.transact(ctx, func(tx pgx.Tx) error {
		var fence int64
		var validLease bool
		// Lease validity belongs to the database clock, including on a different worker node.
		if err := tx.QueryRow(ctx, `select fence,coalesce(lease_until>now(),false)
 from xhsky_meta_state.sys_processqueue where id=$1 for update`, c.QueueID).Scan(&fence, &validLease); err != nil {
			return err
		}
		if fence != c.Fence || !validLease {
			return problem(409, "旧worker的fence或租约已失效")
		}
		var stop bool
		if err := tx.QueryRow(ctx, "select cancel_requested from xhsky_c_job_run where id=$1 for update", c.ID).Scan(&stop); err != nil {
			return err
		}
		status := "failed"
		message := "任务执行失败"
		var transient RetryableError
		var unknown UnknownError
		switch {
		case errors.As(cause, &unknown):
			status = "unknown"
			message = "结果待核对"
		case stop || errors.Is(cause, context.Canceled):
			status = "cancelled"
			message = "任务已取消"
		case errors.Is(cause, context.DeadlineExceeded):
			status = "timed_out"
			message = "任务执行超时"
		case errors.As(cause, &transient) && h.spec.RetrySafe && c.Attempts < h.spec.MaxAttempts:
			status = "retry_wait"
			message = "等待失败重试"
		default:
			var e *Error
			if errors.As(cause, &e) {
				message = e.Message
			}
		}
		if logs == nil {
			logs = &bufferedLog{}
		}
		_ = logs.Append(ctx, "error", message)
		return s.finishTx(ctx, tx, c, status, message, JobResult{}, logs, time.Now())
	})
}
func (s *Service) finishTx(ctx context.Context, tx pgx.Tx, c Claim, status, message string, result JobResult, logs *bufferedLog, start time.Time) error {
	resultCode := 1
	if status == "succeeded" {
		resultCode = 0
	}
	var code any = resultCode
	state := "M"
	var finished any = time.Now()
	if status == "retry_wait" {
		code = nil
		state = "I"
		finished = nil
	}
	artifacts := result.ArtifactRefs
	if artifacts == nil {
		artifacts = []string{}
	}
	_, err := tx.Exec(ctx, `update xhsky_c_job_run set status=$2,result=$3,message=$4,receipt=$5,artifact_refs=$6,
 finished_at=$7,next_attempt_at=now()+$8*interval '1 millisecond',version=version+1 where id=$1 and fence=$9`,
		c.ID, status, code, message, result.Receipt, bodyJSON(artifacts), finished, s.RetryDelay.Milliseconds(), c.Fence)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "update xhsky_c_job_attempt set status=$2,message=$3,finished_at=now() where id=$1", c.AttemptID, status, message)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "update sys_pinstance set state=$2,result=$3,errormsg=$4,version=version+1,modifieddate=now() where id=$1",
		c.InstanceID, state, code, message)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `update sys_process p set tot_count=coalesce(tot_count,0)+1,
 tot_seconds=coalesce(tot_seconds,0)+greatest(0,floor(extract(epoch from now()-a.started_at)))
 from sys_pinstance i,xhsky_c_job_attempt a where i.id=$1 and p.id=i.sys_process_id and a.id=$2`, c.InstanceID, c.AttemptID)
	if err != nil {
		return err
	}
	if status == "succeeded" && logs != nil {
		_ = logs.Append(ctx, "info", message)
	}
	if logs != nil {
		logs.mu.Lock()
		defer logs.mu.Unlock()
		for _, item := range logs.items {
			if _, err = tx.Exec(ctx, "insert into xhsky_c_job_log(run_id,attempt_id,level,message) values($1,$2,$3,$4)", c.ID, c.AttemptID, item[0], item[1]); err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, `insert into sys_pinstance_log(sys_client_id,sys_org_id,sys_pinstance_id,p_date,p_msg,run_id,event_at)
 values($1,$2,$3,current_date,$4,$5,now())`, c.Subject.TenantID, c.Subject.OrgID, c.InstanceID, item[1], c.ID); err != nil {
				return err
			}
		}
	}
	_, err = tx.Exec(ctx, `update xhsky_meta_state.sys_processqueue set lease_owner=null,lease_until=null,lastmsg=$2,version=version+1 where id=$1`,
		c.QueueID, status+": "+message)
	return err
}
func (s *Service) RunWorker(ctx context.Context, worker string) error {
	poll, err := s.LoadWorkerSettings(ctx, worker)
	if err != nil {
		return err
	}
	var metadataVersion int64
	ticker := time.NewTicker(poll)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			var nextVersion int64
			if err := s.DB.QueryRow(ctx, "select coalesce(max(version),0) from xhsky_meta_published").Scan(&nextVersion); err != nil {
				return err
			}
			if nextVersion != metadataVersion {
				nextPoll, err := s.LoadWorkerSettings(ctx, worker)
				if err != nil {
					return err
				}
				ticker.Reset(nextPoll)
				metadataVersion = nextVersion
			}
			if err := s.Tick(ctx); err != nil && ctx.Err() == nil {
				log.Printf("scheduler cycle failed: %T", err)
			}
			if _, err := s.RunOnce(ctx, worker); err != nil && ctx.Err() == nil {
				log.Printf("worker attempt failed: %T", err)
			}
		}
	}
}

var logSecret = regexp.MustCompile(`(?i)(password|token|secret)=[^\s]+`)
var logPhone = regexp.MustCompile(`\+?[0-9]{7,20}`)

func redactLog(message string) string {
	return logPhone.ReplaceAllString(logSecret.ReplaceAllString(message, "$1=[redacted]"), "[redacted]")
}

func (s *Service) authorizeExecution(ctx context.Context, tx pgx.Tx, c Claim) error {
	h, err := s.resolve(c.Handler, c.HandlerVersion)
	if err != nil {
		return err
	}
	internal, err := s.authorizeDomain(ctx, tx, h.handler, c.Subject, c.QueueID, 0, c.ID, c.Params)
	if err != nil {
		return err
	}
	if !internal {
		if err = s.Auth.Authorize(ctx, tx, c.Subject, Resource{Table: "sys_pinstance", ID: c.InstanceID}, "M"); err != nil {
			return err
		}
	}
	var active bool
	var process int64
	err = tx.QueryRow(ctx, `select i.isactive='Y' and p.isactive='Y' and q.isactive='Y' and i.sys_user_id=$3 and i.sys_org_id=$4,p.id
 from sys_pinstance i join xhsky_meta_runtime.sys_process p on p.id=i.sys_process_id join xhsky_meta_runtime.sys_processqueue q on q.id=i.sys_processqueue_id
 where i.id=$1 and i.sys_client_id=$2`, c.InstanceID, c.Subject.TenantID, c.Subject.UserID, c.Subject.OrgID).Scan(&active, &process)
	if err != nil {
		return err
	}
	if !active {
		return problem(403, "执行权限或任务可用性已失效")
	}
	if internal {
		return nil
	}
	for _, resource := range []Resource{{Table: "sys_process", ID: process}, {Table: "sys_processqueue", ID: c.QueueID}} {
		if err = s.Auth.Authorize(ctx, tx, c.Subject, resource, "Q"); err != nil {
			return err
		}
	}
	return nil
}
