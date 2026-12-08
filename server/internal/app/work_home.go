package app

import (
	"net/http"

	"xh-sky/server/internal/meta"
)

// WorkHomeParameter names the system parameter holding the navigation address
// of the work home (X3), for example page:portal?portalId=12. It is read by
// name from the system client like portal.environment_name, so replacing the
// home is a parameter edit and no code names a portal.
const WorkHomeParameter = "portal.home_target"

// workHomeTarget resolves the configured work home for the signed-in reader.
// It returns nil when no address is configured, when it is not a navigation
// address, or when this reader may not open it; the caller then shows no home.
func (a *App) workHomeTarget(r *http.Request) (*navigationTarget, error) {
	var raw string
	err := a.db(r.Context()).QueryRow(r.Context(), `select coalesce(max(value),'') from (
 select distinct on (name) name,btrim(value) value from public.sys_param
 where name=$1 and sys_client_id=1 and isactive='Y'
 order by name,coalesce(sys_org_id,0) desc,id) p`, WorkHomeParameter).Scan(&raw)
	if err != nil {
		return nil, err
	}
	target, ok, err := meta.ParseNavURL(raw)
	if !ok || err != nil {
		return nil, nil
	}
	// The work home is a portal: either navigation form (portal:N or
	// page:portal?portalId=N) and it must be published and enabled.
	var portal int64
	switch target.Kind {
	case meta.NavPortal:
		portal = target.ID
	case meta.NavPage:
		if target.Key == meta.PortalPage {
			portal = number(target.Props["portalId"])
		}
	}
	if portal <= 0 {
		return nil, nil
	}
	var published bool
	if err = a.db(r.Context()).QueryRow(r.Context(), `select exists(select from xhsky_meta_runtime.sys_portal where id=$1 and isactive='Y')`, portal).Scan(&published); err != nil || !published {
		return nil, err
	}
	var p managedPlacement
	found, err := a.resolvePlacement(r, &p, target)
	if err != nil || !found {
		return nil, err
	}
	if err = a.placementAccess(r, p); err != nil {
		if managedDenied(err) {
			return nil, nil
		}
		return nil, err
	}
	resolved := p.target()
	return &resolved, nil
}
