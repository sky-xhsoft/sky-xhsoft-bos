package app

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"net/http"
	"strconv"
	"strings"

	"xh-sky/server/internal/security"
	"xh-sky/server/internal/system"
)

// C routes reuse route(): session, origin, CSRF and error handling remain in one place.
func (a *App) mountSystem() {
	a.System.RegisterHTTP(func(pattern string, handler system.HTTPHandler) {
		a.route(pattern, true, func(w http.ResponseWriter, r *http.Request) error {
			sub, err := a.System.ResolveSubject(r.Context(), current(r).ID)
			if err != nil {
				return systemError(err)
			}
			return systemError(handler(w, r, sub))
		})
	})
	names := []string{"sys_param"}
	for _, t := range systemManifestTables() {
		names = append(names, t)
	}
	for _, table := range names {
		a.route("GET /api/data/"+table, true, func(w http.ResponseWriter, r *http.Request) error { return a.systemList(w, r, table, false) })
		a.route("GET /api/data/"+table+"/{id}", true, func(w http.ResponseWriter, r *http.Request) error { return a.systemList(w, r, table, true) })
		for _, method := range []string{"POST", "PATCH", "DELETE"} {
			path := "/api/data/" + table
			if method != "POST" {
				path += "/{id}"
			}
			a.route(method+" "+path, true, func(w http.ResponseWriter, r *http.Request) error {
				sub, err := a.System.ResolveSubject(r.Context(), current(r).ID)
				if err != nil {
					return systemError(err)
				}
				var id int64
				if r.PathValue("id") != "" {
					id, err = rowID(r.PathValue("id"))
					if err != nil {
						return err
					}
				}
				if method == "DELETE" {
					version, _ := strconv.ParseInt(r.URL.Query().Get("version"), 10, 64)
					if err = a.System.Delete(r.Context(), sub, table, id, version); err != nil {
						return systemError(err)
					}
					write(w, 200, map[string]bool{"ok": true})
					return nil
				}
				var body map[string]any
				if err = decode(w, r, &body); err != nil {
					return err
				}
				if version, ok := body["_version"]; ok {
					body["version"] = version
					delete(body, "_version")
				}
				if body == nil {
					return fail(400, "对象不能为空")
				}
				if parent := r.URL.Query().Get("parent_table"); parent != "" {
					parentID, e := rowID(r.URL.Query().Get("parent_id"))
					if e != nil {
						return e
					}
					m, e := a.model(r.Context(), parent)
					if e != nil {
						return e
					}
					found := false
					for _, tab := range m.Tabs {
						if tab.Table == table {
							if v, ok := body[tab.ForeignKey]; ok && v != nil && number(v) != parentID {
								return fail(422, "子表不能更换固定父记录")
							}
							body[tab.ForeignKey] = parentID
							found = true
							break
						}
					}
					if !found {
						return fail(422, "主从关系未发布")
					}
				}
				out, err := a.System.Save(r.Context(), sub, table, id, body)
				if err != nil {
					return systemError(err)
				}
				status := 200
				if id == 0 {
					status = 201
				}
				write(w, status, out)
				return nil
			})
		}
	}
}
func systemManifestTables() []string {
	m, _ := system.MetadataEvidence()
	out := []string{}
	for _, t := range m.Tables {
		out = append(out, t.Name)
	}
	return out
}
func systemError(err error) error {
	var e *system.Error
	if errors.As(err, &e) {
		return fail(e.Status, e.Message)
	}
	return err
}
func (a *App) systemList(w http.ResponseWriter, r *http.Request, table string, one bool) error {
	r.SetPathValue("table", table)
	if parent := r.URL.Query().Get("parent_table"); parent != "" {
		sub, err := a.System.ResolveSubject(r.Context(), current(r).ID)
		if err != nil {
			return err
		}
		pid, err := rowID(r.URL.Query().Get("parent_id"))
		if err != nil {
			return err
		}
		pm, err := a.model(r.Context(), parent)
		if err != nil {
			return err
		}
		for _, tab := range pm.Tabs {
			if tab.Table == table {
				if err = a.System.CheckParent(r.Context(), a.db(r.Context()).(pgx.Tx), sub, table, map[string]any{tab.ForeignKey: pid}, false); err != nil {
					return err
				}
			}
		}
	}
	if one {
		return a.get(w, r)
	}
	return a.list(w, r)
}
func (a *App) systemMetadata(r *http.Request, m *Model) error {
	if m.formRole != "system.runtime" && m.formRole != "system.parameter" {
		return nil
	}
	sub, err := a.System.ResolveSubject(r.Context(), current(r).ID)
	if err != nil {
		return systemError(err)
	}
	for _, op := range m.Mask {
		if !strings.Contains(system.SourceMask(m.Name), string(op)) {
			m.Mask = strings.ReplaceAll(m.Mask, string(op), "")
		}
	}
	for i := range m.Fields {
		f := &m.Fields[i]
		if len(f.Mask) == 10 {
			mask := []byte(f.Mask)
			if !strings.Contains(m.Mask, "A") {
				mask[1] = '0'
			}
			if !strings.Contains(m.Mask, "M") {
				mask[3] = '0'
				f.Modifiable = false
			}
			f.Mask = string(mask)
		}
		if f.Key == "sys_user_id" {
			f.Default = sub.UserID
		}
		// ColType is the published SYS_COLUMN.COLTYPE read by model().
		if f.ID != 0 && strings.Contains(f.ColType, ",") {
			f.Type = "text"
			if f.Expr != "" {
				f.Expr += "::text"
			}
		}
	}
	return nil
}

