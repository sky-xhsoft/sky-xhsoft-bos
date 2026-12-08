package published

import (
	"context"
	"strings"

	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
	"xh-sky/server/migrations"
)

func uiBindingIssues(s Snapshot) []Issue {
	forms, fields, dirs := index(s["sys_table"]), index(s["sys_column"]), index(s["sys_directory"])
	roles := map[int64]map[string]any{}
	for _, r := range s["sys_form_role"] {
		if r["enabled"] == true {
			roles[integer(r["sys_table_id"])] = r
		}
	}
	var issues []Issue
	_, hasUI := s["sys_form_ui_binding"]
	_, hasCmd := s["sys_command_binding"]
	if !hasUI && !hasCmd {
		return nil
	}
	if !hasUI || !hasCmd {
		return []Issue{{Table: "sys_form_ui_binding", Reason: "快照缺少页面或命令绑定定义"}}
	}
	nativePages := map[int64]map[string]any{}
	aliases := map[int64]int64{}
	for _, binding := range s["sys_form_ui_binding"] {
		if binding["slot"] != "page" {
			continue
		}
		owner := integer(binding["sys_table_id"])
		if binding["component_key"] == "managed-page" {
			aliases[owner] = integer(object(binding["props"])["target_id"])
		} else {
			nativePages[owner] = binding
		}
	}
	categories, subsystems := index(s["sys_tablecategory"]), index(s["sys_subsystem"])
	single := map[[2]string]bool{}
	seenBindings := map[[3]string]bool{}
	for _, b := range s["sys_form_ui_binding"] {
		id := integer(b["sys_table_id"])
		f := forms[id]
		key, slot := text(b["component_key"]), text(b["slot"])
		add := func(col, msg string) {
			issues = append(issues, recordIssue("sys_form_ui_binding", b, text(f["name"]), col, msg))
		}
		identity := [3]string{text(id), slot, key}
		if seenBindings[identity] {
			add("slot", "重复的组件绑定")
		}
		seenBindings[identity] = true
		role := meta.UIHostRole(id, text(f["name"]), integer(f["realtable_id"]), text(roles[id]["role_key"]))
		if source := text(f["source_key"]); source != "" {
			role = source
		}
		if !meta.UIContracts[key].Allows(slot, role) {
			add("component_key", "未知组件、插槽或不相容的系统角色："+key)
			continue
		}
		props := object(b["props"])
		if err := meta.ValidateUIProps(key, props); err != nil {
			add("props", err.Error())
			continue
		}
		if slot == "object-title" && !meta.UIPlainText(text(props["text"]), 120) {
			add("props", "对象标题须为 1 至 120 字")
		}
		if b["isactive"] != "Y" {
			continue
		}
		if f["isactive"] != "Y" {
			add("sys_table_id", "宿主表单不存在或未启用")
		}
		if slot == "page" || slot == "one-to-one" || slot == "object-fields" || slot == "list-body" || key == "text" {
			pair := [2]string{text(id), slot}
			if single[pair] {
				add("slot", "单值插槽重复："+slot)
			}
			single[pair] = true
		}
		if key == "table-sql" && (integer(props["relation_id"]) == 0 || integer(props["relation_id"]) != integer(roles[id]["relation_id"])) {
			add("props", "表 SQL 需要角色登记的一对一关系")
		}
		if key == "managed-page" {
			target := aliases[id]
			dest := forms[target]
			category := categories[integer(dest["sys_tablecategory_id"])]
			if nativePages[target]["isactive"] != "Y" || id == target || dest["isactive"] != "Y" || category["isactive"] != "Y" ||
				subsystems[integer(category["sys_subsystem_id"])]["isactive"] != "Y" || !strings.Contains(text(dest["mask"]), "Q") || !uiSourceScope(f, dest) {
				add("props", "受管目标需要同范围且可查询的已启用原生页面")
			}
		}
		if field, ok := props["file_field"].(string); ok {
			found := false
			for _, c := range fields {
				if integer(c["sys_table_id"]) == id && c["isactive"] == "Y" && strings.EqualFold(text(c["dbname"]), field) && !migrations.SensitiveColumn(field) {
					found = true
					break
				}
			}
			if !found {
				add("props", "附件字段必须是宿主启用的非敏感字段")
			}
		}
		if key != "download-tools" {
			continue
		}
		srcID := integer(props["source_id"])
		src := forms[srcID]
		category := categories[integer(src["sys_tablecategory_id"])]
		if src["isactive"] != "Y" || category["isactive"] != "Y" || subsystems[integer(category["sys_subsystem_id"])]["isactive"] != "Y" || !strings.Contains(text(src["mask"]), "Q") || !uiSourceScope(f, src) {
			add("props", "列表源必须可查询且与宿主范围相容")
			continue
		}
		for _, k := range []string{"title_id", "link_id", "icon_id", "active_id", "sort_id"} {
			c := fields[integer(props[k])]
			typ := strings.ToUpper(text(c["coltype"]))
			name := strings.ToLower(text(c["dbname"]))
			_, physical := meta.PhysicalColumn(name)
			if integer(c["sys_table_id"]) != srcID || c["isactive"] != "Y" || !physical || migrations.SensitiveColumn(name) || !uiSourceScope(src, c) ||
				(k != "sort_id" && !strings.Contains(typ, "CHAR") && typ != "TEXT") {
				add("props", "工具字段类型或归属无效："+k)
			}
		}
	}
	seenCommands := map[string]bool{}
	for _, b := range s["sys_command_binding"] {
		key := text(b["command_key"])
		d := dirs[integer(b["directory_id"])]
		add := func(col, msg string) { issues = append(issues, recordIssue("sys_command_binding", b, key, col, msg)) }
		if seenCommands[key] {
			add("command_key", "重复的命令绑定")
		}
		seenCommands[key] = true
		if meta.CommandDirectory[key] == 0 {
			add("command_key", "未注册的系统命令")
		}
		if !meta.UIPlainText(text(b["label"]), 120) || !meta.UIPlainText(text(b["description"]), 1000) {
			add("label", "命令标题和说明须为受限文本")
		}
		if b["isactive"] == "Y" && (d["isactive"] != "Y" || integer(d["sys_client_id"]) != 0 || integer(d["sys_org_id"]) != 0) {
			add("directory_id", "命令目录必须启用且属于系统范围")
		}
	}
	return issues
}

