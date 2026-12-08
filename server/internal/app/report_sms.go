package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/published"
	"xh-sky/server/internal/security"
	"xh-sky/server/internal/system"
	"xh-sky/server/internal/timerule"
)

type smsReportParams struct {
	Table      string `json:"table"`
	Filter     string `json:"filter"`
	Sort       string `json:"sort,omitempty"`
	Direction  string `json:"direction,omitempty"`
	Lines      int    `json:"lines"`
	ReportName string `json:"reportname"`
	RecordNo   string `json:"recordno,omitempty"`
	GroupID    int64  `json:"group_id,omitempty"`
	Actor      int64  `json:"actor_id,omitempty"`
	Tenant     int64  `json:"tenant_id,omitempty"`
	Org        int64  `json:"org_id,omitempty"`
	Version    string `json:"binding_version,omitempty"`
}

func (in smsReportParams) matchesSubject(sub system.Subject) bool {
	return in.Actor == sub.UserID && in.Tenant == sub.TenantID && in.Org == sub.OrgID
}

func smsError(status int, msg string) error { return &system.Error{Status: status, Message: msg} }

func (a *App) smsReportAllowed(ctx context.Context, db security.DB, tableID, user int64) (bool, error) {
	var source string
	err := db.QueryRow(ctx, `select coalesce((select lower(src.name) from xhsky_meta_runtime.sys_table h join xhsky_meta_runtime.sys_sms_report_binding b on b.sys_table_id=h.id
 join xhsky_meta_runtime.sys_table src on src.id=b.report_or_view_ref and src.isactive='Y'
 join xhsky_meta_runtime.sys_processqueue q on q.id=b.queue_id and q.isactive='Y'
 join xhsky_meta_runtime.sys_process p on p.id=b.sys_process_id and p.isactive='Y' and p.handler_key='sms.report' and p.handler_version='1'
 where h.id=$1 and h.issms='Y' and b.isactive='Y' and (b.template_ref is null or exists(select from xhsky_meta_runtime.sys_notification_template t
 where t.id=b.template_ref and t.isactive='Y' and t.channel='local-recording')) and exists(select from public.xhsky_user where id=$2 and issms='Y' and isactive)),'')`, tableID, user).Scan(&source)
	if err != nil || source == "" {
		return false, err
	}
	decision, err := (security.Service{DB: db}).Authorize(ctx, security.Subject{UserID: user}, security.Resource{Table: source}, security.Query)
	return decision.Allowed, err
}
func smsRequest(ctx context.Context, tx pgx.Tx, user int64, table string, q url.Values) *http.Request {
	ctx = system.WithTx(context.WithValue(context.WithValue(ctx, transactionKey{}, tx), userKey, identity{ID: user}), tx)
	ctx = context.WithValue(ctx, decisionMemoKey, &decisionMemo{m: map[string]security.Decision{}})
	r, _ := http.NewRequestWithContext(ctx, "GET", "/api/data/"+url.PathEscape(table)+"?"+q.Encode(), nil)
	r.SetPathValue("table", table)
	return r
}
func (in smsReportParams) validate() error {
	if !meta.ValidIdentifier(in.Table) || in.Lines < 1 || in.Lines > 200 || len([]rune(in.ReportName)) > 80 || len([]rune(in.RecordNo)) > 80 || in.GroupID < 0 {
		return smsError(422, "短信报表表名、行数、名称、记录号或用户组无效")
	}
	var filter map[string]json.RawMessage
	if len(in.Filter) > 12000 || json.Unmarshal([]byte(in.Filter), &filter) != nil || filter == nil {
		return smsError(422, "查询条件无效")
	}
	return nil
}
func (a *App) smsPlan(ctx context.Context, tx pgx.Tx, sub system.Subject, in smsReportParams, legacy bool) (published.SMSPlan, error) {
	var p published.SMSPlan
	if err := in.validate(); err != nil {
		return p, err
	}
	if err := a.allow(smsRequest(ctx, tx, sub.UserID, in.Table, nil), in.Table, "Q"); err != nil {
		return p, smsError(403, "请求人没有报表查询权限")
	}
	var host int64
	err := tx.QueryRow(ctx, `select t.id from xhsky_meta_runtime.sys_table t, public.xhsky_user u where lower(t.name)=$1 and t.isactive='Y' and t.issms='Y'
 and u.id=$2 and u.isactive and u.issms='Y' and u.sys_client_id=$3 and u.sys_org_id=$4`, in.Table, sub.UserID, sub.TenantID, sub.OrgID).Scan(&host)
	if err == pgx.ErrNoRows {
		return p, smsError(403, "没有短信报表权限（表与用户都需要开启短信）")
	}
	if err != nil {
		return p, err
	}
	if legacy {
		p = published.SMSPlan{SMSBinding: published.SMSBinding{Host: host, Source: host, Policy: "admin_group"}, SourceName: in.Table}
		var disabled bool
		if err = tx.QueryRow(ctx, "select exists(select from xhsky_meta_runtime.sys_sms_report_binding where sys_table_id=$1 and isactive='N')", host).Scan(&disabled); err != nil {
			return p, err
		}
		if disabled {
			return p, smsError(422, "短信报表绑定已停用")
		}
	} else {
		p, err = published.ResolveSMSPlan(ctx, tx, host, false)
		if err == pgx.ErrNoRows || err == nil && p.Active != "Y" {
			return p, smsError(422, "短信报表绑定缺失或已停用")
		}
		var invalid *published.ValidationError
		if errors.As(err, &invalid) {
			return p, smsError(422, invalid.Issues[0].Reason)
		}
		if err != nil {
			return p, err
		}
	}
	if in.GroupID != 0 {
		var ok bool
		if p.Policy != "admin_group" {
			return p, smsError(403, "当前收件人策略不允许指定组")
		}
		err = tx.QueryRow(ctx, `select exists(select from public.b_security_admin where user_id=$1) and exists(select from public.xhsky_group where id=$2 and sys_client_id=$3 and isactive)`, sub.UserID, in.GroupID, sub.TenantID).Scan(&ok)
		if err != nil {
			return p, err
		}
		if !ok {
			return p, smsError(403, "只有管理员可以指定本租户的有效接收组")
		}
	}
	return p, nil
}

