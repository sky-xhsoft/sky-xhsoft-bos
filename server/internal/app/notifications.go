package app

import (
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/workflow"
)

// 消息中心 (2026-11-14, user: the workflow messages and notices were too crude). The top
// bar panel has three tabs; every item has a readable title, a summary and the record it
// opens. Read state is per user (xhsky_notification_read, migration 0851).
//
//	approval  待我审批: the caller's pending approval phases (the workflow inbox)
//	workflow  工作流通知: outcomes of documents the caller takes part in
//	job       后台任务: the caller's finished background jobs

type notificationItem struct {
	Event      string `json:"-"`
	OpenRecord bool   `json:"open_record,omitempty"`
	Status     string `json:"-"`
	Key        string `json:"key"`
	Category   string `json:"category"`
	Title      string `json:"title"`
	Summary    string `json:"summary"`
	Actor      string `json:"actor,omitempty"`
	Time       string `json:"time"`
	Unread     bool   `json:"unread"`
	Tone       string `json:"tone"` // primary | success | danger | warning | neutral
	Table      string `json:"table,omitempty"`
	DocumentID int64  `json:"document_id,omitempty"`
	PhaseID    int64  `json:"phase_id,omitempty"`
}

var notificationKey = regexp.MustCompile(`^(phase|notice|job):[0-9]+$`)

func (a *App) registerNotifications() {
	a.route("GET /api/b/notification-settings", true, a.notificationSettings)
	a.route("PUT /api/b/notification-settings/{kind}", true, a.notificationSettings)
	a.route("GET /api/c/me/feed", true, a.portalNotificationFeed)
	a.route("GET /api/me/notifications", true, a.notifications)
	a.route("POST /api/me/notifications/read", true, a.readNotifications)
}

func (a *App) notifications(w http.ResponseWriter, r *http.Request) error {
	limit, err := bound(r.URL.Query().Get("limit"), 20, 200)
	if err != nil {
		return err
	}
	read, err := a.readKeys(r)
	if err != nil {
		return err
	}
	feed, err := a.notificationFeed(r, read, limit, nil)
	if err != nil {
		return err
	}
	write(w, 200, map[string]any{"approval": feed.Items["approval"], "workflow": feed.Items["workflow"], "job": feed.Items["job"], "counts": feed.Counts, "unread": feed.Unread, "sources": feed.Sources})
	return nil
}

type feedSource struct {
	Events   map[string]meta.NotificationText `json:"-"`
	Category string                           `json:"category_key"`
	Key      string                           `json:"key"`
	Title    string                           `json:"title"`
	Empty    string                           `json:"empty_text"`
	Subject  string                           `json:"-"`
	Body     string                           `json:"-"`
}
type notificationFeed struct {
	Items          map[string][]notificationItem
	Counts, Unread map[string]int
	Sources        []feedSource
	Keys           []string
}

