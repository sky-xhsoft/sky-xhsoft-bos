package app

import (
	"encoding/json"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
	"xh-sky/server/internal/security"
)

type favoriteEntry struct {
	ID       int64  `json:"id"`
	Table    string `json:"table,omitempty"`
	Name     string `json:"name"`
	Link     string `json:"link"`
	IsReport bool   `json:"is_report"`
	Target   string `json:"target"`
	Order    int    `json:"order"`
	Public   bool   `json:"public"`
	Active   bool   `json:"active"`
	Owner    int64  `json:"owner"`
	Version  int64  `json:"version"`
	Created  string `json:"created,omitempty"`
	Modified string `json:"modified"`
	Writable bool   `json:"writable"`
}

type favoriteWrite struct {
	favoriteEntry
	Delete bool                       `json:"delete"`
	Create bool                       `json:"create"`
	Values map[string]json.RawMessage `json:"values"`
}

// Personal menu metadata and bookmarks reuse the existing user preference store.
// The preference ID is a runtime row ID, not a metadata publishing ID.
func (a *App) manageFavorites(w http.ResponseWriter, r *http.Request) error {
	kind := r.URL.Query().Get("kind")
	if kind != "menu" && kind != "link" {
		return fail(400, "收藏夹类型无效")
	}
	module := "t_" + kind + "_favorite"
	if r.Method == "GET" {
		if _, err := a.favoriteFormRequest(r, kind, "Q"); err != nil {
			return err
		}
		entries := []favoriteEntry{}
		if kind == "menu" {
			items, err := a.visibleMenu(r)
			if err != nil {
				return err
			}
			reports := map[string]bool{}
			labels := map[string]string{}
			for _, item := range items {
				labels[item["table"].(string)] = item["label"].(string)
				if target, ok := item["target"].(navigationTarget); ok {
					reports[str(item["table"])] = target.Report > 0
				}
			}
			rows, err := a.db(r.Context()).Query(r.Context(), `select f.table_name,coalesce(p.value,''),coalesce(p.version,0) from xhsky_favorite f left join
 ad_user_pref p on p.sys_user_id=f.user_id and p.module='t_menu_favorite' and p.name=f.table_name where
 f.user_id=$1 order by f.table_name`, current(r).ID)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var table, raw string
				var version int64
				if err = rows.Scan(&table, &raw, &version); err != nil {
					return err
				}
				v := favoriteEntry{Table: table, Name: labels[table], Link: "table:" + table, Active: true}
				if raw != "" {
					if err = json.Unmarshal([]byte(raw), &v); err != nil {
						return err
					}
				}
				v.Table = table
				v.IsReport = reports[table] || strings.HasPrefix(table, "ba_report_")
				v.Version = version
				v.Owner = current(r).ID
				v.Writable = true
				if v.Name == "" {
					v.Name = table + "（入口不可访问）"
				}
				entries = append(entries, v)
			}
			if err = rows.Err(); err != nil {
				return err
			}
		} else {
			rows, err := a.db(r.Context()).Query(r.Context(), `select p.id,p.value,p.version,p.sys_user_id from ad_user_pref p join xhsky_user u on u.id=p.sys_user_id
 join xhsky_user me on me.id=$1 where p.module='t_link_favorite' and (p.sys_user_id=$1 or
 (u.sys_client_id=me.sys_client_id and u.isactive='Y' and p.value::jsonb->>'public'='true')) order by
 p.id`, current(r).ID)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var v favoriteEntry
				var raw string
				if err = rows.Scan(&v.ID, &raw, &v.Version, &v.Owner); err != nil {
					return err
				}
				id, version, owner := v.ID, v.Version, v.Owner
				if err = json.Unmarshal([]byte(raw), &v); err != nil {
					return err
				}
				v.ID = id
				v.Version = version
				v.Owner = owner
				v.Writable = owner == current(r).ID
				entries = append(entries, v)
			}
			if err = rows.Err(); err != nil {
				return err
			}
		}
		sort.SliceStable(entries, func(i, j int) bool { return entries[i].Order < entries[j].Order })
		write(w, 200, entries)
		return nil
	}
	var body favoriteWrite
	if err := decode(w, r, &body); err != nil {
		return err
	}
	action := "M"
	if body.Delete {
		action = "D"
	} else if body.Create {
		action = "A"
	}
	model, err := a.favoriteFormRequest(r, kind, action)
	if err != nil {
		return err
	}
	if model != nil {
		if err = a.favoriteWriteValues(r, model, &body); err != nil {
			return err
		}
	}
	maxName := 200
	if kind == "link" {
		maxName = 30
	}
	if !body.Delete && (strings.TrimSpace(body.Name) == "" || len([]rune(body.Name)) > maxName) {
		return fail(422, "收藏名称必填或长度超出限制")
	}
	if kind == "link" && body.Public && !body.Delete {
		sub, err := security.LoadSubject(r.Context(), a.db(r.Context()), current(r).ID)
		if err != nil {
			return err
		}
		if err = security.Capability(r.Context(), a.db(r.Context()), sub, "metadata.publish"); err != nil {
			return fail(403, "当前用户没有公开链接的权限")
		}
	}
	if !body.Delete && len([]rune(body.Link)) > 1000 {
		return fail(422, "菜单链接不能超过1000字")
	}
	tx, err := a.db(r.Context()).Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context())
	if kind == "menu" {
		// Creation and subsequent metadata writes share the same per-user lock.
		if _, err = tx.Exec(r.Context(), "select id from xhsky_user where id=$1 for update", current(r).ID); err != nil {
			return err
		}
		var exists bool
		if err = tx.QueryRow(r.Context(),
			"select exists(select 1 from xhsky_favorite where user_id=$1 and table_name=$2)",
			current(r).ID, body.Table).Scan(&exists); err != nil {
			return err
		}
		if exists && body.Create {
			return fail(409, "菜单已收藏")
		}
		if !exists {
			if body.Delete || body.Version != 0 || model != nil && !body.Create {
				return fail(404, "收藏不存在")
			}
			if err = a.allowFavorite(r, body.Table); err != nil {
				return err
			}
			if _, err = tx.Exec(r.Context(), "insert into xhsky_favorite(user_id,table_name) values($1,$2)", current(r).ID, body.Table); err != nil {
				return err
			}
		}
		var version int64
		if err = tx.QueryRow(r.Context(),
			"select coalesce((select version from ad_user_pref where sys_user_id=$1 and module=$2 and name=$3),0)",
			current(r).ID, module, body.Table).Scan(&version); err != nil {
			return err
		}
		if version != body.Version {
			return fail(409, "收藏已修改，请刷新")
		}
		if body.Delete {
			_, err = tx.Exec(r.Context(), "delete from xhsky_favorite where user_id=$1 and table_name=$2", current(r).ID, body.Table)
			if err != nil {
				return err
			}
			_, err = tx.Exec(r.Context(), "delete from ad_user_pref where sys_user_id=$1 and module=$2 and name=$3", current(r).ID, module, body.Table)
		} else {
			if err = a.allowFavorite(r, body.Table); err != nil {
				return err
			}
			v := favoriteEntry{Table: body.Table, Name: strings.TrimSpace(body.Name), Link: "table:" + body.Table,
				Order: body.Order, Active: body.Active,
				Modified: time.Now().UTC().Format(time.RFC3339), Created: time.Now().UTC().Format(time.RFC3339)}
			raw, _ := json.Marshal(v)
			_, err = tx.Exec(r.Context(), `insert into ad_user_pref(sys_user_id,module,name,value) values($1,$2,$3,$4) on
 conflict(sys_user_id,module,name) do update set value=jsonb_set(excluded.value::jsonb,'{created}',
 coalesce(ad_user_pref.value::jsonb->'created',excluded.value::jsonb->'created'))::text,
 version=ad_user_pref.version+1`, current(r).ID, module, body.Table, string(raw))
		}
	} else {
		if !body.Delete {
			parsed, e := url.Parse(body.Link)
			if e != nil || (parsed.Scheme != "http" && parsed.Scheme != "https" && parsed.Scheme != "file" && parsed.Scheme != "table") ||
				((parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host == "") {
				return fail(422, "菜单链接仅支持http、https、file或table")
			}
			if parsed.Scheme == "table" {
				if err = a.allowFavorite(r, strings.TrimPrefix(body.Link, "table:")); err != nil {
					return err
				}
			}
			switch body.Target {
			case "_self", "_blank", "_parent", "_top", "_popup":
			default:
				return fail(422, "目标窗口无效")
			}
		}
		v := favoriteEntry{Name: strings.TrimSpace(body.Name), Link: body.Link, Target: body.Target,
			Order: body.Order, Active: body.Active, Public: body.Public,
			Modified: time.Now().UTC().Format(time.RFC3339), Created: time.Now().UTC().Format(time.RFC3339)}
		raw, _ := json.Marshal(v)
		if body.ID == 0 && !body.Delete {
			err = tx.QueryRow(r.Context(), `insert into ad_user_pref(sys_user_id,module,name,value) values($1,$2,'link-'||gen_random_uuid(),$3)
 returning id`, current(r).ID, module, string(raw)).Scan(&body.ID)
		} else {
			var rows int64
			if body.Delete {
				tag, e := tx.Exec(r.Context(),
					"delete from ad_user_pref where id=$1 and sys_user_id=$2 and module=$3 and version=$4",
					body.ID, current(r).ID, module, body.Version)
				err = e
				rows = tag.RowsAffected()
			} else {
				tag, e := tx.Exec(r.Context(),
					`update ad_user_pref set value=jsonb_set($1::jsonb,'{created}',
 coalesce(value::jsonb->'created',$1::jsonb->'created'))::text,version=version+1
 where id=$2 and sys_user_id=$3 and module=$4 and version=$5`,
					string(raw),
					body.ID, current(r).ID, module, body.Version)
				err = e
				rows = tag.RowsAffected()
			}
			if err == nil && rows != 1 {
				return fail(409, "收藏不存在、不属于当前用户或已修改")
			}
		}
	}
	if err != nil {
		return err
	}
	if err = tx.Commit(r.Context()); err != nil {
		return err
	}
	write(w, 200, map[string]any{"ok": true, "id": body.ID})
	return nil
}
