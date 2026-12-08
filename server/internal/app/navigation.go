package app

import (
	"net/http"
	"strings"

	"xh-sky/server/internal/imageurl"
	"xh-sky/server/internal/portal"
)

func (a *App) catalogNavigation(w http.ResponseWriter, r *http.Request) error {
	items, err := a.visibleMenu(r)
	if err != nil {
		return err
	}
	modulesUsed, categories := map[int64]bool{}, map[int64]bool{}
	fallback := map[int64]navigationTarget{}
	fallbackMenu := map[int64]string{}
	for _, item := range items {
		if _, taken := fallback[number(item["module"])]; item["menu_home"] == true && !taken {
			fallback[number(item["module"])] = item["target"].(navigationTarget)
			fallbackMenu[number(item["module"])] = str(item["table"])
		}
		modulesUsed[item["module"].(int64)] = true
		categories[item["category_id"].(int64)] = true
	}
	accordions, err := a.portalAccordionNavigation(r, categories)
	if err != nil {
		return err
	}
	var reportModule int64
	if err = a.db(r.Context()).QueryRow(r.Context(), `select coalesce((select subsystem_id from xhsky_meta_runtime.sys_report_navigation where source_key='report.catalog'),0)`).Scan(&reportModule); err != nil {
		return err
	}
	for _, ac := range accordions {
		id := number(ac["module"])
		// An empty accordion alone does not make a report module available.
		if id != reportModule {
			modulesUsed[id] = true
		}
	}
	homes, err := a.managedPlacements(r, true)
	if err != nil {
		return err
	}
	targets := map[int64]navigationTarget{}
	for _, p := range homes {
		targets[p.module] = p.target()
		modulesUsed[p.module] = true
	}
	rows, err := a.db(r.Context()).Query(r.Context(), `select id,name,coalesce(pico,''),coalesce(mlink,''),coalesce(mdisp,''),coalesce(iconurl,''),coalesce(url,''),coalesce(sidebar_style,'standard')
 from xhsky_meta_runtime.sys_subsystem where isactive='Y' order by orderno nulls last,id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	modules := []map[string]any{}
	subsystems := []map[string]any{}
	for rows.Next() {
		var id int64
		var name, icon, link, display, subsystemIcon, webLink, style string
		if err = rows.Scan(&id, &name, &icon, &link, &display, &subsystemIcon, &webLink, &style); err != nil {
			return err
		}
		if !modulesUsed[id] {
			continue
		}
		icon = portal.ModuleIcon(icon)
		if link != "" && !strings.HasPrefix(link, "table:") {
			link = ""
		}
		if strings.HasPrefix(link, "table:") {
			allowed := false
			for _, item := range items {
				if item["module"] == id && item["table"] == strings.TrimPrefix(link, "table:") {
					allowed = true
				}
			}
			if !allowed {
				link = ""
			}
		}
		module := map[string]any{
			"id": id, "name": portal.ModuleCaption(name, display), "config_name": name,
			"display": display, "sidebar_style": style, "icon": icon, "link": link,
			"url": safeWebLink(webLink),
		}
		if target, ok := targets[id]; ok {
			module["home_target"] = target
		} else if target, ok := fallback[id]; ok && link == "" {
			// The menu entry the home opens, so the shell can highlight it.
			module["home_target"], module["home_menu"] = target, fallbackMenu[id]
		}
		modules = append(modules, module)
		subsystems = append(subsystems, map[string]any{"id": id, "name": name, "module": id, "icon": imageurl.Safe(subsystemIcon)})
	}

	if err = rows.Err(); err != nil {
		return err
	}
	response := map[string]any{"modules": modules, "accordions": accordions, "subsystems": subsystems}
	// The work home (X3) is the navigation address of portal.home_target.
	home, err := a.workHomeTarget(r)
	if err != nil {
		return err
	}
	if home != nil {
		response["home"] = home
	}
	write(w, 200, response)
	return nil
}

// safeWebLink keeps the subsystem's 网页链接 only when it is a plain http(s) address; anything
// else (javascript:, relative paths) is dropped so the page never opens an unsafe target.
func safeWebLink(raw string) string {
	value := strings.TrimSpace(raw)
	if strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "https://") {
		return value
	}
	return ""
}
