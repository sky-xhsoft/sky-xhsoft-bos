package published

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/formrules"
	"xh-sky/server/internal/managedaction"
	"xh-sky/server/internal/security"
	"xh-sky/server/internal/timerule"
)

func compileTimeRules(ctx context.Context, db security.DB, s Snapshot) (map[int64]timerule.Plan, []Issue, error) {
	defs := s["sys_time_rule"]
	if len(defs) == 0 {
		return nil, nil, nil
	}
	forms, err := notificationPathForms(ctx, db, s)
	if err != nil {
		return nil, nil, err
	}
	tables, actions := index(s["sys_table"]), index(s["sys_action"])
	bindings := map[int64]map[string]string{}
	for _, kind := range []string{"sys_state_model", "sys_workflow_binding"} {
		for _, r := range s[kind] {
			id := integer(r["sys_table_id"])
			if bindings[id] == nil {
				bindings[id] = map[string]string{}
			}
			def := object(r["definition"])
			if kind == "sys_state_model" {
				bindings[id]["state.value"] = text(def["field"])
			} else {
				for role, k := range object(def["roles"]) {
					bindings[id]["workflow."+role] = text(k)
				}
			}
		}
	}
	var issues []Issue
	plans := map[int64]timerule.Plan{}
	templates := index(s["sys_notification_template"])
	for _, r := range defs {
		id := integer(r["sys_table_id"])
		name, code := strings.ToLower(text(tables[id]["name"])), text(r["code"])
		var d timerule.Definition
		var p timerule.Plan
		err := calcDefinition(r["definition"], &d)
		if err == nil && d.TemplateRef != 0 {
			t := templates[d.TemplateRef]
			if t["kind"] != "rule" || t["isactive"] != "Y" || d.Message != "" || d.Recipient != "" || d.Subject != "" {
				err = fmt.Errorf("须选择启用的规则模板，且不能覆盖模板的主题、正文和收件人")
			} else {
				d.Subject = text(t["subject"])
				d.Message = text(t["body"])
				d.Recipient = text(t["recipient"])
			}
		}
		if err == nil {
			bindingID := id
			if real := integer(tables[id]["realtable_id"]); real > 0 {
				bindingID = real
			}
			p, err = timerule.Compile(forms, name, code, d, bindings[bindingID])
		}
		if err == nil && d.ActionID != 0 {
			a := actions[d.ActionID]
			if a["isactive"] != "Y" || a["actiontype"] != "managed" || integer(a["sys_table_id"]) != id {
				err = fmt.Errorf("定时动作须为本表启用的受管动作")
			} else {
				var o managedaction.Options
				if err = calcDefinition(a["managed_options"], &o); err == nil {
					for _, param := range o.Parameters {
						if param.Required {
							err = fmt.Errorf("定时动作不能要求输入参数")
							break
						}
					}
				}
			}
		}
		if err != nil {
			issues = append(issues, Issue{Table: name, Field: code, Reason: err.Error(), RecordTable: "sys_table", RecordID: id})
			continue
		}
		if !p.Disabled {
			plans[integer(r["id"])] = p
		}
	}
	return plans, issues, nil
}

func installTimeRules(ctx context.Context, tx pgx.Tx, s Snapshot, plans map[int64]timerule.Plan) error {
	if _, ok := s["sys_time_rule"]; !ok {
		return nil
	}
	forms := index(s["sys_time_rule"])
	ids := []int64{}
	for id, p := range plans {
		ids = append(ids, id)
		_, err := tx.Exec(ctx, `insert into xhsky_time.plan(rule_id,definition) values($1,$2)
            on conflict(rule_id) do update set definition=excluded.definition,version=excluded.version
            where xhsky_time.plan.definition is distinct from excluded.definition`, id, p)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `insert into xhsky_time.revision(version,rule_id,form_id,definition)
    select version,rule_id,$2,definition from xhsky_time.plan where rule_id=$1 on conflict(version) do nothing`, id, integer(forms[id]["sys_table_id"]))
		if err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx, `insert into xhsky_time.receipt(tenant_id,rule_id,version,record_id,kind,due_at,actor_id,record_version,recipient,status)
        select distinct on(s.tenant_id,s.rule_id,s.version,s.record_id,s.kind,s.due_at) s.tenant_id,s.rule_id,s.version,s.record_id,s.kind,s.due_at,s.actor_id,s.record_version,s.recipient,'cancelled'
        from xhsky_time.slot s join xhsky_time.plan p using(rule_id)
        where s.due_at is not null and (p.version<>s.version or not(p.rule_id=any($1)))
        order by s.tenant_id,s.rule_id,s.version,s.record_id,s.kind,s.due_at,s.actor_id
        on conflict(tenant_id,rule_id,version,record_id,kind,due_at) do update set status='cancelled',updated_at=now()
        where xhsky_time.receipt.status in ('failed','no_recipient')`, ids)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "delete from xhsky_time.slot s using xhsky_time.plan p where s.rule_id=p.rule_id and s.version<>p.version"); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "delete from xhsky_time.plan where not(rule_id=any($1))", ids)
	if err != nil {
		return err
	}
	if _, modern := s["sys_notification_source"]; modern {
		_, err = tx.Exec(ctx, `update xhsky_time.receipt r set status='cancelled',updated_at=now()
 where r.event_occurrence is not null and r.status='no_recipient' and not exists(select from xhsky_time.plan p where p.version=r.version)`)
	}
	return err
}

func notificationPathForms(ctx context.Context, db security.DB, s Snapshot) (map[string]formrules.Form, error) {
	forms, err := ruleForms(ctx, db, s)
	if err != nil {
		return nil, err
	}
	tables := index(s["sys_table"])
	for _, col := range s["sys_column"] {
		var props map[string]any
		_ = json.Unmarshal([]byte(text(col["props"])), &props)
		password := strings.ToLower(text(props["ispassword"]))
		if col["obtainmanner"] == "password" || password == "true" || password == "y" {
			name := strings.ToLower(text(tables[integer(col["sys_table_id"])]["name"]))
			delete(forms[name].Fields, strings.ToLower(text(col["dbname"])))
		}
	}
	return forms, nil
}
