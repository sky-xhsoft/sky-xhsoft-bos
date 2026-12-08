// Package b owns the system metadata catalog and the staged security contract.
package catalog

import (
	_ "embed"
	"encoding/json"
	"strings"
	"xh-sky/server/migrations"
)

//go:embed catalog.json
var catalogJSON []byte

type Callback struct {
	Event      string `json:"event"`
	Enabled    string `json:"enabled"`
	Configured string `json:"configured"`
	Source     string `json:"source"`
	Effective  string `json:"effective"`
	Status     string `json:"status"`
}

type Entry struct {
	ID            int64      `json:"id"`
	Table         string     `json:"table"`
	Label         string     `json:"label"`
	SourceMask    string     `json:"sourceMask"`
	EffectiveMask string     `json:"effectiveMask"`
	DirectoryID   int64      `json:"directoryId"`
	Storage       string     `json:"storage"`
	LogicalFilter string     `json:"logicalFilter"`
	Status        string     `json:"status"`
	FieldCount    int        `json:"fieldCount"`
	Conditions    []string   `json:"conditions"`
	Callbacks     []Callback `json:"callbacks"`
}

type Command struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Label  string `json:"label"`
	Status string `json:"status"`
}

var catalog struct {
	Entries  []Entry   `json:"entries"`
	Commands []Command `json:"commands"`
}

func init() {
	if err := json.Unmarshal(catalogJSON, &catalog); err != nil {
		panic(err)
	}
}

// Lookup returns an independent descriptor. Mutable runtime grants never live here.
func Lookup(table string) (Entry, bool) {
	for _, entry := range catalog.Entries {
		if entry.Table == table {
			entry.EffectiveMask = entry.SourceMask
			entry.Status = "runtime-enabled"
			entry.Conditions = append([]string{}, entry.Conditions...)
			entry.Callbacks = append([]Callback{}, entry.Callbacks...)
			return entry, true
		}
	}
	return Entry{}, false
}

func Entries() []Entry {
	out := make([]Entry, 0, len(catalog.Entries))
	for _, entry := range catalog.Entries {
		copy, _ := Lookup(entry.Table)
		out = append(out, copy)
	}
	return out
}

func Commands() []Command { return append([]Command{}, catalog.Commands...) }

// CanOperate preserves source table capabilities; the database Provider applies live masks and grants.
func CanOperate(table, action string) bool {
	entry, exists := Lookup(table)
	if !exists {
		return true
	}
	return len(action) == 1 && strings.Contains(entry.SourceMask, action)
}

func CredentialField(_ string, key string) bool { return migrations.SensitiveColumn(key) }
