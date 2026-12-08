// Package a holds list-template contracts and validation. SQL and authentication stay in the shared kernel.
package listops

import (
	_ "embed"
	"encoding/json"
)

// ManifestJSON archives all eleven entries, including deferred entries and their original field rules.
//
//go:embed manifest.json
var ManifestJSON []byte

type Entry struct {
	SourceID   string   `json:"source_id"`
	Name       string   `json:"name"`
	Label      string   `json:"label"`
	Published  bool     `json:"published"`
	Owner      string   `json:"owner"`
	MetadataID string   `json:"metadata_id"`
	Conditions []string `json:"conditions"`
	Fields     []struct {
		SourceID string `json:"source_id"`
		Name     string `json:"name"`
		Mask     string `json:"mask"`
	} `json:"fields"`
}

func Entries() []Entry {
	var entries []Entry
	if err := json.Unmarshal(ManifestJSON, &entries); err != nil {
		panic(err)
	}
	return entries
}
