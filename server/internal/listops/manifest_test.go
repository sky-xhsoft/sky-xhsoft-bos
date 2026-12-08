package listops_test

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"xh-sky/server/internal/listops"
	"xh-sky/server/internal/testutil"
)

func TestEntryManifestMatchesDriven(t *testing.T) {
	snapshot, registry := testutil.InstalledMetadata(t)
	entries := listops.Entries()
	if len(entries) != 11 {
		t.Fatal("eleven entries must stay mapped")
	}
	published := 0
	for _, entry := range entries {
		if entry.Name == "re_report" && (entry.Owner != "E" || entry.Published) {
			t.Fatal("RE_REPORT must remain owned by E")
		}
		if !entry.Published {
			continue
		}
		published++
		tid, _ := strconv.ParseInt(entry.MetadataID, 10, 64)
		if tid < 150000 || tid > 159999 || registry.TableName(tid) != entry.Name {
			t.Fatal("invalid A metadata allocation", entry.Name, tid)
		}
		for _, source := range entry.Fields {
			found := false
			for _, field := range snapshot["sys_column"] {
				if int64(field["sys_table_id"].(float64)) != tid || field["dbname"] != source.Name {
					continue
				}
				found = true
				if field["mask"] != source.Mask || field["xhsky_source"].(map[string]any)["original_id"] != source.SourceID {
					t.Fatal("lost source MASK or original ID", entry.Name, source.Name)
				}
			}
			if !found {
				t.Fatal("missing source field", entry.Name, source.Name)
			}
		}
		for _, table := range snapshot["sys_table"] {
			if int64(table["id"].(float64)) != tid {
				continue
			}
			encoded, _ := json.Marshal(table["xhsky_layouts"])
			var layouts []struct {
				Conditions []struct{ C string }
			}
			if err := json.Unmarshal(encoded, &layouts); err != nil {
				t.Fatal(err)
			}
			if len(layouts) != 1 || len(layouts[0].Conditions) != len(entry.Conditions) {
				t.Fatal("query condition count changed", entry.Name)
			}
			for i, name := range entry.Conditions {
				if layouts[0].Conditions[i].C != strings.ToUpper(entry.Name)+"."+name {
					t.Fatal("query condition order changed", entry.Name)
				}
			}
		}
	}
	if published != 4 {
		t.Fatal("current A manifest must publish four maintenance entries")
	}
}
