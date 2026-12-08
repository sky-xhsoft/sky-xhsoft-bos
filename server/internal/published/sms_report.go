package published

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
	"xh-sky/server/internal/timerule"
)

type SMSBinding struct {
	ID       int64  `json:"id"`
	Host     int64  `json:"sys_table_id"`
	Source   int64  `json:"report_or_view_ref"`
	Process  int64  `json:"sys_process_id"`
	Queue    int64  `json:"queue_id"`
	Template int64  `json:"template_ref"`
	Policy   string `json:"recipient_policy"`
	Active   string `json:"isactive"`
}
type SMSPlan struct {
	SMSBinding
	SourceName string
	Storage    string
	Text       meta.NotificationTemplate
	Path       []timerule.Hop
}

func (p SMSPlan) Version() string {
	raw, _ := json.Marshal(p)
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}
func smsPlans(ctx context.Context, db security.DB, s Snapshot) (map[int64]SMSPlan, []Issue, error) {
	plans := map[int64]SMSPlan{}
	var issues []Issue
	tables, queues, processes, templates := index(s["sys_table"]), index(s["sys_processqueue"]), index(s["sys_process"]), index(s["sys_notification_template"])
	seen := map[int64]bool{}
	for _, row := range s["sys_sms_report_binding"] {
		var p SMSPlan
		if err := calcDefinition(row, &p.SMSBinding); err != nil {
			return nil, nil, err
		}
		host, source, q, proc := tables[p.Host], tables[p.Source], queues[p.Queue], processes[p.Process]
		p.SourceName = strings.ToLower(text(source["name"]))
		reason := ""
		switch {
		case p.Host <= 0 || host == nil || seen[p.Host] || (p.Active != "N" && p.Active != "Y"):
			reason = "宿主重复、缺失或启用状态无效"
		case p.Policy != "requester" && p.Policy != "admin_group" && p.Policy != "template":
			reason = "无效的收件人策略"
		case p.Active == "N":
		case host["isactive"] != "Y" || source["isactive"] != "Y" || text(source["source_key"]) != "" || !meta.ValidIdentifier(p.SourceName) || (p.Source != p.Host && integer(source["realtable_id"]) != p.Host) || !uiSourceScope(host, source):
			reason = "来源须为本表或同范围的有效逻辑视图"
		case proc["isactive"] != "Y" || proc["handler_key"] != "sms.report" || proc["handler_version"] != "1" || !uiSourceScope(host, proc):
			reason = "需要同范围的已启用 sms.report@1 程序"
		case q["isactive"] != "Y" || !uiSourceScope(host, q):
			reason = "绑定的队列缺失、已停用或范围不相容"
		case p.Template != 0:
			if err := calcDefinition(templates[p.Template], &p.Text); err != nil || p.Text.Validate() != nil || p.Text.Active != "Y" || p.Text.Kind != "rule" || p.Policy != "template" {
				reason = "模板策略需要已启用的本地规则模板"
			} else {
				forms, err := notificationPathForms(ctx, db, s)
				if err != nil {
					return nil, nil, err
				}
				p.Storage = forms[p.SourceName].Storage
				if !meta.OrdinaryLogicalTarget(p.SourceName) || !meta.ValidIdentifier(p.Storage) || !meta.OrdinaryLogicalTarget(p.Storage) {
					reason = "模板路径需要有效的业务实体或逻辑视图"
					break
				}
				p.Path, err = timerule.RecipientPath(forms, p.SourceName, p.Text.Recipient)
				if err != nil {
					reason = err.Error()
				}
			}
		case p.Policy == "template":
			reason = "模板策略需要收件人路径"
		}
		seen[p.Host] = true
		if reason != "" {
			issues = append(issues, recordIssue("sys_sms_report_binding", row, text(host["name"]), "sys_table_id", reason))
		} else {
			plans[p.Host] = p
		}
	}
	return plans, issues, nil
}

// Resolve just the selected binding. Path templates additionally need the published reference graph.
func ResolveSMSPlan(ctx context.Context, db security.DB, host int64, draft bool) (SMSPlan, error) {
	ns := "xhsky_meta_runtime."
	if draft {
		ns = "public."
	}
	var raw []byte
	err := db.QueryRow(ctx, `with recursive b as (select * from `+ns+`sys_sms_report_binding where sys_table_id=$1),
 path(form_id,hops,step,col_id,ref_id) as (
   select b.report_or_view_ref,string_to_array(t.recipient,'.'),1,null::bigint,null::bigint
    from b join `+ns+`sys_notification_template t on t.id=b.template_ref
   union all
   select target.sys_table_id,path.hops,path.step+1,c.id,target.id
    from path join `+ns+`sys_column c on c.sys_table_id=path.form_id and lower(c.dbname)=path.hops[path.step]
    join `+ns+`sys_column target on target.id=c.ref_column_id
    where path.step<=5 and c.isactive='Y'
 ), forms as (select sys_table_id id from b union select report_or_view_ref from b union select form_id from path)
 select jsonb_build_object('sys_sms_report_binding',jsonb_build_array(to_jsonb(b)),
 'sys_table',(select jsonb_agg(t) from `+ns+`sys_table t where t.id in(select id from forms union select realtable_id from `+ns+`sys_table where id in(select id from forms))),
 'sys_column',(select jsonb_agg(c) from `+ns+`sys_column c where c.id in(select col_id from path union select ref_id from path)),
 'sys_processqueue',(select jsonb_agg(q) from `+ns+`sys_processqueue q where q.id=b.queue_id),
 'sys_process',(select jsonb_agg(p) from `+ns+`sys_process p where p.id=b.sys_process_id),
 'sys_notification_template',(select jsonb_agg(t) from `+ns+`sys_notification_template t where t.id=b.template_ref)) from b`, host).Scan(&raw)
	if err != nil {
		return SMSPlan{}, err
	}
	var s Snapshot
	if err = decodeSnapshot(raw, &s); err != nil {
		return SMSPlan{}, err
	}
	plans, issues, err := smsPlans(ctx, db, s)
	if len(issues) > 0 {
		return SMSPlan{}, &ValidationError{issues}
	}
	return plans[host], err
}

func restoreSMSReports(ctx context.Context, tx pgx.Tx, s Snapshot) (Snapshot, error) {
	if _, ok := s["sys_sms_report_binding"]; !ok {
		var ready bool
		if err := tx.QueryRow(ctx, "select to_regprocedure('public.xhsky_sms_report_compat(jsonb)') is not null").Scan(&ready); err != nil || !ready {
			return s, err
		}
		var raw []byte
		if err := tx.QueryRow(ctx, "select public.xhsky_sms_report_compat($1::jsonb)->'sys_sms_report_binding'", s).Scan(&raw); err != nil {
			return nil, err
		}
		var rows []map[string]any
		if err := decodeSnapshot(raw, &rows); err != nil {
			return nil, err
		}
		s["sys_sms_report_binding"] = rows
	}
	_, issues, err := smsPlans(ctx, tx, s)
	if len(issues) > 0 {
		return nil, &ValidationError{issues}
	}
	return s, err
}
