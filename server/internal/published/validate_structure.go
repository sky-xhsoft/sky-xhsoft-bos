package published

import (
	"context"
	"regexp"
	"strings"

	"xh-sky/server/internal/listops"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

func validateStructure(s Snapshot, subject security.Subject, declared, physical fieldSet) []Issue {
	issues := managedNavigationIssues(s)
	issues = append(issues, recordMergeIssues(s, physical)...)
	issues = append(issues, managedActionIssues(s, physical)...)
	var relation string
	var record map[string]any
	add := func(table, field, reason string) {
		issues = append(issues, recordIssue(relation, record, table, field, reason))
	}
	tables, columns := index(s["sys_table"]), index(s["sys_column"])
	fieldsByTable := map[int64]map[string]bool{}
	for _, c := range columns {
		id := integer(c["sys_table_id"])
		if fieldsByTable[id] == nil {
			fieldsByTable[id] = map[string]bool{}
		}
		fieldsByTable[id][text(c["dbname"])] = true
	}
	categories, subsystems, dirs := index(s["sys_tablecategory"]), index(s["sys_subsystem"]), index(s["sys_directory"])
	checkScope := func(table, field, raw string) {
		if !meta.ValidIdentifier(table) {
			add(table, field, "过滤条件所属表无效")
			return
		}
		scope, err := security.ParseTableScope(table, raw)
		if err == nil {
			_, _, err = security.CompileScopeWithFields(scope, table, table, subject, 0, declared.has)
		}
		if err != nil {
			add(table, field, err.Error())
		}
	}
	for _, t := range s["sys_table"] {
		relation, record = "sys_table", t
		if !validateForm(t, declared, physical) {
			continue
		}
		name := text(t["name"])
		if t["istree"] == "Y" {
			pk, p, summary := columns[integer(t["pk_column_id"])], columns[integer(t["parent_column_id"])], columns[integer(t["summary_column_id"])]
			groups := index(s["sys_limitvalue_group"])
			group := groups[integer(summary["sys_limitvalue_group_id"])]
			if pk == nil || p == nil || summary == nil || integer(p["ref_column_id"]) != integer(pk["id"]) ||
				p["isactive"] != "Y" || summary["isactive"] != "Y" || integer(p["id"]) == integer(summary["id"]) ||
				(integer(group["id"]) != 238 && group["name"] != "YESNO") {
				add(name, "istree", "树字段必须引用本表主键并具有独立汇总标识")
			}
		}

		if categories[integer(t["sys_tablecategory_id"])] == nil {
			add(name, "sys_tablecategory_id", "表类别不存在")
		}
		seen := map[int64]bool{}
		current := integer(t["id"])
		for current > 0 {
			if seen[current] || len(seen) > 64 {
				add(name, "parent_table_id", "表父链存在循环或超过64层")
				break
			}
			seen[current] = true
			row := tables[current]
			if row == nil {
				break
			}
			current = integer(row["parent_table_id"])
		}
		if id := integer(t["sys_directory_id"]); id > 0 && dirs[id] == nil {
			add(name, "sys_directory_id", "安全目录不存在")
		}
		layouts, _ := t["xhsky_layouts"].([]any)
		for _, raw := range layouts {
			l := object(raw)
			for _, key := range []string{"selections", "conditions", "orders"} {
				items, _ := l[key].([]any)
				for _, item := range items {
					field := strings.TrimPrefix(text(object(item)["c"]), strings.ToUpper(name)+".")
					if field == "" {
						add(name, "xhsky_layouts", "视图字段为空")
						continue
					}
					if strings.Contains(field, ";") {
						if err := validateChain(t, field, tables, columns); err != "" {
							add(name, field, err)
						}
						continue
					}
					found := fieldsByTable[integer(t["id"])][field]
					if !found {
						add(name, field, "视图引用的字段不存在")
					}
				}
			}
		}
	}
	dataConfigs := index(s["sys_listdataconf"])
	listLayouts, objectLayouts := index(s["sys_listuiconf"]), index(s["sys_objuiconf"])
	for _, portal := range s["sys_portal"] {
		if portal["isactive"] != "Y" {
			continue
		}
		relation, record = "sys_portal", portal
		// A portal made of blocks (X3) has no single list; its own data
		// configuration is then optional and each list block is checked by
		// portalBlockIssues.
		blocks := false
		for _, block := range s["sys_portal_block"] {
			if integer(block["portal_id"]) == integer(portal["id"]) && block["isactive"] == "Y" {
				blocks = true
			}
		}
		for _, ref := range []struct {
			key  string
			rows map[int64]map[string]any
		}{{"dataconf_id", dataConfigs}, {"listuiconf_id", listLayouts}, {"objuiconf_id", objectLayouts}} {
			id := integer(portal[ref.key])
			if (id == 0 && ref.key == "objuiconf_id") || (id == 0 && blocks) {
				continue
			}
			if ref.rows[id]["isactive"] != "Y" {
				add("SYS_PORTAL", ref.key, "布局配置不存在或已停用")
			}
		}
		data := dataConfigs[integer(portal["dataconf_id"])]
		if data == nil {
			continue
		}
		relation, record = "sys_listdataconf", data
		table := strings.ToLower(text(tables[integer(data["sys_table_id"])]["name"]))
		if _, err := listops.PortalFilter(text(data["filter"]), table, 1); err != nil {
			add("SYS_LISTDATACONF", text(data["id"])+" / filter", err.Error())
		}
	}
	for _, c := range s["sys_tablecategory"] {
		relation, record = "sys_tablecategory", c
		if id := integer(c["sys_subsystem_id"]); id > 0 && subsystems[id] == nil {
			add("SYS_TABLECATEGORY", text(c["id"]), "子系统不存在")
		}
	}
	for _, r := range s["sys_refbytable"] {
		relation, record = "sys_refbytable", r
		if r["isactive"] == "Y" && text(r["filter"]) != "" {
			checkScope(strings.ToLower(text(tables[integer(r["sys_table_id"])]["name"])), "关联表 "+text(r["id"]), text(r["filter"]))
		}
	}
	for _, a := range s["sys_action"] {
		relation, record = "sys_action", a
		if a["isactive"] != "Y" {
			continue
		}
		if id := integer(a["sys_table_id"]); id > 0 && tables[id] == nil {
			add("SYS_ACTION", text(a["id"]), "动作目标表不存在")
		}
		// Historical unsupported scripts stay disabled by the action registry. A scope
		// that is present must still compile before a configured action can be published.
		if raw := text(a["filter"]); strings.HasPrefix(strings.TrimSpace(raw), "{") {
			checkScope(strings.ToLower(text(tables[integer(a["sys_table_id"])]["name"])), "动作 "+text(a["id"]), raw)
		}
		// A url action written as a page target must be a valid navigation url (X2a);
		// the action reads content first, then scripts.
		if text(a["actiontype"]) == "url" {
			content := text(a["content"])
			if content == "" {
				content = text(a["scripts"])
			}
			if reason := urlActionPageIssue(s, content); reason != "" {
				add("SYS_ACTION", "scripts", reason)
			}
		}
	}
	// Typed callback names are never arbitrary SQL. Database registration is also
	// checked by the draft trigger; this validates optional submit/property fields.
	nameRE := regexp.MustCompile(`^[A-Za-z_][A-Za-z_0-9]*(?:[ ,;:]+[0-9]+)?$`)
	for _, t := range s["sys_table"] {
		relation, record = "sys_table", t
		if t["isactive"] != "Y" {
			continue
		}
		for _, key := range []string{"trig_ac", "trig_am", "trig_bd", "proc_submit"} {
			if v := strings.TrimSpace(text(t[key])); v != "" && !nameRE.MatchString(v) {
				add(text(t["name"]), key, "过程名称无效")
			}
		}
	}
	// Changes to protected structure must leave the metadata repair models present.
	for _, name := range []string{"sys_table", "sys_column", "sys_subsystem", "sys_tablecategory"} {
		for _, t := range s["sys_table"] {
			relation, record = "sys_table", t
			if strings.EqualFold(text(t["name"]), name) && t["isactive"] != "Y" {
				add(name, "isactive", "元数据维护表必须保持启用")
			}
		}
	}
	return issues
}

// Structural SQL validates variable names against the live environment registry.
// Values remain runtime inputs and never become part of a publication snapshot.
func validationSubject(ctx context.Context, db security.DB) (security.Subject, error) {
	subject := security.Subject{UserID: 1, ClientID: 1, OrgID: 1, Variables: map[string]string{}}
	rows, err := db.Query(ctx, "select name from public.sys_user_attr where isactive='Y'")
	if err != nil {
		return subject, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err = rows.Scan(&name); err != nil {
			return subject, err
		}
		subject.Variables["$"+strings.Trim(strings.ToUpper(name), "$")+"$"] = "1"
	}
	return subject, rows.Err()
}
