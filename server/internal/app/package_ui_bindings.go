package app

import (
	"encoding/json"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
	b "xh-sky/server/internal/packagebundle"
	"xh-sky/server/internal/security"
)

// A shipped entry already exists in every installation. Only the factory
// ledger can establish its identity for the package installer's three-way
// merge. A later deletion or another package's claim is a conflict.
func (p *packageInstall) bindingRecord(it b.Item, r packageRecord, values map[string]string) (packageRecord, error) {
	table := "sys_directory"
	owner := meta.CommandDirectory[it.Values["command_key"]]
	if it.Type == "sms-report-binding" || it.Type == "time-rule" || strings.HasSuffix(it.Type, "-print-binding") || it.Type == "ui-binding" || it.Type == "workflow-binding" || b.StateKind(it.Type) {
		table = "sys_table"
		owner = p.records[it.Refs["sys_table_id"]].id
	}
	if it.Type == "notification-source" || it.Type == "notification-template" {
		table = "sys_table"
		owner = 10010
	}
	// New package forms acquire their permissions when the whole package is
	// published. Existing hosts always require a current row-level grant.
	newHost := false
	if it.Type == "sms-report-binding" || it.Type == "time-rule" || strings.HasSuffix(it.Type, "-print-binding") || it.Type == "ui-binding" || it.Type == "workflow-binding" || b.StateKind(it.Type) {
		for _, item := range p.manifest.Items {
			if item.Key == it.Refs["sys_table_id"] && item.Type == "form" {
				if err := p.tx.QueryRow(p.ctx, "select not exists(select from xhsky_meta_runtime.sys_table where id=$1)", owner).Scan(&newHost); err != nil {
					return r, err
				}
				break
			}
		}
	}
	if it.Type == "report-navigation" {
		table = "sys_directory"
		owner = p.records[it.Refs["catalog_id"]].id
	}
	if !newHost {
		d, err := (security.Service{DB: p.tx}).Authorize(p.ctx, p.subject, security.Resource{Table: table, ObjectID: &owner}, security.Modify)
		if err != nil {
			return r, err
		}
		if !d.Allowed {
			return r, security.Deny("没有入口宿主的修改权限")
		}
	}
	if it.Type == "command-binding" {
		dir := p.records[it.Refs["directory_id"]].id
		d, err := (security.Service{DB: p.tx}).Authorize(p.ctx, p.subject, security.Resource{Table: "sys_directory", ObjectID: &dir}, security.Query)
		if err != nil {
			return r, err
		}
		if !d.Allowed {
			return r, security.Deny("没有入口目录的查询权限")
		}
	}
	if it.Type == "sms-report-binding" {
		for col, table := range map[string]string{"report_or_view_ref": "sys_table", "queue_id": "sys_processqueue", "sys_process_id": "sys_process"} {
			id := p.records[it.Refs[col]].id
			if col == "report_or_view_ref" && id == owner && newHost {
				continue
			}
			var exists bool
			if col == "report_or_view_ref" {
				if err := p.tx.QueryRow(p.ctx, "select exists(select from xhsky_meta_runtime.sys_table where id=$1)", id).Scan(&exists); err != nil {
					return r, err
				}
				if !exists {
					continue
				} // New package form; publication checks its host and owner.
			}
			d, err := (security.Service{DB: p.tx}).Authorize(p.ctx, p.subject, security.Resource{Table: table, ObjectID: &id}, security.Query)
			if err != nil {
				return r, err
			}
			if !d.Allowed {
				return r, security.Deny("没有短信绑定引用的查询权限")
			}
		}
	}
	if r.previous != nil {
		return r, nil
	}
	kind := b.Kinds[it.Type]
	identity := map[string]any{}
	for _, col := range strings.Fields(kind.Identity) {
		if value, ok := values[col]; ok {
			identity[col] = value
		} else {
			identity[col] = nil
		}
	}
	var prior map[string]json.RawMessage
	var id int64
	err := p.tx.QueryRow(p.ctx, `select record_id,attrs from (select record_id,jsonb_object_agg(property,product_value) attrs,
  jsonb_object_agg(property,product_value#>>'{}') keys from public.xhsky_form_upgrade_property
  where relation_name=$1 group by record_id) f where keys @> $2::jsonb`, kind.Table, identity).Scan(&id, &prior)
	if err == pgx.ErrNoRows {
		return r, nil
	}
	if err != nil {
		return r, err
	}
	var claimed bool
	if err = p.tx.QueryRow(p.ctx, `select exists(select from public.xhsky_package_item where kind=$1 and local_id=$2)`, it.Type, id).Scan(&claimed); err != nil {
		return r, err
	}
	if claimed {
		return r, fail(409, "出厂绑定已由另一稳定键管理")
	}
	r = packageRecord{id: id, previous: map[string]string{}}
	for col, raw := range prior {
		if b.JSONColumn(kind.Table, col) {
			r.previous[col] = canonicalPackageJSON(raw)
		} else {
			r.previous[col] = packageText(raw)
		}
	}
	return r, nil
}
