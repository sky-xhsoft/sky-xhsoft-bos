package app

import (
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

// Table is the existing execution route, distinct from the directory menu key.
type navigationTarget struct {
	Kind    string         `json:"kind,omitempty"`
	PageKey string         `json:"page_key,omitempty"`
	Props   map[string]any `json:"props,omitempty"`
	Report  int64          `json:"report_id,omitempty"`
	Bound   *bool          `json:"bound_template,omitempty"`
	Table   string         `json:"table"`
	Portal  string         `json:"portal,omitempty"`
	Layout  int64          `json:"layout,omitempty"`
}

type managedPlacement struct {
	id, module, category                           int64
	moduleName, categoryName, label, master        string
	portal, report, layout                         int64
	page                                           string
	props                                          map[string]any
	bound, home, categoryEntry                     bool
	view, portalSource                             string
	dataConfig, listConfig, objectConfig, sourceID int64
}

// target is the resolved url sent to the client (I1).
func (p managedPlacement) target() navigationTarget {
	switch {
	case p.page != "":
		return navigationTarget{Kind: "page", Table: p.page, PageKey: p.page, Props: p.props}
	case p.portal > 0:
		return navigationTarget{Table: "sys_portal", Portal: strconv.FormatInt(p.portal, 10)}
	case p.report > 0:
		return reportTarget(p.report, p.bound)
	default:
		return navigationTarget{Table: p.view, Layout: p.layout}
	}
}

func reportTarget(id int64, bound bool) navigationTarget {
	return navigationTarget{Kind: "report", Table: "ba_report_" + strconv.FormatInt(id, 10), Report: id, Bound: &bound}
}

func (a *App) managedOrigins(r *http.Request, home bool, reportID int64) ([]managedPlacement, error) {
	enabled, err := a.userSubsystems(r)
	if err != nil {
		return nil, err
	}
	db := a.db(r.Context())
	subject, err := security.LoadSubject(r.Context(), db, current(r).ID)
	if err != nil {
		return nil, err
	}
	// Navigation targets are written in url (I1). A form's own permission
	// directory keeps url table:<form> and is not a menu entry.
	owners := `select d.id,s.id as module,c.id as category,s.name as module_name,c.name as category_name,
       coalesce(nullif(d.description,''),d.name,'') as label,coalesce(lower(m.name),'') as master,
       coalesce(trim(d.url),'') as url,coalesce(lower(own.name),'') as own,coalesce((to_jsonb(d)->>'nav_home')::boolean,false) as home,false as category_entry
       from xhsky_meta_runtime.sys_directory d join xhsky_meta_runtime.sys_tablecategory c on c.id=d.sys_tablecategory_id
       join xhsky_meta_runtime.sys_subsystem s on s.id=c.sys_subsystem_id
       left join xhsky_meta_runtime.sys_table m on m.id=d.sys_table_id and m.sys_directory_id=d.id
       left join xhsky_meta_runtime.sys_table own on own.id=d.sys_table_id
       where d.isactive='Y' and c.isactive='Y' and s.isactive='Y' and coalesce(trim(d.url),'')<>''
         and coalesce((to_jsonb(d)->>'sys_client_id')::bigint,0) in (0,$1)
       union all select c.id,s.id,c.id,s.name,c.name,c.name,'',trim(c.url),'',false,true
       from xhsky_meta_runtime.sys_tablecategory c join xhsky_meta_runtime.sys_subsystem s on s.id=c.sys_subsystem_id
       where c.isactive='Y' and s.isactive='Y' and coalesce(trim(c.url),'')<>''
         and coalesce((to_jsonb(c)->>'sys_client_id')::bigint,0) in (0,$1)
       order by 1`
	if home {
		owners = `select s.id,s.id as module,0::bigint as category,s.name as module_name,'' as category_name,
        s.name as label,'' as master,coalesce(trim(s.url),'') as url,'' as own,false as home,false from xhsky_meta_runtime.sys_subsystem s
        where s.isactive='Y' and coalesce(trim(s.url),'')<>'' and coalesce((to_jsonb(s)->>'sys_client_id')::bigint,0) in (0,$1) order by s.id`
	}
	rows, err := db.Query(r.Context(), owners, subject.ClientID)
	if err != nil {
		return nil, err
	}
	type origin struct {
		p        managedPlacement
		url, own string
	}
	candidates, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (origin, error) {
		var o origin
		p := &o.p
		err := row.Scan(&p.id, &p.module, &p.category, &p.moduleName, &p.categoryName, &p.label, &p.master, &o.url, &o.own, &p.home, &p.categoryEntry)
		return o, err
	})
	if err != nil {
		return nil, err
	}
	var placements []managedPlacement
	for _, o := range candidates {
		t, ok, perr := meta.ParseNavURL(o.url)
		if !ok || perr != nil || t.Kind == meta.NavTable && t.Key == o.own && t.Layout == 0 {
			continue
		}
		if reportID > 0 && (t.Kind != meta.NavReport || t.ID != reportID) {
			continue
		}
		found, err := a.resolvePlacement(r, &o.p, t)
		if err != nil {
			return nil, err
		}
		if found {
			placements = append(placements, o.p)
		}
	}

	var visible []managedPlacement
	for _, p := range placements {
		if enabled != "" && !containsSubsystem(enabled, p.moduleName) {
			continue
		}
		if !home && !p.categoryEntry {
			if shippedFavoriteDirectory(p) {
				// A new directory can be governed by its own permission matrix.
				// Until provisioned, keep the old option-menu authorization.
				var configured bool
				err = db.QueryRow(r.Context(), `select exists(select from public.b_groupperm where sys_directory_id=$1)`, p.id).Scan(&configured)
				if err != nil {
					return nil, err
				}
				if !configured {
					if err = a.allow(r, "sys_option", "Q"); managedDenied(err) {
						continue
					} else if err != nil {
						return nil, err
					}
					visible = append(visible, p)
					continue
				}
			}
			allowed, err := (security.Service{DB: db}).NavigationDirectoryVisible(r.Context(), subject, p.id, p.master)
			if err != nil {
				return nil, err
			}
			if !allowed {
				continue
			}
		}
		visible = append(visible, p)
	}
	return visible, nil
}

