package published

import (
	"context"
	"fmt"
	"strings"

	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
	"xh-sky/server/migrations"
)

// Grants are live. A retired field can also appear in a SQL subquery of a
// grant on another directory. Recompile under the publication lock.
func changedGrantIssues(ctx context.Context, db security.DB, candidate, before Snapshot, subject security.Subject, has func(string,
	string) bool, retired fieldSet) ([]Issue, error) {
	previous := index(before["sys_directory"])
	directories := map[int64]map[string]any{}
	var ids []int64
	for _, directory := range candidate["sys_directory"] {
		id := integer(directory["id"])
		if len(retired) > 0 || integer(directory["sys_table_id"]) != integer(previous[id]["sys_table_id"]) {
			directories[id] = directory
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	tables := index(candidate["sys_table"])
	activeTables := map[string]bool{}
	for _, t := range tables {
		activeTables[strings.ToLower(text(t["name"]))] = t["isactive"] == "Y"
	}
	types, oldTypes := grantColumnTypes(candidate), grantColumnTypes(before)
	rows, err := db.Query(ctx, `select sys_directory_id,group_id,sqlfilter,fkfilters from public.b_groupperm
		where sys_directory_id=any($1) order by sys_directory_id,group_id`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var issues []Issue
	for rows.Next() {
		var id, group int64
		var scope security.Scope
		var linked []security.Scope
		if err := rows.Scan(&id, &group, &scope, &linked); err != nil {
			return nil, err
		}
		dir := directories[id]
		master := integer(dir["sys_table_id"])
		table := strings.ToLower(text(tables[master]["name"]))
		if !meta.ValidIdentifier(table) || migrations.ForbiddenTable(table) || (!has(table, "id") && !retired.has(table, "id")) {
			table = ""
		}
		old := oldTypes[integer(previous[id]["sys_table_id"])]
		all := security.Scope{Kind: "and", Terms: append([]security.Scope{scope}, linked...)}
		usesRetired := false
		_, _, err := security.CompileScopeWithFields(all, table, table, subject, 0, func(name, key string) bool {
			if retired.has(name, key) {
				usesRetired = true
				return activeTables[name] && has(name, key)
			}
			return has(name, key)
		})
		if master == integer(previous[id]["sys_table_id"]) && !usesRetired {
			continue
		}
		if err == nil {
			err = security.ValidateScopeTypes(all, func(field string) (string, error) {
				kind := types[master][field]
				if prior, ok := old[field]; ok && prior != kind {
					return "", fmt.Errorf("范围字段 %s 的类型从 %s 变为 %s", field, prior, kind)
				}
				return kind, nil
			})
		}
		if err != nil {
			if usesRetired {
				reason := fmt.Sprintf("权限组 %d 的现有授权引用停用字段，请在同次发布中处理：%v", group, err)
				issues = append(issues, recordIssue("sys_directory", dir, text(dir["name"]), "sys_table_id", reason))
				continue
			}
			reason := fmt.Sprintf("目录 %d 的主表变更后，权限组 %d 的现有授权范围无效：%v", id, group, err)
			issues = append(issues, recordIssue("sys_directory", dir, text(dir["name"]), "sys_table_id", reason))
		}
	}
	return issues, rows.Err()
}

func grantColumnTypes(snapshot Snapshot) map[int64]map[string]string {
	types := map[int64]map[string]string{}
	for _, c := range snapshot["sys_column"] {
		if c["isactive"] != "Y" {
			continue
		}
		id := integer(c["sys_table_id"])
		if types[id] == nil {
			types[id] = map[string]string{}
		}
		types[id][strings.ToLower(text(c["dbname"]))] = meta.Type(text(c["coltype"]))
	}
	return types
}
