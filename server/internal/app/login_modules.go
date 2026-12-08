package app

import (
	"context"
	"net/http"

	"xh-sky/server/internal/portal"
)

// loginModules lists the top-level modules for the login page's tagline (user, 2026-11-15:
// 登录页改成当前模块名): active modules that have a menu, plus 报表分析, in navigation order.
// Only the captions are public; menus and permissions still need a session.
func (a *App) loginModules(w http.ResponseWriter, r *http.Request) error {
	rows, err := a.db(r.Context()).Query(r.Context(), `select s.name,coalesce(s.mdisp,'') from xhsky_meta_runtime.sys_subsystem s
 where s.isactive='Y' and (exists(select from xhsky_meta_runtime.sys_report_navigation n where n.subsystem_id=s.id and n.isactive='Y') or exists(select 1 from xhsky_meta_runtime.sys_tablecategory c
   join xhsky_meta_runtime.sys_table t on t.sys_tablecategory_id=c.id
   where c.sys_subsystem_id=s.id and c.isactive='Y' and t.isactive='Y' and t.ismenuobj='Y'))
 order by s.orderno nulls last,s.id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	names := []string{}
	for rows.Next() {
		var name, display string
		if err = rows.Scan(&name, &display); err != nil {
			return err
		}
		names = append(names, portal.ModuleCaption(name, display))
	}
	if err = rows.Err(); err != nil {
		return err
	}
	env, err := a.environment(r.Context())
	if err != nil {
		return err
	}
	write(w, 200, map[string]any{"modules": names, "environment": env})
	return nil
}

// environment is the deployment's display name from the system client's
// parameters portal.environment_name / portal.environment_short. It is public
// like the module captions; blank or missing values hide the badge.
type environment struct {
	Name  string `json:"name"`
	Short string `json:"short"`
}

func (a *App) environment(ctx context.Context) (environment, error) {
	var env environment
	err := a.db(ctx).QueryRow(ctx, `select coalesce(max(value) filter(where name='portal.environment_name'),''),
 coalesce(max(value) filter(where name='portal.environment_short'),'')
 from (select distinct on (name) name,btrim(value) value from public.sys_param
  where name in ('portal.environment_name','portal.environment_short') and sys_client_id=1 and isactive='Y'
  order by name,coalesce(sys_org_id,0) desc,id) p`).Scan(&env.Name, &env.Short)
	return env, err
}

// session is the signed-in identity returned by POST /login and GET /me.
type session struct {
	identity
	Environment environment `json:"environment"`
}

func (a *App) me(w http.ResponseWriter, r *http.Request) error {
	return a.writeSession(w, r, current(r))
}

func (a *App) writeSession(w http.ResponseWriter, r *http.Request, u identity) error {
	env, err := a.environment(r.Context())
	if err != nil {
		return err
	}
	write(w, 200, session{identity: u, Environment: env})
	return nil
}