func uiSourceScope(owner, target map[string]any) bool {
	for _, key := range []string{"sys_client_id", "sys_org_id"} {
		if id := integer(target[key]); id != 0 && id != integer(owner[key]) {
			return false
		}
	}
	return true
}

// CheckFormUI uses the same contracts for the draft editor and publication.
// Only load the inspected form, its bindings and their referenced sources.
func CheckFormUI(ctx context.Context, db security.DB, id int64) error {
	var raw []byte
	err := db.QueryRow(ctx, `with own as (select * from public.sys_form_ui_binding where sys_table_id=$1),
 forms as (select * from public.sys_table where id=$1 or id::text in
    (select coalesce(props->>'source_id',props->>'target_id') from own)),
 bindings as (select b.* from public.sys_form_ui_binding b join forms f on f.id=b.sys_table_id
   where b.sys_table_id=$1 or (b.slot='page' and b.component_key in ('page:portal','page:system-commands')
    and b.sys_table_id::text in (select props->>'target_id' from own)))
 select jsonb_build_object('sys_form_ui_binding',coalesce((select jsonb_agg(to_jsonb(b)) from bindings b),'[]'),
 'sys_command_binding','[]'::jsonb,'sys_table',(select jsonb_agg(case when t.id=$1 then to_jsonb(t) else to_jsonb(t)-'url' end) from forms t),
 'sys_column',(select coalesce(jsonb_agg(to_jsonb(c)),'[]') from public.sys_column c join forms t on t.id=c.sys_table_id),
 'sys_tablecategory',(select coalesce(jsonb_agg(to_jsonb(c)),'[]') from public.sys_tablecategory c where c.id in (select sys_tablecategory_id from forms)),
 'sys_subsystem',(select coalesce(jsonb_agg(to_jsonb(m)),'[]') from public.sys_subsystem m where m.id in
     (select c.sys_subsystem_id from public.sys_tablecategory c join forms f on c.id=f.sys_tablecategory_id)),
 'sys_form_role',(select coalesce(jsonb_agg(to_jsonb(r)),'[]') from public.sys_form_role r join forms f on f.id=r.sys_table_id))`, id).Scan(&raw)
	if err != nil {
		return err
	}
	var s Snapshot
	if err = decodeSnapshot(raw, &s); err != nil {
		return err
	}
	dropManagedStepBindings(s)
	if issues := uiBindingIssues(s); len(issues) > 0 {
		return &ValidationError{issues}
	}
	return nil
}
