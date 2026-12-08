package meta

import "slices"

// PublicationTables contains structure and executable definitions. Identity, grants,
// memberships, personal/shared views and parameter values remain live in public.
// Optional migration extensions are listed here even before their physical creation.
var PublicationTables = []string{
	"sys_subsystem", "sys_tablecategory", "sys_table", "sys_column", "sys_tablesql", "ad_aliastable",
	"sys_refbytable", "sys_limitvalue_group", "sys_limitvalue", "sys_directory", "sys_accordion", "sys_action", "sys_syscommand",
	"ad_v_column",
	"b_display_binding", "sys_listdataconf", "sys_listuiconf", "sys_objuiconf", "sys_portal", "sys_portal_block", "re_print_template",
	"sys_option", "sys_option_group", "sys_sequence", "sys_process", "sys_process_para", "sys_trigger", "sys_processqueue",
	"au_process", "au_phase", "au_phase_user", "au_process_tpl", "au_definition_revision",
	"re_report", "re_v_cxtab", "re_v_cxtab_category", "re_cxtab_dimension", "re_cxtab_fact",
	"re_cxtab_jpara", "re_cxtab_reftable", "re_cxtab_dexp", "re_cxtab_sql", "re_query", "xhsky_lookup", "bc_report_file",
	"bc_ba_template_file", "sys_package_manifest",
	"sys_match_rule", "sys_merge_rule",
	"sys_time_rule", "sys_notification_source", "sys_notification_template",
	"sys_state_model", "sys_transition", "sys_state_lock", "sys_workflow_binding",
	"sys_sms_report_binding", "sys_report_navigation", "sys_form_print_binding",
	"sys_form_profile", "sys_form_role", "sys_form_ui_binding", "sys_command_binding", "sys_reference_label_field",
	"sys_validation_rule", "sys_unique_rule", "sys_field_calc", "sys_form_parameter",
	"sys_table_hook", "sys_kanban_layout",
}

func IsConfiguration(table string) bool {
	return slices.Contains(PublicationTables, table)
}

// IsOrganizationConfiguration includes live settings that carry an organization
// even though their values are not part of a metadata publication.
func IsOrganizationConfiguration(table string) bool {
	switch table {
	case "sys_param", "sys_user_attr", "sys_columnsgrade", "sys_dw_tools":
		return true
	default:
		return IsConfiguration(table)
	}
}

// OrganizationInput enables the shipped hidden configuration field in create,
// edit and object views. Keep customized scene masks and edit restrictions.
func OrganizationInput(mask, obtain string, modifiable bool) (string, string, bool) {
	if mask == "0000000000" {
		return "1111001000", "object", true
	}
	return mask, obtain, modifiable
}

// RuntimeRelation is for configuration consumers, never generic configuration editors.
func RuntimeRelation(table string) string {
	if slices.Contains(PublicationTables, table) {
		return "xhsky_meta_runtime." + Quote(table)
	}
	return Quote(table)
}

// VolatileConfigurationColumns are execution state embedded in configuration tables.
// They are excluded from snapshots/diffs and read from public by their consumers.
func VolatileConfigurationColumns(table string) []string {
	switch table {
	case "sys_process":
		return []string{"tot_count", "tot_seconds"}
	case "sys_sequence":
		return []string{"currentnext", "lastdate"}
	case "sys_processqueue":
		return []string{"enabled", "next_fire_at", "pending_fire_at", "lastmsg", "config_version", "version", "lease_owner", "lease_until", "fence", "tot_procs"}
	}
	return nil
}
