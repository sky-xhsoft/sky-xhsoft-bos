package app

import (
	"encoding/json"
	"sort"
	"strings"
	"unicode/utf8"
)

func trimRequest(value any, budget int) any {
	raw, _ := json.Marshal(value)
	if len(raw) <= budget {
		return value
	}
	switch value := value.(type) {
	case map[string]any:
		out := map[string]any{}
		keys := make([]string, 0, len(value))
		for key := range value {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			keyJSON, _ := json.Marshal(key)
			remaining := budget - len(keyJSON) - 8
			if remaining < 32 {
				break
			}
			out[key] = trimRequest(value[key], remaining)
			encoded, _ := json.Marshal(out[key])
			budget -= len(keyJSON) + len(encoded) + 2
			if budget < 32 {
				break
			}
		}
		return out
	case []any:
		out := []any{}
		for _, child := range value {
			if budget < 32 {
				break
			}
			child = trimRequest(child, budget-4)
			encoded, _ := json.Marshal(child)
			budget -= len(encoded) + 1
			out = append(out, child)
		}
		return out
	case string:
		// Encoded JSON strings must stay parseable, for permission filtering on read.
		if parsed := requestJSON([]byte(value)); parsed != nil {
			switch parsed.(type) {
			case map[string]any, []any:
				raw, _ := json.Marshal(trimRequest(parsed, budget/2))
				return string(raw)
			}
		}
		low, high := 0, len(value)
		for low < high {
			mid := (low + high + 1) / 2
			raw, _ := json.Marshal(value[:mid] + "…（已截断）")
			if len(raw) <= budget {
				low = mid
			} else {
				high = mid - 1
			}
		}
		for low > 0 && low < len(value) && !utf8.RuneStart(value[low]) {
			low--
		}
		return value[:low] + "…（已截断）"
	}
	return "（已截断）"
}

// Request control keys are allowed only outside direct object bodies. Unknown keys
// fail closed, including fields removed from today's metadata or another table.
var objectRequestControls = strings.Fields(`key skip_invalid background ids scope query filter sort direction parent table id
 parent_table parent_id values fields changes assignments updates rows operation_id version _version
 field column mode value formula kind expression exclude include min max`)

func filterObjectRequest(raw []byte, m, all *Model) any {
	if len(raw) == 0 {
		return nil
	}
	envelope, ok := requestJSON(raw).(map[string]any)
	if !ok {
		return nil
	}
	readable := map[string]bool{}
	for _, f := range m.Fields {
		if f.Expr != "" && readableScene(f) {
			readable[strings.ToLower(f.Key)] = true
			readable[strings.ToLower(f.Original)] = true
		}
	}
	controls := map[string]bool{}
	for _, key := range objectRequestControls {
		controls[key] = true
	}
	for _, f := range all.Fields {
		for _, key := range []string{strings.ToLower(f.Key), strings.ToLower(f.Original)} {
			if !readable[key] {
				readable[key] = false
				delete(controls, key)
			}
		}
	}
	out := map[string]any{}
	for _, key := range []string{"method", "path", "truncated"} {
		if value, ok := envelope[key]; ok {
			out[key] = value
		}
	}
	if value, ok := envelope["body"]; ok {
		direct := strings.HasPrefix(str(envelope["path"]), "/api/data/")
		out["body"] = filterRequestFields(value, readable, controls, direct)
	}
	if value, ok := envelope["query"]; ok {
		out["query"] = filterRequestFields(value, readable, controls, false)
	}
	secrets := map[string]bool{}
	for _, f := range all.Fields {
		if f.Password || strings.EqualFold(f.Obtain, "password") {
			secrets[strings.ToLower(f.Key)] = true
		}
	}
	return transformRequest(out, func(string) bool { return true }, secrets)
}

func filterRequestFields(value any, readable, controls map[string]bool, fieldsOnly bool) any {
	switch value := value.(type) {
	case map[string]any:
		// Column selectors must not reveal a hidden field's value/formula indirectly.
		for _, selector := range []string{"field", "column"} {
			if key, ok := value[selector].(string); ok && !readable[strings.ToLower(key)] {
				return map[string]any{}
			}
		}
		out := map[string]any{}
		for key, child := range value {
			lower := strings.ToLower(key)
			if lower != "_version" && !readable[lower] && (fieldsOnly || !controls[lower]) {
				continue
			}
			if credentialKey(key) {
				out[key] = "******"
				continue
			}
			if readable[lower] {
				// A readable JSON field owns its arbitrary JSON keys. Remove only known
				// inaccessible columns inside it, preserving the submitted document.
				out[key] = transformRequest(child, func(key string) bool {
					allowed, known := readable[key]
					return !known || allowed
				}, nil)
				continue
			}
			// Field values may themselves be structured JSON. Apply the same allowlist:
			// hidden/unknown column keys cannot hide inside a JSON control or filter.
			switch lower {
			case "sort":
				if text, ok := child.(string); ok && !readable[strings.ToLower(text)] {
					continue
				}
			case "fields", "columns":
				if items, ok := child.([]any); ok {
					filtered := []any{}
					for _, item := range items {
						if readable[strings.ToLower(str(item))] {
							filtered = append(filtered, item)
						}
					}
					out[key] = filtered
					continue
				}
			}
			fieldMap := lower == "rows" || lower == "values" || lower == "filter" || lower == "assignments"
			out[key] = filterRequestFields(child, readable, controls, fieldMap)
		}
		return out
	case []any:
		out := make([]any, 0, len(value))
		for _, child := range value {
			out = append(out, filterRequestFields(child, readable, controls, fieldsOnly))
		}
		return out
	case string:
		if parsed := requestJSON([]byte(value)); parsed != nil {
			switch parsed.(type) {
			case map[string]any, []any:
				raw, _ := json.Marshal(filterRequestFields(parsed, readable, controls, fieldsOnly))
				return string(raw)
			}
		}
	}
	return value
}
