package app

import (
	"encoding/json"
	"net/http"
	"strings"
)

// bigTableMessage stands in for the original @specify-filter-for-big-table@ (its text is
// not in the collected resources).
const bigTableMessage = "该表数据量大，请先输入查询条件再查找"

// bigTableWithoutFilter reports a list request on an ISBIG table with no condition: no
// filter value, no quick search and no parent (the original also allows fixedcolumns).
func (a *App) bigTableWithoutFilter(r *http.Request, m *Model) (bool, error) {
	q := r.URL.Query()
	if q.Get("parent_table") != "" || q.Get("id") != "" {
		return false, nil
	}
	var big string
	if err := a.db(r.Context()).QueryRow(r.Context(), "select coalesce(isbig,'N') from xhsky_meta_runtime.sys_table where id=$1", m.ID).
		Scan(&big); err != nil {
		return false, err
	}
	if big != "Y" {
		return false, nil
	}
	// A lookup can constrain the query with values from the source record.
	if q.Get("source_field") != "" {
		var record map[string]any
		if json.Unmarshal([]byte(q.Get("record")), &record) == nil {
			for _, v := range record {
				if !emptyCondition(v) {
					return false, nil
				}
			}
		}
	}
	raw := strings.TrimSpace(q.Get("filter"))
	if raw == "" || raw == "{}" {
		return true, nil
	}
	var filter map[string]any
	if json.Unmarshal([]byte(raw), &filter) != nil {
		return false, nil // malformed filters are reported by the query itself
	}
	for _, v := range filter {
		if !emptyCondition(v) {
			return false, nil
		}
	}
	return true, nil
}

func emptyCondition(v any) bool {
	switch x := v.(type) {
	case nil, bool:
		return true
	case string:
		return strings.TrimSpace(x) == ""
	case map[string]any:
		for _, inner := range x {
			if !emptyCondition(inner) {
				return false
			}
		}
		return true
	case []any:
		return len(x) == 0
	}
	return false
}
