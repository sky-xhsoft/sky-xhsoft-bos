package published

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"strings"
	"xh-sky/server/internal/meta"
)

func notificationIssues(s Snapshot) []Issue {
	var issues []Issue
	tables := index(s["sys_table"])
	for _, action := range s["sys_action"] {
		key := strings.TrimPrefix(text(action["content"]), "go:")
		if !strings.HasPrefix(key, "message.") && !strings.HasPrefix(key, "notice.") {
			continue
		}
		host := strings.ToLower(text(tables[integer(action["sys_table_id"])]["name"]))
		if action["isactive"] == "Y" && (meta.MessageActionHost[key] == "" || meta.MessageActionHost[key] != host || action["actiontype"] != "adproc") {
			issues = append(issues, recordIssue("sys_action", action, host, "content", "消息能力未登记或宿主不匹配"))
		}
	}
	templates := index(s["sys_notification_template"])
	seen := map[string]bool{}
	for _, r := range s["sys_notification_template"] {
		var t meta.NotificationTemplate
		err := calcDefinition(r, &t)
		if err == nil {
			err = t.Validate()
		}
		if err == nil && seen["template/"+t.Key] {
			err = fmt.Errorf("通知模板键重复")
		}
		seen["template/"+t.Key] = true
		if err != nil {
			issues = append(issues, recordIssue("sys_notification_template", r, t.Key, "template_key", err.Error()))
		}
	}
	for _, r := range s["sys_notification_source"] {
		var src meta.NotificationSource
		err := calcDefinition(r, &src)
		if err == nil {
			err = src.Validate()
		}
		t := templates[src.Template]
		if err == nil && (t["kind"] != "feed" || src.Active == "Y" && t["isactive"] != "Y") {
			err = fmt.Errorf("来源需要相容的通知模板，启用来源须引用启用模板")
		}
		if err == nil {
			for event := range object(t["events"]) {
				if meta.NotificationEvents[event] != src.Provider {
					err = fmt.Errorf("模板事件 %s 不属于此提供方", event)
					break
				}
			}
		}
		if err == nil && (seen["provider/"+src.Provider] || seen["source/"+src.Key] || seen["category/"+src.Category]) {
			err = fmt.Errorf("通知来源或提供方重复")
		}
		seen["provider/"+src.Provider] = true
		seen["source/"+src.Key] = true
		seen["category/"+src.Category] = true
		if err != nil {
			issues = append(issues, recordIssue("sys_notification_source", r, src.Key, "provider_key", err.Error()))
		}
	}
	return issues
}

// Old snapshots predate the source list. Use the recorded factory values,
// independently of later drafts. A modern empty list is an intentional choice.
func restoreNotifications(ctx context.Context, tx pgx.Tx, s Snapshot) (Snapshot, error) {
	_, sources := s["sys_notification_source"]
	_, templates := s["sys_notification_template"]
	var installed bool
	if err := tx.QueryRow(ctx, "select to_regclass('public.sys_notification_source') is not null").Scan(&installed); err != nil || !installed {
		return s, err
	}
	if sources != templates {
		return nil, fmt.Errorf("快照缺少通知模板或来源")
	}
	if !sources {
		var raw []byte
		err := tx.QueryRow(ctx, `with seeds as (
    select relation_name,record_id,jsonb_build_object('id',record_id)||jsonb_object_agg(property,product_value) attrs
    from public.xhsky_form_upgrade_property where relation_name in ('sys_notification_source','sys_notification_template') group by relation_name,record_id
  ) select $1::jsonb || jsonb_build_object(
    'sys_time_rule',coalesce($1->'sys_time_rule','[]'),
    'sys_notification_source',(select coalesce(jsonb_agg(attrs order by record_id),'[]') from seeds where relation_name='sys_notification_source'),
    'sys_notification_template',(select coalesce(jsonb_agg(attrs order by record_id),'[]') from seeds where relation_name='sys_notification_template'),
    'sys_action',(select coalesce(jsonb_agg(public.xhsky_notification_action_compat(a) order by ord),'[]')
       from jsonb_array_elements(coalesce(nullif($1->'sys_action','null'),'[]')) with ordinality actions(a,ord)))`, s).Scan(&raw)
		if err != nil {
			return nil, err
		}
		var upgraded Snapshot
		if err = decodeSnapshot(raw, &upgraded); err != nil {
			return nil, err
		}
		s = upgraded
	}
	if issues := notificationIssues(s); len(issues) > 0 {
		return nil, &ValidationError{issues}
	}
	plans, issues, err := compileTimeRules(ctx, tx, s)
	if err != nil {
		return nil, err
	}
	if len(issues) > 0 {
		return nil, &ValidationError{issues}
	}
	return s, installTimeRules(ctx, tx, s, plans)
}
