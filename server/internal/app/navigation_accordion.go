package app

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

type portalActionPlacement struct{ id, table, category, subsystem, accordion, priority int64 }

func (a *App) portalMenuActions(r *http.Request, items []map[string]any) ([]map[string]any, error) {
	rows, err := a.db(r.Context()).Query(r.Context(), `select id,coalesce(sys_table_id,0),coalesce(sys_tablecategory_id,0),
 coalesce(sys_subsystem_id,0),coalesce(sys_accordion_id,0),coalesce(priority,0) from xhsky_meta_runtime.sys_action
 where isactive='Y' and displaytype='accord' order by priority nulls last,id`)
	if err != nil {
		return nil, err
	}
	placements := []portalActionPlacement{}
	for rows.Next() {
		var p portalActionPlacement
		if err = rows.Scan(&p.id, &p.table, &p.category, &p.subsystem, &p.accordion, &p.priority); err != nil {
			rows.Close()
			return nil, err
		}
		placements = append(placements, p)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return nil, err
	}
	result := []map[string]any{}
	cache := map[string][]catalog.Action{}
	for _, p := range placements {
		for _, item := range items {
			table := str(item["table"])
			if !meta.HasTable(table) {
				continue
			}
			if p.table != 0 && meta.TableName(p.table) != table {
				continue
			}
			if p.table == 0 && p.category != 0 && p.category != number(item["category_id"]) {
				continue
			}
			if p.table == 0 && p.category == 0 && p.subsystem != number(item["subsystem_id"]) {
				continue
			}
			actions, loaded := cache[table]
			if !loaded {
				actions, err = catalog.AvailableActions(r.Context(), a.db(r.Context()), current(r).ID, table)
				if err != nil {
					continue
				}
				cache[table] = actions
			}
			found := false
			for _, action := range actions {
				if action.ID != p.id {
					continue
				}
				scope, e := security.ParseScope(action.Filter)
				if e != nil || scope.Kind != "true" {
					continue
				}
				if strings.HasPrefix(action.Content, "table:") && a.allowMenu(r, strings.TrimPrefix(action.Content, "table:")) != nil {
					continue
				}
				entry := map[string]any{}
				for k, v := range item {
					entry[k] = v
				}
				entry["table"] = fmt.Sprintf("f_action_%d", p.id)
				entry["label"] = action.Label
				entry["aliasname"] = ""
				entry["icon"] = action.Icon
				entry["order"] = p.priority
				entry["accordion_id"] = p.accordion
				entry["action"] = action
				entry["action_table"] = table
				result = append(result, entry)
				found = true
				break
			}
			// Category actions use the first authorized published table as context.
			if found {
				break
			}
		}
	}
	return result, nil
}

func (a *App) portalAccordionNavigation(r *http.Request, categories map[int64]bool) ([]map[string]any, error) {
	rows, err := a.db(r.Context()).Query(r.Context(), `select ac.id,ac.name,ac.sys_tablecategory_id,coalesce(ac.orderno,''),
 s.id,s.name,c.name from xhsky_meta_runtime.sys_accordion ac
 join xhsky_meta_runtime.sys_tablecategory c on c.id=ac.sys_tablecategory_id join xhsky_meta_runtime.sys_subsystem s on s.id=c.sys_subsystem_id

 where ac.isactive='Y' and c.isactive='Y' and s.isactive='Y' order by ac.orderno nulls last,ac.id`)
	if err != nil {
		return nil, err
	}
	all := []map[string]any{}
	for rows.Next() {
		var id, cat, sub int64
		var name, raw, subName, category string
		if err = rows.Scan(&id, &name, &cat, &raw, &sub, &subName, &category); err != nil {
			rows.Close()
			return nil, err
		}
		order, _ := strconv.ParseInt(raw, 10, 64)
		all = append(all, map[string]any{"id": id, "name": name, "category_id": cat, "order": order,
			"subsystem_id": sub, "subsystem": subName, "module": sub, "category": category})
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return nil, err
	}
	var enabled string
	if enabled, err = a.userSubsystems(r); err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, ac := range all {
		if enabled != "" && !containsSubsystem(enabled, str(ac["subsystem"])) {
			continue
		}
		if categories[number(ac["category_id"])] || a.authorizeRecord(r, "sys_accordion", "Q", number(ac["id"])) == nil {
			out = append(out, ac)
		}
	}
	return out, nil
}

func containsSubsystem(raw, name string) bool {
	for _, n := range strings.Split(raw, ",") {
		if strings.TrimSpace(n) == name || (name == "系统管理" && strings.TrimSpace(n) == "后台管理") {
			return true
		}
	}
	return false
}
