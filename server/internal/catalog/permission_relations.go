package catalog

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/published"
	"xh-sky/server/internal/security"
)

func init() { published.RegisterValidator(validatePublishedRelations) }

func validateRelationSave(ctx context.Context, db security.DB, actor security.Subject, root string, policy security.RelationPolicy) error {
	registry, err := meta.TransactionRegistry(ctx, db)
	if err != nil {
		return err
	}
	type fieldKey struct{ table, key string }
	found := map[fieldKey]security.AccessField{}
	capabilities := map[string]map[string]security.FieldCapability{}
	return policy.Validate(root, func(table, key string) (security.AccessField, error) {
		k := fieldKey{table, key}
		if cached, ok := found[k]; ok {
			return cached, nil
		}
		var f security.AccessField
		if !registry.HasColumn(table, key) {
			return f, security.Invalid("关系字段未发布：" + table + "." + key)
		}
		if capabilities[table] == nil {
			fields, err := (security.Service{DB: db}).Fields(ctx, actor, table)
			if err != nil {
				return f, err
			}
			capabilities[table] = fields
		}
		if !capabilities[table][key].Allowed {
			return f, security.Deny("关系字段不可见：" + table + "." + key)
		}
		var kind string
		err := db.QueryRow(ctx, `select c.coltype,coalesce(lower(rt.name),'') from xhsky_meta_runtime.sys_table t
   join xhsky_meta_runtime.sys_tablecategory cat on cat.id=t.sys_tablecategory_id and cat.isactive='Y'
   join xhsky_meta_runtime.sys_subsystem sub on sub.id=cat.sys_subsystem_id and sub.isactive='Y'
   join xhsky_meta_runtime.sys_column c on c.sys_table_id=t.id and c.isactive='Y'
   left join xhsky_meta_runtime.sys_column rc on rc.id=c.ref_column_id and rc.isactive='Y' and lower(rc.dbname)='id'
   left join xhsky_meta_runtime.sys_table rt on rt.id=rc.sys_table_id and rt.isactive='Y'
   where t.isactive='Y' and lower(t.name)=$1 and lower(c.dbname)=$2`, table, key).Scan(&kind, &f.RefTable)
		if err == pgx.ErrNoRows {
			return f, security.Invalid("关系字段未启用：" + table + "." + key)
		}
		f.Kind = meta.Type(kind)
		found[k] = f
		return f, err
	})
}

func validatePublishedRelations(ctx context.Context, tx pgx.Tx, candidate published.Snapshot) ([]published.Issue, error) {
	// Earlier installation fixtures can publish before migration 1024 has run.
	rows, err := tx.Query(ctx, `select gp.sys_directory_id,gp.group_id,to_jsonb(gp)->'relation_policy' from public.b_groupperm gp
 where to_jsonb(gp)->'relation_policy'->'enabled'='true'::jsonb order by 1,2`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var issues []published.Issue
	var lookup func(string, string) (security.AccessField, error)
	var roots map[int64]string
	for rows.Next() {
		var dir, group int64
		var p security.RelationPolicy
		if err := rows.Scan(&dir, &group, &p); err != nil {
			return nil, err
		}
		if lookup == nil {
			roots, lookup = relationCandidate(candidate)
		}
		if err := p.Validate(roots[dir], lookup); err != nil {
			issues = append(issues, published.Issue{RecordTable: "sys_directory", RecordID: dir, Table: roots[dir], Field: "sys_table_id", Reason: fmt.Sprintf("权限组 %d 的关系授权无效：%v", group, err)})
		}
	}
	return issues, rows.Err()
}

func relationCandidate(candidate published.Snapshot) (map[int64]string, func(string, string) (security.AccessField, error)) {
	activeSubsystems := map[int64]bool{}
	for _, sub := range candidate["sys_subsystem"] {
		activeSubsystems[integer(sub["id"])] = value(sub["isactive"]) == "Y"
	}
	activeCategories := map[int64]bool{}
	for _, cat := range candidate["sys_tablecategory"] {
		activeCategories[integer(cat["id"])] = value(cat["isactive"]) == "Y" && activeSubsystems[integer(cat["sys_subsystem_id"])]
	}
	tables := map[int64]string{}
	for _, t := range candidate["sys_table"] {
		if value(t["isactive"]) == "Y" && activeCategories[integer(t["sys_tablecategory_id"])] {
			tables[integer(t["id"])] = strings.ToLower(value(t["name"]))
		}
	}
	roots := map[int64]string{}
	for _, d := range candidate["sys_directory"] {
		if value(d["isactive"]) == "Y" {
			roots[integer(d["id"])] = tables[integer(d["sys_table_id"])]
		}
	}
	ids := map[int64]string{}
	for _, c := range candidate["sys_column"] {
		if value(c["isactive"]) == "Y" && strings.EqualFold(value(c["dbname"]), "id") {
			ids[integer(c["id"])] = tables[integer(c["sys_table_id"])]
		}
	}
	fields := map[string]map[string]security.AccessField{}
	for _, c := range candidate["sys_column"] {
		t := tables[integer(c["sys_table_id"])]
		key, ok := meta.PhysicalColumn(value(c["dbname"]))
		if t == "" || !ok || value(c["isactive"]) != "Y" || c["xhsky_physical"] == false {
			continue
		}
		if fields[t] == nil {
			fields[t] = map[string]security.AccessField{}
		}
		fields[t][key] = security.AccessField{Kind: meta.Type(value(c["coltype"])), RefTable: ids[integer(c["ref_column_id"])]}
	}
	return roots, func(table, key string) (security.AccessField, error) {
		f, ok := fields[table][key]
		if !ok {
			return f, security.Invalid("关系字段未启用：" + table + "." + key)
		}
		return f, nil
	}
}
