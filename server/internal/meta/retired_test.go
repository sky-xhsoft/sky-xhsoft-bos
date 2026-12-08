package meta_test

import (
	"testing"

	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/testutil"
)

func TestRetiredMetadataStaysAbsent(t *testing.T) {
	snapshot, registry := testutil.InstalledMetadata(t)
	for _, row := range snapshot["sys_table"] {
		if meta.RetiredTable(int64(row["id"].(float64)), row["name"].(string)) {
			t.Fatal("retired form in installed metadata", row["id"], row["name"])
		}
		switch row["sys_tablecategory_id"] {
		case float64(120002), float64(170901):
			t.Fatal("installed form points to a retired category", row["name"])
		}
	}
	for _, row := range snapshot["sys_column"] {
		if meta.RetiredTable(int64(row["sys_table_id"].(float64)), "") {
			t.Fatal("retired field in installed metadata", row["id"])
		}
	}
	for _, row := range snapshot["xhsky_lookup"] {
		if row["table_id"] == float64(22887) || row["id"] == float64(120600) ||
			row["id"] == float64(120601) || row["id"] == float64(120602) {
			t.Fatal("retired lookup in installed metadata", row)
		}
	}
	for _, name := range []string{"bb_tree_east", "bb_tree_node", "c_begiinning", "c_begiinningitem",
		"c_begiinning_storyitem", "d_demo_document", "d_demo_posting", "t_day", "t_month", "ad_sysmodel"} {
		if registry.HasTable(name) || len(meta.Presentation(name)) != 0 {
			t.Fatal("retired runtime or presentation binding", name)
		}
	}
	for _, name := range []string{"sys_notice2", "sys_v_param", "sys_listdataconf", "sys_listuiconf",
		"sys_objuiconf", "sys_dw_tools", "au_process", "au_phase", "au_process_tpl", "crm_quote", "crm_contact"} {
		if !registry.HasColumn(name, "id") {
			t.Fatal("retained form missing", name)
		}
	}
	for _, key := range []string{"mdisp", "pico", "mlink"} {
		if registry.Check("sys_subsystem", key) != nil {
			t.Fatal("missing subsystem presentation field", key)
		}
	}
	if registry.HasColumn("sys_subsystem", "ad_sysmodel_id") {
		t.Fatal("retired system module reference")
	}
	groups := map[float64]bool{238: false, 120002: false, 130100: false, 130102: false}
	for _, option := range snapshot["sys_limitvalue"] {
		id := option["sys_limitvalue_group_id"].(float64)
		if _, retained := groups[id]; retained {
			groups[id] = true
		}
	}
	for group, present := range groups {
		if !present {
			t.Errorf("shared option group %v is empty", group)
		}
	}
}

func TestRetiredTableIdentity(t *testing.T) {
	for _, tc := range []struct {
		id   int64
		name string
		want bool
	}{
		{171000, "RENAMED", true}, {171200, "", true}, {999001, "Bb_TrEe_NoDe", true},
		{999002, "BB_TREE_EAST", true}, {971000, "q4_test_tree_node", false}, {181300, "crm_contact", false},
		{150006, "RENAMED", true}, {979999, "T_DAY", true}, {130020, "RENAMED", true},
		{1000001, "RENAMED", true}, {1000002, "RENAMED", true},
		{979999, "t_bosqa1114ad98", true}, {979999, "V_BOSQA1114AD98", true},
		{181300, "CRM_CONTACT", false}, {979999, "T_OTHER_USER_DRAFT", false},
	} {
		if meta.RetiredTable(tc.id, tc.name) != tc.want {
			t.Fatal(tc)
		}
	}
}
