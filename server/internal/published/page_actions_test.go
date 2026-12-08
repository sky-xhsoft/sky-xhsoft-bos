package published

import (
	"strings"
	"testing"

	"xh-sky/server/internal/security"
)

// X2a: the content of a url action written as a page target is checked like a
// navigation url. Other url action content is not judged here.
func TestURLActionPageTargetPublication(t *testing.T) {
	s := Snapshot{
		"sys_table":         {{"id": 1, "name": "CRM_OPPORTUNITY", "mask": "Q", "isactive": "Y", "sys_tablecategory_id": 2}, {"id": 3, "name": "OLD_FORM", "mask": "Q", "isactive": "N", "sys_tablecategory_id": 2}},
		"sys_tablecategory": {{"id": 2, "isactive": "Y", "sys_subsystem_id": 4}},
		"sys_subsystem":     {{"id": 4, "isactive": "Y"}},
		"sys_portal":        {{"id": 5, "isactive": "Y", "dataconf_id": 6, "listuiconf_id": 7}},
		"sys_listdataconf":  {{"id": 6, "isactive": "Y", "sys_table_id": 1}},
		"sys_listuiconf":    {{"id": 7, "isactive": "Y"}},
	}
	action := map[string]any{"id": 9, "isactive": "Y", "actiontype": "url", "sys_table_id": 1}
	s["sys_action"] = []map[string]any{action}
	issuesOf := func() []Issue {
		var mine []Issue
		for _, issue := range validateStructure(s, security.Subject{}, nil, nil) {
			if issue.RecordTable == "sys_action" && issue.RecordID == 9 {
				mine = append(mine, issue)
			}
		}
		return mine
	}
	for _, tc := range []struct {
		name, content string
		valid         bool
	}{
		{"page", "crm:board?table=crm_opportunity", true},
		{"page_without_parameters", "crm:home", true},
		{"page_portal", "page:portal?portalId=5", true},
		{"web_link", "https://example.invalid/x", true},
		{"path", "/fei/board.jsp", true},
		{"legacy_table", "CRM_OPPORTUNITY", true},
		{"related", "new:crm_quote", true},
		// go: names a registered handler (factory rows go:f.certificate, go:b.demo.4).
		{"go_handler", "go:test.effect.0", true},
		{"go_handler_plain", "go:f", true},
		// Not pages: left to the action registry as before.
		{"table", "table:crm_opportunity", true},
		{"table_unknown", "table:nope", true},
		{"table_malformed", "table:Not A Form", true},
		{"report", "report:12", true},
		{"portal", "portal:5", true},
		{"malformed", "crm:board?", false},
		{"malformed_name", "crm:board now", false},
		{"repeated_parameter", "crm:board?table=a&table=b", false},
		{"reserved_prop", "crm:board?class=x", false},
		{"unknown_form", "crm:board?table=nope", false},
		{"inactive_form", "crm:board?table=old_form", false},
		{"unknown_portal", "page:portal?portalId=99", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			action["scripts"] = tc.content
			issues := issuesOf()
			if (len(issues) == 0) != tc.valid {
				t.Fatalf("action issues=%+v", issues)
			}
			if len(issues) > 0 && (issues[0].Field != "scripts" || !strings.Contains(issues[0].Reason, "动作") && !strings.Contains(issues[0].Reason, "表单") && !strings.Contains(issues[0].Reason, "门户")) {
				t.Fatalf("issue=%+v", issues[0])
			}
		})
	}
	// The action reads content first, then scripts (catalog.loadActions).
	action["scripts"], action["content"] = "crm:board?", "crm:home"
	if issues := issuesOf(); len(issues) != 0 {
		t.Fatalf("content is not read first: %+v", issues)
	}
	action["content"] = "crm:board?"
	if issues := issuesOf(); len(issues) != 1 {
		t.Fatalf("malformed content in the content column: %+v", issues)
	}
	// Like the other action checks: active url actions only.
	for change, value := range map[string]any{"isactive": "N", "actiontype": "js"} {
		keep := action[change]
		action[change] = value
		if issues := issuesOf(); len(issues) != 0 {
			t.Fatalf("%s=%v: %+v", change, value, issues)
		}
		action[change] = keep
	}
}
