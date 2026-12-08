package system

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"xh-sky/server/internal/formrules"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
)

type Delivery struct {
	DedupeKey string
	Address   string
	Body      string
}
type SendReceipt struct {
	Status    string `json:"status"`
	Provider  string `json:"provider"`
	RequestID string `json:"request_id"`
}
type Sender interface {
	Send(context.Context, Delivery) (SendReceipt, error)
}

// RecordingSender has no network capability. A success means local recording, never handset delivery.
type RecordingSender struct{}

func (RecordingSender) Send(ctx context.Context, d Delivery) (SendReceipt, error) {
	if err := ctx.Err(); err != nil {
		return SendReceipt{}, err
	}
	return SendReceipt{Status: "recorded", Provider: "local-recording", RequestID: d.DedupeKey}, nil
}

var addressRE = regexp.MustCompile(`^(local:[A-Za-z0-9_-]{1,60}|\+?[0-9]{5,20})$`)

func decodeRecipients(raw string) ([]string, error) {
	var d struct {
		Addresses []string `json:"addresses"`
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil || len(d.Addresses) == 0 || len(d.Addresses) > 500 {
		return nil, problem(422, "请设置接收人（本地安全地址列表）")
	}
	for _, a := range d.Addresses {
		if !addressRE.MatchString(a) {
			return nil, problem(422, "接收地址无效")
		}
	}
	return d.Addresses, nil
}
func (s *Service) NoticeAction(ctx context.Context, sub Subject, id, version int64, action, key string) (map[string]any, error) {
	var out map[string]any
	err := s.transact(ctx, func(tx pgx.Tx) error {
		var capability string
		if err := tx.QueryRow(ctx, "select public.xhsky_submit_capability('sys_notice2')").Scan(&capability); err != nil {
			return err
		}
		if capability != "notice.submit" {
			return problem(403, "通知提交能力未登记")
		}
		op := "S"
		if action == "unsubmit" {
			op = "U"
		}
		if action == "send-now" {
			op = "M"
		}
		if err := s.Auth.Authorize(ctx, tx, sub, Resource{Table: "sys_notice2", ID: id}, op); err != nil {
			return err
		}
		if key == "" {
			return problem(422, "请提供Idempotency-Key")
		}
		hash := requestHash(map[string]any{"id": id, "version": version, "action": action})
		if _, err := tx.Exec(ctx, "select pg_advisory_xact_lock(hashtextextended($1,0))", fmt.Sprint(sub.TenantID, sub.UserID, action, key)); err != nil {
			return err
		}
		var oldHash string
		var old []byte
		err := tx.QueryRow(ctx, `select request_hash,response from xhsky_c_request where tenant_id=$1 and actor_id=$2 and action=$3 and key=$4`,
			sub.TenantID, sub.UserID, action, key).Scan(&oldHash, &old)
		if err == nil {
			if oldHash != hash {
				return problem(409, "同键请求参数不同")
			}
			return json.Unmarshal(old, &out)
		}
		if err != pgx.ErrNoRows {
			return err
		}
		row, err := s.scopedRow(ctx, tx, sub, "sys_notice2", id, true)
		if err != nil {
			return err
		}
		if integer(row["version"]) != version {
			return conflict()
		}
		status := integer(row["status"])
		switch action {
		case "submit":
			if status != 1 {
				return problem(409, "通知单不在未提交状态")
			}
			if err = formrules.Check(ctx, tx, sub.UserID, "sys_notice2", id, "submit"); err != nil {
				return err
			}
			_, err = tx.Exec(ctx, "update sys_notice2 set status=2,version=version+1 where id=$1", id)
			out = map[string]any{"status": 2, "message": "增强型通知单提交成功 !"}
		case "unsubmit":
			if status != 2 || row["handletime"] != nil {
				return problem(409, "通知单已经被处理或不在已提交状态，无法反提交")
			}
			_, err = tx.Exec(ctx, "update sys_notice2 set status=1,version=version+1 where id=$1", id)
			out = map[string]any{"status": 1}
		case "send-now":
			if status != 1 || integer(row["ownerid"]) != sub.UserID {
				return problem(409, "要求通知单未提交并且操作人是创建人")
			}
			var message int64
			var run RunRef
			message, run, err = s.generateNotice(ctx, tx, sub, row, key)
			out = map[string]any{"status": 2, "message_id": message, "run_id": run.RunID, "delivery_mode": "local-recording"}
		default:
			return problem(422, "未知通知动作")
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `insert into xhsky_c_request(tenant_id,actor_id,action,key,request_hash,response) values($1,$2,$3,$4,$5,$6)`,
			sub.TenantID, sub.UserID, action, key, hash, bodyJSON(out))
		return err
	})
	return out, err
}
func (s *Service) generateNotice(ctx context.Context, tx pgx.Tx, sub Subject, row map[string]any, key string) (int64, RunRef, error) {
	addresses, err := decodeRecipients(textValue(row["recipients"]))
	if err != nil {
		return 0, RunRef{}, err
	}
	var message int64
	err = tx.QueryRow(ctx, `insert into sys_message(sys_client_id,sys_org_id,msgtype,priorityrule,subject,recipient_cnt,
 success_cnt,state,eventinfo,scheduletime,body_text,notice_id,ownerid,modifierid,creationdate,modifieddate)
 values($1,$2,'sms',$3,$4,$5,0,'1',$6,now(),$7,$8,$9,$9,now(),now()) returning id`, sub.TenantID, sub.OrgID,
		row["priorityrule"], row["title"], len(addresses), "SYS_NOTICE2."+textValue(row["no"]), row["description"], integer(row["id"]), sub.UserID).Scan(&message)
	if err != nil {
		return 0, RunRef{}, err
	}
	for i, address := range addresses {
		_, err = tx.Exec(ctx, `insert into sys_message_addr(sys_client_id,sys_org_id,sys_message_id,
 sys_recipient_id,addr,rectype,state,creationdate,modifieddate) values($1,$2,$3,$4,$5,'1','1',now(),now())`,
			sub.TenantID, sub.OrgID, message, i+1, address)
		if err != nil {
			return 0, RunRef{}, err
		}
	}
	if _, err = tx.Exec(ctx, `update sys_notice2 set status=2,handletime=now(),recipient_cnt=$2,version=version+1 where id=$1`,
		integer(row["id"]), len(addresses)); err != nil {
		return 0, RunRef{}, err
	}
	run, err := s.enqueueMessage(ctx, tx, sub, message, key)
	return message, run, err
}
func (s *Service) enqueueMessage(ctx context.Context, tx pgx.Tx, sub Subject, message int64, key string) (RunRef, error) {
	var queue int64
	err := tx.QueryRow(ctx, "select id from xhsky_meta_runtime.sys_processqueue where id=120250 and sys_client_id=0 and isactive='Y'").Scan(&queue)
	if err != nil {
		return RunRef{}, problem(422, "本地消息队列尚未配置")
	}
	return s.EnqueueTx(ctx, tx, EnqueueRequest{Subject: sub, QueueID: queue, HandlerKey: "message.dispatch", HandlerVersion: "1",
		Params:         bodyJSON(map[string]any{"message_id": fmt.Sprint(message), "immediate": !strings.HasPrefix(key, "due:")}),
		IdempotencyKey: "message:" + key, RequestHash: requestHash(message)})
}
func (s *Service) GenerateDue(ctx context.Context) error {
	return s.transact(ctx, func(tx pgx.Tx) error { return s.generateDueTx(ctx, tx, 0) })
}
func (s *Service) generateDueTx(ctx context.Context, tx pgx.Tx, tenant int64) error {
	rows, err := tx.Query(ctx, `select to_jsonb(n) from sys_notice2 n where status=2 and handletime is null and isactive='Y'
 and (sys_client_id=$1 or $1=0) and (scheduletime is null or scheduletime<=now()) order by id desc for update skip locked limit 10`, tenant)
	if err != nil {
		return err
	}
	items := []map[string]any{}
	for rows.Next() {
		var b []byte
		if err = rows.Scan(&b); err != nil {
			rows.Close()
			return err
		}
		r, e := decodeObject(b)
		if e != nil {
			rows.Close()
			return e
		}
		items = append(items, r)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, row := range items {
		sub := Subject{UserID: integer(row["ownerid"]), TenantID: integer(row["sys_client_id"]), OrgID: integer(row["sys_org_id"])}
		if _, _, err = s.generateNotice(ctx, tx, sub, row, fmt.Sprint("due:", row["id"])); err != nil {
			return err
		}
	}
	return nil

}
func (s *Service) dispatch(ctx context.Context, tx pgx.Tx, rc RunContext) (JobResult, error) {
	params, err := decodeParams(rc.Params)
	if err != nil {
		return JobResult{}, err
	}
	id := integer(params["message_id"])
	row, err := s.scopedRow(ctx, tx, rc.Subject, "sys_message", id, true)
	if err != nil {
		return JobResult{}, err
	}
	if row["isactive"] != "Y" {
		return JobResult{}, problem(409, "消息已作废")
	}
	addresses, err := tx.Query(ctx, "select id,addr,state from sys_message_addr where sys_message_id=$1 and sys_client_id=$2 order by id for update",
		id, rc.Subject.TenantID)
	if err != nil {
		return JobResult{}, err
	}
	type address struct {
		id          int64
		addr, state string
	}
	items := []address{}
	for addresses.Next() {
		var a address
		if err = addresses.Scan(&a.id, &a.addr, &a.state); err != nil {
			addresses.Close()
			return JobResult{}, err
		}
		items = append(items, a)
	}
	err = addresses.Err()
	addresses.Close()
	if err != nil {
		return JobResult{}, err
	}
	expiredDelivery := false
	if params["immediate"] != true {
		if scheduled, e := time.Parse(time.RFC3339, textValue(row["scheduletime"])); e == nil {
			expiredDelivery = time.Since(scheduled) > 24*time.Hour
		}
	}
	seen := map[string]bool{}
	success, failed, expired := 0, 0, 0
	for _, a := range items {
		state := a.state
		if state == "1" {
			switch {
			case expiredDelivery:
				state = "3"
			case seen[a.addr]:
				state = "6"
			default:
				key := fmt.Sprintf("message:%d:address:%d", id, a.id)
				receipt, e := s.Sender.Send(ctx, Delivery{DedupeKey: key, Address: a.addr, Body: textValue(row["body_text"])})
				if e != nil {
					var u UnknownError
					if asUnknown(e, &u) {
						return JobResult{}, u
					}
					state = "4"
				} else {
					switch receipt.Status {
					case "recorded", "sent":
						if receipt.Provider == "" || receipt.RequestID == "" {
							return JobResult{}, UnknownError{"发送器缺少可核对回执"}
						}
						state = "2"
					case "failed":
						state = "4"
					case "expired":
						state = "3"
					default:
						return JobResult{}, UnknownError{"发送器结果未知或协议无效"}
					}
				}
			}
			if _, err = tx.Exec(ctx, "update sys_message_addr set state=$2,version=version+1,modifieddate=now() where id=$1", a.id, state); err != nil {
				return JobResult{}, err
			}
		}
		seen[a.addr] = true
		switch state {
		case "2":
			success++
		case "4":
			failed++
		case "3":
			expired++
		}
	}
	state := "2"
	if success == 0 && failed > 0 {
		state = "4"
	} else if failed > 0 || expired > 0 {
		state = "5"
	}
	if success == 0 && failed == 0 && expired > 0 {
		state = "3"
	}
	message := fmt.Sprintf("本地记录：成功%d，失败%d，过期%d（不代表外部送达）", success, failed, expired)
	if _, err = tx.Exec(ctx, "update sys_message set success_cnt=$2,state=$3,handletime=now(),errmsg=$4,version=version+1 where id=$1",
		id, success, state, message); err != nil {
		return JobResult{}, err
	}
	_ = rc.Logger.Append(ctx, "info", message)
	return JobResult{Message: message, Receipt: bodyJSON(map[string]any{"local": true, "message_id": id, "state": state})}, nil
}
func asUnknown(err error, target *UnknownError) bool { return errors.As(err, target) }
func (s *Service) CopyMessages(ctx context.Context, sub Subject, ids []int64, versions []int64, key string) ([]map[string]any, error) {
	out := []map[string]any{}
	if len(ids) == 0 {
		return nil, problem(422, "请勾选要发送的行")
	}
	if len(ids) > 20 || len(ids) != len(versions) {
		return nil, problem(422, "选择最多20行并提供版本")
	}
	err := s.transact(ctx, func(tx pgx.Tx) error {
		if key == "" {
			return problem(422, "请提供Idempotency-Key")
		}
		if err := s.Auth.Authorize(ctx, tx, sub, Resource{Table: "sys_message"}, "V"); err != nil {
			return err
		}
		hash := requestHash(map[string]any{"ids": ids, "versions": versions})
		if _, e := tx.Exec(ctx, "select pg_advisory_xact_lock(hashtextextended($1,0))", fmt.Sprint(sub.TenantID, sub.UserID, "copy", key)); e != nil {
			return e
		}
		var previousHash string
		var previous []byte
		e := tx.QueryRow(ctx, `select request_hash,response from xhsky_c_request where tenant_id=$1 and actor_id=$2 and action='copy-send' and key=$3`,
			sub.TenantID, sub.UserID, key).Scan(&previousHash, &previous)
		if e == nil {
			if previousHash != hash {
				return problem(409, "同键复制参数不同")
			}
			return json.Unmarshal(previous, &out)
		}
		if e != pgx.ErrNoRows {
			return e
		}
		seen := map[int64]bool{}
		for i, id := range ids {
			if seen[id] {
				return problem(422, "选择存在重复ID")
			}
			seen[id] = true
			row, err := s.scopedRow(ctx, tx, sub, "sys_message", id, true)
			if err != nil {
				return err
			}
			if integer(row["version"]) != versions[i] {
				return conflict()
			}
			var dest int64
			err = tx.QueryRow(ctx, `insert into sys_message(sys_client_id,sys_org_id,msgtype,priorityrule,subject,body_text,body_html,
 recipient_cnt,success_cnt,state,scheduletime,source_message_id,dispatch_key,ownerid,modifierid,creationdate,modifieddate)
 select sys_client_id,sys_org_id,msgtype,priorityrule,subject,body_text,body_html,recipient_cnt,0,'1',now(),id,$3,$4,$4,now(),now()
 from sys_message where id=$1 and sys_client_id=$2 returning id`, id, sub.TenantID, "copy:"+key+":"+fmt.Sprint(id), sub.UserID).Scan(&dest)
			if err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `insert into sys_message_addr(sys_client_id,sys_org_id,sys_message_id,sys_recipient_id,description,addr,rectype,state)
 select sys_client_id,sys_org_id,$2,sys_recipient_id,description,addr,rectype,'1' from sys_message_addr where sys_message_id=$1`, id, dest)
			if err != nil {
				return err
			}
			run, err := s.enqueueMessage(ctx, tx, sub, dest, "copy:"+key+":"+fmt.Sprint(id))
			if err != nil {
				return err
			}
			out = append(out, map[string]any{"source_id": id, "message_id": dest, "run_id": run.RunID})
		}
		_, e = tx.Exec(ctx, `insert into xhsky_c_request(tenant_id,actor_id,action,key,request_hash,response)
        values($1,$2,'copy-send',$3,$4,$5)`, sub.TenantID, sub.UserID, key, hash, bodyJSON(out))
		return e
	})
	return out, err
}
func (s *Service) VoidMessage(ctx context.Context, sub Subject, id, version int64, active bool) error {
	return s.transact(ctx, func(tx pgx.Tx) error {
		if err := s.Auth.Authorize(ctx, tx, sub, Resource{Table: "sys_message", ID: id}, "V"); err != nil {
			return err
		}
		row, err := s.scopedRow(ctx, tx, sub, "sys_message", id, true)
		if err != nil {
			return err
		}
		if integer(row["version"]) != version {
			return conflict()
		}
		value := "N"
		if active {
			value = "Y"
		}
		_, err = tx.Exec(ctx, "update sys_message set isactive=$2,version=version+1,modifieddate=$3 where id=$1", id, value, time.Now())
		return err
	})
}

// AttachmentPort is supplied by the file owner; raw legacy URLs never become browser links.
type AttachmentPort interface {
	MessageDownload(context.Context, pgx.Tx, Subject, int64, string) (map[string]any, error)
}

func (s *Service) MessageLink(ctx context.Context, sub Subject, id int64, attachment bool) (map[string]any, error) {
	var out map[string]any
	err := s.transact(ctx, func(tx pgx.Tx) error {
		if err := s.Auth.Authorize(ctx, tx, sub, Resource{Table: "sys_message", ID: id}, "Q"); err != nil {
			return err
		}
		row, err := s.scopedRow(ctx, tx, sub, "sys_message", id, false)
		if err != nil {
			return err
		}
		if attachment {
			if textValue(row["attachurl"]) == "" {
				out = map[string]any{"kind": "none", "message": "没有附件"}
				return nil
			}
			if s.Attachments == nil {
				return problem(422, "附件授权服务尚未接入")
			}
			out, err = s.Attachments.MessageDownload(ctx, tx, sub, id, textValue(row["attachurl"]))
			return err
		}
		out = map[string]any{"kind": "none", "message": "只有对象监控器才能定位"}
		parts := strings.Split(textValue(row["eventinfo"]), "_")
		if len(parts) != 2 {
			return nil
		}
		tableID, recordID := integer(parts[0]), integer(parts[1])
		table := meta.TableName(tableID)
		if table == "" || recordID <= 0 {
			return nil
		}
		if err = s.Auth.Authorize(ctx, tx, sub, Resource{Table: table, ID: recordID}, "Q"); err != nil {
			return err
		}
		if Owned(table) {
			if _, err = s.scopedRow(ctx, tx, sub, table, recordID, false); err != nil {
				return err
			}
		} else {
			if meta.Check(table, "id") != nil {
				return problem(404, "触发对象尚未发布")
			}
			var exists bool
			if err = tx.QueryRow(ctx, "select exists(select 1 from "+ident(table)+" where id=$1)", recordID).Scan(&exists); err != nil {
				return err
			}
			if !exists {
				return problem(404, "触发对象不存在或不可访问")
			}
		}
		out = map[string]any{"kind": "object", "table": table, "table_id": tableID, "record_id": recordID}
		return nil
	})
	return out, err
}

// RecordLocalMessage records one SMS (sys_message + sys_message_addr) for local-recording
// delivery and queues it like a notice. Used by the 短信报表 job (R4 T11).
func (s *Service) RecordLocalMessage(ctx context.Context, tx pgx.Tx, sub Subject, subject, body, event string,
	addresses []string, key string) (int64, error) {
	var message int64
	err := tx.QueryRow(ctx, `insert into sys_message(sys_client_id,sys_org_id,msgtype,priorityrule,subject,recipient_cnt,
 success_cnt,state,eventinfo,scheduletime,body_text,ownerid,modifierid,creationdate,modifieddate)
 values($1,$2,'sms','3',$3,$4,0,'1',$5,now(),$6,$7,$7,now(),now()) returning id`, sub.TenantID, sub.OrgID,
		subject, len(addresses), event, body, sub.UserID).Scan(&message)
	if err != nil {
		return 0, err
	}
	for i, address := range addresses {
		if _, err = tx.Exec(ctx, `insert into sys_message_addr(sys_client_id,sys_org_id,sys_message_id,
 sys_recipient_id,addr,rectype,state,creationdate,modifieddate) values($1,$2,$3,$4,$5,'1','1',now(),now())`,
			sub.TenantID, sub.OrgID, message, i+1, address); err != nil {
			return 0, err
		}
	}
	_, err = s.enqueueMessage(ctx, tx, sub, message, key)
	return message, err
}
