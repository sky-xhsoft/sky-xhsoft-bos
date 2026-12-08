package app

import (
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/report"
	"xh-sky/server/internal/security"
)

// Register BA configuration and execution. Navigation retains its catalog policy below.
func (a *App) registerReportSubsystem() {
	a.registerBAReports()
}

// Real tables and configured reports retain their own B authorization.
func (a *App) allowMenu(r *http.Request, table string) error {
	if strings.HasPrefix(table, "ba_report_") {
		return a.reportAllowMenu(r, table)
	}
	return a.allow(r, table, "Q")
}

type reportNavigation struct {
	id, directory, catalog, directoryCategory                               int64
	name, label, order, category, use, master, categoryMode, directoryLabel string
}

func (a *App) reportNavigationSource(r *http.Request, reportID int64) (n reportNavigation, err error) {
	db := a.db(r.Context())
	var active bool
	err = db.QueryRow(r.Context(), `select m.id,m.name,n.directory_id,n.catalog_id,n.label_key,n.sort_key,n.category_label,n.template_use,coalesce(lower(t.name),''),n.category_mode,c.id,c.name,
      n.isactive='Y' and m.isactive='Y' and d.isactive='Y' and c.isactive='Y' and dm.isactive='Y'
      from xhsky_meta_runtime.sys_report_navigation n
      join xhsky_meta_runtime.sys_subsystem m on m.id=n.subsystem_id
      join xhsky_meta_runtime.sys_directory d on d.id=n.directory_id
      join xhsky_meta_runtime.sys_tablecategory c on c.id=d.sys_tablecategory_id
      join xhsky_meta_runtime.sys_subsystem dm on dm.id=c.sys_subsystem_id
      join xhsky_meta_runtime.sys_form_role f on f.sys_table_id=n.report_form_id and f.enabled and f.role_key='report.definition'
      join xhsky_meta_runtime.sys_form_role fc on fc.sys_table_id=n.category_form_id and fc.enabled and fc.role_key='report.category'
      left join xhsky_meta_runtime.sys_table t on t.id=d.sys_table_id and t.sys_directory_id=d.id
      where n.source_key='report.catalog'`).Scan(&n.id, &n.name, &n.directory, &n.catalog, &n.label, &n.order, &n.category, &n.use, &n.master, &n.categoryMode, &n.directoryCategory, &n.directoryLabel, &active)
	if err == pgx.ErrNoRows {
		return n, fail(403, "报表导航未启用")
	}
	if err != nil {
		return n, err
	}
	svc := security.Service{DB: db}
	subject := security.Subject{UserID: current(r).ID}
	if err = svc.AuthorizeCatalog(r.Context(), subject, n.catalog, report.CatalogPermission); err != nil {
		return n, err
	}
	if active && n.directory != n.catalog {
		subject, err = security.LoadSubject(r.Context(), db, subject.UserID)
		if err != nil {
			return n, err
		}
		visible, err := svc.NavigationDirectoryVisible(r.Context(), subject, n.directory, n.master)
		if err != nil {
			return n, err
		}
		active = visible
	}
	subsystems, err := a.userSubsystems(r)
	if err != nil {
		return n, err
	}
	if active && (subsystems == "" || containsSubsystem(subsystems, n.name)) {
		return n, nil
	}
	if reportID > 0 {
		for _, home := range []bool{false, true} {
			origins, err := a.managedOrigins(r, home, reportID)
			if err != nil {
				return n, err
			}
			if len(origins) > 0 {
				return n, nil
			}
		}
	}
	return n, fail(403, "没有可用的报表导航入口")
}
