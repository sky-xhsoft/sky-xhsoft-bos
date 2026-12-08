package system

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/security"
)

func queueTriggerPredicate(client, org string) string {
	return "t.isactive='Y' and coalesce(t.sys_client_id,0) in(0," + client + ") and " + security.ConfigurationReadPredicate("t.sys_org_id", client, org)
}

func (s *Service) QueueControl(ctx context.Context, sub Subject, id, version int64, start bool) (map[string]any, error) {
	var out map[string]any
	err := s.transact(ctx, func(tx pgx.Tx) error {
		if err := s.Auth.Authorize(ctx, tx, sub, Resource{Table: "sys_processqueue", ID: id}, "M"); err != nil {
			return err
		}
		row, err := s.runtimeRow(ctx, tx, sub, "sys_processqueue", id, true)
		if err != nil {
			return err
		}
		var cron string
		var zone *string
		if start {
			err = tx.QueryRow(ctx, "select cron,timezone from xhsky_meta_runtime.sys_trigger t where id=$1 and "+queueTriggerPredicate("$2::bigint",
				"$3::bigint"), integer(row["sys_trigger_id"]), integer(row["sys_client_id"]), integer(row["sys_org_id"])).
				Scan(&cron, &zone)
			if err != nil || zone == nil {
				return problem(422, "定时器或时区未就绪")
			}
		}
		// Explicit desired state is idempotent; repeated start/stop never reverses it.
		if row["enabled"] == start {
			out = row
			return nil
		}
		if integer(row["version"]) != version {
			return conflict()
		}
		var next any
		if start {
			var active bool
			if err = tx.QueryRow(ctx, "select exists(select 1 from xhsky_c_job_run where queue_id=$1 and status in('running','unknown'))", id).
				Scan(&active); err != nil {
				return err
			}
			if active {
				return problem(409, "队列仍在停止中或有待核对任务")
			}
			parsed, e := ParseCron(cron, *zone)
			if e != nil {
				return e
			}
			next, e = parsed.Next(time.Now())
			if e != nil {
				return e
			}
			rows, e := tx.Query(ctx, `select coalesce(p.handler_key,''),coalesce(p.handler_version,'') from sys_pinstance i
 join xhsky_meta_runtime.sys_process p on p.id=i.sys_process_id where i.sys_processqueue_id=$1 and i.isactive='Y'
 and i.sys_client_id=$2 and i.sys_org_id=$3 and coalesce(p.sys_client_id,0) in(0,$2) and `+security.ConfigurationReadPredicate("p.sys_org_id",
				"$2", "$3"), id, sub.TenantID, sub.OrgID)
			if e != nil {
				return e
			}
			for rows.Next() {
				var h, v string
				if e = rows.Scan(&h, &v); e != nil {
					rows.Close()
					return e
				}
				if _, e = s.resolve(h, v); e != nil {
					rows.Close()
					return e
				}
			}
			e = rows.Err()
			rows.Close()
			if e != nil {
				return e
			}
		} else {
			if _, err = tx.Exec(ctx, `update xhsky_c_job_run set cancel_requested=true,version=version+1
 where queue_id=$1 and status='running'`, id); err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, `with cancelled as(update xhsky_c_job_run set status='cancelled',result=1,
 message='队列已停止',finished_at=now(),version=version+1 where queue_id=$1 and status in('queued','retry_wait') returning instance_id)
 update sys_pinstance set state='M',result=1,errormsg='队列已停止',version=version+1 where id in(select instance_id from cancelled)`, id); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `update xhsky_meta_state.sys_processqueue set enabled=$2,next_fire_at=$3,pending_fire_at=null,
 config_version=config_version+1,version=version+1 where id=$1`,
			id, start, next)
		if err != nil {
			return err
		}
		out, err = s.runtimeRow(ctx, tx, sub, "sys_processqueue", id, false)
		return err
	})
	return out, err
}
func (s *Service) Tick(ctx context.Context) error {
	return s.transact(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select q.id,cfg.proctype,coalesce(q.pending_fire_at,q.next_fire_at),q.config_version,coalesce(cfg.duration,0),t.cron,t.timezone,
 coalesce(cfg.svrs,'') from xhsky_meta_state.sys_processqueue q
 join xhsky_meta_runtime.sys_processqueue cfg on cfg.id=q.id join xhsky_meta_runtime.sys_trigger t on t.id=cfg.sys_trigger_id
 where `+queueTriggerPredicate("cfg.sys_client_id", "cfg.sys_org_id")+`
 and q.enabled and cfg.isactive='Y' and (q.next_fire_at<=now() or (q.pending_fire_at is not null and not exists(
 select 1 from xhsky_c_job_run r where r.queue_id=q.id and r.status in('queued','running','retry_wait','unknown'))))
 order by q.id for update of q skip locked`)
		if err != nil {
			return err
		}
		type dueQueue struct {
			id, version, duration     int64
			kind, cron, zone, servers string
			at                        time.Time
		}
		queues := []dueQueue{}
		for rows.Next() {
			var q dueQueue
			if err = rows.Scan(&q.id, &q.kind, &q.at, &q.version, &q.duration, &q.cron, &q.zone, &q.servers); err != nil {
				rows.Close()
				return err
			}
			queues = append(queues, q)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		for _, q := range queues {
			if _, err = tx.Exec(ctx, "savepoint c_queue_tick"); err != nil {
				return err
			}
			queueErr := func() error {
				parsed, e := ParseCron(q.cron, q.zone)
				if e != nil {
					return e
				}
				next, e := parsed.Next(time.Now())
				if e != nil {
					return e
				}
				// SVRS is a controlled tag allowlist. A configured tag must match WorkerTag.
				if q.servers != "" && !serverAllowed(q.servers, s.WorkerTag) {
					return nil
				}
				var busy bool
				if e = tx.QueryRow(ctx, `select exists(select 1 from xhsky_c_job_run where queue_id=$1
 and status in('queued','running','retry_wait','unknown'))`, q.id).Scan(&busy); e != nil {
					return e
				}
				if !busy {
					var deadline *time.Time
					if q.duration > 0 {
						d := q.at.Add(time.Duration(q.duration) * time.Minute)
						deadline = &d
					}
					var cycle int64
					e = tx.QueryRow(ctx, `insert into xhsky_c_job_cycle(queue_id,scheduled_for,config_version,deadline_at)
 values($1,$2,$3,$4) on conflict do nothing returning id`, q.id, q.at, q.version, deadline).Scan(&cycle)
					if e != nil && e != pgx.ErrNoRows {
						return e
					}
					if e == nil {
						instances, e := tx.Query(ctx, `select i.id,i.sys_user_id,i.sys_client_id,i.sys_org_id from sys_pinstance i
 join xhsky_meta_runtime.sys_process p on p.id=i.sys_process_id
 join xhsky_meta_runtime.sys_processqueue cfg on cfg.id=i.sys_processqueue_id
 where i.sys_processqueue_id=$1 and i.isactive='Y' and p.isactive='Y'
 and coalesce(cfg.sys_client_id,0) in(0,i.sys_client_id) and `+security.ConfigurationReadPredicate("cfg.sys_org_id", "i.sys_client_id", "i.sys_org_id")+`
 and coalesce(p.sys_client_id,0) in(0,i.sys_client_id) and `+security.ConfigurationReadPredicate("p.sys_org_id", "i.sys_client_id", "i.sys_org_id")+`
 and ($2='C' or i.state='U') order by i.orderno,i.id`, q.id, q.kind)
						if e != nil {
							return e
						}
						type item struct {
							id  int64
							sub Subject
						}
						items := []item{}
						for instances.Next() {
							var x item
							if e = instances.Scan(&x.id, &x.sub.UserID, &x.sub.TenantID, &x.sub.OrgID); e != nil {
								instances.Close()
								return e
							}
							items = append(items, x)
						}
						e = instances.Err()
						instances.Close()
						if e != nil {
							return e
						}
						for _, x := range items {
							if _, e = s.enqueueInstanceTx(ctx, tx, x.sub, x.id, "", "", nil, cycle, deadline); e != nil {
								return e
							}
						}
					}
				}
				if _, err = tx.Exec(ctx, "update xhsky_meta_state.sys_processqueue set next_fire_at=$2,pending_fire_at=$3 where id=$1", q.id, next, func() any {
					if busy {
						return q.at
					}
					return nil
				}()); err != nil {
					return err
				}
				return nil
			}()
			if queueErr != nil {
				if _, err = tx.Exec(ctx, "rollback to c_queue_tick"); err != nil {
					return err
				}
				if _, err = tx.Exec(ctx,
					"update xhsky_meta_state.sys_processqueue set enabled=false,lastmsg='调度配置或执行授权无效，请检查',version=version+1 where id=$1", q.id); err != nil {
					return err
				}
			}
			if _, err = tx.Exec(ctx, "release c_queue_tick"); err != nil {
				return err
			}
		}
		return nil
	})
}
func serverAllowed(allowed, tag string) bool {
	for _, v := range strings.FieldsFunc(allowed, func(r rune) bool { return r == ',' || r == ';' || r == ' ' }) {
		if v == tag {
			return true
		}
	}
	return false
}

type ProcessParameter struct {
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Type        string  `json:"type"`
	Required    bool    `json:"required"`
	Length      int     `json:"length"`
	Default     *string `json:"default"`
}

func processParameters(ctx context.Context, tx pgx.Tx, sub Subject, process int64) ([]ProcessParameter, error) {
	scope, args := Scope("sys_process_para", sub, 2)
	rows, err := tx.Query(ctx, `select name,description,valuetype,nullable,valuelength,valuedefault from xhsky_meta_runtime.sys_process_para
 where sys_process_id=$1 and isactive='Y' and `+scope+` order by orderno,id`, append([]any{process}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ProcessParameter{}
	for rows.Next() {
		var p ProcessParameter
		var nullable string
		if err = rows.Scan(&p.Name, &p.Description, &p.Type, &nullable, &p.Length, &p.Default); err != nil {
			return nil, err
		}
		p.Required = nullable != "Y"
		out = append(out, p)
	}
	return out, rows.Err()
}
func (s *Service) CreateInstance(ctx context.Context, sub Subject, process, queue, version int64, record string,
	input map[string]any, key string) (int64, error) {
	var instance int64
	err := s.transact(ctx, func(tx pgx.Tx) error {
		for _, check := range []struct {
			resource  Resource
			operation string
		}{
			{Resource{Table: "sys_pinstance"}, "A"},
			{Resource{Table: "sys_process", ID: process}, "Q"},
			{Resource{Table: "sys_processqueue", ID: queue}, "Q"},
		} {
			if err := s.Auth.Authorize(ctx, tx, sub, check.resource, check.operation); err != nil {
				return err
			}
		}
		if _, err := s.runtimeRow(ctx, tx, sub, "sys_process", process, false); err != nil {
			return err
		}
		if _, err := s.runtimeRow(ctx, tx, sub, "sys_processqueue", queue, false); err != nil {
			return err
		}
		hash := requestHash(map[string]any{"process": process, "queue": queue, "version": version, "record": record, "params": input})
		if key == "" {
			return problem(422, "请提供Idempotency-Key")
		}
		if _, err := tx.Exec(ctx, "select pg_advisory_xact_lock(hashtextextended($1,0))", fmt.Sprint(sub.TenantID, sub.UserID, "create:", key)); err != nil {
			return err
		}
		var oldHash string
		var response []byte
		e := tx.QueryRow(ctx, `select request_hash,response from xhsky_c_request where tenant_id=$1 and actor_id=$2
 and action='create-instance' and key=$3`, sub.TenantID, sub.UserID, key).Scan(&oldHash, &response)
		if e == nil {
			if oldHash != hash {
				return problem(409, "同键请求参数不同")
			}
			_ = json.Unmarshal(response, &instance)
			return nil
		}
		if e != pgx.ErrNoRows {
			return e
		}
		if e = s.Auth.Authorize(ctx, tx, sub, Resource{Table: "sys_pinstance"}, "A"); e != nil {
			return e
		}
		if e = s.Auth.Authorize(ctx, tx, sub, Resource{Table: "sys_process", ID: process}, "Q"); e != nil {
			return e
		}
		p, e := s.runtimeRow(ctx, tx, sub, "sys_process", process, true)
		if e != nil {
			return e
		}
		if integer(p["version"]) != version {
			return conflict()
		}
		if p["isactive"] != "Y" {
			return problem(422, "程序已停用")
		}
		queueRow, e := s.runtimeRow(ctx, tx, sub, "sys_processqueue", queue, true)
		if e != nil {
			return e
		}
		if queueRow["isactive"] != "Y" {
			return problem(422, "任务队列已停用")
		}
		if e = s.Auth.Authorize(ctx, tx, sub, Resource{Table: "sys_processqueue", ID: queue}, "Q"); e != nil {
			return e
		}
		if s.ResolveReferences != nil {
			candidate := map[string]any{"sys_process_id": process, "sys_processqueue_id": queue, "record_no": record}
			if e = s.ResolveReferences(ctx, tx, sub, "sys_pinstance", 0, candidate); e != nil {
				return e
			}
		}
		defs, e := processParameters(ctx, tx, sub, process)
		if e != nil {
			return e
		}
		values := map[string]any{}
		known := map[string]bool{}
		for _, d := range defs {
			known[d.Name] = true
			value, provided := input[d.Name]
			if !provided && d.Default != nil {
				value = *d.Default
			}
			if e = validateTyped(d.Type, textValue(value), d.Required, d.Length, false); e != nil {
				return problem(422, "参数"+d.Name+"："+e.Error())
			}
			if d.Type == "N" && textValue(value) != "" {
				if e = validatePrecision(textValue(value), "NUMBER(20,4)"); e != nil {
					return e
				}
			}
			if value != nil {
				value = textValue(value)
			}
			values[d.Name] = value
		}
		for k := range input {
			if !known[k] {
				return problem(422, "未知参数："+k)
			}
		}
		if len(record) > 80 {
			return problem(422, "记录标识过长")
		}
		if e = security.CheckBusinessOrganization(ctx, tx, sub.TenantID, sub.OrgID); e != nil {
			return e
		}
		e = tx.QueryRow(ctx, `insert into sys_pinstance(sys_client_id,sys_org_id,sys_processqueue_id,sys_process_id,sys_user_id,
 orderno,state,record_no,ownerid,modifierid,creationdate,modifieddate) values($1,$2,$3,$4,$5,2,'U',$6,$5,$5,now(),now()) returning id`,
			sub.TenantID, sub.OrgID, queue, process, sub.UserID, record).Scan(&instance)
		if e != nil {
			return e
		}
		for i, d := range defs {
			if values[d.Name] == nil || textValue(values[d.Name]) == "" {
				continue
			}
			column := map[string]string{"S": "p_string", "N": "p_number", "D": "p_date", "B": "p_clob"}[d.Type]
			if column == "" {
				return problem(422, "未知参数类型")
			}
			_, e = tx.Exec(ctx, `insert into sys_pinstance_para(sys_client_id,sys_org_id,sys_pinstance_id,orderno,name,`+ident(column)+`)
 values($1,$2,$3,$4,$5,$6)`, sub.TenantID, sub.OrgID, instance, i+1, d.Name, values[d.Name])
			if e != nil {
				return e
			}
		}
		_, e = tx.Exec(ctx, `insert into xhsky_c_request(tenant_id,actor_id,action,key,request_hash,response)
 values($1,$2,'create-instance',$3,$4,$5)`, sub.TenantID, sub.UserID, key, hash, bodyJSON(instance))
		return e
	})
	return instance, err
}
func stringID(raw string) (int64, error) {
	n, e := strconv.ParseInt(raw, 10, 64)
	if e != nil || n < 1 {
		return 0, problem(422, "ID无效")
	}
	return n, nil
}
