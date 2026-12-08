package app

import (
	"fmt"
	"net/http"
	"strings"

	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
	"xh-sky/server/internal/system"
)

type recordCounts struct {
	Tabs   []string         `json:"tabs"`
	Counts map[string]int64 `json:"counts"`
}

func (a *App) recordCounts(w http.ResponseWriter, r *http.Request) error {
	ctx, err := security.WithReadSnapshot(r.Context(), a.db(r.Context()), current(r).ID)
	if err != nil {
		return err
	}
	r = r.WithContext(ctx)
	m, err := a.load(r, "Q")
	if err != nil {
		return err
	}
	id, err := rowID(r.PathValue("id"))
	if err != nil {
		return err
	}
	if err = a.authorizeRecord(r, m.Name, "Q", id); err != nil {
		return err
	}
	result, err := a.countTabs(r, m, id)
	if err != nil {
		return err
	}
	write(w, 200, result)
	return nil
}

// All authorization is evaluated per child, but facts are preloaded and the data
// query is a single UNION ALL. We never fetch/decorate one child row just to count.
func (a *App) countTabs(r *http.Request, m *Model, id int64) (recordCounts, error) {
	out := recordCounts{Tabs: []string{}, Counts: map[string]int64{}}
	subject, err := security.LoadSubject(r.Context(), a.db(r.Context()), current(r).ID)
	if err != nil {
		return out, err
	}
	parts, args := []string{}, []any{}
	firstKeys := map[string]string{}
	for index, tab := range m.Tabs {
		// parentUsing chooses the first published relationship for this table,
		// even if a later duplicate tab has another foreign key or FILTER.
		if key, ok := firstKeys[tab.Table]; ok {
			tab.ForeignKey = key
		} else {
			firstKeys[tab.Table] = tab.ForeignKey
		}
		shown := fmt.Sprintf("$%d::bigint > 0", len(args)+1)
		values := []any{id}
		if tab.Filter != "" {
			filter, err := security.ParseTableScope(m.Name, tab.Filter)
			if err != nil {
				continue
			}
			where, more, err := security.CompileScope(filter, m.Name, "", subject, len(args)+1)
			if err != nil {
				continue
			}
			shown = "exists(select 1 from " + meta.Quote(m.Name) + fmt.Sprintf(" where id=$%d AND ", len(args)+1) + where + ")"
			values = append(values, more...)
		}
		// Match /data/{child}: configuration content comes from the draft, while
		// authorization and relationship definitions remain the published snapshot.
		child := r
		if meta.IsConfiguration(tab.Table) {
			child = r.WithContext(meta.WithDraftData(r.Context()))
		}
		decision, decisionErr := a.decision(child, tab.Table, "Q", nil)
		total := "NULL::bigint"
		fk := decision.Fields[tab.ForeignKey]
		if decisionErr == nil && decision.Allowed && catalogOperation(tab.Table, "Q") == nil &&
			meta.Check(tab.Table, tab.ForeignKey) == nil && fk.Allowed && readableScene(Field{Mask: fk.Mask}) {
			where, more, err := a.scope(child, tab.Table, "Q", len(args)+len(values))
			if err == nil {
				extra, extraArgs, err := a.countSystemParent(child, tab, id, subject, len(args)+len(values)+len(more))
				if err == nil {
					values = append(values, more...)
					values = append(values, extraArgs...)
					total = "(select count(*) from " + meta.DataRelation(child.Context(), tab.Table) + " where (" + where + ") AND " +
						meta.Quote(tab.ForeignKey) + fmt.Sprintf("=$%d", len(args)+1) + ")"
					if extra != "" {
						total = "CASE WHEN " + extra + " THEN " + total + " ELSE NULL::bigint END"
					}
				}
			}
		}
		// Use a positional relation index, never an interpolated table label value.
		parts = append(parts, fmt.Sprintf("select %d AS tab, %s AS shown, CASE WHEN %s THEN %s ELSE NULL::bigint END AS total", index, shown, shown, total))
		args = append(args, values...)
	}
	if len(parts) == 0 {
		return out, nil
	}
	rows, err := a.db(r.Context()).Query(r.Context(), strings.Join(parts, " UNION ALL "), args...)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var index int
		var shown bool
		var total *int64
		if err = rows.Scan(&index, &shown, &total); err != nil {
			return out, err
		}
		if !shown {
			continue
		}
		table := m.Tabs[index].Table
		out.Tabs = append(out.Tabs, table)
		if total != nil {
			out.Counts[table] = *total
		}
	}
	return out, rows.Err()
}

// C's concrete list routes additionally call CheckParent. Compile its read-only
// checks into the same statement: exact live tenant/org scope plus B authorization
// for every manifest parent whose foreign key matches this relationship.
func (a *App) countSystemParent(r *http.Request, tab Tab, id int64, subject security.Subject, offset int) (string, []any, error) {
	if !system.Owned(tab.Table) {
		return "", nil, nil
	}
	manifest, _ := system.MetadataEvidence()
	terms, args := []string{}, []any{}
	for _, parent := range manifest.Tables {
		for _, relation := range parent.Tabs {
			if relation.Table != tab.Table || relation.ForeignKey != tab.ForeignKey {
				continue
			}
			where, more, err := a.scope(r, parent.Name, "Q", offset+len(args))
			if err != nil {
				return "", nil, err
			}
			args = append(args, more...)
			// ResolveSubject reads the live identity; equality with the published context
			// is enforced by unifiedPermissions before scopedRow is allowed.
			domain, more := system.Scope(parent.Name, system.Subject{UserID: subject.UserID, TenantID: subject.ClientID, OrgID: subject.OrgID}, offset+len(args)+1)
			args = append(args, more...)
			args = append(args, id)
			terms = append(terms, "exists(select 1 from "+meta.DataRelation(r.Context(), parent.Name)+fmt.Sprintf(" where id=$%d AND ", offset+len(args))+where+")")
			terms = append(terms, "exists(select 1 from "+meta.Quote(system.Storage(parent.Name))+fmt.Sprintf(" where id=$%d AND ", offset+len(args))+domain+")")
		}
	}
	if len(terms) > 0 {
		args = append(args, subject.UserID, subject.ClientID, subject.OrgID)
		terms = append(terms, fmt.Sprintf("exists(select 1 from xhsky_user where id=$%d AND isactive AND "+
			"coalesce(sys_client_id,0)=$%d AND coalesce(sys_org_id,0)=$%d)",
			offset+len(args)-2, offset+len(args)-1, offset+len(args)))
	}
	return strings.Join(terms, " AND "), args, nil
}
