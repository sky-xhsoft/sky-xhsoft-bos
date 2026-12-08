package catalog

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"xh-sky/server/internal/security"
)

type HTTP struct {
	ManagedRunner ManagedRunner
	Autonomous    security.DB
	DB            func(*http.Request) security.DB
	Actor         func(*http.Request) int64
}
type Handler func(http.ResponseWriter, *http.Request) error

func body(w http.ResponseWriter, r *http.Request, v any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if e := decoder.Decode(v); e != nil {
		return security.Invalid("请求JSON无效")
	}
	if decoder.Decode(&struct{}{}) != io.EOF {
		return security.Invalid("仅允许一个JSON对象")
	}
	return nil
}
func respond(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(v)
}
func pathID(r *http.Request, key string) (int64, error) {
	id, e := strconv.ParseInt(r.PathValue(key), 10, 64)
	if e != nil || id < 1 {
		return 0, security.Invalid("对象ID无效")
	}
	return id, nil
}
func (h HTTP) Register(route func(string, Handler)) {
	route("GET /api/b/capabilities", func(w http.ResponseWriter, r *http.Request) error {
		s, e := security.LoadSubject(r.Context(), h.DB(r), h.Actor(r))
		if e != nil {
			return e
		}
		caps := map[string]bool{}
		for _, cap := range []string{"permission.manage", "user.resetPassword", "user.disable", "user.manageMembership", "metadata.publish"} {
			caps[cap] = security.Capability(r.Context(), h.DB(r), s, cap) == nil
		}
		respond(w, caps)
		return nil
	})

	route("GET /api/b/versions", func(w http.ResponseWriter, r *http.Request) error {
		v, e := security.Version(r.Context(), h.DB(r))
		if e == nil {
			respond(w, v)
		}
		return e
	})
	route("GET /api/b/permissions/{table}", func(w http.ResponseWriter, r *http.Request) error {
		op := security.Operation(r.URL.Query().Get("operation"))
		if op == "" {
			op = security.Query
		}
		resource := security.Resource{Table: r.PathValue("table")}
		if raw := r.URL.Query().Get("id"); raw != "" {
			id, e := strconv.ParseInt(raw, 10, 64)
			if e != nil {
				return security.Invalid("对象ID无效")
			}
			resource.ObjectID = &id
		}
		d, e := (security.Service{DB: h.DB(r)}).Authorize(r.Context(), security.Subject{UserID: h.Actor(r)}, resource, op)
		if e != nil {
			return e
		}
		respond(w, map[string]any{"allowed": d.Allowed, "reason": d.Reason, "policy_version": d.PolicyVersion, "fields": d.Fields})
		return nil
	})
	route("GET /api/b/groups/{id}/permissions", func(w http.ResponseWriter, r *http.Request) error {
		id, e := pathID(r, "id")
		if e != nil {
			return e
		}
		result, e := PermissionMatrix(r.Context(), h.DB(r), h.Actor(r), id)
		if e == nil {
			respond(w, result)
		}
		return e
	})
	route("PUT /api/b/groups/{id}/permissions", func(w http.ResponseWriter, r *http.Request) error {
		id, e := pathID(r, "id")
		if e != nil {
			return e
		}
		var input struct {
			Version    int64   `json:"version"`
			Changes    []Grant `json:"changes"`
			CopiedFrom *int64  `json:"copied_from"`
		}
		if e = body(w, r, &input); e != nil {
			return e
		}
		if e = SavePermissions(r.Context(), h.DB(r), h.Actor(r), id, input.Version, input.Changes, input.CopiedFrom); e != nil {
			return e
		}
		v, e := security.Version(r.Context(), h.DB(r))
		if e == nil {
			respond(w, v)
		}
		return e
	})
	route("POST /api/b/users/{id}/password", func(w http.ResponseWriter, r *http.Request) error {
		id, e := pathID(r, "id")
		if e != nil {
			return e
		}
		var input PasswordChange
		if e = body(w, r, &input); e != nil {
			return e
		}
		if e = ChangePassword(r.Context(), h.DB(r), h.Actor(r), id, input); e != nil {
			return e
		}
		respond(w, map[string]string{"message": "密码修改成功！旧会话已撤销"})
		return nil
	})
	route("PUT /api/b/{table}/{id}/active", func(w http.ResponseWriter, r *http.Request) error {
		id, e := pathID(r, "id")
		if e != nil {
			return e
		}
		var input struct {
			Active bool `json:"active"`
		}
		if e = body(w, r, &input); e != nil {
			return e
		}
		table := r.PathValue("table")
		// The identity management routes use module names as well as form names.
		switch table {
		case "users":
			table = "sys_users"
		case "groups":
			table = "sys_groups"
		}
		if e = ChangeActive(r.Context(), h.DB(r), h.Actor(r), table, id, input.Active); e != nil {
			return e
		}
		respond(w, map[string]bool{"ok": true})
		return nil
	})
	route("GET /api/b/{table}/{id}/memberships", h.memberships)
	route("PUT /api/b/memberships", func(w http.ResponseWriter, r *http.Request) error {
		var input struct {
			User  int64 `json:"user_id"`
			Group int64 `json:"group_id"`
			Add   bool  `json:"add"`
		}
		if e := body(w, r, &input); e != nil {
			return e
		}
		if e := ChangeMembership(r.Context(), h.DB(r), h.Actor(r), input.User, input.Group, input.Add); e != nil {
			return e
		}
		respond(w, map[string]bool{"ok": true})
		return nil
	})
	route("PUT /api/b/groups/{id}/grade", func(w http.ResponseWriter, r *http.Request) error {
		id, e := pathID(r, "id")
		if e != nil {
			return e
		}
		s, e := security.LoadSubject(r.Context(), h.DB(r), h.Actor(r))
		if e != nil {
			return e
		}
		if e = security.Capability(r.Context(), h.DB(r), s, "user.grade"); e != nil {
			return e
		}
		if _, e = requireManagement(r.Context(), h.DB(r), h.Actor(r), id); e != nil {
			return e
		}
		var input struct {
			Grade int `json:"grade"`
		}
		if e = body(w, r, &input); e != nil {
			return e
		}
		if input.Grade < 0 || input.Grade > 999 {
			return security.Invalid("级别须为0到999")
		}
		if _, e = h.DB(r).Exec(r.Context(), "update xhsky_group set sgrade=$1 where id=$2", input.Grade, id); e != nil {
			return e
		}
		// Changing the group grade is a SYS_GROUPS modification: run the ported GROUPS_AM
		// through the same registry dispatch as the generic save path.
		if _, e = h.DB(r).Exec(r.Context(), "select xhsky_legacy.run_callback('sys_groups','AM',$1)", id); e != nil {
			return e
		}
		if e = AfterSave(r.Context(), h.DB(r), h.Actor(r), "sys_groups", id); e != nil {
			return e
		}
		respond(w, map[string]bool{"ok": true})
		return nil
	})
	h.registerActions(route)
	h.registerRuntime(route)
}
