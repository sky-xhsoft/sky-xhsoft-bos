package app

import (
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"net/http"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/published"
	"xh-sky/server/internal/security"
)

type smsDraft struct {
	published.SMSBinding
	Version string `json:"version"`
}
type smsChoice struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func (a *App) smsDraftReferences(r *http.Request, b published.SMSBinding) error {
	for _, ref := range []struct {
		table string
		id    int64
	}{{"sys_table", b.Source}, {"sys_process", b.Process}, {"sys_processqueue", b.Queue}} {
		if err := a.authorizeRecord(r, ref.table, "Q", ref.id); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) formSMSBinding(w http.ResponseWriter, r *http.Request) error {
	host, err := rowID(r.PathValue("id"))
	if err != nil {
		return err
	}
	ctx := meta.WithDraftData(r.Context())
	r = r.WithContext(ctx)
	tx := a.db(ctx).(pgx.Tx)
	if err = security.Capability(ctx, tx, security.Subject{UserID: current(r).ID}, "metadata.publish"); err != nil {
		return err
	}
	op := "Q"
	if r.Method == "PUT" {
		op = "M"
	}
	if err = a.authorizeRecord(r, "sys_table", op, host); err != nil {
		return err
	}
	var old smsDraft
	var raw []byte
	err = tx.QueryRow(ctx, "select to_jsonb(b)||jsonb_build_object('version',xmin::text) from public.sys_sms_report_binding b where sys_table_id=$1", host).Scan(&raw)
	if err != nil && err != pgx.ErrNoRows {
		return err
	}
	if len(raw) > 0 {
		if err = json.Unmarshal(raw, &old); err != nil {
			return err
		}
		if err = a.smsDraftReferences(r, old.SMSBinding); err != nil {
			return err
		}
	}
	if r.Method == "GET" {
		choices := map[string][]smsChoice{}
		for _, opt := range []struct{ key, table, name, condition string }{
			{"sources", "sys_table", "name", "(t.id=h.id or t.realtable_id=h.id)"},
			{"queues", "sys_processqueue", "name", "true"},
			{"processes", "sys_process", "name", "handler_key='sms.report' and handler_version='1'"},
			{"templates", "sys_notification_template", "template_key", "kind='rule' and channel='local-recording'"},
		} {
			rows, err := tx.Query(ctx, "select t.id,t."+opt.name+" from public."+opt.table+" t,public.sys_table h where h.id=$1 and "+opt.condition+" and t.isactive='Y' and coalesce((to_jsonb(t)->>'sys_client_id')::bigint,0) in(0,coalesce((to_jsonb(h)->>'sys_client_id')::bigint,0)) and coalesce((to_jsonb(t)->>'sys_org_id')::bigint,0) in(0,coalesce((to_jsonb(h)->>'sys_org_id')::bigint,0)) order by t.id", host)
			if err != nil {
				return err
			}
			list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[smsChoice])
			if err != nil {
				return err
			}
			choices[opt.key] = []smsChoice{}
			for _, item := range list {
				if opt.key != "templates" {
					if err = a.authorizeRecord(r, opt.table, "Q", item.ID); err != nil {
						if managedDenied(err) {
							continue
						}
						return err
					}
				}
				choices[opt.key] = append(choices[opt.key], item)
			}
		}
		// A new binding starts from the host form, the first sms.report@1 program,
		// the system SMS_REPORT queue (as migration 1046 binds) and the requester.
		defaults := published.SMSBinding{Source: host, Policy: "requester", Active: "Y"}
		if len(choices["processes"]) > 0 {
			defaults.Process = choices["processes"][0].ID
		}
		for _, q := range choices["queues"] {
			if q.Name == "SMS_REPORT" {
				defaults.Queue = q.ID
				break
			}
		}
		write(w, 200, map[string]any{"binding": old, "choices": choices, "defaults": defaults})
		return nil
	}
	var d smsDraft
	if err = decode(w, r, &d); err != nil {
		return err
	}
	if d.Version != old.Version {
		return fail(409, "绑定已变更，请刷新")
	}
	if err = a.smsDraftReferences(r, d.SMSBinding); err != nil {
		return err
	}
	if d.Active != "Y" && d.Active != "N" || d.Policy != "requester" && d.Policy != "admin_group" && d.Policy != "template" || (d.Policy == "template") != (d.Template > 0) {
		return fail(422, "短信报表策略、模板或启用状态无效")
	}
	args := []any{host, d.Source, d.Process, d.Queue, d.Template, d.Policy, d.Active}
	var id int64
	if old.ID == 0 {
		err = tx.QueryRow(ctx, `insert into public.sys_sms_report_binding(sys_table_id,report_or_view_ref,sys_process_id,queue_id,template_ref,recipient_policy,isactive)
    values($1,$2,$3,$4,nullif($5::bigint,0),$6,$7) on conflict do nothing returning id`, args...).Scan(&id)
	} else {
		err = tx.QueryRow(ctx, `update public.sys_sms_report_binding set report_or_view_ref=$2,sys_process_id=$3,queue_id=$4,template_ref=nullif($5::bigint,0),recipient_policy=$6,isactive=$7 where sys_table_id=$1 and xmin::text=$8 returning id`, append(args, d.Version)...).Scan(&id)
	}
	if err == pgx.ErrNoRows {
		return fail(409, "绑定已变更，请刷新")
	}
	if err != nil {
		return err
	}
	if _, err = published.ResolveSMSPlan(ctx, tx, host, true); err != nil {
		return err
	}
	return a.bindingSaved(w, r, "form.sms-report.draft", id)
}

func (a *App) smsGroupOptions(w http.ResponseWriter, r *http.Request) error {
	m, err := a.load(r, "Q")
	if err != nil {
		return err
	}
	ctx := r.Context()
	tx := a.db(ctx).(pgx.Tx)
	sub, err := taskSubject(ctx, tx, current(r).ID)
	if err != nil {
		return err
	}
	p, err := a.smsPlan(ctx, tx, sub, smsReportParams{Table: m.Name, Filter: "{}", Lines: 1}, false)
	if err != nil {
		return systemError(err)
	}
	groups := []smsChoice{}
	if p.Policy == "admin_group" {
		rows, err := tx.Query(ctx, `select id,name from public.xhsky_group where isactive and sys_client_id=$1 and exists(select from public.b_security_admin where user_id=$2) order by name,id`, sub.TenantID, sub.UserID)
		if err != nil {
			return err
		}
		groups, err = pgx.CollectRows(rows, pgx.RowToStructByPos[smsChoice])
		if err != nil {
			return err
		}
	}
	write(w, 200, map[string]any{"groups": groups})
	return nil
}