type smsJob struct {
	localJob
	jobs applicationJobs
}

func (j smsJob) AuthorizeTarget(ctx context.Context, tx pgx.Tx, sub system.Subject, queue, process, run int64, raw json.RawMessage) error {
	var in smsReportParams
	if err := json.Unmarshal(raw, &in); err != nil {
		return smsError(422, "短信报表参数无效")
	}
	legacy := in.Version == ""
	if legacy {
		var ok bool
		err := tx.QueryRow(ctx, `select exists(select from public.xhsky_sms_report_legacy where run_id=$1 and queue_id=$2 and process_id=$3 and actor_id=$4 and params=$5)`, run, queue, process, sub.UserID, raw).Scan(&ok)
		if err != nil {
			return err
		}
		if !ok {
			return smsError(403, "未知的历史短信作业")
		}
	}
	p, err := j.jobs.app.smsPlan(ctx, tx, sub, in, legacy)
	if err != nil {
		return err
	}
	scope, args := system.Scope("sys_process", sub, 3)
	var available bool
	err = tx.QueryRow(ctx, `select exists(select from xhsky_meta_runtime.sys_process where id=$1 and isactive='Y' and handler_key='sms.report' and handler_version='1' and `+scope+
		`) and exists(select from xhsky_meta_runtime.sys_processqueue where id=$2 and isactive='Y' and `+scope+")", append([]any{process, queue}, args...)...).Scan(&available)
	if err != nil {
		return err
	}
	if !available {
		return smsError(403, "短信程序或队列已失效，或不在执行身份范围")
	}
	if !legacy && (p.Version() != in.Version || !in.matchesSubject(sub) || p.Queue != queue || p.Process != process) {
		return smsError(403, "短信绑定版本、执行目标或身份已变更")
	}
	return nil
}
func (a *App) createSMSReport(w http.ResponseWriter, r *http.Request) error {
	m, err := a.load(r, "Q")
	if err != nil {
		return err
	}
	var in smsReportParams
	if err = decode(w, r, &in); err != nil {
		return err
	}
	in.Table = m.Name
	if in.Lines == 0 {
		in.Lines = 20
	}
	in.ReportName = strings.TrimSpace(in.ReportName)
	if in.ReportName == "" {
		in.ReportName = m.Label
	}
	in.ReportName = strings.NewReplacer(";", ",", "=", "-").Replace(in.ReportName)
	if in.Filter == "" {
		in.Filter = "{}"
	}
	ctx := r.Context()
	tx := a.db(ctx).(pgx.Tx)
	sub, err := taskSubject(ctx, tx, current(r).ID)
	if err != nil {
		return err
	}
	plan, err := a.smsPlan(ctx, tx, sub, in, false)
	if err != nil {
		return err
	}
	in.Actor, in.Tenant, in.Org, in.Version = sub.UserID, sub.TenantID, sub.OrgID, plan.Version()
	if _, err = a.smsProjection(ctx, tx, sub.UserID, in, plan, nil); err != nil {
		return err
	}
	params, _ := json.Marshal(in)
	key := r.Header.Get("Idempotency-Key")
	if key == "" {
		key = fmt.Sprint(time.Now().UnixNano())
	}
	run, err := a.System.EnqueueTx(ctx, tx, system.EnqueueRequest{Subject: sub, ProcessID: plan.Process, QueueID: plan.Queue, HandlerKey: "sms.report", HandlerVersion: "1", Params: params, IdempotencyKey: "sms.report:" + key})
	if err != nil {
		return err
	}
	write(w, 200, map[string]any{"message": "任务已生成", "run_id": run.RunID})
	return nil
}

