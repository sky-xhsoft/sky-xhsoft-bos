package app

// Menu visibility shared by /api/menu, navigation and favorites (P2: batched authorization).

import (
	"net/http"
	"slices"
	"strings"
	"xh-sky/server/internal/imageurl"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

func (a *App) menu(w http.ResponseWriter, r *http.Request) error {
	items, err := a.visibleMenu(r)
	if err != nil {
		return err
	}
	write(w, 200, items)
	return nil
}

func (a *App) visibleMenu(r *http.Request) ([]map[string]any, error) {
	rows, e := a.db(r.Context()).Query(r.Context(), menuSQL)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	items := []map[string]any{}
	pageURLs := map[string]meta.NavTarget{}
	legacyModules := map[string]string{}
	for rows.Next() {
		var sid, cid, accordion, order int64
		var sn, cn, table, label, alias, icon, legacy, source, rawURL string
		if e = rows.Scan(&sid, &sn, &cid, &cn, &table, &label, &accordion, &order, &alias, &icon, &legacy, &source, &rawURL); e != nil {
			return nil, e
		}
		if target, ok, err := meta.ParseNavURL(rawURL); ok && err == nil {
			pageURLs[table] = target
		}
		legacyModules[table] = legacy
		item := map[string]any{
			"subsystem_id": sid,
			"subsystem":    sn,
			"module":       sid,
			"category_id":  cid,
			"category":     cn,
			"table":        table,
			"label":        label,
			"aliasname":    alias,
			"icon":         imageurl.Safe(icon),
			"accordion_id": accordion,
			"order":        order,
		}
		// Controlled virtual forms (F5-07): the client picks its adapter by source key.
		if source != "" {
			item["source_key"] = source
		}
		items = append(items, item)
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	rows.Close()
	var subsystems string
	if subsystems, e = a.userSubsystems(r); e != nil {
		return nil, e
	}
	allowedSubsystem := map[string]bool{}
	for _, name := range strings.Split(subsystems, ",") {
		name = strings.TrimSpace(name)
		if name == "后台管理" {
			name = "系统管理"
		}
		allowedSubsystem[name] = true
	}
	// Authorize table entries in one batch.
	tables := []string{}
	for _, item := range items {
		tables = append(tables, item["table"].(string))
	}
	queryable, e := (security.Service{DB: a.db(r.Context())}).QueryableTables(r.Context(),
		security.Subject{UserID: current(r).ID}, tables)
	if e != nil {
		return nil, e
	}
	visible := []map[string]any{}
	for _, item := range items {
		table := item["table"].(string)
		// Users with the former System Management entry can reach the same
		// authorized maintenance forms under Report Analysis after consolidation.
		movedReportForm := legacyModules[table] != "" && allowedSubsystem[legacyModules[table]]
		if subsystems != "" && !allowedSubsystem[item["subsystem"].(string)] && !movedReportForm {
			continue
		}
		if queryable[table] {
			if t, ok := pageURLs[table]; ok {
				if _, err := a.formURLTarget(r, t); err != nil {
					if managedDenied(err) {
						continue
					}
					return nil, err
				}
			}
			visible = append(visible, item)
		}
	}
	configured, err := a.reportMenu(r)
	if err != nil {
		return nil, err
	}
	visible = append(visible, configured...)
	actions, err := a.portalMenuActions(r, visible)
	if err != nil {
		return nil, err
	}
	visible = append(visible, actions...)
	placements, err := a.managedPlacements(r, false)
	if err != nil {
		return nil, err
	}
	if len(placements) > 0 {
		rows, err := a.db(r.Context()).Query(r.Context(), `select id,coalesce(orderno,2147483647) from xhsky_meta_runtime.sys_tablecategory`)
		if err != nil {
			return nil, err
		}
		categoryOrder := map[int64][2]int64{}
		for rows.Next() {
			var id, order int64
			if err = rows.Scan(&id, &order); err != nil {
				rows.Close()
				return nil, err
			}
			categoryOrder[id] = [2]int64{order, id}
		}
		rows.Close()
		if err = rows.Err(); err != nil {
			return nil, err
		}
		for _, p := range placements {
			visible = placeMenuItem(visible, p.menuItem(), categoryOrder)
		}
	}
	return visible, nil
}

// placeMenuItem puts a directory placement with its subsystem, before the first
// entry of a later category, so a category of placements only keeps its own order.
func placeMenuItem(items []map[string]any, item map[string]any, order map[int64][2]int64) []map[string]any {
	key := order[number(item["category_id"])]
	at := -1
	for i, existing := range items {
		if existing["module"] != item["module"] {
			continue
		}
		other := order[number(existing["category_id"])]
		if other[0] > key[0] || other[0] == key[0] && other[1] > key[1] {
			return slices.Insert(items, i, item)
		}
		at = i + 1
	}
	if at < 0 {
		return append(items, item)
	}
	return slices.Insert(items, at, item)
}
