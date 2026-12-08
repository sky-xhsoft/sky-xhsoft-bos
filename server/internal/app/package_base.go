package app

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	b "xh-sky/server/internal/packagebundle"
	"xh-sky/server/internal/security"
)

// Base references select a published product definition by portable names.
// These rows are resolved, never copied or edited by the package installer.
var baseQueries = map[string]string{
	"base-stat-report": `select r.id,jsonb_build_object('name',r.name,'category',c.name,'form',lower(t.name))
 from xhsky_meta_runtime.re_v_cxtab r join xhsky_meta_runtime.re_v_cxtab_category c on c.id=r.re_cxtab_category_id
 join xhsky_meta_runtime.sys_table t on t.id=r.sys_table_id
 where r.reporttype='S' and r.isactive='Y' and c.isactive='Y' and t.isactive='Y'
 and coalesce(r.sys_client_id,0) in (0,$1) and coalesce(c.sys_client_id,0) in (0,$1)`,
	"base-portal":    `select id,jsonb_build_object('name',name) from xhsky_meta_runtime.sys_portal where isactive='Y'`,
	"base-subsystem": `select id,jsonb_build_object('name',name) from xhsky_meta_runtime.sys_subsystem where isactive='Y'`,
	"base-action":    `select a.id,jsonb_build_object('form',lower(t.name),'name',a.name) from xhsky_meta_runtime.sys_action a join xhsky_meta_runtime.sys_table t on t.id=a.sys_table_id where t.isactive='Y' and (a.isactive='Y' or a.actiontype='ui')`,
	"base-directory": `select id,jsonb_build_object('name',name) from xhsky_meta_runtime.sys_directory d where isactive='Y' and coalesce((to_jsonb(d)->>'sys_client_id')::bigint,0)=0 and coalesce((to_jsonb(d)->>'sys_org_id')::bigint,0)=0`,
	"base-relation": `select r.id,jsonb_build_object('parent',lower(p.name),'child',lower(c.name),'field',lower(f.dbname)) from xhsky_meta_runtime.sys_refbytable r
 join xhsky_meta_runtime.sys_table p on p.id=r.sys_table_id join xhsky_meta_runtime.sys_table c on c.id=r.sys_refby_table_id
 join xhsky_meta_runtime.sys_column f on f.id=r.sys_refby_column_id where r.isactive='Y' and coalesce(r.sys_client_id,0)=0 and coalesce(r.sys_org_id,0)=0`,
	"base-form-profile": `select id,jsonb_build_object('profile_key',profile_key) from xhsky_meta_runtime.sys_form_profile where enabled`,
	"base-form":         `select id,jsonb_build_object('name',lower(name)) from xhsky_meta_runtime.sys_table where isactive='Y'`,
	"base-field":        `select c.id,jsonb_build_object('form',lower(t.name),'dbname',lower(c.dbname)) from xhsky_meta_runtime.sys_column c join xhsky_meta_runtime.sys_table t on t.id=c.sys_table_id where c.isactive='Y' and t.isactive='Y'`,
	"base-options":      `select id,jsonb_build_object('name',name) from xhsky_meta_runtime.sys_limitvalue_group where id<1000000 and isactive='Y'`,
	"base-category":     `select c.id,jsonb_build_object('subsystem',s.name,'name',c.name) from xhsky_meta_runtime.sys_tablecategory c join xhsky_meta_runtime.sys_subsystem s on s.id=c.sys_subsystem_id where c.id<1000000 and c.isactive='Y' and s.isactive='Y'`,
	"base-sms-process":  `select id,jsonb_build_object('name',name,'handler_key',handler_key,'handler_version',handler_version) from xhsky_meta_runtime.sys_process where isactive='Y' and handler_key='sms.report' and handler_version='1' and coalesce(sys_client_id,0) in (0,$1)`,
	"base-queue":        `select id,jsonb_build_object('name',name) from xhsky_meta_runtime.sys_processqueue where isactive='Y' and sys_client_id in (0,$1)`,
}

func baseRecord(ctx context.Context, db security.DB, kind string, client, id int64, values map[string]string) (packageRecord, error) {
	q := baseQueries[kind]
	if q == "" {
		return packageRecord{}, fail(422, "缺少已选配置依赖")
	}
	args := []any{}
	if kind == "base-queue" || kind == "base-sms-process" || kind == "base-stat-report" {
		args = append(args, client)
	}
	q = "select id,attrs from (" + q + ") as product(id,attrs)"
	if id != 0 {
		args = append(args, id)
		q += fmt.Sprintf(" where id=$%d", len(args))
	} else {
		args = append(args, values)
		q += fmt.Sprintf(" where attrs=$%d::jsonb", len(args))
	}
	rows, err := db.Query(ctx, q, args...)
	if err != nil {
		return packageRecord{}, err
	}
	matches, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (packageRecord, error) {
		var rec packageRecord
		err := row.Scan(&rec.id, &rec.previous)
		return rec, err
	})
	if err != nil {
		return packageRecord{}, err
	}
	if len(matches) != 1 {
		return packageRecord{}, fail(422, "需要唯一的已发布基础配置："+kind)
	}
	return matches[0], nil
}
func packagePrintSource(kind string) printSource {
	if kind == "print" {
		return printCrossSource()
	}
	return printReportSource()
}
func isRule(it b.Item) bool {
	return it.Type == "validation" || it.Type == "unique"
}
