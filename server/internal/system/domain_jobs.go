package system

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/security"
)

// Registered domain jobs either use a fixed queue or validate the actual persisted
// queue and process against a published binding. Other handlers use ordinary job grants.
func (s *Service) authorizeDomain(ctx context.Context, tx pgx.Tx, handler LocalHandler, sub Subject, queue, process, run int64, params json.RawMessage) (bool, error) {
	fixed, fixedQueue := handler.(DomainHandler)
	bound, boundQueue := handler.(boundDomainHandler)
	if !fixedQueue && !boundQueue {
		return false, nil
	}
	if fixedQueue && fixed.QueueID() != queue {
		return true, security.Deny("领域处理器不能使用其他队列")
	}
	if _, err := tx.Exec(ctx, "select id from b_policy_state where id=1 for share"); err != nil {
		return true, err
	}
	subject, err := security.LoadSubject(ctx, tx, sub.UserID)
	if err != nil {
		return true, err
	}
	if subject.ClientID != sub.TenantID || subject.OrgID != sub.OrgID {
		return true, security.Deny("执行身份范围已变化")
	}
	if boundQueue {
		if run != 0 {
			err := tx.QueryRow(ctx, `select i.sys_process_id from public.xhsky_c_job_run r join public.sys_pinstance i on i.id=r.instance_id
    where r.id=$1 and r.queue_id=$2 and i.sys_processqueue_id=r.queue_id`, run, queue).Scan(&process)
			if err == pgx.ErrNoRows {
				return true, problem(403, "作业实例与原队列不相符")
			}
			if err != nil {
				return true, err
			}
		}
		return true, bound.AuthorizeTarget(ctx, tx, sub, queue, process, run, params)
	}
	return true, fixed.AuthorizeJob(ctx, tx, sub, params)
}
func (s *Service) authorizeInstance(ctx context.Context, tx pgx.Tx, sub Subject, id int64, domain bool) error {
	if domain {
		return nil
	} // Only EnqueueTx's registered domain branch can set this flag.
	return s.Auth.Authorize(ctx, tx, sub, Resource{Table: "sys_pinstance", ID: id}, "M")
}
func (s *Service) authorizeProcess(ctx context.Context, tx pgx.Tx, sub Subject, id int64, domain bool) error {
	if domain {
		return nil
	}
	return s.Auth.Authorize(ctx, tx, sub, Resource{Table: "sys_process", ID: id}, "Q")
}

// LatestOwnRun projects a domain job back to its caller without granting queue
// administration. Identity and exact parameter selection stay server-owned.
func (s *Service) LatestOwnRun(ctx context.Context, sub Subject, handler string, params json.RawMessage) (RunStatus, error) {
	var out RunStatus
	err := s.transact(ctx, func(tx pgx.Tx) error {
		actor, err := security.LoadSubject(ctx, tx, sub.UserID)
		if err != nil {
			return err
		}
		if actor.ClientID != sub.TenantID || actor.OrgID != sub.OrgID {
			return security.Deny("执行身份范围已变化")
		}
		if _, err = decodeParams(params); err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `select status,message from xhsky_c_job_run
 where tenant_id=$1 and org_id=$2 and actor_id=$3 and handler_key=$4 and params @> $5::jsonb order by id desc limit 1`,
			sub.TenantID, sub.OrgID, sub.UserID, handler, params).Scan(&out.State, &out.Message)
		if err == pgx.ErrNoRows {
			return nil
		}
		return err
	})
	return out, err
}
