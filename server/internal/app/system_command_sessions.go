package app

import (
	"net/http"
	"strings"
	"time"

	"xh-sky/server/internal/security"
)

type onlineUser struct {
	ID         int64      `json:"id"`
	Username   string     `json:"username"`
	Name       string     `json:"name"`
	Sessions   int64      `json:"sessions"`
	LastActive *time.Time `json:"last_active"`
	Expires    time.Time  `json:"expires"`
	IP         *string    `json:"ip"`
	Terminal   *string    `json:"terminal"`
	CanRevoke  bool       `json:"can_revoke"`
}

func (a *App) onlineUsers(w http.ResponseWriter, r *http.Request, subject security.Subject, input commandInput, parameters map[string]any) error {
	ctx := r.Context()
	db := a.db(ctx)
	if input.UserID != 0 {
		parameters["operation"] = "强制下线"
		parameters["user_id"] = input.UserID
		if input.UserID < 0 || input.UserID == subject.UserID || !input.Confirmed {
			return fail(422, "请选择其他用户并确认强制下线")
		}
		if err := security.Capability(ctx, db, subject, "user.disable"); err != nil {
			return err
		}
		if err := a.authorizeRecord(r, "sys_users", "V", input.UserID); err != nil {
			return err
		}
		tag, err := db.Exec(ctx, `delete from xhsky_session s using xhsky_user u where s.user_id=u.id
 and u.id=$1 and u.isactive and s.expires_at>now() and coalesce(u.sys_client_id,0)=$2`, input.UserID, subject.ClientID)
		if err != nil {
			return err
		}
		parameters["revoked"] = tag.RowsAffected()
		write(w, 200, map[string]any{"message": "已撤销该用户的会话", "revoked": tag.RowsAffected()})
		return nil
	}
	parameters["operation"] = "查看在线用户"
	query := strings.ToLower(strings.TrimSpace(input.Query))
	if len([]rune(query)) > 100 || input.Page > 100000 {
		return fail(422, "用户搜索或页码超出范围")
	}
	const size = 20
	page := max(input.Page, 1)
	rows, err := db.Query(ctx, `select u.id,u.username,u.display_name,count(*),max(s.last_active_at),max(s.expires_at),
 (array_agg(host(s.source_ip) order by s.last_active_at desc nulls last, s.expires_at desc, s.token_hash))[1],
 (array_agg(s.terminal order by s.last_active_at desc nulls last, s.expires_at desc, s.token_hash))[1]
 from xhsky_session s join xhsky_user u on u.id=s.user_id where u.isactive and s.expires_at>now()
 and coalesce(u.sys_client_id,0)=$1 and ($2='' or strpos(lower(u.username),$2)>0 or strpos(lower(u.display_name),$2)>0)
 group by u.id order by u.username,u.id limit $3 offset $4`, subject.ClientID, query, size+1, (page-1)*size)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []onlineUser{}
	for rows.Next() {
		var u onlineUser
		if err = rows.Scan(&u.ID, &u.Username, &u.Name, &u.Sessions, &u.LastActive, &u.Expires, &u.IP, &u.Terminal); err != nil {
			return err
		}
		out = append(out, u)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	more := len(out) > size
	if more {
		out = out[:size]
	}
	for i := range out {
		if out[i].ID != subject.UserID {
			d, err := a.decision(r, "sys_users", "V", &out[i].ID)
			if err != nil {
				return err
			}
			out[i].CanRevoke = d.Allowed
		}
	}
	parameters["users"] = len(out)
	parameters["filtered"] = query != ""
	parameters["page"] = page
	write(w, 200, map[string]any{"rows": out, "page": page, "more": more})
	return nil
}
