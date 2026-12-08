// Package migrations exposes the metadata registration policy maintained alongside the SQL migrations.
package migrations

import (
	_ "embed"
	"encoding/json"
	"slices"
	"strings"
)

//go:embed metadata_policy.json
var manifest []byte

type legacyField struct {
	ID      int64
	Virtual bool
}

var policy struct {
	Tables    []string
	Sensitive []string
	Existing  map[string]map[string]legacyField
}

func init() {
	if err := json.Unmarshal(manifest, &policy); err != nil {
		panic(err)
	}
}

func ForbiddenTable(name string) bool {
	return slices.Contains(policy.Tables, strings.ToLower(name))
}

func SensitiveColumn(name string) bool {
	return slices.Contains(policy.Sensitive, strings.ToLower(name))
}

func ExistingSensitiveColumn(table, name string, id int64) bool {
	return id > 0 && policy.Existing[strings.ToLower(table)][strings.ToLower(name)].ID == id
}

// LegacyVirtualColumn identifies preserved credential definitions absent from their view.
func LegacyVirtualColumn(table, name string, id int64) bool {
	field := policy.Existing[strings.ToLower(table)][strings.ToLower(name)]
	return field.ID == id && field.Virtual
}