func (a *App) resolvePlacement(r *http.Request, p *managedPlacement, t meta.NavTarget) (bool, error) {
	db := a.db(r.Context())
	found := true
	var err error
	switch t.Kind {
	case meta.NavPage:
		p.page, p.props = t.Key, t.Props
	case meta.NavReport:
		p.report, p.bound = t.ID, t.Bound
		err = db.QueryRow(r.Context(), `select exists(select from xhsky_meta_runtime.re_v_cxtab where id=$1 and isactive='Y' and reporttype='S')`, t.ID).Scan(&found)
	case meta.NavPortal:
		p.portal = t.ID
		err = db.QueryRow(r.Context(), `select coalesce(p.dataconf_id,0),coalesce(p.listuiconf_id,0),coalesce(p.objuiconf_id,0),coalesce(src.id,0),coalesce(lower(src.name),'')
        from xhsky_meta_runtime.sys_portal p left join xhsky_meta_runtime.sys_listdataconf data on data.id=p.dataconf_id
        left join xhsky_meta_runtime.sys_table src on src.id=data.sys_table_id and src.isactive='Y'
        where p.id=$1 and p.isactive='Y'`, t.ID).Scan(&p.dataConfig, &p.listConfig, &p.objectConfig, &p.sourceID, &p.portalSource)
	case meta.NavTable:
		p.layout = t.Layout
		err = db.QueryRow(r.Context(), `select lower(v.name) from xhsky_meta_runtime.sys_table v where lower(v.name)=$1 and v.isactive='Y'`, t.Key).Scan(&p.view)
	}
	if err == pgx.ErrNoRows {
		return false, nil
	}
	return found, err
}

