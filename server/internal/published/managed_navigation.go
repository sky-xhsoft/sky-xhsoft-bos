package published

import (
	"strings"

	"xh-sky/server/internal/meta"
)

// Validate the whole candidate so that disabling or removing a referenced target
// is checked in the same publication as edits to the binding itself.
// Navigation targets are written in url (I1): page ns:name?k=v, report:<id>
// [?template=1], portal:<id>, table:<name>[?layout=<id>].
func managedNavigationIssues(s Snapshot) []Issue {
	categories := index(s["sys_tablecategory"])
	tables := index(s["sys_table"])
	var issues []Issue
	for _, relation := range []string{"sys_directory", "sys_subsystem", "sys_tablecategory"} {
		for _, row := range s[relation] {
			if row["isactive"] != "Y" {
				continue
			}
			add := func(field, reason string) {
				issues = append(issues, recordIssue(relation, row, strings.ToUpper(relation), field, reason))
			}
			t, target, reason := navURLIssue(s, row["url"])
			// A form's own permission directory keeps url table:<form>; it is not a menu entry.
			own := relation == "sys_directory" && t.Kind == meta.NavTable && t.Layout == 0 && strings.EqualFold(text(tables[integer(row["sys_table_id"])]["name"]), t.Key)
			if reason != "" && !own {
				add("url", reason)
			}
			if row["nav_home"] == true && (!target || own) {
				add("nav_home", "作为子系统首页的目录须在网页链接中填写导航目标")
			}
			if target && !own && relation == "sys_directory" && categories[integer(row["sys_tablecategory_id"])] == nil {
				add("sys_tablecategory_id", "受管目录必须指定菜单类别")
			}
		}
	}
	return issues
}
