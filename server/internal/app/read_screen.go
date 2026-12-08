package app

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"xh-sky/server/internal/security"
)

type listScreenQuery struct {
	Filter    map[string]any `json:"filter"`
	Sort      string         `json:"sort"`
	Direction string         `json:"direction"`
	Size      int            `json:"page_size"`
	Layout    int64          `json:"layout"`
}

// First-page defaults are the same personal QLC, presentation page size and orders
// that the list previously applied after GET /meta. Explicit initial filters win.
func initialListRequest(r *http.Request, m *Model) (*http.Request, *listScreenQuery, error) {
	q := r.URL.Query()
	compact := q.Get("compact") == "1"
	size := 20
	if compact {
		size = 10
	}
	if configured := number(m.Display.List["pagesize"]); configured != 0 {
		size = int(configured)
	}
	size = max(1, min(100, size))
	state := &listScreenQuery{Filter: map[string]any{}, Direction: "asc", Size: size, Layout: m.DefaultLayout}
	if raw := q.Get("initial_layout"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			return nil, nil, fail(422, "受管视图 ID 无效")
		}
		state.Layout = id
	}
	var layout *Layout
	for i := range m.Layouts {
		if layout == nil || m.Layouts[i].ID == state.Layout {
			layout = &m.Layouts[i]
		}
		if m.Layouts[i].ID == state.Layout {
			break
		}
	}
	if q.Get("initial_layout") != "" && (layout == nil || layout.ID != state.Layout) {
		return nil, nil, fail(404, "受管视图不可用")
	}
	keys, directions := []string{}, []string{}
	if layout != nil {
		for key, value := range layout.Defaults {
			state.Filter[key] = value
		}
		for _, order := range layout.Orders {
			for _, field := range m.Fields {
				if strings.ToUpper(m.Name)+"."+field.Original == order.C {
					keys = append(keys, field.Key)
					direction := "desc"
					if order.T {
						direction = "asc"
					}
					directions = append(directions, direction)
					break
				}
			}
		}
	}
	var filter map[string]any
	if raw := q.Get("filter"); raw != "" {
		if len(raw) > 12000 || json.Unmarshal([]byte(raw), &filter) != nil {
			return nil, nil, fail(400, "查询条件无效")
		}
	}
	for key, value := range filter {
		state.Filter[key] = value
	}
	state.Sort = strings.Join(keys, ",")
	if len(keys) > 0 {
		state.Direction = strings.Join(directions, ",")
	}
	raw, _ := json.Marshal(state.Filter)
	q.Set("filter", string(raw))
	q.Set("start", "0")
	q.Set("page_size", strconv.Itoa(size))
	q.Del("page")
	q.Del("sort")
	q.Del("direction")
	q.Del("tree")
	if state.Sort != "" {
		q.Set("sort", state.Sort)
		q.Set("direction", state.Direction)
	}
	scene := 4
	if compact {
		scene = 5
	}
	if treeReadable(m, scene) {
		q.Set("tree", "1")
	}
	// The UI keeps totals asynchronous so slow totals never delay usable rows.
	// Clients that want a complete rows+total response may explicitly opt in.
	if q.Get("subtotal") != "optional" {
		q.Del("subtotal")
	}
	clone := r.Clone(r.Context())
	clone.URL.RawQuery = q.Encode()
	return clone, state, nil
}

// A failed automatic total must not poison the snapshot or discard successful rows.
// The legacy explicit subtotal modes remain fail-fast. Nested transactions are savepoints.
func (a *App) isolatedSubtotal(r *http.Request, m *Model, where string, args []any) (map[string]any, error) {
	tx, err := a.db(r.Context()).Begin(r.Context())
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(r.Context())
	totals, err := a.fullRangeSubtotal(r, m, where, args)
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(r.Context()); err != nil {
		return nil, err
	}
	return totals, nil
}

// Preload before load/secureModel: even the master model may have many child
// tabs. Authorization still runs for each tab, with no per-tab metadata SQL.
func (a *App) screenSnapshot(r *http.Request) (*http.Request, error) {
	total := r.URL.Query().Get("subtotal")
	if r.URL.Query().Get("screen") != "1" && total != "optional" && total != "only" {
		return r, nil
	}
	ctx, err := security.WithReadSnapshot(r.Context(), a.db(r.Context()), current(r).ID)
	if err != nil {
		return nil, err
	}
	return r.WithContext(ctx), nil
}
