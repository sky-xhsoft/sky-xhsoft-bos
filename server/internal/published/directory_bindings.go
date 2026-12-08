package published

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
	"xh-sky/server/migrations"
)

// Only read the draft columns used to resolve bindings. A proposed edit may
// change a parent, directory or relationship before any of them is published.
func CheckDraftDirectoryBindings(ctx context.Context, db security.DB, relation string, id int64) error {
	s := Snapshot{}
	queries := []struct{ table, query string }{
		{"sys_directory", "select id, sys_table_id, isactive, to_jsonb(d)->>'sys_client_id' as sys_client_id from public.sys_directory d"},
		{"sys_table", "select id,name,isactive,realtable_id,pk_column_id,sys_directory_id,parent_table_id from public.sys_table"},
		{"sys_refbytable", "select sys_table_id,sys_refby_table_id,sys_refby_column_id,sys_client_id,isactive from public.sys_refbytable where isactive='Y'"},
		{"sys_column", `select c.id,c.sys_table_id,c.dbname,c.orderno,c.ref_column_id,
			case when exists(select from pg_attribute a where a.attrelid=to_regclass('public.'||quote_ident(lower(t.name))) and a.attname=lower(c.dbname)
			and a.attnum>0 and not a.attisdropped) then c.isactive else 'N' end as isactive
			from public.sys_column c join public.sys_table t on t.id=c.sys_table_id`},
	}
	for _, q := range queries {
		var raw []byte
		if err := db.QueryRow(ctx, "select coalesce(jsonb_agg(x),'[]') from ("+q.query+") x").Scan(&raw); err != nil {
			return err
		}
		var rows []map[string]any
		if err := decodeSnapshot(raw, &rows); err != nil {
			return err
		}
		s[q.table] = rows
	}
	fields := enabledFields(s)
	if issues := directoryBindingIssues(s, relation, id, fields.has); len(issues) > 0 {
		return security.Invalid(issues[0].Field + "：" + issues[0].Reason)
	}
	return nil
}

