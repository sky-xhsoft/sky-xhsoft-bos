package app

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"
)

// Reordering is one transaction: every displayed version must still belong to
// the current user. A conflict rolls back all ranks, including newly made prefs.
func (a *App) reorderFavorites(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Kind  string `json:"kind"`
		Items []struct {
			ID      int64  `json:"id"`
			Table   string `json:"table"`
			Version int64  `json:"version"`
			Order   int    `json:"order"`
		} `json:"items"`
	}
	if err := decode(w, r, &body); err != nil {
		return err
	}
	if (body.Kind != "menu" && body.Kind != "link") || len(body.Items) == 0 || len(body.Items) > 1000 {
		return fail(422, "收藏排序请求无效")
	}
	form, err := a.favoriteFormRequest(r, body.Kind, "M")
	if err != nil {
		return err
	}
	if err = validateFavoriteInputs(form, []string{"order"}, false); err != nil {
		return err
	}
	labels := map[string]string{}
	if body.Kind == "menu" {
		items, err := a.visibleMenu(r)
		if err != nil {
			return err
		}
		for _, item := range items {
			labels[item["table"].(string)] = item["label"].(string)
		}
	}
	tx, err := a.db(r.Context()).Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context())
	if _, err = tx.Exec(r.Context(), "select id from xhsky_user where id=$1 for update", current(r).ID); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, item := range body.Items {
		key := item.Table
		if body.Kind == "link" {
			key = strconv.FormatInt(item.ID, 10)
		}
		if seen[key] {
			return fail(422, "排序记录重复")
		}
		seen[key] = true
		var raw string
		var version int64
		if body.Kind == "menu" {
			if labels[item.Table] == "" {
				return fail(403, "收藏入口不可访问")
			}
			err = tx.QueryRow(r.Context(), `select coalesce(p.value,''),coalesce(p.version,0) from xhsky_favorite f
left join ad_user_pref p on p.sys_user_id=f.user_id and p.module='t_menu_favorite' and p.name=f.table_name
where f.user_id=$1 and f.table_name=$2`, current(r).ID, item.Table).Scan(&raw, &version)
		} else {
			err = tx.QueryRow(r.Context(), `select value,version from ad_user_pref where id=$1 and sys_user_id=$2
and module='t_link_favorite' for update`, item.ID, current(r).ID).Scan(&raw, &version)
		}
		if err != nil || version != item.Version {
			return fail(409, "收藏不存在、不属于当前用户或已修改，请刷新")
		}
		now := time.Now().UTC().Format(time.RFC3339)
		value := favoriteEntry{Table: item.Table, Name: labels[item.Table], Link: "table:" + item.Table, Active: true, Created: now}
		if raw != "" {
			if err = json.Unmarshal([]byte(raw), &value); err != nil {
				return err
			}
		}
		value.Order, value.Modified = item.Order, now
		data, err := json.Marshal(value)
		if err != nil {
			return err
		}
		if body.Kind == "menu" {
			_, err = tx.Exec(r.Context(), `insert into ad_user_pref(sys_user_id,module,name,value) values($1,'t_menu_favorite',$2,$3)
on conflict(sys_user_id,module,name) do update set value=excluded.value,version=ad_user_pref.version+1`, current(r).ID, item.Table, string(data))
		} else {
			_, err = tx.Exec(r.Context(), "update ad_user_pref set value=$1,version=version+1 where id=$2", string(data), item.ID)
		}
		if err != nil {
			return err
		}
	}
	if err = tx.Commit(r.Context()); err != nil {
		return err
	}
	write(w, 200, map[string]bool{"ok": true})
	return nil
}
