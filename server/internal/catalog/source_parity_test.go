package catalog_test

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"xh-sky/server/internal/testutil"
)

// This frozen fixture was captured directly from the eleven logical cards. The
// generator intentionally does not rewrite it. The rename inventory provides the
// expected installed column names and identifies source references to retired fields.
func TestAll207SourceFields(t *testing.T) {
	snapshot, _ := testutil.InstalledMetadata(t)
	file, err := os.Open("testdata/source-fields.tsv")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	reader := csv.NewReader(file)
	reader.Comma = '\t'
	rows, err := reader.ReadAll()
	if err != nil || len(rows) != 208 {
		t.Fatal("invalid frozen source fixture", err)
	}
	raw, err := os.ReadFile("../testfixtures/testdata/rename_map.json")
	if err != nil {
		t.Fatal(err)
	}
	var plan struct {
		Fields map[string][]struct {
			ID  int
			Old string
			New string
		} `json:"field_inventory"`
		Dangling []struct {
			Dataset string
			Schema  string
			ID      int
			Ref     int `json:"ref_column_id"`
		}
	}
	if err := json.Unmarshal(raw, &plan); err != nil {
		t.Fatal(err)
	}
	names := map[string]string{}
	for _, fields := range plan.Fields {
		for _, field := range fields {
			if field.Old != field.New {
				names[fmt.Sprint(field.ID)] = field.New
			}
		}
	}
	dangling := map[string]string{}
	for _, ref := range plan.Dangling {
		if ref.Dataset == "installed" && ref.Schema == "public" {
			dangling[fmt.Sprint(ref.ID)] = fmt.Sprint(ref.Ref)
		}
	}
	fields := map[string]map[string]any{}
	for _, field := range snapshot["sys_column"] {
		fields[fmt.Sprint(field["id"])] = field
	}
	text := func(value any) string {
		if value == nil {
			return ""
		}
		return fmt.Sprint(value)
	}
	for _, row := range rows[1:] {
		field := fields[row[1]]
		tableID := row[0]
		if tableID == "22887" {
			switch row[1] {
			case "138037", "138039", "138040":
				tableID = "14443"
			default:
				if field != nil {
					t.Fatal("retired system module field still seeded", row[1])
				}
				continue
			}
		}
		if field == nil {
			t.Fatal("missing source field", row[1])
		}
		if name := names[row[1]]; name != "" {
			row[2] = name
		}
		switch strings.ToUpper(row[10]) {
		case "$AD_CLIENT_ID$":
			row[10] = "$sys_client_id$"
		case "$AD_ORG_ID$":
			row[10] = "$SYS_ORG_ID$"
		}
		if row[1] == "868" {
			// Migration 1026 lets a managed directory exist without a legacy URL.
			row[5] = "Y"
		}
		if row[1] == "1305" {
			// Organization migration 1009 makes the users' organization field editable and required.
			row[5], row[6], row[7] = "N", "1111111111", "Y"
		}
		for index, key := range map[int]string{
			1: "id", 2: "dbname", 3: "description", 5: "nullable",
			6: "mask", 7: "modifiable", 10: "defaultvalue", 11: "isactive",
		} {
			if got := text(field[key]); got != row[index] {
				t.Errorf("source field %s %s: want %q got %q", row[1], key, row[index], got)
			}
		}
		if got := text(field["sys_table_id"]); got != tableID {
			t.Errorf("source field %s has table %s, want %s", row[1], got, tableID)
		}
		source := field["xhsky_source"].(map[string]any)
		if text(source["original_type"]) != row[4] || text(field["coltype"]) != strings.Split(row[4], "//")[0] {
			t.Error("source type changed", row[1])
		}
		if text(source["legacy_option_group"]) != row[9] {
			t.Error("source option mapping lost", row[1])
		}
		ref := strings.Split(row[8], "/")
		refColumn := ref[len(ref)-1]
		if dangling[row[1]] == refColumn && refColumn != "" {
			refColumn = ""
		}
		if row[1] == "1305" {
			ref[0], refColumn = "187912", "187913"
		}
		if text(source["reference_table"]) != ref[0] || text(field["ref_column_id"]) != refColumn {
			t.Error("source reference changed", row[1])
		}
	}
}
