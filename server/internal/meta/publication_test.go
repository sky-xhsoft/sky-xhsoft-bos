package meta

import "testing"

func TestPublicationBoundary(t *testing.T) {
	for _, table := range []string{
		"xhsky_meta_subject", "xhsky_meta_shared_view", "xhsky_user", "sys_users", "sys_groups", "groupuser", "groupperm", "xhsky_group",
		"xhsky_group_user", "xhsky_group_permission", "b_groupperm", "b_security_admin", "sys_columnsgrade", "sys_param",
		"sys_v_param", "sys_user_attr", "xhsky_user_view", "ad_client", "sys_org",
	} {
		if IsConfiguration(table) || RuntimeRelation(table) != Quote(table) {
			t.Errorf("runtime data must be live: %s", table)
		}
	}
	for _, table := range []string{
		"sys_table", "sys_column", "ad_v_column", "sys_subsystem", "sys_directory", "sys_action", "sys_limitvalue", "sys_option", "sys_process_para",
	} {
		if !IsConfiguration(table) || RuntimeRelation(table) != "xhsky_meta_runtime."+Quote(table) {
			t.Errorf("structure must remain published: %s", table)
		}
	}
}