type smsRow struct {
	id    int64
	cells map[string]string
	text  string
}

// Use the normal list predicates, scene projection and reference decoration under each reader.
func (a *App) smsProjection(ctx context.Context, tx pgx.Tx, user int64, in smsReportParams, p published.SMSPlan, ids []int64) ([]smsRow, error) {
	q := url.Values{"filter": {in.Filter}, "sort": {in.Sort}, "direction": {in.Direction}}
	r := smsRequest(ctx, tx, user, p.SourceName, q)
	if p.Source != p.Host {
		if err := a.allow(r, in.Table, "Q"); err != nil {
			return nil, err
		}
	}
	m, err := a.load(r, "Q")
	if err != nil {
		return nil, err
	}
	query, err := a.prepareListQuery(r, m)
	if err != nil {
		return nil, err
	}
	if big, err := a.bigTableWithoutFilter(r, m); err != nil {
		return nil, err
	} else if big {
		return nil, smsError(422, bigTableMessage)
	}
	if ids != nil {
		query.args = append(query.args, ids)
		query.where += fmt.Sprintf(" and id=any($%d::bigint[])", len(query.args))
	}
	query.args = append(query.args, in.Lines)
	sql := "select row_to_json(s) from (select " + project(m) + " from " + meta.DataRelation(ctx, m.Name) + " where " + query.where + " order by " + query.order + fmt.Sprintf(" limit $%d) s", len(query.args))
	rs, err := tx.Query(ctx, sql, query.args...)
	if err != nil {
		return nil, err
	}
	rows, err := pgx.CollectRows(rs, func(rr pgx.CollectableRow) (map[string]any, error) {
		var raw []byte
		if err := rr.Scan(&raw); err != nil {
			return nil, err
		}
		var row map[string]any
		d := json.NewDecoder(bytes.NewReader(raw))
		d.UseNumber()
		if err := d.Decode(&row); err != nil {
			return nil, err
		}
		projectRow(m, row, 4)
		return row, nil
	})
	if err != nil {
		return nil, err
	}
	if err = a.decorate(r, m, rows); err != nil {
		return nil, err
	}
	var cols []Field
	scenes := []int{8, 4}
	// Compare the sender's exact cells against everything this recipient can read in the list.
	if ids != nil {
		scenes = []int{4}
	}
	for _, pos := range scenes {
		for _, f := range m.Fields {
			if f.Expr != "" && !f.Password && f.Obtain != "password" && f.Key != "id" && bit(f.Mask, pos) {
				cols = append(cols, f)
			}
		}
		if len(cols) > 0 {
			break
		}
	}
	out := make([]smsRow, 0, len(rows))
	for _, row := range rows {
		line := smsRow{id: number(row["id"]), cells: map[string]string{}}
		if line.id <= 0 {
			return nil, smsError(422, "短信报表缺少有效记录标识")
		}
		if p.Source != p.Host {
			if err = a.authorizeRecord(r, in.Table, "Q", line.id); err != nil {
				return nil, err
			}
		}
		var parts []string
		for _, f := range cols {
			v := row[f.Key+"_label"]
			if v == nil {
				v = row[f.Key]
			}
			if v == nil || v == "" {
				continue
			}
			line.cells[f.Key] = fmt.Sprint(v)
			parts = append(parts, f.Label+":"+fmt.Sprint(v))
		}
		line.text = strings.Join(parts, " ")
		out = append(out, line)
	}
	return out, nil
}

