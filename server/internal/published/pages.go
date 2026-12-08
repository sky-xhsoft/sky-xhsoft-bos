package published

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"

	"xh-sky/server/internal/meta"
)

// Custom pages are written in url (plan I, I1); there is no page registry.
// Publication checks the format and that referenced forms, reports and
// portals exist. The front end decides whether it knows a page key.

// navURLIssue validates a url written as a navigation target. Web links and
// other non-target values are not checked here.
func navURLIssue(s Snapshot, raw any) (meta.NavTarget, bool, string) {
	t, ok, err := meta.ParseNavURL(text(raw))
	if !ok {
		return t, false, ""
	}
	if err != nil {
		return t, true, "网页链接格式无效：" + err.Error()
	}
	switch t.Kind {
	case meta.NavPortal:
		if index(s["sys_portal"])[t.ID]["isactive"] != "Y" {
			return t, true, "门户不存在或未启用"
		}
	case meta.NavReport:
		if r := index(s["re_v_cxtab"])[t.ID]; r["isactive"] != "Y" || r["reporttype"] != "S" {
			return t, true, "目标必须是启用的统计报表"
		}
	case meta.NavTable:
		tab := snapshotTable(s, t.Key)
		categories, subsystems := index(s["sys_tablecategory"]), index(s["sys_subsystem"])
		cat := categories[integer(tab["sys_tablecategory_id"])]
		if tab["isactive"] != "Y" || !strings.Contains(text(tab["mask"]), "Q") || cat["isactive"] != "Y" || subsystems[integer(cat["sys_subsystem_id"])]["isactive"] != "Y" {
			return t, true, "视图表单及所属类别、子系统必须启用并允许查询"
		}
		if t.Layout != 0 {
			layouts, _ := tab["xhsky_layouts"].([]any)
			found := false
			for _, layout := range layouts {
				if integer(object(layout)["id"]) == t.Layout {
					found = true
					break
				}
			}
			if !found {
				return t, true, "layout 须为该表单的已发布列表视图 ID"
			}
		}
	case meta.NavPage:
		if table, ok := t.Props["table"]; ok {
			name, _ := table.(string)
			if tab := snapshotTable(s, name); tab["isactive"] != "Y" {
				return t, true, "页面参数 table 指向的表单不存在或未启用"
			}
		}
		if portal, ok := t.Props["portalId"]; ok {
			id, _ := portal.(int64)
			if index(s["sys_portal"])[id]["isactive"] != "Y" {
				return t, true, "页面参数 portalId 指向的门户不存在或未启用"
			}
		}
	}
	return t, true, ""
}

func snapshotTable(s Snapshot, name string) map[string]any {
	if name == "" {
		return nil
	}
	for _, t := range s["sys_table"] {
		if strings.EqualFold(text(t["name"]), name) {
			return t
		}
	}
	return nil
}

// urlActionPageIssue validates the content of a url action written as a page
// target (X2a) with the checks of a navigation url. Other content is left to
// the action registry: web links and legacy table names, go: (a registered
// handler), table: (its own handler), new: / list:, and report: / portal:
// targets, which a url action cannot open.
func urlActionPageIssue(s Snapshot, raw string) string {
	switch scheme, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(raw)), ":"); scheme {
	case "go", meta.NavTable, meta.NavReport, meta.NavPortal:
		return ""
	}
	t, ok, err := meta.ParseNavURL(raw)
	if !ok {
		return ""
	}
	if err != nil {
		return "动作内容不是有效的页面目标：" + err.Error()
	}
	if t.Kind != meta.NavPage {
		return ""
	}
	_, _, reason := navURLIssue(s, raw)
	return reason
}

var retiredNavFields = []string{"nav_page_id", "nav_props", "nav_report_id", "nav_portal_id", "nav_layout_id", "nav_view_table_id", "nav_bound_template"}

