package catalog

import (
	"net/http"
	"xh-sky/server/internal/security"
)

func (h HTTP) memberships(w http.ResponseWriter, r *http.Request) error {
	table := r.PathValue("table")
	if table != "sys_users" && table != "sys_groups" {
		return security.Missing("对象不支持成员管理")
	}
	id, e := pathID(r, "id")
	if e != nil {
		return e
	}
	s, e := security.LoadSubject(r.Context(), h.DB(r), h.Actor(r))
	if e != nil {
		return e
	}
	if e = security.Capability(r.Context(), h.DB(r), s, "user.manageMembership"); e != nil {
		return e
	}
	d, e := (security.Service{DB: h.DB(r)}).Authorize(r.Context(), s, security.Resource{Table: table, ObjectID: &id}, security.Query)
	if e != nil {
		return e
	}
	if !d.Allowed {
		return security.Deny(d.Reason)
	}
	column := "gu.group_id"
	if table == "sys_users" {
		column = "gu.user_id"
	}
	rows, e := h.DB(r).Query(r.Context(), `select u.id,u.username,u.display_name,g.id,g.name,u.sgrade,g.sgrade,u.isactive,g.isactive
 from xhsky_group_user gu join xhsky_user u on u.id=gu.user_id join xhsky_group g on g.id=gu.group_id where `+column+"=$1 order by u.id,g.id", id)
	if e != nil {
		return e
	}
	defer rows.Close()
	result := []map[string]any{}
	for rows.Next() {
		var uid, gid int64
		var username, name, group string
		var ug, gg int
		var ua, ga bool
		if e = rows.Scan(&uid, &username, &name, &gid, &group, &ug, &gg, &ua, &ga); e != nil {
			return e
		}
		result = append(result, map[string]any{"user_id": uid, "username": username, "name": name, "group_id": gid, "group": group,
			"user_grade": ug, "group_grade": gg, "user_active": ua, "group_active": ga})
	}
	if e = rows.Err(); e != nil {
		return e
	}
	rows.Close()
	visible := []map[string]any{}
	for _, item := range result {
		allowed := true
		for t, id := range map[string]int64{"sys_users": item["user_id"].(int64), "sys_groups": item["group_id"].(int64)} {
			d, e := (security.Service{DB: h.DB(r)}).Authorize(r.Context(), s, security.Resource{Table: t, ObjectID: &id}, security.Query)
			if e != nil {
				return e
			}
			allowed = allowed && d.Allowed
		}
		if allowed {
			visible = append(visible, item)
		}
	}
	var active bool
	physical := "xhsky_user"
	if table == "sys_groups" {
		physical = "xhsky_group"
	}
	if e = h.DB(r).QueryRow(r.Context(), "select isactive from "+physical+" where id=$1", id).Scan(&active); e != nil {
		return e
	}
	respond(w, map[string]any{"rows": visible, "active": active})
	return nil
}
