package published

import (
	"context"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

type formContract struct{ Form, Role, Parent, ForeignKey string }

func formContracts(ctx context.Context, db security.DB) ([]formContract, error) {
	rows, err := db.Query(ctx, `select form_name,role_key,coalesce(parent_form,''),coalesce(foreign_key,'') from public.xhsky_form_role_contract order by form_name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[formContract])
}

// The SQL resolver strips a numeric version suffix before looking up a
// registered function. Disabled programs retain their historical names.
var callbackVersionSuffix = regexp.MustCompile(`[ ,;:]+[0-9]+$`)

func validateRoleCallbacks(ctx context.Context, db security.DB, forms map[int64]map[string]any, roles map[int64]map[string]any) ([]Issue, error) {
	rows, err := db.Query(ctx, "select program,event,role_key from public.xhsky_form_callback_contract")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	allowed := map[string]map[string]string{}
	for rows.Next() {
		var program, event, role string
		if err = rows.Scan(&program, &event, &role); err != nil {
			return nil, err
		}
		if allowed[program] == nil {
			allowed[program] = map[string]string{}
		}
		allowed[program][event] = role
	}
	var issues []Issue
	for id, f := range forms {
		for _, event := range []string{"ac", "am", "bd"} {
			if f["has_trig_"+event] != "Y" {
				continue
			}
			program := strings.ToUpper(strings.TrimSpace(text(f["trig_"+event])))
			if program == "" {
				program = strings.ToUpper(text(f["name"]) + "_" + event)
			}
			program = callbackVersionSuffix.ReplaceAllString(program, "")
			if events := allowed[program]; events != nil && (events[strings.ToUpper(event)] == "" || events[strings.ToUpper(event)] != text(roles[id]["role_key"])) {
				issues = append(issues, recordIssue("sys_table", f, text(f["name"]), "trig_"+event, "平台回调与系统角色或事件不匹配："+program))
			}
		}
	}
	return issues, rows.Err()
}

func validateFormRoles(ctx context.Context, db security.DB, s, before Snapshot) ([]Issue, error) {
	// Deployment tests can publish a schema at an earlier migration boundary.
	var ready bool
	if err := db.QueryRow(ctx, "select to_regclass('public.sys_form_role') is not null").Scan(&ready); err != nil || !ready {
		return nil, err
	}
	if _, ok := s["sys_form_role"]; !ok {
		return []Issue{{Table: "sys_form_role", Reason: "快照缺少系统能力定义"}}, nil
	}
	if _, ok := s["sys_form_profile"]; !ok {
		return []Issue{{Table: "sys_form_profile", Reason: "快照缺少新建默认值定义"}}, nil
	}
	contracts, err := formContracts(ctx, db)
	if err != nil {
		return nil, err
	}
	forms, fields, edges := index(s["sys_table"]), index(s["sys_column"]), index(s["sys_refbytable"])
	byName := map[string]map[string]any{}
	for _, f := range forms {
		byName[strings.ToLower(text(f["name"]))] = f
	}
	roles := map[int64]map[string]any{}
	var issues []Issue
	for _, r := range s["sys_form_role"] {
		id := integer(r["sys_table_id"])
		if roles[id] != nil {
			issues = append(issues, recordIssue("sys_form_role", r, "系统能力", "role_key", "一个表单只能绑定一个主角色"))
		}
		roles[id] = r
	}
	callbackIssues, err := validateRoleCallbacks(ctx, db, forms, roles)
	if err != nil {
		return nil, err
	}
	issues = append(issues, callbackIssues...)
	for _, c := range contracts {
		f := byName[c.Form]
		if f == nil {
			continue
		} // A previously tombstoned form has no binding.
		id := integer(f["id"])
		r := roles[id]
		delete(roles, id)
		if r == nil || text(r["role_key"]) != c.Role || r["enabled"] != true {
			issues = append(issues, recordIssue("sys_table", f, c.Form, "role_key", "必需的系统能力缺失、冲突或已停用："+c.Role))
			continue
		}
		storage := strings.ToLower(text(forms[integer(f["realtable_id"])]["name"]))
		allowedStorage := ""
		switch c.Form {
		case "sys_syscommand":
			allowedStorage = "sys_directory"
		case "sys_v_param":
			allowedStorage = "sys_param"
		}
		if storage != allowedStorage || (allowedStorage == "" && integer(f["realtable_id"]) != 0) {
			issues = append(issues, recordIssue("sys_form_role", r, c.Form, "realtable_id", "系统能力不能绑定到其他物理表"))
		}
		if c.Parent == "" && r["relation_id"] == nil {
			continue
		}
		edge := edges[integer(r["relation_id"])]
		field := fields[integer(edge["sys_refby_column_id"])]
		if c.Parent == "" || edge["isactive"] != "Y" || integer(edge["sys_client_id"]) != 0 || integer(edge["sys_org_id"]) != 0 ||
			integer(edge["sys_table_id"]) != integer(byName[c.Parent]["id"]) || integer(edge["sys_refby_table_id"]) != id ||
			integer(field["sys_table_id"]) != id || field["isactive"] != "Y" || !strings.EqualFold(text(field["dbname"]), c.ForeignKey) ||
			(c.Role == "catalog.table_sql" && text(edge["assoctype"]) != "1") {
			issues = append(issues, recordIssue("sys_form_role", r, c.Form, "relation_id", "能力需要已启用的共享主从关系："+c.Parent+" / "+c.ForeignKey))
		}
	}
	for _, r := range roles {
		issues = append(issues, recordIssue("sys_form_role", r, "系统能力", "role_key", "角色与登记表单不匹配"))
	}
	oldForms := index(before["sys_table"])
	for _, r := range before["sys_form_role"] {
		id := integer(r["sys_table_id"])
		if !strings.EqualFold(text(oldForms[id]["name"]), text(forms[id]["name"])) {
			issues = append(issues, recordIssue("sys_form_role", r, "系统能力", "sys_table_id", "受保护的表单不可移除或更换身份"))
		}
	}
	profiles, categories := index(s["sys_form_profile"]), index(s["sys_tablecategory"])
	for _, p := range profiles {
		if err := meta.ValidateDisplayDefaults(p["display_defaults"]); err != nil {
			issues = append(issues, recordIssue("sys_form_profile", p, text(p["profile_key"]), "display_defaults", err.Error()))
		}
		if parent := integer(p["directory_parent_id"]); parent != 0 && categories[parent]["isactive"] != "Y" {
			issues = append(issues, recordIssue("sys_form_profile", p, text(p["profile_key"]), "directory_parent_id", "目录上级类别不存在或已停用"))
		}
	}
	for _, f := range forms {
		if id := integer(f["form_profile_id"]); id != 0 && profiles[id]["enabled"] != true {
			issues = append(issues, recordIssue("sys_table", f, text(f["name"]), "form_profile_id", "所选模板不存在或已停用"))
		}
	}
	return issues, nil
}
