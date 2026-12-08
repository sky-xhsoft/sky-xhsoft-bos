package system

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/security"
)

// Job runs record the actor's tenant and organization under their own column names.
var runOrganization = security.BusinessOrganizationPredicate("org_id", "$2", "$3")

func requestHash(v any) string { h := sha256.Sum256(bodyJSON(v)); return hex.EncodeToString(h[:]) }
func (s *Service) EnqueueTx(ctx context.Context, tx pgx.Tx, req EnqueueRequest) (RunRef, error) {
	if req.IdempotencyKey == "" || len(req.IdempotencyKey) > 200 {
		return RunRef{}, problem(422, "请提供Idempotency-Key")
	}
	h, err := s.resolve(req.HandlerKey, req.HandlerVersion)
	if err != nil {
		return RunRef{}, err
	}
	internal, err := s.authorizeDomain(ctx, tx, h.handler, req.Subject, req.QueueID, req.ProcessID, 0, req.Params)
	if err != nil {
		return RunRef{}, err
	}
	if !internal {
		if err = s.Auth.Authorize(ctx, tx, req.Subject, Resource{Table: "sys_pinstance"}, "A"); err != nil {
			return RunRef{}, err
		}
		if err = s.Auth.Authorize(ctx, tx, req.Subject, Resource{Table: "sys_processqueue", ID: req.QueueID}, "Q"); err != nil {
			return RunRef{}, err
		}
	}
	queue, err := s.runtimeRow(ctx, tx, req.Subject, "sys_processqueue", req.QueueID, true)
	if err != nil {
		return RunRef{}, err
	}
	if queue["isactive"] != "Y" {
		return RunRef{}, problem(422, "队列已停用")
	}
	if req.RequestHash == "" {
		input := map[string]any{
			"not_before": req.NotBefore, "queue": req.QueueID, "handler": req.HandlerKey, "version": req.HandlerVersion, "params": json.RawMessage(req.Params),
		}
		if req.ProcessID != 0 {
			input["process"] = req.ProcessID
		}
		req.RequestHash = requestHash(input)
	}
	if _, err := tx.Exec(ctx, "select pg_advisory_xact_lock(hashtextextended($1,0))",
		fmt.Sprint(req.Subject.TenantID, ":", req.Subject.UserID, ":", req.IdempotencyKey)); err != nil {
		return RunRef{}, err
	}
	var previous RunRef
	var previousHash string
	e := tx.QueryRow(ctx, `select id::text,status,request_hash from xhsky_c_job_run where tenant_id=$1 and actor_id=$2 and request_key=$3`,
		req.Subject.TenantID, req.Subject.UserID, req.IdempotencyKey).Scan(&previous.RunID, &previous.Status, &previousHash)
	if e == nil {
		if previousHash != req.RequestHash {
			return previous, problem(409, "同键请求参数不同")
		}
		return previous, nil
	}
	if e != pgx.ErrNoRows {
		return previous, e
	}
	var process int64
	scope, args := Scope("sys_process", req.Subject, 4)
	err = tx.QueryRow(ctx, `select id from xhsky_meta_runtime.sys_process where handler_key=$1 and handler_version=$2 and ($3::bigint=0 or id=$3) and isactive='Y'
 and `+scope+` order by coalesce(sys_client_id,0) desc,id limit 1`,
		append([]any{req.HandlerKey, req.HandlerVersion, req.ProcessID}, args...)...).Scan(&process)
	if err != nil {
		return RunRef{}, problem(422, "请先发布对应任务程序")
	}
	if err = s.authorizeProcess(ctx, tx, req.Subject, process, internal); err != nil {
		return RunRef{}, err
	}
	if err = security.CheckBusinessOrganization(ctx, tx, req.Subject.TenantID, req.Subject.OrgID); err != nil {
		return RunRef{}, err
	}
	var instance int64
	if err = tx.QueryRow(ctx, `insert into sys_pinstance(sys_client_id,sys_org_id,sys_processqueue_id,sys_process_id,
 sys_user_id,orderno,state,ownerid,modifierid,creationdate,modifieddate)
 values($1,$2,$3,$4,$5,2,'U',$5,$5,now(),now()) returning id`, req.Subject.TenantID, req.Subject.OrgID, req.QueueID, process,
		req.Subject.UserID).Scan(&instance); err != nil {
		return RunRef{}, err
	}
	ref, err := s.enqueueInstanceTx(ctx, tx, req.Subject, instance, req.IdempotencyKey, req.RequestHash, req.Params, 0, nil, internal)
	if err == nil && !req.NotBefore.IsZero() {
		_, err = tx.Exec(ctx, "update xhsky_c_job_run set next_attempt_at=$2 where id=$1", ref.RunID, req.NotBefore)
	}
	return ref, err
}
func (s *Service) enqueueInstanceTx(ctx context.Context, tx pgx.Tx, sub Subject, instance int64, key, hash string,
	override json.RawMessage, cycle int64, deadline *time.Time, domain ...bool) (RunRef, error) {
	var ref RunRef
	internal := len(domain) > 0 && domain[0]
	if err := s.authorizeInstance(ctx, tx, sub, instance, internal); err != nil {
		return ref, err
	}
	if _, err := s.runtimeRow(ctx, tx, sub, "sys_pinstance", instance, false); err != nil {
		return ref, err
	}
	// Serialize the key before creating a run; caller's transaction rolls back any speculative instance.
	if key != "" {
		if _, err := tx.Exec(ctx, "select pg_advisory_xact_lock(hashtextextended($1,0))", fmt.Sprint(sub.TenantID, ":", sub.UserID, ":", key)); err != nil {
			return ref, err
		}
		var oldHash string
		err := tx.QueryRow(ctx, `select id::text,status,request_hash from xhsky_c_job_run
 where tenant_id=$1 and actor_id=$2 and request_key=$3`, sub.TenantID, sub.UserID, key).Scan(&ref.RunID, &ref.Status, &oldHash)
		if err == nil {
			if hash != oldHash {
				return ref, problem(409, "同一幂等键的请求内容不同")
			}
			return ref, nil
		}
		if err != pgx.ErrNoRows {
			return ref, err
		}
	}
	row, err := s.runtimeRow(ctx, tx, sub, "sys_pinstance", instance, true)
	if err != nil {
		return ref, err
	}
	if err = s.authorizeInstance(ctx, tx, sub, instance, internal); err != nil {
		return ref, err
	}
	if row["isactive"] != "Y" {
		return ref, problem(422, "任务已停用")
	}
	var h, v string
	scope, args := Scope("sys_process", sub, 2)
	err = tx.QueryRow(ctx, `select coalesce(handler_key,''),coalesce(handler_version,'') from xhsky_meta_runtime.sys_process
 where id=$1 and isactive='Y' and `+scope, append([]any{integer(row["sys_process_id"])}, args...)...).Scan(&h, &v)
	if err != nil {
		return ref, problem(422, "任务程序不可用")
	}
	registeredHandler, resolveErr := s.resolve(h, v)
	if resolveErr != nil {
		err = resolveErr
		return ref, err
	}
	params := override
	if len(params) == 0 {
		params, err = s.parameterSnapshot(ctx, tx, instance)
		if err != nil {
			return ref, err
		}
	}
	if _, err = decodeParams(params); err != nil {
		return ref, err
	}
	var active string
	err = tx.QueryRow(ctx, `select id::text from xhsky_c_job_run where instance_id=$1
 and status in('queued','running','retry_wait','unknown')`, instance).Scan(&active)
	if err == nil {
		return ref, problem(409, "任务已有活动运行："+active)
	}
	if err != pgx.ErrNoRows {
		return ref, err
	}
	var cycleValue any
	if cycle != 0 {
		cycleValue = cycle
	}
	var keyValue any
	if key != "" {
		keyValue = key
	}
	err = tx.QueryRow(ctx, `insert into xhsky_c_job_run(cycle_id,queue_id,instance_id,tenant_id,org_id,actor_id,
 handler_key,handler_version,params,status,request_key,request_hash,deadline_at,spec_snapshot)
 values($1,$2,$3,$4,$5,$6,$7,$8,$9,'queued',$10,$11,$12,$13) returning id::text,status`, cycleValue,
		integer(row["sys_processqueue_id"]), instance, sub.TenantID, sub.OrgID, sub.UserID, h, v, params, keyValue, hash, deadline,
		bodyJSON(registeredHandler.spec)).Scan(&ref.RunID, &ref.Status)
	if h, ok := registeredHandler.handler.(interface {
		SnapshotRun(context.Context, pgx.Tx, Subject, string) error
	}); err == nil && ok {
		err = h.SnapshotRun(ctx, tx, sub, ref.RunID)
	}
	return ref, err
}
func (s *Service) parameterSnapshot(ctx context.Context, tx pgx.Tx, instance int64) (json.RawMessage, error) {
	rows, err := tx.Query(ctx, `select name,p_string,p_number::text,p_date::text,coalesce(p_clob,info),
 p_string_to,p_number_to::text,p_date_to::text,info,info_to,p_clob
 from sys_pinstance_para where sys_pinstance_id=$1 and isactive='Y' order by orderno,id`, instance)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	p := map[string]any{}
	legacy := []map[string]any{}
	for rows.Next() {
		var name string
		var a, b, c, d, stringTo, numberTo, dateTo, info, infoTo, clob *string
		if err = rows.Scan(&name, &a, &b, &c, &d, &stringTo, &numberTo, &dateTo, &info, &infoTo, &clob); err != nil {
			return nil, err
		}
		value := any(nil)
		for _, v := range []*string{a, b, c, d} {
			if v != nil {
				value = *v
				break
			}
		}
		if name == "__c_parameters" {
			return nil, problem(422, "参数名为系统保留名称")
		}
		p[name] = value
		legacy = append(legacy, map[string]any{"name": name, "p_string": a, "p_number": b, "p_date": c,
			"p_string_to": stringTo, "p_number_to": numberTo, "p_date_to": dateTo, "info": info, "info_to": infoTo, "p_clob": clob})
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	p["__c_parameters"] = legacy
	return bodyJSON(p), nil
}
func (s *Service) RunNow(ctx context.Context, sub Subject, id, version int64, key string) (RunRef, error) {
	var ref RunRef
	if key == "" || len(key) > 200 {
		return ref, problem(422, "请提供有效Idempotency-Key")
	}
	err := s.transact(ctx, func(tx pgx.Tx) error {
		row, err := s.runtimeRow(ctx, tx, sub, "sys_pinstance", id, true)
		if err != nil {
			return err
		}
		if err = s.Auth.Authorize(ctx, tx, sub, Resource{Table: "sys_pinstance", ID: id}, "M"); err != nil {
			return err
		}
		var previousHash string
		hash := requestHash(map[string]any{"id": id, "version": version})
		e := tx.QueryRow(ctx, `select id::text,status,request_hash from xhsky_c_job_run
 where tenant_id=$1 and actor_id=$2 and request_key=$3`, sub.TenantID, sub.UserID, "run-now:"+key).Scan(&ref.RunID, &ref.Status, &previousHash)
		if e == nil {
			if hash != previousHash {
				return problem(409, "同键请求内容不同")
			}
			return nil
		}
		if e != pgx.ErrNoRows {
			return e
		}
		if integer(row["version"]) != version {
			return conflict()
		}
		var active bool
		if err = tx.QueryRow(ctx, `select exists(select 1 from xhsky_c_job_run where queue_id=$1
 and status in('running','retry_wait','unknown'))`, integer(row["sys_processqueue_id"])).Scan(&active); err != nil {
			return err
		}
		if active {
			return problem(409, "队列存在活动任务")
		}
		ref, err = s.enqueueInstanceTx(ctx, tx, sub, id, "run-now:"+key, requestHash(map[string]any{"id": id, "version": version}), nil, 0, nil)
		return err
	})
	return ref, err
}
func (s *Service) CancelTx(ctx context.Context, tx pgx.Tx, sub Subject, id string, version int64) error {
	runID, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return problem(422, "运行ID无效")
	}
	var instance int64
	var status string
	var current int64
	err = tx.QueryRow(ctx, "select instance_id,status,version from xhsky_c_job_run where id=$1 and tenant_id=$2 and "+runOrganization+" for update",
		runID, sub.TenantID, sub.OrgID).Scan(&instance, &status, &current)
	if err != nil {
		return problem(404, "运行不存在")
	}
	if err = s.Auth.Authorize(ctx, tx, sub, Resource{Table: "sys_pinstance", ID: instance}, "M"); err != nil {
		return err
	}
	if current != version {
		return conflict()
	}
	if terminal(status) {
		return nil
	}
	if status == "unknown" {
		return problem(409, "结果待核对，不能以取消消除未知副作用")
	}
	if status == "running" {
		_, err = tx.Exec(ctx, "update xhsky_c_job_run set cancel_requested=true,version=version+1 where id=$1", runID)
	} else {
		_, err = tx.Exec(ctx, `update xhsky_c_job_run set status='cancelled',result=1,finished_at=now(),version=version+1 where id=$1`, runID)
		if err == nil {
			_, err = tx.Exec(ctx, "update sys_pinstance set state='M',result=1,errormsg='已取消',version=version+1 where id=$1", instance)
		}
	}
	return err
}
func terminal(status string) bool {
	return status == "succeeded" || status == "failed" || status == "timed_out" || status == "cancelled"
}
func (s *Service) Retry(ctx context.Context, sub Subject, id string, key string) (RunRef, error) {
	var ref RunRef
	if key == "" || len(key) > 200 {
		return ref, problem(422, "请提供有效Idempotency-Key")
	}
	err := s.transact(ctx, func(tx pgx.Tx) error {
		var instance int64
		var h, v, status string
		if err := tx.QueryRow(ctx, `select instance_id,handler_key,handler_version,status from xhsky_c_job_run
 where id=$1 and tenant_id=$2 and `+runOrganization, id, sub.TenantID, sub.OrgID).Scan(&instance, &h, &v, &status); err != nil {
			return problem(404, "运行不存在")
		}
		handler, err := s.resolve(h, v)
		if err != nil {
			return err
		}
		if !terminal(status) || !handler.spec.RetrySafe {
			return problem(409, "此运行不允许重试")
		}
		ref, err = s.enqueueInstanceTx(ctx, tx, sub, instance, "retry:"+key, requestHash(id), nil, 0, nil)
		return err
	})
	return ref, err
}

