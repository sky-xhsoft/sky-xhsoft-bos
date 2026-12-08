package catalog

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"net/http"
	"strings"
	"time"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/published"
	"xh-sky/server/internal/security"
	"xh-sky/server/internal/sequenceformat"
)

func Parameter(ctx context.Context, db security.DB, s security.Subject, name string, fallback *string) (string, error) {
	p := security.Service{DB: db}
	d, e := p.Authorize(ctx, s, security.Resource{Table: "sys_param"}, security.Query)
	if e != nil {
		return "", e
	}
	if !d.Allowed || !d.Fields["value"].Visible {
		return "", security.Deny("系统参数不可读")
	}
	scope, args, e := p.Where(ctx, s, "sys_param", d, 1)
	if e != nil {
		return "", e
	}
	args = append([]any{name}, args...)
	var v *string
	e = db.QueryRow(ctx, `select value from public.sys_param where name=$1 and isactive='Y' AND `+scope+`
 order by coalesce(sys_org_id,0) desc,coalesce(sys_client_id,0) desc,id limit 1`, args...).Scan(&v)
	if e == pgx.ErrNoRows {
		return "", security.Missing("系统参数不存在：" + name)
	}
	if e != nil {
		return "", e
	}
	if v != nil {
		return *v, nil
	}
	if fallback != nil {
		return *fallback, nil
	}
	return "", nil
}
func UserContext(ctx context.Context, db security.DB, actor int64) (map[string]any, error) {
	s, e := security.LoadSubject(ctx, db, actor)
	if e != nil {
		return nil, e
	}
	result := map[string]any{"USER_ID": s.UserID, "SYS_CLIENT_ID": s.ClientID, "SYS_ORG_ID": s.OrgID, "SGRADE": s.Grade}
	rows, e := db.Query(ctx, `select distinct on (upper(name)) upper(name),value from public.sys_user_attr
 where isactive='Y' and  `+security.ConfigurationReadPredicate("sys_org_id", "$1", "$2")+
		` order by upper(name),coalesce(sys_org_id,0) desc,id`, s.ClientID, s.OrgID)
	if e != nil {
		return nil, e
	}
	type attr struct{ name, source string }
	attrs := []attr{}
	for rows.Next() {
		var a attr
		if e = rows.Scan(&a.name, &a.source); e != nil {
			rows.Close()
			return nil, e
		}
		attrs = append(attrs, a)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	fields, e := (security.Service{DB: db}).Fields(ctx, s, "sys_users")
	if e != nil {
		return nil, e
	}
	for _, a := range attrs {
		parts := strings.Split(a.source, ".")
		if len(parts) != 2 || parts[0] != "SYS_USERS" {
			return nil, security.Invalid("用户变量来源尚未迁移：" + a.name)
		}
		key := strings.ToLower(parts[1])
		if !fields[key].Allowed || meta.Check("sys_users", key) != nil {
			continue
		}
		if _, reserved := result[a.name]; reserved {
			return nil, security.Invalid("变量覆盖系统保留名称")
		}
		var v any
		if e = db.QueryRow(ctx, "select "+meta.Quote(key)+" from sys_users where id=$1", actor).Scan(&v); e != nil {
			return nil, e
		}
		result[a.name] = v
	}
	return result, nil
}

type sequence struct {
	Next                          int64
	Last                          *time.Time
	Cycle, Format, Prefix, Suffix string
}

func sequenceValue(s sequence, now time.Time) (int64, string, error) {
	next := s.Next + 1
	if s.Last != nil {
		before := s.Last.UTC()
		reset := false
		switch s.Cycle {
		case "D":
			reset = before.Format("20060102") != now.UTC().Format("20060102")
		case "M":
			reset = before.Format("200601") != now.UTC().Format("200601")
		case "Y":
			reset = before.Year() != now.UTC().Year()
		case "N", "":
		default:
			return 0, "", security.Invalid("序号循环方式无效")
		}
		if reset {
			next = 1
		}
	}
	value, err := sequenceformat.Render(s.Format, next, now)
	if err != nil {
		return 0, "", security.Invalid(err.Error())
	}
	return next, s.Prefix + value + s.Suffix, nil
}
func loadSequence(ctx context.Context, db security.DB, id int64, lock bool) (sequence, error) {
	sql := `select coalesce(state.currentnext,0),state.lastdate,coalesce(cfg.cycletype,'N'),coalesce(cfg.vformat,''),
coalesce(cfg.prefix,''),coalesce(cfg.suffix,'')
 from xhsky_meta_state.sys_sequence state join xhsky_meta_runtime.sys_sequence cfg on cfg.id=state.id where cfg.id=$1 and cfg.isactive='Y'`
	if lock {
		sql += " FOR UPDATE OF state"
	}
	var s sequence
	e := db.QueryRow(ctx, sql, id).Scan(&s.Next, &s.Last, &s.Cycle, &s.Format, &s.Prefix, &s.Suffix)
	if e == pgx.ErrNoRows {
		return s, security.Missing("序号不存在或已停用")
	}
	return s, e
}

// AllocateNumber begins a transaction on db. With a pool it commits independently;
// with pgx.Tx it uses a savepoint and the caller's rollback also rolls back the number.
func AllocateNumber(ctx context.Context, db security.DB, id int64, key string, now time.Time) (string, error) {
	if len(key) < 8 || len(key) > 128 {
		return "", security.Invalid("取号请求键无效")
	}
	tx, e := db.Begin(ctx)
	if e != nil {
		return "", e
	}
	defer tx.Rollback(ctx)
	s, e := loadSequence(ctx, tx, id, true)
	if e != nil {
		return "", e
	}
	var previous string
	e = tx.QueryRow(ctx, "select value from b_sequence_request where sequence_id=$1 and request_key=$2", id, key).Scan(&previous)
	if e == nil {
		return previous, tx.Commit(ctx)
	}
	if e != pgx.ErrNoRows {
		return "", e
	}
	next, value, e := sequenceValue(s, now)
	if e != nil {
		return "", e
	}
	if _, e = tx.Exec(ctx, "update xhsky_meta_state.sys_sequence set currentnext=$1,lastdate=$2 where id=$3", next, now, id); e != nil {
		return "", e
	}
	if _, e = tx.Exec(ctx, "insert into b_sequence_request(sequence_id,request_key,value) values($1,$2,$3)", id, key, value); e != nil {
		return "", e
	}
	return value, tx.Commit(ctx)
}
func (h HTTP) registerRuntime(route func(string, Handler)) {
	route("GET /api/b/context", func(w http.ResponseWriter, r *http.Request) error {
		values, e := UserContext(r.Context(), h.DB(r), h.Actor(r))
		if e == nil {
			respond(w, values)
		}
		return e
	})
	route("GET /api/b/parameters/{name}", func(w http.ResponseWriter, r *http.Request) error {
		s, e := security.LoadSubject(r.Context(), h.DB(r), h.Actor(r))
		if e != nil {
			return e
		}
		d, e := (security.Service{DB: h.DB(r)}).Authorize(r.Context(), s, security.Resource{Table: "sys_param"}, security.Query)
		if e != nil {
			return e
		}
		if !d.Allowed {
			return security.Deny(d.Reason)
		}
		var fallback *string
		if r.URL.Query().Has("fallback") {
			v := r.URL.Query().Get("fallback")
			fallback = &v
		}
		value, e := Parameter(r.Context(), h.DB(r), s, r.PathValue("name"), fallback)
		if e == nil {
			respond(w, map[string]string{"value": value})
		}
		return e
	})
	for _, mode := range []string{"preview", "next"} {
		method := "GET"
		if mode == "next" {
			method = "POST"
		}
		route(method+" /api/b/sequences/{id}/"+mode, func(w http.ResponseWriter, r *http.Request) error {
			id, e := pathID(r, "id")
			if e != nil {
				return e
			}
			op := security.Query
			if mode == "next" {
				op = security.Modify
			}
			d, e := (security.Service{DB: h.DB(r)}).Authorize(r.Context(), security.Subject{UserID: h.Actor(r)},
				security.Resource{Table: "sys_sequence", ObjectID: &id}, op)
			if e != nil {
				return e
			}
			if !d.Allowed {
				return security.Deny(d.Reason)
			}
			var result string
			if mode == "preview" {
				s, e := loadSequence(r.Context(), h.DB(r), id, false)
				if e != nil {
					return e
				}
				_, result, e = sequenceValue(s, time.Now())
				if e != nil {
					return e
				}
			} else {
				var input struct {
					Key string `json:"request_key"`
				}
				if e = body(w, r, &input); e != nil {
					return e
				}
				result, e = AllocateNumber(r.Context(), h.Autonomous, id, input.Key, time.Now())
				if e != nil {
					return e
				}
			}
			respond(w, map[string]string{"value": result})
			return nil
		})
	}
	route("POST /api/b/publish", func(w http.ResponseWriter, r *http.Request) error {
		s, e := security.LoadSubject(r.Context(), h.DB(r), h.Actor(r))
		if e != nil {
			return e
		}
		if e = security.Capability(r.Context(), h.DB(r), s, "metadata.publish"); e != nil {
			return e
		}
		actor := h.Actor(r)
		if _, e = published.Publish(r.Context(), h.DB(r), &actor, fmt.Sprint(actor)); e != nil {
			return e
		}
		v, e := security.Version(r.Context(), h.DB(r))
		if e == nil {
			respond(w, v)
		}
		return e
	})
}
