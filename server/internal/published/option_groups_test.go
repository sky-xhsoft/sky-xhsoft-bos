package published

import "testing"

// H8: personal options name an active group, a supported control and choices.
func TestOptionIssues(t *testing.T) {
	s := Snapshot{
		"sys_option_group": {{"group_key": "ui", "isactive": "Y"}, {"group_key": "old", "isactive": "N"}},
		"sys_option": {
			{"id": 1, "isactive": "Y", "group_key": "ui", "displaytype": "check", "sys_limitvalue_group_id": 238},
			{"id": 2, "isactive": "Y", "group_key": "", "displaytype": "", "sys_limitvalue_group_id": nil},
			{"id": 3, "isactive": "Y", "group_key": "old"},
			{"id": 4, "isactive": "Y", "group_key": "ui", "displaytype": "button"},
			{"id": 5, "isactive": "Y", "group_key": "ui", "displaytype": "sound"},
			{"id": 6, "isactive": "N", "group_key": "missing"},
		},
	}
	issues := optionIssues(s)
	got := map[int64]string{}
	for _, issue := range issues {
		got[issue.RecordID] = issue.Field
	}
	if len(issues) != 3 || got[3] != "3 / group_key" || got[4] != "4 / displaytype" || got[5] != "5 / sys_limitvalue_group_id" {
		t.Fatal(issues)
	}
	// A snapshot published before 1056 has no groups to check against.
	delete(s, "sys_option_group")
	if issues = optionIssues(s); len(issues) != 2 {
		t.Fatal(issues)
	}
}
