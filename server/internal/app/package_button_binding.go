package app

import (
	"strconv"

	b "xh-sky/server/internal/packagebundle"
	"xh-sky/server/internal/security"
)

// A binding owns one attribute of an existing field. Its identity, mask,
// layout and the referenced action definition stay under their original owner.
func (p *packageInstall) buttonBinding(it b.Item) error {
	field := p.records[it.Refs["id"]].id
	action := p.records[it.Refs["action_id"]].id
	prior := p.records[it.Key]
	if prior.id != 0 && prior.id != field {
		return fail(409, "按钮字段已改指")
	}
	decision, err := (security.Service{DB: p.tx}).Authorize(p.ctx, p.subject, security.Resource{Table: "sys_column", ObjectID: &field}, security.Modify)
	if err != nil {
		return err
	}
	if !decision.Allowed || !decision.Fields["action_id"].EditWritable {
		return fail(403, "没有按钮绑定的修改权限")
	}
	if action != 0 {
		d, err := (security.Service{DB: p.tx}).Authorize(p.ctx, p.subject, security.Resource{Table: "sys_action", ObjectID: &action}, security.Query)
		if err != nil {
			return err
		}
		if !d.Allowed {
			return security.Deny(d.Reason)
		}
	}
	var current, factory string
	var valid, claimed bool
	err = p.tx.QueryRow(p.ctx, `select coalesce(c.action_id::text,''),coalesce(s.product_value#>>'{}',''),
 lower(c.displaytype) in ('button','obj_button') and ($2::bigint=0 or exists(select from public.sys_action a
 where a.id=$2 and a.sys_table_id=c.sys_table_id and (a.isactive='Y' or a.actiontype='ui'))),
 exists(select from public.xhsky_package_item where kind='button-binding' and local_id=c.id and (package_key<>$3 or stable_key<>$4))
 from public.sys_column c left join public.xhsky_form_upgrade_property s on s.relation_name='sys_column' and s.record_id=c.id and s.property='action_id'
 where c.id=$1 and c.isactive='Y' for update of c`, field, action, p.manifest.Key, it.Key).Scan(&current, &factory, &valid, &claimed)
	if err != nil {
		return err
	}
	if !valid || claimed {
		return fail(409, "按钮字段、动作归属或绑定所有者冲突")
	}
	wanted := ""
	if action != 0 {
		wanted = strconv.FormatInt(action, 10)
	}
	base := factory
	if prior.previous != nil {
		base = prior.previous["action_id"]
	}
	if current != wanted && current != base {
		if it.Policy == "fail" {
			return fail(409, "本地已修改按钮动作")
		}
		return p.remember(it, field, map[string]string{"action_id": base})
	}
	if current != wanted {
		if _, err = p.tx.Exec(p.ctx, "update public.sys_column set action_id=nullif($2::bigint,0) where id=$1", field, action); err != nil {
			return err
		}
	}
	return p.remember(it, field, map[string]string{"action_id": wanted})
}