func directoryBindingIssues(s Snapshot, changed string, id int64, has func(string, string) bool) []Issue {
	tables, dirs := index(s["sys_table"]), index(s["sys_directory"])
	columns := index(s["sys_column"])
	// Match directoryGraphSQL's implicit child FK selection: ORDER BY orderno NULLS LAST,id.
	type reference struct{ child, pk int64 }
	first := map[reference]map[string]any{}
	for _, c := range s["sys_column"] {
		pk := integer(c["ref_column_id"])
		if pk == 0 {
			continue
		}
		k := reference{integer(c["sys_table_id"]), pk}
		old := first[k]
		if old == nil || earlierReference(c, old) {
			first[k] = c
		}
	}
	var privateClients []int64
	owners := map[int64]bool{}
	for _, r := range s["sys_refbytable"] {
		owner := integer(r["sys_client_id"])
		if r["isactive"] == "Y" && owner != 0 && !owners[owner] {
			owners[owner] = true
			privateClients = append(privateClients, owner)
		}
	}
	slices.Sort(privateClients)
	graphs := map[int64]map[string][]security.DirectoryEdge{}
	graphFor := func(client int64) map[string][]security.DirectoryEdge {
		if g := graphs[client]; g != nil {
			return g
		}
		g := map[string][]security.DirectoryEdge{}
		for _, r := range s["sys_refbytable"] {
			owner := integer(r["sys_client_id"])
			parent, child := tables[integer(r["sys_table_id"])], tables[integer(r["sys_refby_table_id"])]
			if r["isactive"] != "Y" || owner != 0 && owner != client || parent["isactive"] != "Y" || child["isactive"] != "Y" {
				continue
			}
			name := strings.ToLower(text(parent["name"]))
			if !has(name, "id") {
				continue
			} // Runtime graphs only load published parent tables.
			fk := columns[integer(r["sys_refby_column_id"])]
			if fk == nil || fk["dbname"] == nil {
				fk = first[reference{integer(child["id"]), integer(parent["pk_column_id"])}]
			}
			g[name] = append(g[name], security.DirectoryEdge{Table: strings.ToLower(text(child["name"])), Key: strings.ToLower(text(fk["dbname"]))})
		}
		graphs[client] = g
		return g
	}
	var issues []Issue
	for _, t := range s["sys_table"] {
		name := strings.ToLower(text(t["name"]))
		if t["isactive"] != "Y" || !has(name, "id") {
			continue
		}
		affected := false
		seen := map[int64]bool{}
		var dir map[string]any
		var unresolved int64
		for row := t; row != nil; row = tables[integer(row["parent_table_id"])] {
			tid := integer(row["id"])
			if seen[tid] {
				break
			}
			seen[tid] = true
			affected = affected || changed == "sys_table" && tid == id
			if did := integer(row["sys_directory_id"]); did > 0 {
				dir = dirs[did]
				break
			}
			if parent := integer(row["parent_table_id"]); parent != 0 && unresolved == 0 {
				parentName := strings.ToLower(text(tables[parent]["name"]))
				if !meta.ValidIdentifier(parentName) || migrations.ForbiddenTable(parentName) || !has(parentName, "id") {
					unresolved = parent
				}
			}
		}
		// A table edit also changes the effective binding of its descendants.
		if changed == "sys_table" && !affected || changed == "sys_directory" && integer(dir["id"]) != id {
			continue
		}
		if unresolved != 0 {
			issues = append(issues, recordIssue("sys_table", t, name, "parent_table_id", fmt.Sprintf("继承链中的父表 %d 无法从候选注册表解析", unresolved)))
			continue
		}
		if changed == "sys_table" && dir == nil {
			issues = append(issues, recordIssue("sys_table", t, name, "sys_directory_id", "表未设置安全目录或父表"))
			continue
		}
		client := integer(dir["sys_client_id"])
		if dir["isactive"] != "Y" || changed == "" && client != 0 {
			continue
		}
		master := integer(dir["sys_table_id"])
		root := strings.ToLower(text(tables[master]["name"]))
		// Like Where, a direct binding or two logical entries over the same
		// storage has an ID-based path, without consulting SYS_REFBYTABLE.
		if master == 0 {
			continue
		}
		var err error
		if tables[master]["isactive"] != "Y" || !has(root, "id") {
			err = security.Invalid("目录主表未启用或未发布")
		} else if storageTableID(tables[master]) != storageTableID(t) {
			checkPath := func(owner int64) error {
				_, err := security.ResolveDirectoryPathWithFields(func(table, key string) bool { return has(table, "id") && has(table, key) }, graphFor(owner), root, name)
				return err
			}
			err = checkPath(client)
			if client == 0 && err == nil {
				for _, owner := range privateClients {
					if merged := checkPath(owner); merged != nil {
						err = fmt.Errorf("租户 %d 合并共享与私有关联后：%w", owner, merged)
						break
					}
				}
			}
		}
		if err != nil {
			reason := "目录绑定缺少可用路径"
			if client == 0 {
				reason = "共享目录绑定必须具有可用的共享关联路径"
			}
			issues = append(issues, recordIssue("sys_table", t, name, "sys_directory_id", reason+"："+root+" → "+name+"："+err.Error()))
		}
	}
	return issues
}

// PostgreSQL's ORDER BY orderno NULLS LAST, id selects the implicit foreign key.
func earlierReference(a, b map[string]any) bool {
	if (a["orderno"] == nil) != (b["orderno"] == nil) {
		return a["orderno"] != nil
	}
	if x, y := integer(a["orderno"]), integer(b["orderno"]); x != y {
		return x < y
	}
	return integer(a["id"]) < integer(b["id"])
}

func storageTableID(t map[string]any) int64 {
	if real := integer(t["realtable_id"]); real != 0 {
		return real
	}
	return integer(t["id"])
}
