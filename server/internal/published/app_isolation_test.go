package published

import "testing"

func TestDiffRowFields_SkipsVolatileAuditColumns(t *testing.T) {
	before := map[string]any{
		"id":           int64(10),
		"description":  "旧名称",
		"mask":         "1111111110",
		"modifieddate": "2026-12-01",
		"draft_revision": int64(1),
	}
	after := map[string]any{
		"id":           int64(10),
		"description":  "新名称",
		"mask":         "1110111110",
		"modifieddate": "2026-12-08",
		"draft_revision": int64(2),
	}
	changes := diffRowFields(before, after)
	if len(changes) != 2 {
		t.Fatalf("expected 2 field changes, got %d: %+v", len(changes), changes)
	}
	if changes[0].Attr != "description" || changes[1].Attr != "mask" {
		t.Fatalf("unexpected changed attrs: %+v", changes)
	}
}

func TestAppOwnership_IsolatesTablesAndSubordinates(t *testing.T) {
	draft := Snapshot{
		"sys_table": {
			{"id": int64(101), "subsystem_id": int64(200), "name": "PM_PROJECT"},
			{"id": int64(102), "subsystem_id": int64(1000001), "name": "CRM_ACCOUNT"},
		},
		"sys_column": {
			{"id": int64(1001), "sys_table_id": int64(101), "name": "PM_PROJECT.NAME"},
			{"id": int64(1002), "sys_table_id": int64(102), "name": "CRM_ACCOUNT.NAME"},
		},
		"sys_limitvalue_group": {
			{"id": int64(501), "subsystem_id": int64(200), "name": "pm_stage"},
			{"id": int64(502), "name": "shared_status"},
		},
		"sys_limitvalue": {
			{"id": int64(601), "sys_limitvalue_group_id": int64(501), "value": "OPEN"},
			{"id": int64(602), "sys_limitvalue_group_id": int64(502), "value": "ACTIVE"},
		},
	}
	own := buildAppOwnership(200, draft, Snapshot{})
	if !own.belongsToTarget("sys_table", draft["sys_table"][0]) {
		t.Fatal("expected pm_project to belong to target app 200")
	}
	if own.belongsToTarget("sys_table", draft["sys_table"][1]) {
		t.Fatal("expected crm_account NOT to belong to target app 200")
	}
	if !own.belongsToTarget("sys_column", draft["sys_column"][0]) {
		t.Fatal("expected pm_project.name to belong to target app 200")
	}
	if own.belongsToTarget("sys_column", draft["sys_column"][1]) {
		t.Fatal("expected crm_account.name NOT to belong to target app 200")
	}
	if !own.belongsToTarget("sys_limitvalue", draft["sys_limitvalue"][0]) {
		t.Fatal("expected private option value to belong to target app 200")
	}
	if own.belongsToTarget("sys_limitvalue", draft["sys_limitvalue"][1]) {
		t.Fatal("expected shared option value NOT to belong to target app 200")
	}
}