func (a *App) notificationFeed(r *http.Request, read map[string]bool, limit int, selected map[string][]int64) (notificationFeed, error) {
	feed := notificationFeed{Items: map[string][]notificationItem{"approval": {}, "workflow": {}, "job": {}}, Counts: map[string]int{"approval": 0, "workflow": 0, "job": 0}, Unread: map[string]int{"approval": 0, "workflow": 0, "job": 0}}
	rows, err := a.db(r.Context()).Query(r.Context(), `select t.events,s.category_key,s.provider_key,s.label,coalesce(s.empty_text,''),t.subject,t.body from xhsky_meta_runtime.sys_notification_source s join xhsky_meta_runtime.sys_notification_template t on t.id=s.template_ref
 where s.isactive='Y' and t.isactive='Y' and t.kind='feed' and t.channel='local-recording' order by s.order_no,s.source_key`)
	if err != nil {
		return feed, err
	}
	feed.Sources, err = pgx.CollectRows(rows, pgx.RowToStructByPos[feedSource])
	if err != nil {
		return feed, err
	}
	for _, src := range feed.Sources {
		var items []notificationItem
		var keys []string
		ids := selected[src.Key]
		if selected != nil && len(ids) == 0 {
			continue
		}
		switch src.Key {
		case "approval":
			items, keys, err = a.approvalItems(r, min(limit, 200))
		case "workflow":
			items, err = a.workflowNoticeItems(r, read, limit, ids...)
		case "job":
			items, err = a.jobItems(r, read, limit, ids)
		default:
			return feed, fail(422, "通知来源未登记")
		}
		if err != nil {
			return feed, err
		}
		for i := range items {
			n := &items[i]
			render := strings.NewReplacer("{title}", n.Title, "{summary}", n.Summary, "{actor}", n.Actor)
			subject, body := src.Subject, src.Body
			if v, ok := src.Events[n.Event]; ok {
				subject, body = v.Subject, v.Body
			}
			n.Title, n.Summary = render.Replace(subject), render.Replace(body)
			n.Unread = !read[n.Key]
			if src.Key != "approval" {
				keys = append(keys, n.Key)
			}
		}
		feed.Items[src.Key] = items
		feed.Counts[src.Key] = len(keys)
		for _, k := range keys {
			if !read[k] {
				feed.Unread[src.Key]++
			}
		}
		feed.Keys = append(feed.Keys, keys...)
	}
	return feed, nil
}
func (a *App) portalNotificationFeed(w http.ResponseWriter, r *http.Request) error {
	feed, err := a.notificationFeed(r, nil, 20, nil)
	if err != nil {
		return err
	}
	items := []map[string]any{}
	for _, src := range feed.Sources {
		if src.Key == "approval" {
			continue
		}
		for _, n := range feed.Items[src.Key] {
			key, status := n.Key, "recorded"
			if src.Key == "job" {
				key = strings.TrimPrefix(key, "job:")
				status = n.Status
			}
			items = append(items, map[string]any{"id": key, "title": n.Title, "status": status, "priority": 3})
		}
	}
	sub, err := a.System.ResolveSubject(r.Context(), current(r).ID)
	if err != nil {
		return err
	}
	title, err := a.System.ResolveParameter(r.Context(), sub, "portal.message_title", "消息")
	if err != nil {
		title = "消息"
	}
	write(w, 200, map[string]any{"items": items, "title": title, "server_time": time.Now()})
	return nil
}

func (a *App) readKeys(r *http.Request) (map[string]bool, error) {
	rows, err := a.db(r.Context()).Query(r.Context(), "select item_key from xhsky_notification_read where user_id=$1", current(r).ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var key string
		if err = rows.Scan(&key); err != nil {
			return nil, err
		}
		out[key] = true
	}
	return out, rows.Err()
}

func (a *App) tableLabels(r *http.Request) (map[string]string, error) {
	rows, err := a.db(r.Context()).Query(r.Context(), "select lower(name),coalesce(nullif(description,''),name) from xhsky_meta_runtime.sys_table")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var name, label string
		if err = rows.Scan(&name, &label); err != nil {
			return nil, err
		}
		out[name] = label
	}
	return out, rows.Err()
}

func (a *App) approvalItems(r *http.Request, limit int) ([]notificationItem, []string, error) {
	var keys []string
	inbox, err := a.workflowFor(r).RecentInbox(r.Context(), current(r).ID, limit, func(id int64) { keys = append(keys, fmt.Sprint("phase:", id)) })
	if err != nil {
		return nil, nil, err
	}
	labels, err := a.tableLabels(r)
	if err != nil {
		return nil, nil, err
	}
	rows, _ := inbox["rows"].([]map[string]any)
	items := []notificationItem{}
	for _, row := range rows {
		table := str(row["table"])
		key := fmt.Sprint("phase:", number(row["id"]))
		summary := "待您审批"
		if phase := str(row["phase"]); phase != "" {
			summary += " · " + phase
		}
		if brief := strings.TrimSpace(str(row["brief"])); brief != "" {
			summary += "（" + brief + "）"
		}
		items = append(items, notificationItem{Event: "PENDING", Key: key, Category: "approval", Title: documentTitle(labels[table], row["name"], row["documentId"]),
			Summary: summary, Actor: str(row["process"]), Time: str(row["createdAt"]), Tone: "primary",
			Table: table, DocumentID: number(row["documentId"]), PhaseID: number(row["id"])})
	}
	return items, keys, nil
}

func documentTitle(label string, name, id any) string {
	text := strings.TrimSpace(str(name))
	if text == "" || text == "<nil>" {
		text = fmt.Sprint(id)
	}
	if label == "" {
		return text
	}
	return label + " " + text
}