func (s *Service) ResolveUnknown(ctx context.Context, sub Subject, id string, version int64, outcome, reason, receipt string) error {
	if outcome != "succeeded" && outcome != "failed" {
		return problem(422, "核对结论无效")
	}
	if len(reason) < 3 || len(reason) > 500 || len(receipt) < 3 || len(receipt) > 500 {
		return problem(422, "请填写核对说明和回执依据（3至500字节）")
	}
	return s.transact(ctx, func(tx pgx.Tx) error {
		var instance, queue, current int64
		var state string
		if err := tx.QueryRow(ctx, `select instance_id,queue_id,version,status from xhsky_c_job_run
 where id=$1 and tenant_id=$2 and `+runOrganization+" for update", id, sub.TenantID, sub.OrgID).Scan(&instance, &queue, &current, &state); err != nil {
			return problem(404, "运行不存在")
		}
		for _, r := range []Resource{{Table: "sys_pinstance", ID: instance}, {Table: "sys_processqueue", ID: queue}} {
			if err := s.Auth.Authorize(ctx, tx, sub, r, "M"); err != nil {
				return err
			}
		}
		if current != version {
			return conflict()
		}
		if state != "unknown" {
			return problem(409, "运行不在待核对状态")
		}
		result := 1
		if outcome == "succeeded" {
			result = 0
		}
		if _, err := tx.Exec(ctx, "update xhsky_c_job_run set status=$2,result=$3,message='人工核对完成',finished_at=now(),version=version+1 where id=$1",
			id, outcome, result); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "update sys_pinstance set state='M',result=$2,errormsg='人工核对完成',version=version+1 where id=$1", instance, result); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "insert into xhsky_c_job_log(run_id,level,message) values($1,'warn',$2)", id, "人工核对："+redactLog(reason))
		return err
	})
}
