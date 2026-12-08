package system

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"xh-sky/server/internal/meta"
)

// ImportRow is local, operator-supplied evidence. The planner never reads a legacy database.
// Values remain unchanged in the report, including original IDs, dates and enum values.
type ImportRow struct {
	Table  string            `json:"table"`
	ID     string            `json:"id"`
	Values map[string]string `json:"values"`
}

type ImportIssue struct {
	Row   int    `json:"row"`
	Field string `json:"field"`
	Code  string `json:"code"`
}

type ImportReport struct {
	Rows     []ImportRow   `json:"rows"`
	Issues   []ImportIssue `json:"issues"`
	Timezone string        `json:"timezone"`
	Ready    bool          `json:"ready"`
}

var varcharLength = regexp.MustCompile(`(?i)^(?:var)?char2?\((\d+)\)$`)

// PlanImport produces a dry-run report. C06's full Quartz parser and a reviewed handler
// mapping are required before a report can authorize runtime import; no weak cron parser
// is passed off as Quartz compatibility. Queues always require an explicit disabled value.
// Option values are checked against the published runtime options in db.
func PlanImport(ctx context.Context, db meta.Querier, rows []ImportRow, timezone string) (ImportReport, error) {
	m, err := MetadataEvidence()
	if err != nil {
		return ImportReport{}, err
	}
	// Copy through JSON-independent scalar maps; callers cannot mutate the returned evidence.
	report := ImportReport{Timezone: timezone, Ready: true, Rows: []ImportRow{}, Issues: []ImportIssue{}}
	tables := map[string]TableEvidence{}
	for _, table := range m.Tables {
		tables[table.Name] = table
	}
	_, zoneError := time.LoadLocation(timezone)
	seenID, seenName := map[string]bool{}, map[string]bool{}
	for i, row := range rows {
		copyRow := ImportRow{Table: row.Table, ID: row.ID, Values: map[string]string{}}
		for k, v := range row.Values {
			copyRow.Values[k] = v
		}
		report.Rows = append(report.Rows, copyRow)
		add := func(field, code string) {
			report.Issues = append(report.Issues, ImportIssue{Row: i + 1, Field: field, Code: code})
			report.Ready = false
		}
		table, ok := tables[row.Table]
		if !ok {
			add("table", "unpublished_table")
			continue
		}
		id, parseErr := strconv.ParseInt(row.ID, 10, 64)
		if parseErr != nil || id <= 0 {
			add("id", "invalid_source_id")
		}
		key := row.Table + ":" + row.ID
		if seenID[key] {
			add("id", "duplicate_source_id")
		}
		seenID[key] = true
		if name := row.Values["name"]; name != "" {
			key = row.Table + ":" + row.Values["sys_client_id"] + ":" + strings.ToUpper(name)
			if seenName[key] {
				add("name", "duplicate_name")
			}
			seenName[key] = true
		}
		fields := map[string]FieldEvidence{}
		for _, field := range table.Fields {
			if field.Source.Physical {
				fields[field.Source.Key] = field
			}
		}
		// Ordered traversal makes the report stable across Go map iteration orders.
		for _, field := range table.Fields {
			key := field.Source.Key
			value, present := row.Values[key]
			if !present || value == "" || !field.Source.Physical {
				continue
			}
			if field.OptionGroup > 0 {
				valid, err := publishedOption(ctx, db, field.OptionGroup, value)
				if err != nil {
					return ImportReport{}, err
				}
				if !valid {
					add(key, "unknown_enum")
				}
			}
			if match := varcharLength.FindStringSubmatch(field.Type); match != nil {
				limit, _ := strconv.Atoi(match[1])
				if utf8.RuneCountInString(value) > limit {
					add(key, "character_length_overflow")
				} else if len(value) > limit {
					add(key, "byte_length_requires_review")
				}
			}
			if strings.HasPrefix(strings.ToUpper(field.Type), "DATE") {
				if zoneError != nil || timezone == "" {
					add(key, "source_timezone_required")
				}
				layout := "2006-01-02 15:04:05"
				if strings.EqualFold(field.Type, "DATENUMBER") {
					layout = "20060102"
				}
				if _, err := time.Parse(layout, value); err != nil {
					add(key, "invalid_source_date")
				}
			}
		}
		if row.Table == "sys_trigger" {
			add("cron", "quartz_validation_required")
			if timezone == "" || zoneError != nil {
				add("timezone", "source_timezone_required")
			}
		}
		if row.Table == "sys_processqueue" && row.Values["enabled"] != "false" {
			add("enabled", "import_must_disable_queue")
		}
		if row.Table == "sys_process" {
			add("handler_key", "reviewed_handler_mapping_required")
		}
		// Only published physical legacy columns and the explicit queue switch are accepted.
		for _, key := range sortedKeys(row.Values) {
			if _, exists := fields[key]; !exists && !(row.Table == "sys_processqueue" && key == "enabled") {
				add(key, "unpublished_field")
			}
		}
	}
	return report, nil
}

func sortedKeys(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func (r ImportReport) RequireReady() error {
	if !r.Ready {
		return fmt.Errorf("migration quarantined: %d issues require review", len(r.Issues))
	}
	return nil
}
