package published

import (
	"testing"
	"xh-sky/server/internal/security"
)

func TestManagedNavigationPublication(t *testing.T) {
	s := Snapshot{
		"sys_table":         {{"id": 1, "name": "FORM", "mask": "Q", "isactive": "Y", "sys_tablecategory_id": 2, "xhsky_layouts": []any{map[string]any{"id": 9}}}},
		"sys_tablecategory": {{"id": 2, "isactive": "Y", "sys_subsystem_id": 3}},
		"sys_subsystem":     {{"id": 3, "isactive": "Y"}},
		// Portals must reference active data and list layout configurations.
		"sys_portal":       {{"id": 4, "isactive": "Y", "dataconf_id": 6, "listuiconf_id": 7}},
		"sys_listdataconf": {{"id": 6, "isactive": "Y", "sys_table_id": 1}},
		"sys_listuiconf":   {{"id": 7, "isactive": "Y"}},
		"re_v_cxtab":       {{"id": 5, "isactive": "Y", "reporttype": "S"}},
	}
	for _, relation := range []string{"sys_directory", "sys_subsystem"} {
		for _, tc := range []struct {
			name, url string
			valid     bool
		}{
			{"unbound", "", true}, {"web_link", "https://example.invalid/x", true}, {"portal", "portal:4", true},
			{"report", "report:5", true}, {"report_bound", "report:5?template=1", true}, {"view", "table:form?layout=9", true},
			{"missing", "report:99", false}, {"bad_report_param", "report:5?template=2", false}, {"bad_id", "portal:x", false},
			{"foreign_layout", "table:form?layout=8", false}, {"unknown_form", "table:nope", false},
		} {
			t.Run(relation+"/"+tc.name, func(t *testing.T) {
				row := map[string]any{"id": 42, "isactive": "Y", "sys_tablecategory_id": 2, "sys_subsystem_id": 3}
				if tc.url != "" {
					row["url"] = tc.url
				}
				orig := s[relation]
				s[relation] = append(orig, row)
				defer func() { s[relation] = orig }()
				issues := validateStructure(s, security.Subject{}, nil, nil)
				if (len(issues) == 0) != tc.valid {
					t.Fatalf("issues=%v", issues)
				}
			})
		}
	}
	s["sys_subsystem"][0]["url"] = "report:5"
	s["re_v_cxtab"][0]["reporttype"] = "P"
	if len(managedNavigationIssues(s)) != 1 {
		t.Fatal("print target accepted")
	}
	s["re_v_cxtab"][0]["reporttype"] = "S"
	s["re_v_cxtab"][0]["isactive"] = "N"
	if len(managedNavigationIssues(s)) != 1 {
		t.Fatal("disabled target accepted")
	}
}

// Custom pages are written in url (I1): only the format and the referenced
// forms and portals are checked; unknown page keys are the client's concern.
func TestManagedPagePublication(t *testing.T) {
	s := Snapshot{
		"sys_table":         {{"id": 1, "name": "CRM_ACCOUNT", "mask": "Q", "isactive": "Y", "sys_tablecategory_id": 2}},
		"sys_tablecategory": {{"id": 2, "isactive": "Y", "sys_subsystem_id": 3}},
		"sys_subsystem":     {{"id": 3, "isactive": "Y"}},
		"sys_portal":        {{"id": 4, "isactive": "Y"}},
		"re_v_cxtab":        {{"id": 5, "isactive": "Y", "reporttype": "S"}},
	}
	for _, tc := range []struct {
		name, url string
		home      bool
		valid     bool
	}{
		{"page", "crm:home", false, true},
		{"unknown_page_key", "site:anything", false, true},
		{"managed", "page:managed?table=crm_account", false, true},
		{"portal_param", "page:portal?portalId=4&title=CRM%20首页", true, true},
		{"missing_required", "page:managed", false, false},
		{"event_prop", "crm:home?onClick=x", false, false},
		{"dom_prop", "crm:home?style=x", false, false},
		{"repeated", "crm:board?table=crm_account&table=crm_account", false, false},
		{"nested", "crm:board?a[b]=1", false, false},
		{"missing_table", "crm:board?table=crm_quote", false, false},
		{"missing_portal", "page:portal?portalId=9", false, false},
		{"bad_name", "crm:Home", false, false},
		{"home_without_target", "", true, false},
		{"home_web_link", "https://example.invalid", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row := map[string]any{"id": 42, "isactive": "Y", "sys_tablecategory_id": 2, "url": tc.url}
			if tc.home {
				row["nav_home"] = true
			}
			orig := s["sys_directory"]
			s["sys_directory"] = append(orig, row)
			defer func() { s["sys_directory"] = orig }()
			if issues := managedNavigationIssues(s); (len(issues) == 0) != tc.valid {
				t.Fatalf("issues=%v", issues)
			}
		})
	}
	// A form's own permission directory keeps url table:<form> without a menu category.
	s["sys_directory"] = []map[string]any{{"id": 43, "isactive": "Y", "url": "table:crm_account", "sys_table_id": 1}}
	if issues := managedNavigationIssues(s); len(issues) != 0 {
		t.Fatalf("permission directory: %v", issues)
	}
	s["sys_directory"][0]["sys_table_id"] = nil
	if issues := managedNavigationIssues(s); len(issues) != 1 {
		t.Fatalf("menu entry without category: %v", issues)
	}
}
