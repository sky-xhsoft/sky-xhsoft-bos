package published

import "testing"

func TestG1ButtonPublication(t *testing.T) {
	a := map[string]any{"id": 3, "sys_table_id": 1, "isactive": "Y", "actiontype": "managed", "scripts": "api.select(api.record.table, api.record.id);"}
	c := map[string]any{"id": 4, "sys_table_id": 1, "action_id": 3, "isactive": "Y", "displaytype": "button"}
	s := Snapshot{"sys_table": {{"id": 1, "name": "one", "isactive": "Y"}, {"id": 2, "name": "two", "isactive": "Y"}}, "sys_column": {c}, "sys_action": {a}}
	if issues := managedActionIssues(s, fieldSet{"one": {"id": true}, "two": {"id": true}}); len(issues) != 0 {
		t.Fatal(issues)
	}
	for _, tc := range []struct {
		row map[string]any
		key string
		bad any
	}{{c, "sys_table_id", 2}, {c, "displaytype", "text"}, {a, "isactive", "N"}, {a, "actiontype", "js"}, {c, "action_id", 99}} {
		old := tc.row[tc.key]
		tc.row[tc.key] = tc.bad
		if len(managedActionIssues(s, nil)) == 0 {
			t.Errorf("accepted invalid binding %s=%v", tc.key, tc.bad)
		}
		tc.row[tc.key] = old
	}
}

func TestRegisteredUIButtonPublication(t *testing.T) {
	form := map[string]any{"id": 1, "name": "sys_users", "isactive": "Y"}
	action := map[string]any{"id": 3, "sys_table_id": 1, "isactive": "Y", "actiontype": "ui", "scripts": `ui.effect("identity.password")`}
	field := map[string]any{"id": 4, "sys_table_id": 1, "isactive": "Y", "displaytype": "button", "action_id": 3}
	s := Snapshot{"sys_table": {form}, "sys_action": {action}, "sys_column": {field}}
	if issues := managedActionIssues(s, nil); len(issues) > 0 {
		t.Fatal(issues)
	}
	for _, tc := range []struct {
		key   string
		value string
	}{{"scripts", `ui.effect("anything")`}, {"scripts", `ui.effect("report.copy")`}, {"scripts", `ui.effect("identity.password"`},
		{"scripts", `ui.fetch("/api")`}, {"scripts", `const k = "identity.password"; ui.effect(k)`},
		{"scripts", `ui.effect("identity.password"); ui.effect("identity.permissions")`},
		{"scripts", `ui.effect("certificate.view")`}, {"scripts", ""}, {"isactive", "N"}} {
		old := action[tc.key]
		action[tc.key] = tc.value
		if len(managedActionIssues(s, nil)) == 0 {
			t.Fatal("accepted", tc)
		}
		action[tc.key] = old
	}
	// A script without an effect only uses the record APIs.
	action["scripts"] = `if (await ui.confirm("打开?")) ui.openObject(context.table, context.id)`
	if issues := managedActionIssues(s, nil); len(issues) > 0 {
		t.Fatal(issues)
	}
	// A publication made before 1066 carries the effect key in ui_effect.
	delete(action, "scripts")
	action["ui_effect"] = "identity.password"
	upgradeUIEffectScripts(s)
	if _, kept := action["ui_effect"]; kept || action["scripts"] != `ui.effect("identity.password")` || len(managedActionIssues(s, nil)) > 0 {
		t.Fatal("historical effect key not converted", action)
	}
	form["name"] = "sys_table"
	action["scripts"] = `ui.effect("catalog.copy")`
	if len(managedActionIssues(s, nil)) == 0 {
		t.Fatal("activated unresolved historical effect")
	}
	action["isactive"] = "N"
	if issues := managedActionIssues(s, nil); len(issues) > 0 {
		t.Fatal(issues)
	}
}
