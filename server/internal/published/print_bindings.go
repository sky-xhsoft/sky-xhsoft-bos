package published

import (
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

func printBindingIssues(s Snapshot) []Issue {
	forms, relations := index(s["sys_table"]), index(s["sys_refbytable"])
	families := map[string]map[int64]map[string]any{"report": index(s["re_report"]), "cross": index(s["re_v_cxtab"]), "grid": index(s["re_print_template"])}
	var issues []Issue
	navs := s["sys_report_navigation"]
	for _, n := range navs {
		id := integer(n["subsystem_id"])
		dirs := index(s["sys_directory"])
		mods := index(s["sys_subsystem"])
		roles := map[int64]string{}
		for _, r := range s["sys_form_role"] {
			if r["enabled"] == true {
				roles[integer(r["sys_table_id"])] = text(r["role_key"])
			}
		}
		d, c := dirs[integer(n["directory_id"])], dirs[integer(n["catalog_id"])]
		category := index(s["sys_tablecategory"])[integer(d["sys_tablecategory_id"])]
		directoryModule := mods[integer(category["sys_subsystem_id"])]
		inactive := n["isactive"] == "Y" && (mods[id]["isactive"] != "Y" || d["isactive"] != "Y" || c["isactive"] != "Y" || category["isactive"] != "Y" || directoryModule["isactive"] != "Y")
		invalid := inactive || (n["category_mode"] != "template" && n["category_mode"] != "directory") || len(navs) != 1 || n["source_key"] != "report.catalog" || mods[id] == nil || c["is_inspection_catalog"] != true || d == nil || !uiSourceScope(nil, mods[id]) || !uiSourceScope(nil, d) || !uiSourceScope(nil, c) || !uiSourceScope(nil, category) || !uiSourceScope(nil, directoryModule) ||
			roles[integer(n["report_form_id"])] != "report.definition" || roles[integer(n["category_form_id"])] != "report.category" ||
			n["template_use"] != "S" || (n["label_key"] != "name" && n["label_key"] != "description") ||
			(n["sort_key"] != "id" && n["sort_key"] != "orderno" && n["sort_key"] != "name") || !meta.UIPlainText(text(n["category_label"]), 120)
		if invalid {
			issues = append(issues, recordIssue("sys_report_navigation", n, "报表导航", "directory_id", "报表来源、角色、目录、排序或显示字段不相容"))
		}
	}
	defaults := map[[3]string]bool{}
	generators := map[int64]bool{}
	identities := map[string]bool{}
	activeChild := map[[2]int64]bool{}
	for _, b := range s["sys_form_print_binding"] {
		host := integer(b["sys_table_id"])
		family, use := text(b["template_kind"]), text(b["use_kind"])
		ref, rel, style := integer(b["template_id"]), integer(b["relation_id"]), integer(b["style_ref"])
		add := func(col, why string) {
			issues = append(issues, recordIssue("sys_form_print_binding", b, text(forms[host]["name"]), col, why))
		}
		identity := fmt.Sprint(host, "/", use, "/", family, "/", ref, "/", rel)
		if identities[identity] {
			add("template_id", "重复的打印绑定")
		}
		identities[identity] = true
		if b["sys_table_id"] == nil {
			if b["inherited"] != true || ref != 0 || rel != 0 || style != 0 || b["is_default"] == true || b["column_source"] != "published" || !slices.Contains([]string{"object/cross", "object/report", "list/cross", "list/report", "list/grid", "child/report", "generate/grid"}, use+"/"+family) {
				add("sys_table_id", "无表单的记录只能登记受管打印兼容策略")
			}
			continue
		}
		if use == "generate" {
			if generators[host] {
				add("use_kind", "每个表单只能有一个生成入口")
			}
			generators[host] = true
		}
		if forms[host] == nil || families[family] == nil || !slices.Contains([]string{"object", "list", "child", "generate"}, use) ||
			(use == "child" && family != "report") || (use == "generate" && family != "grid") || (family == "grid" && use == "object") ||
			(use != "child" && rel != 0) || (family == "cross" && style != 0) || (use != "generate" && b["column_source"] != "published") {
			add("use_kind", "表单、模板家族与用途不相容")
			continue
		}
		if b["isactive"] == "N" {
			continue
		}
		key := [3]string{fmt.Sprint(host), use, fmt.Sprint(rel)}
		if b["is_default"] == true {
			if defaults[key] || ref == 0 || use == "generate" {
				add("is_default", "同一用途只能选择一个可用默认模板")
			}
			defaults[key] = true
		}
		t := families[family][ref]
		expected := map[string]string{"object": "O", "list": "L", "generate": "L", "child": "S"}[use]
		if family == "cross" && use == "object" {
			expected = "P"
		}
		owner := host
		if use == "child" {
			k := [2]int64{host, ref}
			if activeChild[k] {
				add("relation_id", "同一子模板在本表需要唯一关系")
			}
			activeChild[k] = true
			edge := relations[rel]
			owner = integer(edge["sys_refby_table_id"])
			if integer(edge["sys_table_id"]) != host || edge["isactive"] != "Y" || edge["displaymode"] == "H" || !printScopeCompatible(forms[host], edge, t) {
				add("relation_id", "需要本表已启用且可见的子关系")
			}
		}
		if (use != "generate" || ref != 0) && (t["isactive"] != "Y" || integer(t["sys_table_id"]) != owner || t["reporttype"] != expected || !printScopeCompatible(forms[host], t) || (family != "grid" && t["ismaster"] == "Y")) {
			add("template_id", "模板不存在、已停用、跨表或用途错误")
		}
		if style != 0 {
			st := families[family][style]
			if !printScopeCompatible(forms[host], t, st) || st["isactive"] != "Y" || st["reporttype"] != expected || (family == "report" && (st["ismaster"] != "Y" || integer(st["sys_table_id"]) != 0)) ||
				(family == "grid" && integer(st["sys_table_id"]) != host && st["ismaster"] != "Y") {
				add("style_ref", "样式模板不存在、已停用或用途不相容")
			}
		}
		if use == "generate" && b["column_source"] == "template" && style == 0 {
			add("style_ref", "模板列来源需要生成样式")
		}
	}
	return issues
}

// A shared form may have a tenant's template and child relation. All
// non-shared owners in a single binding must agree on the tenant and org.
func printScopeCompatible(rows ...map[string]any) bool {
	for _, key := range []string{"sys_client_id", "sys_org_id"} {
		var scope int64
		for _, r := range rows {
			id := integer(r[key])
			if id == 0 {
				continue
			}
			if scope != 0 && scope != id {
				return false
			}
			scope = id
		}
	}
	return true
}

// CheckPrintBindingDraft evaluates the same contract as publication, using only
// this form's bindings and the records they reference.
func CheckPrintBindingDraft(ctx context.Context, db security.DB, id int64) error {
	var raw []byte
	err := db.QueryRow(ctx, `with b as (select * from sys_form_print_binding where sys_table_id=$1),
       refs as (select template_kind family,template_id id from b union select template_kind,style_ref from b)
       select jsonb_build_object('sys_form_print_binding',(select jsonb_agg(to_jsonb(x)) from b x),
       'sys_table',(select jsonb_agg(to_jsonb(x)) from sys_table x where id=$1),
       'sys_refbytable',(select jsonb_agg(to_jsonb(x)) from sys_refbytable x where id in(select relation_id from b)),
       're_report',(select jsonb_agg(to_jsonb(x)) from re_report x where id in(select id from refs where family='report')),
       're_print_template',(select jsonb_agg(to_jsonb(x)) from re_print_template x where id in(select id from refs where family='grid')),
       're_v_cxtab',(select jsonb_agg(to_jsonb(x)) from re_v_cxtab x where id in(select id from refs where family='cross')))`, id).Scan(&raw)
	if err != nil {
		return err
	}
	var s Snapshot
	if err = decodeSnapshot(raw, &s); err != nil {
		return err
	}
	if issues := printBindingIssues(s); len(issues) > 0 {
		return &ValidationError{issues}
	}
	return nil
}

func restorePrintBindings(ctx context.Context, tx pgx.Tx, s Snapshot) (Snapshot, error) {
	_, nav := s["sys_report_navigation"]
	_, bindings := s["sys_form_print_binding"]
	if nav != bindings {
		return nil, fmt.Errorf("快照缺少报表导航或打印绑定")
	}
	if !nav {
		var ready bool
		if err := tx.QueryRow(ctx, "select to_regprocedure('public.xhsky_report_print_compat(jsonb)') is not null").Scan(&ready); err != nil || !ready {
			return s, err
		}
		var raw []byte
		if err := tx.QueryRow(ctx, "select public.xhsky_report_print_compat($1::jsonb)", s).Scan(&raw); err != nil {
			return nil, err
		}
		var upgraded Snapshot
		if err := decodeSnapshot(raw, &upgraded); err != nil {
			return nil, err
		}
		s = upgraded
	}
	if issues := printBindingIssues(s); len(issues) > 0 {
		return nil, &ValidationError{issues}
	}
	return s, nil
}
