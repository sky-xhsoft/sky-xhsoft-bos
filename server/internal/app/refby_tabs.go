package app

import (
	"net/http"

	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

// recordTabs lists the child tabs shown for one master record. As UserWebImpl.constructTabs
// does, a SYS_REFBYTABLE FILTER is checked against the master row (it decides whether the
// tab exists, not which child rows it lists). A filter that no longer compiles hides the tab.
func (a *App) recordTabs(w http.ResponseWriter, r *http.Request) error {
	m, err := a.load(r, "Q")
	if err != nil {
		return err
	}
	id, err := rowID(r.URL.Query().Get("id"))
	if err != nil {
		return err
	}
	if err = a.authorizeRecord(r, m.Name, "Q", id); err != nil {
		return err
	}
	subject, err := security.LoadSubject(r.Context(), a.db(r.Context()), current(r).ID)
	if err != nil {
		return err
	}
	shown := []string{}
	for _, tab := range m.Tabs {
		if tab.Filter == "" {
			shown = append(shown, tab.Table)
			continue
		}
		scope, err := security.ParseTableScope(m.Name, tab.Filter)
		if err != nil {
			continue
		}
		filter, args, err := security.CompileScope(scope, m.Name, "", subject, 1)
		if err != nil {
			continue
		}
		var matches bool
		err = a.db(r.Context()).QueryRow(r.Context(),
			"select exists(select 1 from "+meta.Quote(m.Name)+" where id=$1 AND "+filter+")",
			append([]any{id}, args...)...).Scan(&matches)
		if err != nil {
			return err
		}
		if matches {
			shown = append(shown, tab.Table)
		}
	}
	write(w, 200, map[string]any{"tabs": shown})
	return nil
}
