package system

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
	"xh-sky/server/internal/testutil"

	"xh-sky/server/internal/meta"
)

func TestMetadataManifest(t *testing.T) {
	snapshot, registry := testutil.InstalledMetadata(t)
	m, err := MetadataEvidence()
	if err != nil {
		t.Fatal(err)
	}
	masks := map[string]string{
		"sys_notice2": "AMDQSU", "sys_message": "VQ", "sys_v_param": "MQ",
		"sys_trigger": "AMDQ", "sys_processqueue": "AMDQ", "sys_process": "AMDQ", "sys_pinstance": "AMDQ",
		"sys_option": "AMDQ", "sys_message_addr": "Q", "sys_process_para": "AMDQ", "sys_pinstance_para": "AMDQ",
		"sys_pinstance_log": "Q",
	}
	if len(m.Tables) != 12 {
		t.Fatalf("table count = %d", len(m.Tables))
	}
	count := 0
	active := make(map[int64]bool, len(snapshot["sys_column"]))
	for _, row := range snapshot["sys_column"] {
		active[int64(row["id"].(float64))] = row["isactive"] == "Y"
	}
	relations := map[int64]string{}
	for _, table := range m.Tables {
		if table.LegacyMask != masks[table.Name] {
			t.Errorf("%s legacy MASK = %s", table.Name, table.LegacyMask)
		}
		if registry.TableName(table.ID) != table.Name {
			t.Errorf("original ID lost: %d %s", table.ID, table.Name)
		}
		for _, row := range snapshot["sys_table"] {
			if int64(row["id"].(float64)) == table.ID && row["mask"] != table.LegacyMask {
				t.Errorf("round 2 must publish original capabilities behind domain routes: %s", table.Name)
			}
		}
		for _, field := range table.Fields {
			count++
			if len(field.Mask) != 10 || field.Type == "" || field.Nullable == "" || field.Modifiable == "" {
				t.Fatalf("incomplete field evidence: %+v", field)
			}
			enabled, exists := active[field.ID]
			if !exists {
				t.Fatalf("missing installed field: %s.%s (%d)", table.Name, field.Name, field.ID)
			}
			_, physical := meta.PhysicalColumn(field.Name)
			if (registry.Check(table.Name, field.Source.Key) == nil) != (enabled && physical) {
				t.Errorf("physical whitelist mismatch: %s.%s", table.Name, field.Name)
			}
		}
		for _, tab := range table.Tabs {
			relations[tab.SourceID] = table.Name + ":" + tab.Table + ":" + tab.ForeignKey
		}
		if table.Name == "sys_v_param" {
			if table.PhysicalTable != "sys_param" || table.FixedFilter != "SYS_V_PARAM.IS_SHOW='Y' and SYS_V_PARAM.ISACTIVE='Y'" {
				t.Fatal("alias source/filter must survive")
			}
		}
	}
	if count != 224 {
		t.Fatalf("expected 224 original fields on retained tables, got %d", count)
	}
	want := map[int64]string{
		2038: "sys_message:sys_message_addr:sys_message_id",
		311:  "sys_processqueue:sys_pinstance:sys_processqueue_id",
		335:  "sys_process:sys_pinstance:sys_process_id", 336: "sys_process:sys_process_para:sys_process_id",
		310: "sys_pinstance:sys_pinstance_para:sys_pinstance_id", 312: "sys_pinstance:sys_pinstance_log:sys_pinstance_id",
	}
	if !reflect.DeepEqual(relations, want) {
		t.Fatalf("fixed parent mapping: %#v", relations)
	}
	options := map[int64]map[string]string{}
	for _, row := range snapshot["sys_limitvalue"] {
		group := int64(row["sys_limitvalue_group_id"].(float64))
		if options[group] == nil {
			options[group] = map[string]string{}
		}
		options[group][row["value"].(string)] = row["description"].(string)
	}
	for original, mapped := range m.OptionGroups {
		if mapped < 120000 || mapped > 129999 || len(options[mapped]) == 0 {
			t.Fatalf("missing reserved option mapping: %s -> %d", original, mapped)
		}
	}
	// Same code B has different meanings in process parameters and system parameters.
	if options[m.OptionGroups["353"]]["B"] != "长文本" || options[m.OptionGroups["469"]]["B"] != "布尔值" {
		t.Fatal("process B and parameter B must remain distinct")
	}
}

func jsonNumber(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func TestViewsPreserveObservedAndConfiguredDifferences(t *testing.T) {
	snapshot, _ := testutil.InstalledMetadata(t)
	for _, table := range snapshot["sys_table"] {
		name := table["name"]
		if name != "SYS_PROCESS" && name != "SYS_PINSTANCE" {
			continue
		}
		layouts := table["xhsky_layouts"].([]any)
		observed := layouts[0].(map[string]any)["conditions"].([]any)
		if name == "SYS_PROCESS" && len(observed) != 2 || name == "SYS_PINSTANCE" && len(observed) != 4 {
			t.Fatalf("observed query lost: %s", name)
		}
		if len(layouts) != 2 {
			t.Fatalf("archive must remain available: %s", name)
		}
	}
}

// The fixture is frozen separately from design.md Appendix A, not produced by the compiler.
func TestAllFieldsMatchDesignAppendix(t *testing.T) {
	data, err := os.ReadFile("field_contract.tsv")
	if err != nil {
		t.Fatal(err)
	}
	m, err := MetadataEvidence()
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string]FieldEvidence{}
	for _, table := range m.Tables {
		for _, field := range table.Fields {
			fields[jsonNumber(field.ID)] = field
		}
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 278 {
		t.Fatal("incomplete appendix fixture")
	}
	for _, line := range lines {
		cols := strings.Split(line, "\t")
		// The frozen appendix still records the original fields of the three J03 forms.
		switch cols[0] {
		case "33420", "33421", "33422", "33436", "33429", "33430", "33431", "33465",
			"33466", "33467", "33468", "33432", "33423", "33424", "33425", "33426",
			"33427", "33428", "33440", "33441", "33442", "33449", "33450", "33461",
			"33454", "33455", "33452", "33453", "33456", "33457", "33451", "33443",
			"33444", "33445", "33446", "33447", "33448", "106056", "106057", "106058",
			"106072", "106065", "106066", "106067", "106068", "106069", "106070", "106071",
			"106059", "106060", "106061", "106062", "106063", "106064":
			continue
		}
		f, exists := fields[cols[0]]
		if !exists || f.Name != cols[1] || !strings.EqualFold(f.Type, cols[2]) ||
			f.Nullable != cols[3] || f.Modifiable != cols[4] || f.Mask != cols[5] {
			t.Errorf("design mismatch: %s, actual %+v", line, f)
		}
	}
}

func TestLegacyButtonsAreMappedButNotPublishedAsExecutables(t *testing.T) {
	m, err := MetadataEvidence()
	if err != nil {
		t.Fatal(err)
	}
	want := map[int64]string{
		1117: "u_notice2.send-now", 1121: "u_message.copy-send", 1082: "u_message.origin", 1118: "u_message.attachment",
		11673: "jobs.trigger.check", 11770: "jobs.queue.start-stop", 12014: "jobs.process.create-instance", 15815: "jobs.instance.run-now",
	}
	if len(m.Actions) != len(want) {
		t.Fatal("missing button evidence")
	}
	for _, action := range m.Actions {
		if action.Key != want[action.ID] || action.Table == "" || action.Kind == "" {
			t.Fatalf("bad action: %+v", action)
		}
	}
}
