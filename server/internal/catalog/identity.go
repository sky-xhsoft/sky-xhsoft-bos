package catalog

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
	"xh-sky/server/internal/security"
)

// IdentityColumns preserves one identity store. Passwords are never generic fields.
func IdentityColumns(table string, vals map[string]any, create bool) (string, map[string]any, error) {
	if table != "sys_users" {
		return table, vals, nil
	}
	out := map[string]any{}
	for key, v := range vals {
		switch key {
		case "name":
			key = "username"
		case "truename":
			key = "display_name"
		case "isactive":
			v = value(v) == "Y"
		}
		out[key] = v
	}
	if create {
		token := make([]byte, 32)
		if _, e := rand.Read(token); e != nil {
			return "", nil, e
		}
		hashed, e := bcrypt.GenerateFromPassword([]byte(hex.EncodeToString(token)), bcrypt.DefaultCost)
		if e != nil {
			return "", nil, e
		}
		out["password_hash"] = string(hashed)
		out["passwordreset"] = "Y"
		out["issms"] = "N"
	}
	return "xhsky_user", out, nil
}

type PasswordChange struct {
	Current  string `json:"current_password"`
	Password string `json:"password"`
	Confirm  string `json:"confirm"`
}

func ChangePassword(ctx context.Context, db security.DB, actor, id int64, input PasswordChange) error {
	s, e := security.LoadSubject(ctx, db, actor)
	if e != nil {
		return e
	}
	if actor != id {
		if e = security.Capability(ctx, db, s, "user.resetPassword"); e != nil {
			return e
		}
		d, e := (security.Service{DB: db}).Authorize(ctx, s, security.Resource{Table: "sys_users", ObjectID: &id}, security.Modify)
		if e != nil {
			return e
		}
		if !d.Allowed {
			return security.Deny(d.Reason)
		}
	}
	if input.Password != input.Confirm {
		return security.Invalid("两次密码不匹配,请重新输入!")
	}
	if len(input.Password) < 12 || len(input.Password) > 72 {
		return security.Invalid("密码无效，请更换! 请使用12到72字节的密码")
	}
	var previous string
	if e = db.QueryRow(ctx, "select password_hash from xhsky_user where id=$1 for update", id).Scan(&previous); e == pgx.ErrNoRows {
		return security.Missing("用户不存在")
	} else if e != nil {
		return e
	}
	if actor == id && bcrypt.CompareHashAndPassword([]byte(previous), []byte(input.Current)) != nil {
		return security.Deny("当前密码不正确")
	}
	if bcrypt.CompareHashAndPassword([]byte(previous), []byte(input.Password)) == nil {
		return security.Invalid("密码已经被使用过了,请更换!")
	}
	hashed, e := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if e != nil {
		return e
	}
	if _, e = db.Exec(ctx, "update xhsky_user set password_hash=$1,passwordreset='N' where id=$2", string(hashed), id); e != nil {
		return e
	}
	if _, e = db.Exec(ctx, "delete from xhsky_session where user_id=$1", id); e != nil {
		return e
	}
	if e = security.AuditEvent(ctx, db, actor, "password", id, map[string]any{}); e != nil {
		return e
	}
	return security.Bump(ctx, db)
}

func ChangeActive(ctx context.Context, db security.DB, actor int64, table string, id int64, active bool) error {
	if table != "sys_users" && table != "sys_groups" {
		return security.Invalid("此对象不支持作废恢复")
	}
	s, e := security.LoadSubject(ctx, db, actor)
	if e != nil {
		return e
	}
	if e = security.Capability(ctx, db, s, "user.disable"); e != nil {
		return e
	}
	// Groups have no legacy V flag: dedicated command is an explicit B extension, gated by M.
	op := security.Modify
	if table == "sys_users" {
		op = security.Void
	}
	d, e := (security.Service{DB: db}).Authorize(ctx, s, security.Resource{Table: table, ObjectID: &id}, op)
	if e != nil {
		return e
	}
	if !d.Allowed {
		return security.Deny(d.Reason)
	}
	if !active && table == "sys_users" {
		var last bool
		e = db.QueryRow(ctx, `select exists(select 1 from b_security_admin where user_id=$1) and
   (select count(*) from b_security_admin a join xhsky_user u on u.id=a.user_id where u.isactive)<=1`, id).Scan(&last)
		if e != nil {
			return e
		}
		if last {
			return security.Conflict("不能作废最后一个有效管理员")
		}
	}
	physical := "xhsky_user"
	if table == "sys_groups" {
		physical = "xhsky_group"
	}
	tag, e := db.Exec(ctx, "update "+physical+" set isactive=$1 where id=$2", active, id)
	if e != nil {
		return e
	}
	if tag.RowsAffected() == 0 {
		return security.Missing("记录不存在")
	}
	if table == "sys_users" && !active {
		if _, e = db.Exec(ctx, "delete from xhsky_session where user_id=$1", id); e != nil {
			return e
		}
	}
	if e = security.AuditEvent(ctx, db, actor, "active:"+table, id, map[string]any{"active": active}); e != nil {
		return e
	}
	return security.Bump(ctx, db)
}

func ChangeMembership(ctx context.Context, db security.DB, actor, user, group int64, add bool) error {
	s, e := security.LoadSubject(ctx, db, actor)
	if e != nil {
		return e
	}
	if e = security.Capability(ctx, db, s, "user.manageMembership"); e != nil {
		return e
	}
	for table, id := range map[string]int64{"sys_users": user, "sys_groups": group} {
		d, e := (security.Service{DB: db}).Authorize(ctx, s, security.Resource{Table: table, ObjectID: &id}, security.Modify)
		if e != nil {
			return e
		}
		if !d.Allowed {
			return security.Deny(d.Reason)
		}
	}
	var ug, gg int
	var uc, gc int64
	e = db.QueryRow(ctx, "select coalesce(sgrade,0),coalesce(sys_client_id,0) from xhsky_user where id=$1 for update", user).Scan(&ug, &uc)
	if e != nil {
		return e
	}
	e = db.QueryRow(ctx, "select coalesce(sgrade,0),coalesce(sys_client_id,0) from xhsky_group where id=$1 for update", group).Scan(&gg, &gc)
	if e != nil {
		return e
	}
	if uc != gc || uc != s.ClientID {
		return security.Deny("不能分配其他客户的成员")
	}
	if add {
		if _, e = db.Exec(ctx, "insert into xhsky_group_user(user_id,group_id) values($1,$2) on conflict do nothing", user, group); e != nil {
			return e
		}
		_, e = db.Exec(ctx, "update xhsky_user set sgrade=greatest(coalesce(sgrade,0),$1) where id=$2", gg, user)
	} else {
		tag, err := db.Exec(ctx, "delete from xhsky_group_user where user_id=$1 and group_id=$2", user, group)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return nil
		}
		_, e = db.Exec(ctx, `update xhsky_user set sgrade=coalesce((select max(g.sgrade) from xhsky_group_user gu
    join xhsky_group g on g.id=gu.group_id where gu.user_id=$1),0) where id=$1`, user)
	}
	if e != nil {
		return e
	}
	if e = security.AuditEvent(ctx, db, actor, "membership", user, map[string]any{"group": group, "add": add, "before_grade": ug}); e != nil {
		return e
	}
	return security.Bump(ctx, db)
}
