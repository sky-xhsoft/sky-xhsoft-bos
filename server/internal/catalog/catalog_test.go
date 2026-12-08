package catalog_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"xh-sky/server/internal/testutil"

	"xh-sky/server/internal/catalog"
)

func TestMetadataSourceParity(t *testing.T) {
	snapshot, registry := testutil.InstalledMetadata(t)
	cases := []struct {
		id        int64
		name      string
		mask      string
		count     int
		directory int64
	}{
		{10009, "sys_syscommand", "Q", 5, 1175},
		{10054, "sys_directory", "AMDQ", 12, 1175},
		{15310, "sys_action", "AMDQ", 26, 4411},
		{10014, "sys_user_attr", "AMDQ", 11, 1180},
		{12729, "sys_param", "AMQ", 22, 2072},
		{10008, "sys_sequence", "AMDQ", 19, 1174},
		{20569, "sys_accordion", "AMDQ", 12, 7267},
		{10085, "sys_users", "AMQV", 67, 1240},
		{10057, "sys_groups", "AMDQ", 7, 1213},
		{18002, "sys_columnsgrade", "AMQ", 12, 6250},
	}
	if len(catalog.Entries()) != len(cases) {
		t.Fatal("entry count drift")
	}
	for _, want := range cases {
		t.Run(want.name, func(t *testing.T) {
			entry, ok := catalog.Lookup(want.name)
			if !ok || entry.ID != want.id || entry.SourceMask != want.mask || entry.DirectoryID != want.directory {
				t.Fatalf("source descriptor changed: %+v", entry)
			}
			count := 0
			for _, row := range snapshot["sys_table"] {
				if row["id"].(float64) == float64(want.id) && row["mask"] != want.mask {
					t.Fatal("source table MASK must not be replaced by the release gate")
				}
			}
			for _, field := range snapshot["sys_column"] {
				if field["sys_table_id"].(float64) != float64(want.id) {
					continue
				}
				source := field["xhsky_source"].(map[string]any)
				// Native columns added later (1026 navigation targets) have no legacy source.
				if source["provenance"] == "C round 2 extension" || len(source) == 0 {
					continue
				}
				count++
				key := source["key"].(string)
				if strings.ContainsAny(field["dbname"].(string), ";.+()") && registry.Check(want.name, key) == nil {
					t.Fatal("expression must not become a physical column", key)
				}
				if len(field["mask"].(string)) != 10 || source["rules"] == nil {
					t.Fatal("missing source field semantics", key)
				}
			}
			if count != want.count || entry.FieldCount != count {
				t.Fatalf("want %d source fields got %d", want.count, count)
			}
		})
	}
}

func TestReleaseGateAndCredentials(t *testing.T) {
	_, registry := testutil.InstalledMetadata(t)
	for _, entry := range catalog.Entries() {
		if !catalog.CanOperate(entry.Table, "Q") {
			t.Fatal("catalog queries must be released", entry.Table)
		}
		for _, action := range []string{"A", "M", "D", "V", "S", "U", "G", "QAMD", ""} {
			if catalog.CanOperate(entry.Table, action) != (len(action) == 1 && strings.Contains(entry.SourceMask, action)) {
				t.Fatalf("table mask mismatch: %s %s", entry.Table, action)
			}
		}
	}
	for _, key := range []string{"passwordhash", "password", "emailverify", "login_ip_rule"} {
		if !catalog.CredentialField("sys_users", key) || registry.Check("sys_users", key) == nil {
			t.Fatal("credential published", key)
		}
	}
	entry, _ := catalog.Lookup("sys_users")
	entry.Conditions[0] = "mutated"
	again, _ := catalog.Lookup("sys_users")
	if again.Conditions[0] == "mutated" {
		t.Fatal("mutable global descriptor escaped")
	}
}

func TestCallbacksAndActionVocabulary(t *testing.T) {
	snapshot, _ := testutil.InstalledMetadata(t)
	want := map[string]map[string]string{
		"sys_users":        {"AC": "INVALID", "AM": "INVALID", "BD": "VALID"},
		"sys_groups":       {"AM": "VALID"},
		"sys_sequence":     {"BD": "VALID"},
		"sys_columnsgrade": {"AC": "VALID", "AM": "VALID"},
	}
	for table, events := range want {
		entry, _ := catalog.Lookup(table)
		for event, status := range events {
			found := false
			for _, callback := range entry.Callbacks {
				if callback.Event == event && callback.Enabled == "Y" && strings.Contains(callback.Status, status) {
					found = true
				}
			}
			if !found {
				t.Fatalf("missing effective callback %s %s %s: %+v", table, event, status, entry.Callbacks)
			}
		}
	}
	// Seven original placement/type values; 1040 added the "fieldbutton" placement and
	// 1029/1040 added the "managed" and "ui" action types.
	for group, want := range map[float64]int{110100: 8, 110101: 9} {
		count := 0
		for _, option := range snapshot["sys_limitvalue"] {
			if option["sys_limitvalue_group_id"] == group {
				count++
			}
		}
		if count != want {
			t.Fatalf("group %v: want %d placement/type values, got %d", group, want, count)
		}
	}
	commands := catalog.Commands()
	wantCommands := map[int64]string{85: "RELOAD_SCHEMA", 87: "LOGINUSER_LIST", 1600: "WIKI", 2118: "EXPORT_SCHEMA"}
	if len(commands) != len(wantCommands) {
		t.Fatalf("command registry size: %+v", commands)
	}
	for _, command := range commands {
		if wantCommands[command.ID] != command.Name {
			t.Fatalf("unexpected command: %+v", command)
		}
		delete(wantCommands, command.ID)
	}
	data, _ := json.Marshal(commands)
	if strings.Contains(string(data), "/html/") || strings.Contains(string(data), "legacyURL") {
		t.Fatal("unadapted executable URL exposed")
	}
}

func TestSourceFingerprintsPresent(t *testing.T) {
	// The manifest is reviewable evidence, including original URL strings; the API
	// uses a narrower descriptor and never serializes these archived values.
	data, err := os.ReadFile("catalog.json")
	if err != nil {
		t.Fatal(err)
	}
	var snapshot struct {
		Entries []struct{ LogicalSHA256, DrivenSHA256 string }
	}
	if err := json.Unmarshal(data, &snapshot); err != nil {
		t.Fatal(err)
	}
	for _, entry := range snapshot.Entries {
		if len(entry.LogicalSHA256) != 64 || len(entry.DrivenSHA256) != 64 {
			t.Fatal("missing evidence fingerprint")
		}
	}
}