// C keeps its domain save/version rules while reference values use the same
// candidate row, AK, fixed filter and dynamic dependencies as all other saves.
func (a *App) systemResolveReferences(ctx context.Context, tx pgx.Tx, sub system.Subject, table string, id int64, values map[string]any) error {
	ctx = context.WithValue(context.WithValue(ctx, transactionKey{}, tx), userKey, identity{ID: sub.UserID})
	r, err := http.NewRequestWithContext(ctx, "POST", "http://localhost/api/data/"+table, nil)
	if err != nil {
		return err
	}
	m, err := a.model(ctx, table)
	if err != nil {
		return err
	}
	for _, f := range m.Fields {
		if value, provided := values[f.Key]; provided && (f.DisplayType == "richtext" || f.DisplayType == "xml") {
			if value == nil {
				if f.Required {
					return fail(422, f.Label+"为必填项")
				}
			} else {
				normalized, err := validateType(f, value)
				if err != nil {
					return err
				}
				values[f.Key] = normalized
				if f.DisplayType == "richtext" {
					for _, fileURL := range richtextFileURLs(str(normalized)) {
						if err := validateUploadedField(r, tx, security.Subject{ClientID: sub.TenantID}, fileURL, "image"); err != nil {
							return err
						}
					}
				}
			}
		}
		if f.DisplayType == "image" || f.DisplayType == "file" {
			subject := security.Subject{UserID: sub.UserID, ClientID: sub.TenantID, OrgID: sub.OrgID}
			if err := validateUploadedField(r, tx, subject, values[f.Key], f.DisplayType); err != nil {
				return err
			}
		}
	}
	return a.resolveMutationReferences(r, tx, m, id, values)
}

func (a *App) systemReferenceInputs(ctx context.Context, tx pgx.Tx, sub system.Subject, table string, body map[string]any) (map[string]any, error) {
	ctx = context.WithValue(context.WithValue(ctx, transactionKey{}, tx), userKey, identity{ID: sub.UserID})
	r, err := http.NewRequestWithContext(ctx, "POST", "http://localhost/api/data/"+table, nil)
	if err != nil {
		return nil, err
	}
	m, err := a.model(ctx, table)
	if err != nil {
		return nil, err
	}
	return a.referenceInputs(r, m, body)
}
