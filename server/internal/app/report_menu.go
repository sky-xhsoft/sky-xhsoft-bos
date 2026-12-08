package app

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"xh-sky/server/internal/meta"
)

func (a *App) reportMenu(r *http.Request) ([]map[string]any, error) {
	out := []map[string]any{}
	nav, err := a.reportNavigationSource(r, 0)
	if err != nil {
		if managedDenied(err) {
			return out, nil
		}
		return out, err
	}
	m, err := a.reportModel(r, reportTemplate, "Q")
	if err != nil {
		return out, nil
	}
	for _, key := range []string{nav.label, nav.order, "isactive", "sys_table_id", "re_cxtab_category_id", "ispublic"} {
		if f := m.field(key); f == nil || f.Expr == "" {
			return out, nil
		}
	}
	where, args, err := a.scope(r, reportTemplate, "Q", 0)
	if err != nil {
		return out, err
	}
	rows, err := a.db(r.Context()).Query(r.Context(), "select id,coalesce("+meta.Quote(nav.label)+",''),re_cxtab_category_id,(select lower(t.name) from xhsky_meta_runtime.sys_table t where t.id=re_v_cxtab.sys_table_id and t.isactive='Y') from xhsky_meta_runtime.re_v_cxtab"+
		" where isactive='Y' and reporttype=$"+fmt.Sprint(len(args)+1)+" and ("+where+") order by "+meta.Quote(nav.order)+" nulls last,id", append(args, nav.use)...)
	if err != nil {
		return out, err
	}
	type item struct {
		id, category int64
		name         string
		source       *string
	}
	items := []item{}
	for rows.Next() {
		var v item
		if err = rows.Scan(&v.id, &v.name, &v.category, &v.source); err != nil {
			rows.Close()
			return out, err
		}
		items = append(items, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	for _, v := range items {
		if v.source == nil {
			continue
		}
		if err := a.allow(r, *v.source, "Q"); err != nil {
			if managedDenied(err) {
				continue
			}
			return out, err
		}
		categoryID := int64(1700000000) + v.category
		category := nav.category
		if nav.categoryMode == "directory" {
			categoryID = nav.directoryCategory
			category = nav.directoryLabel
		} else {
			if cm, e := a.reportModel(r, reportCategory, "Q"); e == nil {
				if f := cm.field("name"); f != nil && f.Expr != "" && a.authorizeRecord(r, reportCategory, "Q", v.category) == nil {
					if err = a.db(r.Context()).QueryRow(r.Context(), "select name from xhsky_meta_runtime.re_v_cxtab_category where id=$1", v.category).
						Scan(&category); err != nil {
						return out, err
					}
				}
			}
		}
		out = append(out, map[string]any{"subsystem_id": nav.id, "subsystem": nav.name, "module": nav.id,
			"category_id": categoryID,
			"category":    category,
			"table": "ba_report_" + strconv.FormatInt(v.id,
				10),
			"target": reportTarget(v.id, false),
			"label":  v.name,
			"order":  len(out) + 1})
	}
	return out, nil
}
func (a *App) reportAllowMenu(r *http.Request, table string) error {
	id, err := rowID(strings.TrimPrefix(table, "ba_report_"))
	if err != nil {
		return err
	}
	nav, err := a.reportNavigationSource(r, id)
	if err != nil {
		return err
	}
	if _, err = a.reportModel(r, reportTemplate, "Q"); err != nil {
		return err
	}
	if err = a.authorizeRecord(r, reportTemplate, "Q", id); err != nil {
		return err
	}
	var source string
	err = a.db(r.Context()).QueryRow(r.Context(), `select coalesce((select lower(t.name) from xhsky_meta_runtime.re_v_cxtab x join xhsky_meta_runtime.sys_table t on t.id=x.sys_table_id and t.isactive='Y' where x.id=$1 and x.isactive='Y' and x.reporttype=$2),'')`, id, nav.use).Scan(&source)
	if err != nil {
		return err
	}
	if source == "" {
		return fail(403, "报表模板不可用")
	}
	return a.allow(r, source, "Q")
}