func (a *App) managedPlacements(r *http.Request, home bool) ([]managedPlacement, error) {
	origins, err := a.managedOrigins(r, home, 0)
	if err != nil {
		return nil, err
	}
	var visible []managedPlacement
	for _, p := range origins {
		err = a.placementAccess(r, p)
		if err != nil {
			if managedDenied(err) {
				continue
			}
			return nil, err
		}
		visible = append(visible, p)
	}
	return visible, nil
}

func (a *App) placementAccess(r *http.Request, p managedPlacement) error {
	var err error
	switch {
	case p.page != "":
		// Page parameters naming a form or a portal follow their access (H10).
		if table := str(p.props["table"]); table != "" || p.page == meta.ManagedPage {
			err = a.allow(r, table, "Q")
		}
		if portal := number(p.props["portalId"]); err == nil && portal > 0 {
			err = a.authorizeRecord(r, "sys_portal", "Q", portal)
		}
	case p.report > 0:
		_, err = a.reportSource(reportPublishedRequest(r), p.report)
	case p.portal > 0:
		err = a.managedPortalAccess(r, p)
	default:
		if meta.FavoriteSource(p.view) != "" {
			_, err = a.loadFavoriteForm(r, p.view, "Q")
		} else {
			err = a.allow(r, p.view, "Q")
		}
	}
	return err
}

func (a *App) formURLTarget(r *http.Request, t meta.NavTarget) (navigationTarget, error) {
	var p managedPlacement
	found, err := a.resolvePlacement(r, &p, t)
	if err != nil {
		return navigationTarget{}, err
	}
	if !found {
		return navigationTarget{}, fail(404, "导航目标不存在")
	}
	return p.target(), a.placementAccess(r, p)
}

func (a *App) managedPortalAccess(r *http.Request, p managedPlacement) error {
	// A portal made of blocks (X3) has no single source list: reading the
	// portal record is the whole requirement. Each list block is separately
	// authorized against its own source when the portal is read.
	blocks, err := a.portalBlockCount(r, p.portal)
	if err != nil {
		return err
	}
	if blocks > 0 {
		return a.authorizeRecord(r, "sys_portal", "Q", p.portal)
	}
	for _, dep := range []struct {
		table string
		id    int64
	}{
		{"sys_portal", p.portal}, {"sys_listdataconf", p.dataConfig}, {"sys_listuiconf", p.listConfig}, {"sys_table", p.sourceID},
	} {
		if dep.id == 0 {
			return fail(404, "门户配置不存在")
		}
		if err := a.authorizeRecord(r, dep.table, "Q", dep.id); err != nil {
			return err
		}
	}
	if p.objectConfig != 0 {
		if err := a.authorizeRecord(r, "sys_objuiconf", "Q", p.objectConfig); err != nil {
			return err
		}
	}
	return a.allow(r, p.portalSource, "Q")
}

func managedDenied(err error) bool {
	switch e := err.(type) {
	case *apiError:
		return e.status == 403 || e.status == 404 || e.status == 422
	case *security.Error:
		return e.Status == 403 || e.Status == 404 || e.Status == 422
	}
	return err == pgx.ErrNoRows
}

func shippedFavoriteDirectory(p managedPlacement) bool {
	return p.id == 188101 && p.view == "mu_favorite" || p.id == 188102 && p.view == "u_favorite"
}

func (p managedPlacement) menuItem() map[string]any {
	key := "managed:directory:" + strconv.FormatInt(p.id, 10)
	if p.categoryEntry {
		key = "managed:category:" + strconv.FormatInt(p.id, 10)
	} else if shippedFavoriteDirectory(p) {
		key = p.view
	}
	return map[string]any{"subsystem_id": p.module, "module": p.module, "subsystem": p.moduleName, "category_id": p.category, "category": p.categoryName,
		"table": key, "label": p.label, "order": p.id, "target": p.target(), "menu_home": p.home}
}