// Replaying a publication from before I1 (migration 1064) writes its
// navigation fields into url the way the migration does.
func restoreNavigationURLs(s Snapshot) Snapshot {
	legacy := false
	for _, relation := range []string{"sys_directory", "sys_subsystem"} {
		for _, row := range s[relation] {
			for _, f := range retiredNavFields {
				if _, ok := row[f]; ok {
					legacy = true
				}
			}
		}
	}
	if !legacy {
		return s
	}
	pages := index(s["sys_page"])
	tables := index(s["sys_table"])
	component := func(key string) string {
		if _, registry := s["sys_page"]; !registry {
			return key
		}
		for _, p := range s["sys_page"] {
			if p["page_key"] == key {
				return text(p["component_key"])
			}
		}
		return ""
	}
	upgraded := maps.Clone(s)
	for _, relation := range []string{"sys_directory", "sys_subsystem"} {
		rows := make([]map[string]any, 0, len(s[relation]))
		for _, old := range s[relation] {
			row := maps.Clone(old)
			url := ""
			switch {
			case row["nav_page_id"] != nil:
				if key := text(pages[integer(row["nav_page_id"])]["page_key"]); key != "" {
					url = key + pageQuery(object(row["nav_props"]))
				}
			case row["nav_report_id"] != nil:
				url = "report:" + fmt.Sprint(integer(row["nav_report_id"]))
				if bound, ok := row["nav_bound_template"].(bool); !ok || bound {
					url += "?template=1"
				}
			case row["nav_portal_id"] != nil:
				url = "portal:" + fmt.Sprint(integer(row["nav_portal_id"]))
			case row["nav_view_table_id"] != nil:
				if name := text(tables[integer(row["nav_view_table_id"])]["name"]); name != "" {
					url = "table:" + strings.ToLower(name)
					if row["nav_layout_id"] != nil {
						url += "?layout=" + fmt.Sprint(integer(row["nav_layout_id"]))
					}
				}
			case relation == "sys_directory" && meta.TablePage(text(row["url"])) != "":
				// A legacy page directory opens the form whose page binding mounts it.
				want := component(strings.TrimSpace(text(row["url"])))
				var host int64
				for _, b := range s["sys_form_ui_binding"] {
					if b["slot"] == "page" && b["isactive"] == "Y" && want != "" && b["component_key"] == want && (host == 0 || integer(b["sys_table_id"]) < host) {
						host = integer(b["sys_table_id"])
					}
				}
				if name := text(tables[host]["name"]); host != 0 && name != "" {
					url = "table:" + strings.ToLower(name)
				}
			}
			if url != "" {
				row["url"] = url
			}
			for _, f := range retiredNavFields {
				delete(row, f)
			}
			rows = append(rows, row)
		}
		upgraded[relation] = rows
	}
	delete(upgraded, "sys_page")
	return upgraded
}

func pageQuery(props map[string]any) string {
	keys := slices.Sorted(maps.Keys(props))
	var parts []string
	for _, k := range keys {
		var v string
		switch x := props[k].(type) {
		case string:
			v = x
		case bool, json.Number, float64, int, int64:
			v = fmt.Sprint(x)
		default:
			continue
		}
		parts = append(parts, url.QueryEscape(k)+"="+strings.ReplaceAll(url.QueryEscape(v), "+", "%20"))
	}
	if len(parts) == 0 {
		return ""
	}
	return "?" + strings.Join(parts, "&")
}

// Replaying a publication from before H2 (no sidebar_style) keeps the report
// sidebar of the report catalog subsystem.
func restoreSidebarStyle(s Snapshot) Snapshot {
	missing := false
	for _, row := range s["sys_subsystem"] {
		if _, ok := row["sidebar_style"]; !ok {
			missing = true
			break
		}
	}
	if !missing {
		return s
	}
	upgraded := maps.Clone(s)
	var reportModule int64
	for _, n := range s["sys_report_navigation"] {
		if n["source_key"] == "report.catalog" {
			reportModule = integer(n["subsystem_id"])
		}
	}
	modules := make([]map[string]any, 0, len(s["sys_subsystem"]))
	for _, row := range s["sys_subsystem"] {
		m := maps.Clone(row)
		if _, ok := m["sidebar_style"]; !ok {
			m["sidebar_style"] = "standard"
			if integer(m["id"]) == reportModule {
				m["sidebar_style"] = "report"
			}
		}
		modules = append(modules, m)
	}
	upgraded["sys_subsystem"] = modules
	return upgraded
}
