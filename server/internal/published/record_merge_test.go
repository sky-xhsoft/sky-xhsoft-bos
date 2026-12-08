package published

import "testing"

func TestG7RulePublication(t *testing.T) {
	group := map[string]any{"mode": "any", "effect": "warn", "fields": map[string]string{"name": "fold"}}
	rule := map[string]any{"keep": "selected", "merge_action": 6, "archive_action": 7, "fields": map[string]string{"name": "choose"}, "relations": []any{map[string]string{"table": "child", "field": "parent_id", "policy": "move"}}}
	s := Snapshot{"sys_table": {{"id": 1, "name": "parent", "isactive": "Y"}, {"id": 2, "name": "child", "isactive": "Y"}}, "sys_column": {{"id": 3, "sys_table_id": 1, "dbname": "id", "isactive": "Y"}, {"id": 4, "sys_table_id": 1, "dbname": "name", "isactive": "Y", "modifiable": "Y", "mask": "1111111111", "obtainmanner": "byPage"}, {"id": 5, "sys_table_id": 2, "dbname": "parent_id", "isactive": "Y", "modifiable": "Y", "mask": "1111111111", "obtainmanner": "object", "ref_column_id": 3}}, "sys_action": {{"id": 6, "sys_table_id": 1, "actiontype": "managed", "isactive": "Y"}, {"id": 7, "sys_table_id": 1, "actiontype": "managed", "isactive": "Y"}}, "sys_match_rule": {{"sys_table_id": 1, "definition": map[string]any{"groups": []any{group}}}}, "sys_merge_rule": {{"sys_table_id": 1, "definition": rule}}}
	phys := fieldSet{"parent": {"id": true, "name": true}, "child": {"id": true, "parent_id": true}}
	if issues := recordMergeIssues(s, phys); len(issues) != 0 {
		t.Fatal(issues)
	}
	for _, tc := range []struct {
		row map[string]any
		key string
		bad any
	}{{group, "mode", "arbitrary"}, {group, "fields", map[string]string{"secret": "fold"}}, {rule, "archive_action", 6}, {s["sys_action"][1], "sys_table_id", 2}, {s["sys_column"][2], "ref_column_id", 4}, {s["sys_column"][2], "modifiable", "N"}, {s["sys_column"][1], "props", `{"ispassword":"Y"}`}} {
		old := tc.row[tc.key]
		tc.row[tc.key] = tc.bad
		if len(recordMergeIssues(s, phys)) == 0 {
			t.Errorf("accepted %s=%v", tc.key, tc.bad)
		}
		tc.row[tc.key] = old
	}
}
