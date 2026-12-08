package meta

import "testing"

func TestLogicalPublicationWhitelist(t *testing.T) {
	for _, tc := range []struct {
		id, targetID int64
		name, target string
		base, want   bool
	}{
		{1, 2, "demo_view", "demo_table", true, true},
		{10009, 10054, "sys_syscommand", "sys_directory", false, true},
		{21967, 12729, "sys_v_param", "sys_param", true, true},
		{1, 10054, "sys_syscommand", "sys_directory", true, false},
		{21967, 10054, "sys_v_param", "sys_directory", false, false},
		{1, 2, "demo_view", "sys_groups", true, false},
		{1, 2, "demo_view", "demo_table", false, false},
		{1, 1, "demo_view", "demo_view", true, false},
	} {
		if AllowedLogicalMapping(tc.id, tc.targetID, tc.name, tc.target, tc.base) != tc.want {
			t.Errorf("unexpected logical mapping decision: %+v", tc)
		}
	}
	useRegistry(t, buildRegistry(1, SourceRuntime,
		[]registryTable{{id: 1, name: "TEST_BASE"}, {id: 2, name: "TEST_VIEW", real: 1}}, idColumns(1, 2)))
	if Storage("test_view") != "test_base" || Storage("test_base") != "test_base" {
		t.Fatal("published storage resolution")
	}
}

// A6: the mapping follows SYS_TABLE.REALTABLE_ID, not a list of table names.
func TestLogicalMappingFromRealTableID(t *testing.T) {
	r := buildRegistry(7, SourceRuntime, []registryTable{
		{id: 10, name: "X_BASE"}, {id: 11, name: "X_VIEW", real: 10}, {id: 12, name: "X_SELF", real: 12},
		{id: 13, name: "X_DANGLING", real: 99}, {id: 14, name: "X_PLAIN"},
	}, idColumns(10, 11, 12, 13, 14))
	for table, want := range map[string]string{"x_view": "x_base", "x_base": "", "x_self": "", "x_dangling": "", "x_plain": "", "x_unknown": ""} {
		if got := r.RealTable(table); got != want {
			t.Fatalf("RealTable(%s)=%q want %q", table, got, want)
		}
	}
	// Renaming the real table only changes data: the mapping follows the id.
	renamed := buildRegistry(8, SourceRuntime, []registryTable{{id: 10, name: "Y_BASE"}, {id: 11, name: "X_VIEW", real: 10}}, idColumns(10, 11))
	if renamed.RealTable("x_view") != "y_base" {
		t.Fatal("mapping must follow REALTABLE_ID")
	}
}
