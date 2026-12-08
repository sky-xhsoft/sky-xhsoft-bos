// Package c owns system settings metadata and the shared jobs integration contract.
package system

import (
	_ "embed"
	"encoding/json"
	"slices"
	"xh-sky/server/internal/meta"
)

//go:embed manifest.json
var manifestJSON []byte

type Manifest struct {
	Actions      []LegacyAction   `json:"actions"`
	Phase        string           `json:"phase"`
	Tables       []TableEvidence  `json:"tables"`
	OptionGroups map[string]int64 `json:"option_groups"`
}

type TableEvidence struct {
	FormRole      string           `json:"form_role"`
	ID            int64            `json:"id"`
	Name          string           `json:"name"`
	LegacyMask    string           `json:"legacy_mask"`
	DirectoryID   string           `json:"directory_id"`
	PhysicalTable string           `json:"physical_table"`
	FixedFilter   string           `json:"fixed_filter"`
	Fields        []FieldEvidence  `json:"fields"`
	Tabs          []TabEvidence    `json:"tabs"`
	ArchivedViews []map[string]any `json:"archived_layouts"`
}

type FieldEvidence struct {
	OptionGroup int64  `json:"sys_limitvalue_group_id"`
	ID          int64  `json:"id"`
	Name        string `json:"dbname"`
	Type        string `json:"coltype"`
	Nullable    string `json:"nullable"`
	Mask        string `json:"mask"`
	Modifiable  string `json:"modifiable"`
	Source      struct {
		Key      string `json:"key"`
		Physical bool   `json:"physical"`
	} `json:"xhsky_source"`
}

type TabEvidence struct {
	Table      string `json:"table"`
	ForeignKey string `json:"foreign_key"`
	SourceID   int64  `json:"source_id"`
}

// MetadataEvidence returns an independent snapshot, including capabilities still gated in C01/C02.
func MetadataEvidence() (Manifest, error) {
	var m Manifest
	err := json.Unmarshal(manifestJSON, &m)
	if err == nil {
		m.Tables = slices.DeleteFunc(m.Tables, func(table TableEvidence) bool { return meta.RetiredTable(table.ID, table.Name) })
		for i := range m.Tables {
			m.Tables[i].Tabs = slices.DeleteFunc(m.Tables[i].Tabs, func(tab TabEvidence) bool { return meta.RetiredTable(0, tab.Table) })
		}
	}
	return m, err
}

// LegacyAction identifies evidence only. The C01/C02 UI publishes no executable action.
type LegacyAction struct {
	ID    int64  `json:"legacy_id"`
	Kind  string `json:"kind"`
	Table string `json:"table"`
	Key   string `json:"key"`
}