func (a *App) workflowNoticeItems(r *http.Request, read map[string]bool, limit int, ids ...int64) ([]notificationItem, error) {
	labels, err := a.tableLabels(r)
	if err != nil {
		return nil, err
	}
	var cursor int64
	items := []notificationItem{}
	batch := min(limit, workflow.StateReadLimit)
	executed := map[int64]bool{}
	for len(items) < limit {
		rows, err := a.db(r.Context()).Query(r.Context(), `select n.id,n.kind,n.document_table,n.document_id,coalesce(i.id,0),
 n.created_at,coalesce(u.display_name,u.username,''),
 coalesce(i.last_comments,''),coalesce(n.payload->>'execution_message',case
 when n.kind='BUSINESS_SUBMITTED' and e.state in ('succeeded','reversed') then e.message
 when n.kind='BUSINESS_SUBMIT_FAILED' and e.state='failed' and e.attempts::text=split_part(n.event_key,':',4) then e.message end,''),w.id
 from xhsky_c_notification n left join xhsky_user u on u.id=n.actor_id
 join xhsky_user recipient on recipient.id=$1 and recipient.sys_client_id=n.tenant_id and n.tenant_id>0
 join d_workflow_round w on w.document_table=n.document_table and w.document_id=n.document_id
   and w.id::text=split_part(n.event_key,':',1) and w.tenant_id=n.tenant_id
 left join au_phaseinstance i on i.id=n.phase_id and i.round_id=w.id
 left join d_business_execution e on e.round_id=w.id
 where $1=any(n.recipients) and n.kind<>'AUDITING' and ($4::bigint[] is null or n.id=any($4)) and ($3::bigint=0 or n.id<$3) order by n.id desc limit $2`, current(r).ID, batch, cursor, ids)
		if err != nil {
			return nil, err
		}
		type receipt struct {
			id, document, phase, round              int64
			kind, table, actor, comments, execution string
			at                                      time.Time
		}
		data, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (receipt, error) {
			var n receipt
			err := row.Scan(&n.id, &n.kind, &n.table, &n.document, &n.phase, &n.at, &n.actor, &n.comments, &n.execution, &n.round)
			return n, err
		})
		if err != nil {
			return nil, err
		}
		if len(data) == 0 {
			break
		}
		cursor = data[len(data)-1].id
		keys := make([]workflow.DocumentKey, len(data))
		for i, n := range data {
			keys[i] = workflow.DocumentKey{Table: n.table, ID: n.document}
		}
		tx := a.db(r.Context()).(pgx.Tx)
		states, err := a.Workflow.DocumentStates(r.Context(), tx, current(r).ID, keys)
		if err != nil {
			return nil, err
		}
		var phases []int64
		for i, n := range data {
			if _, ok := states[keys[i]]; ok && n.phase > 0 {
				phases = append(phases, n.phase)
			}
		}
		phaseLabels, err := a.workflowPhaseLabels(r.Context(), tx, current(r).ID, phases)
		if err != nil {
			return nil, err
		}
		for i, n := range data {
			state, ok := states[keys[i]]
			if !ok {
				continue
			}
			if n.kind == "BUSINESS_SUBMITTED" || n.kind == "BUSINESS_SUBMIT_FAILED" {
				executed[n.round] = true
			} else if n.kind == "WORKFLOW_APPROVED" && executed[n.round] {
				continue
			}
			summary, tone := workflowSummary(n.kind, phaseLabels[n.phase], n.comments, n.execution)
			key := fmt.Sprint("notice:", n.id)
			items = append(items, notificationItem{Event: n.kind, Key: key, Category: "workflow", Title: documentTitle(labels[n.table], state.Name, n.document),
				Summary: summary, Actor: n.actor, Time: n.at.Format(time.RFC3339), Unread: !read[key], Tone: tone, Table: n.table, DocumentID: n.document, PhaseID: n.phase})
		}
		if len(data) < batch {
			break
		}
	}
	reminders, err := a.timeNoticeItems(r, read, limit, ids)
	if err != nil {
		return nil, err
	}
	items = append(items, reminders...)
	sort.SliceStable(items, func(i, j int) bool {
		left, _ := time.Parse(time.RFC3339, items[i].Time)
		right, _ := time.Parse(time.RFC3339, items[j].Time)
		return left.After(right)
	})
	return items[:min(len(items), limit)], nil
}

