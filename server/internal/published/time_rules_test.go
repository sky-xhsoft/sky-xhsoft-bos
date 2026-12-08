package published

import "testing"

func TestG6CandidateBindings(t *testing.T) {
	ctx := t.Context()
	tx, err := calculationTestConn(t, ctx).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	snap, err := Capture(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	var form, other int64
	if err := tx.QueryRow(ctx, "select t.id, a.id from sys_table t, sys_table a where lower(t.name)='crm_opportunity' and lower(a.name)='crm_account'").Scan(&form, &other); err != nil {
		t.Fatal(err)
	}
	d := map[string]any{"anchor_field": "expected_on", "action_id": 9901033, "timezone": "UTC", "period": "daily", "unit": "days", "condition": "state.value == \"READY\""}
	snap["sys_time_rule"] = []map[string]any{{"id": 21, "sys_table_id": form, "code": "g6_candidate", "definition": d}}
	action := map[string]any{"id": 9901033, "sys_table_id": form, "actiontype": "managed", "isactive": "Y", "managed_options": map[string]any{}}
	snap["sys_action"] = append(snap["sys_action"], action)
	snap["sys_state_model"] = []map[string]any{{"sys_table_id": form, "definition": map[string]any{"field": "name"}}}
	validate := func(good bool) {
		t.Helper()
		plans, issues, err := compileTimeRules(ctx, tx, snap)
		if err != nil || good != (len(issues) == 0) || good && plans[21].Fields[0] != "name" || !good && issues[0].RecordID != form {
			t.Fatal(plans, issues, err)
		}
	}
	validate(true)
	action["sys_table_id"] = other
	validate(false)
	action["sys_table_id"] = form
	action["managed_options"] = map[string]any{"parameters": []any{map[string]any{"key": "input", "required": true}}}
	validate(false)
	action["managed_options"] = map[string]any{}
	d["recipient"] = "account_id"
	d["message"] = "bad path"
	validate(false)
	d["recipient"] = "account_id.ownerid"
	validate(true)
	d["condition"] = "password != null"
	validate(false)
}