func smsReportName(name string, now time.Time) string {
	return strings.NewReplacer(
		"$Y", fmt.Sprintf("%dy", now.Year()),
		"$M", fmt.Sprintf("%02dM", int(now.Month())),
		"$D", fmt.Sprintf("%02dd", now.Day()),
		"$H", fmt.Sprintf("%02dh", now.Hour()),
		"$m", fmt.Sprintf("%02dm", now.Minute()),
	).Replace(name)
}

func (j applicationJobs) smsReport(ctx context.Context, tx pgx.Tx, rc system.RunContext) (system.JobResult, error) {
	var in smsReportParams
	var result system.JobResult
	if err := json.Unmarshal(rc.Params, &in); err != nil {
		return result, err
	}
	p, err := j.app.smsPlan(ctx, tx, rc.Subject, in, in.Version == "")
	if err != nil {
		return result, err
	}
	if in.Version != "" && (!in.matchesSubject(rc.Subject) || in.Version != p.Version()) {
		return result, smsError(403, "短信绑定版本或请求身份已变更")
	}
	if _, err = tx.Exec(ctx, "select pg_advisory_xact_lock(hashtextextended($1,0))", "sms.report:"+rc.RunID); err != nil {
		return result, err
	}
	err = tx.QueryRow(ctx, "select message,receipt from public.xhsky_sms_report_receipt where run_id=$1", rc.RunID).Scan(&result.Message, &result.Receipt)
	if err == nil {
		return result, nil
	}
	if err != pgx.ErrNoRows {
		return result, err
	}
	rows, err := j.app.smsProjection(ctx, tx, rc.Subject.UserID, in, p, nil)
	if err != nil {
		return result, reportJobError(err)
	}
	ids := make([]int64, 0, len(rows))
	targets := []int64{rc.Subject.UserID}
	if p.Policy == "template" {
		targets = nil
	}
	scan := timeScan{app: j.app, tx: tx, sub: rc.Subject}
	now := time.Now()
	name := smsReportName(in.ReportName, now)
	var body strings.Builder
	for i, row := range rows {
		ids = append(ids, row.id)
		line := row.text
		if p.Policy == "template" {
			var locked int64
			if err = tx.QueryRow(ctx, "select id from public."+meta.Quote(p.Storage)+" where id=$1 for share", row.id).Scan(&locked); err == pgx.ErrNoRows {
				return result, smsError(403, "整份短信报表拒投：来源记录已变化")
			} else if err != nil {
				return result, err
			}
			uid, err := scan.recipient(ctx, timerule.Plan{Form: p.SourceName, RecipientPath: p.Path}, row.id, "notify")
			if err != nil {
				return result, err
			}
			if uid == 0 {
				return result, smsError(403, "整份短信报表拒投：无法确认模板收件人及其读取权限")
			}
			targets = append(targets, uid)
			render := ruleMessageRenderer(row.id, now, smsReportName(in.ReportName, now))
			line = render.Replace(p.Text.Body) + " " + line
			// A per-record template subject stays with its corresponding row in a multi-row report.
			if len(rows) == 1 {
				name = render.Replace(p.Text.Subject)
			} else {
				line = render.Replace(p.Text.Subject) + " " + line
			}
		}
		fmt.Fprintf(&body, "%d. %s\n", i+1, line)
	}
	if len(rows) == 0 {
		body.WriteString("（无数据）\n")
	}
	rs, err := tx.Query(ctx, `select u.id,u.sys_client_id,coalesce(nullif(btrim(u.phone2),''),nullif(btrim(u.phone),''))
 from public.xhsky_user u where u.isactive and (($1::bigint=0 and u.id=any($2::bigint[])) or ($1<>0 and exists(select from public.xhsky_group_user gu where gu.group_id=$1 and gu.user_id=u.id)))
 order by u.id for share of u`, in.GroupID, targets)
	if err != nil {
		return result, err
	}
	type recipient struct {
		id, tenant int64
		phone      *string
	}
	users, err := pgx.CollectRows(rs, func(r pgx.CollectableRow) (recipient, error) {
		var u recipient
		err := r.Scan(&u.id, &u.tenant, &u.phone)
		return u, err
	})
	if err != nil {
		return result, err
	}
	deny := smsError(403, "整份短信报表拒投：收件人无法读取报表全部数据")
	if in.GroupID == 0 {
		expected := map[int64]bool{}
		for _, id := range targets {
			expected[id] = true
		}
		if len(users) != len(expected) {
			return result, smsError(403, "整份短信报表拒投：已解析的收件人失效")
		}
	}
	var addresses []string
	for _, u := range users {
		if u.tenant != rc.Subject.TenantID {
			return result, deny
		}
		if u.id != rc.Subject.UserID {
			visible, err := j.app.smsProjection(ctx, tx, u.id, in, p, ids)
			if err != nil || !smsRowsVisible(rows, visible) {
				return result, deny
			}
		}
		if u.phone != nil {
			addresses = append(addresses, *u.phone)
		}
	}
	if len(addresses) == 0 {
		return result, smsError(422, "接收人没有手机号码或没有有效收件人")
	}
	message, err := j.app.System.RecordLocalMessage(ctx, tx, rc.Subject, name, body.String(), strings.ToUpper(in.Table)+"_"+in.RecordNo, addresses, "sms.report:"+rc.RunID)
	if err != nil {
		return result, err
	}
	receipt, _ := json.Marshal(map[string]any{"message_id": message, "recipients": len(addresses), "binding_version": in.Version, "actor_id": rc.Subject.UserID, "tenant_id": rc.Subject.TenantID, "org_id": rc.Subject.OrgID})
	result = system.JobResult{Message: fmt.Sprintf("短信报表已生成本地短信记录（%d 位接收人）", len(addresses)), Receipt: receipt}
	_, err = tx.Exec(ctx, "insert into public.xhsky_sms_report_receipt(run_id,message,receipt) values($1,$2,$3)", rc.RunID, result.Message, result.Receipt)
	return result, err
}
func smsRowsVisible(report, visible []smsRow) bool {
	if len(report) != len(visible) {
		return false
	}
	byID := map[int64]map[string]string{}
	for _, r := range visible {
		byID[r.id] = r.cells
	}
	for _, r := range report {
		cells, ok := byID[r.id]
		if !ok {
			return false
		}
		for k, v := range r.cells {
			if got, ok := cells[k]; !ok || v != got {
				return false
			}
		}
	}
	return true
}