// workflowSummary turns a notice kind into the sentence shown to people.
func workflowSummary(kind, phase, comments, execution string) (string, string) {
	switch kind {
	case "WORKFLOW_APPROVED":
		return "审批已通过", "success"
	case "BUSINESS_SUBMITTED":
		switch {
		case execution == "":
			return "审批已通过，提交程序已执行", "success"
		case strings.HasPrefix(execution, "审批通过") || strings.HasPrefix(execution, "审批已通过"):
			return execution, "success"
		}
		return "审批已通过，" + execution, "success"
	case "BUSINESS_SUBMIT_FAILED":
		if execution != "" {
			return "审批已通过，但提交程序失败：" + execution + "，可在单据上重试", "danger"
		}
		return "审批已通过，但提交程序失败，可在单据上重试", "danger"
	case "REJECT":
		text := "已被驳回"
		if phase != "" {
			text += "（" + phase + "）"
		}
		switch comments = strings.TrimPrefix(comments, "(驳回)"); comments {
		case "", "单据被驳回", "单据待审批":
		case "Timeout":
			text += "：审批超时"
		case "审核人数不足，单据被驳回":
			text += "：审核人数不足"
		default:
			text += "：" + comments
		}
		return text + "，可修改后重新提交", "danger"
	case "WITHDRAW":
		return "审批已撤回", "info"
	case "UNSUBMIT":
		return "已取消提交，单据回到未提交状态", "warning"
	}
	return "工作流状态已更新", "neutral"
}

var jobLabels = map[string]string{"list.result": "修改结果集", "list.import": "导入", "workflow.timeout": "审批超时处理", "system.echo": "本地演示程序", reportHandler: "多维数据表"}

func (a *App) jobItems(r *http.Request, read map[string]bool, limit int, ids []int64) ([]notificationItem, error) {
	rows, err := a.db(r.Context()).Query(r.Context(), `select id,case when handler_key='list.import' and exists (
 select 1 from a_list_operation op where op.id=run.params->>'operation_id' and op.actor_id=run.actor_id and op.kind='result'
 ) then 'list.result' else handler_key end,status,coalesce(message,''),coalesce(finished_at,created_at)
 from xhsky_c_job_run run where actor_id=$1 and ($3::bigint[] is null or run.id=any($3)) and status in('succeeded','failed','timed_out','cancelled','unknown')
 and exists(select from xhsky_user u where u.id=$1 and run.tenant_id=u.sys_client_id and run.org_id=u.sys_org_id)
 order by id desc limit $2`, current(r).ID, limit, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []notificationItem{}
	for rows.Next() {
		var id int64
		var handler, status, message string
		var at time.Time
		if err = rows.Scan(&id, &handler, &status, &message, &at); err != nil {
			return nil, err
		}
		title := jobLabels[handler]
		if title == "" {
			title = "后台任务"
		}
		states := map[string][2]string{"succeeded": {"已完成", "success"}, "failed": {"失败", "danger"},
			"timed_out": {"超时", "danger"}, "cancelled": {"已取消", "neutral"}, "unknown": {"结果未知", "warning"}}
		state := states[status]
		summary := state[0]
		if message != "" {
			summary += "：" + message
		}
		key := fmt.Sprint("job:", id)
		items = append(items, notificationItem{Event: status, Key: key, Category: "job", Status: status, Title: fmt.Sprintf("%s #%d", title, id),
			Summary: summary, Time: at.Format(time.RFC3339), Unread: !read[key], Tone: state[1]})
	}
	return items, rows.Err()
}

// readNotifications marks the given keys read; {"all": true} marks every item the panel lists.
func (a *App) readNotifications(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Keys []string `json:"keys"`
		All  bool     `json:"all"`
	}
	if err := decode(w, r, &body); err != nil {
		return err
	}
	keys := body.Keys
	if len(keys) > 1000 {
		return fail(422, "一次最多标记 1000 条")
	}
	var selected map[string][]int64
	limit := 200
	if !body.All {
		selected = map[string][]int64{}
		limit = max(1, len(keys))
		for _, key := range keys {
			prefix, raw, _ := strings.Cut(key, ":")
			id, err := rowID(raw)
			if !notificationKey.MatchString(key) || err != nil {
				return fail(422, "消息标识无效")
			}
			category := map[string]string{"phase": "approval", "notice": "workflow", "job": "job"}[prefix]
			selected[category] = append(selected[category], id)
		}
	}
	feed, err := a.notificationFeed(r, nil, limit, selected)
	if err != nil {
		return err
	}
	if body.All {
		keys = feed.Keys
	} else {
		visible := map[string]bool{}
		for _, k := range feed.Keys {
			visible[k] = true
		}
		for _, k := range keys {
			if !visible[k] {
				return fail(403, "通知来源已停用或消息不可见")
			}
		}
	}
	if _, err := a.db(r.Context()).Exec(r.Context(), `insert into xhsky_notification_read(user_id,item_key)
 select $1,k from unnest($2::text[]) k on conflict do nothing`, current(r).ID, keys); err != nil {
		return err
	}
	write(w, 200, map[string]any{"read": len(keys)})
	return nil
}
