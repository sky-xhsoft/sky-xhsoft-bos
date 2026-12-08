package app

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/security"
)

func (a *App) timeNoticeItems(r *http.Request, read map[string]bool, limit int, ids []int64) ([]notificationItem, error) {
	ctx := r.Context()
	type notice struct {
		ID                      int64
		Table                   string
		Record                  int64
		Message, Stage, Subject string
		At                      time.Time
	}
	var items []notificationItem
	var cursor int64
	for len(items) < limit {
		rows, err := a.db(ctx).Query(ctx, `select n.id,n.document_table,n.document_id,n.payload->>'message',n.payload->>'stage',coalesce(n.payload->>'subject',''),n.created_at
		from xhsky_c_notification n join xhsky_user u on u.sys_client_id=n.tenant_id and u.id=$1
		join xhsky_meta_runtime.sys_table t on lower(t.name)=n.document_table and t.isactive='Y'
		where n.kind='TIME_RULE' and $1=any(n.recipients) and ($3::bigint[] is null or n.id=any($3))
		and ($4::bigint=0 or n.id<$4) order by n.id desc limit $2`, current(r).ID, limit, ids, cursor)
		if err != nil {
			return nil, err
		}
		notices, err := pgx.CollectRows(rows, pgx.RowToStructByPos[notice])
		if err != nil {
			return nil, err
		}
		for _, n := range notices {
			cursor = n.ID
			d, err := a.decision(r, n.Table, "Q", &n.Record)
			if timeAccessRevoked(err) {
				continue
			}
			if err != nil {
				return nil, err
			}
			if !d.Allowed {
				continue
			}
			key := fmt.Sprint("notice:", n.ID)
			title := "表单提醒"
			if n.Stage == "escalate" {
				title = "升级提醒"
			}
			if n.Subject != "" {
				title = n.Subject
			}
			items = append(items, notificationItem{Event: "TIME_RULE", OpenRecord: true, Key: key, Category: "workflow", Title: title, Summary: n.Message, Table: n.Table, DocumentID: n.Record,
				Tone: "warning", Time: n.At.Format(time.RFC3339), Unread: !read[key]})
			if len(items) == limit {
				break
			}
		}
		if len(notices) < limit {
			break
		}
	}
	return items, nil
}

// Configuration readers see receipts for records they can still open in their tenant.
func (a *App) timeReceipts(w http.ResponseWriter, r *http.Request, form int64) error {
	ctx := r.Context()
	rows, err := a.db(ctx).Query(ctx, `select rev.definition->>'Code',rev.definition->>'Form',x.version,x.record_id,x.record_version,case when x.event_occurrence is null then x.kind else split_part(x.kind,':',1)||':'||split_part(x.kind,':',2) end,x.due_at,x.recipient,x.status,x.attempts
        from xhsky_time.revision rev join xhsky_time.receipt x using(version)
        join xhsky_user u on u.id=$1 and u.sys_client_id=x.tenant_id
        where rev.form_id=$2 order by x.updated_at desc,x.record_id,x.kind limit 100`, current(r).ID, form)
	if err != nil {
		return err
	}
	type receipt struct {
		Code          string    `json:"code"`
		Form          string    `json:"form"`
		Version       int64     `json:"version"`
		Record        int64     `json:"record"`
		RecordVersion string    `json:"record_version"`
		Kind          string    `json:"kind"`
		Due           time.Time `json:"due"`
		Recipient     int64     `json:"recipient"`
		Status        string    `json:"status"`
		Attempts      int       `json:"attempts"`
	}
	candidates, err := pgx.CollectRows(rows, pgx.RowToStructByPos[receipt])
	if err != nil {
		return err
	}
	out := []receipt{}
	for _, x := range candidates {
		d, err := a.decision(r, x.Form, "Q", &x.Record)
		if timeAccessRevoked(err) {
			continue
		}
		if err != nil {
			return err
		}
		if d.Allowed {
			out = append(out, x)
		}
	}
	write(w, 200, out)
	return nil
}

func timeAccessRevoked(err error) bool {
	var e *security.Error
	return errors.As(err, &e) && (e.Status == 403 || e.Status == 404)
}
