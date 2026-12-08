package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/security"
)

func (a *App) favorites(w http.ResponseWriter, r *http.Request) error {
	if r.Method == "POST" {
		var body struct {
			Table  string `json:"table"`
			Report int64  `json:"report_id"`
		}
		if e := decode(w, r, &body); e != nil {
			return e
		}
		if body.Report != 0 {
			items, err := a.visibleMenu(r)
			if err != nil {
				return err
			}
			key := ""
			for _, item := range items {
				target, ok := item["target"].(navigationTarget)
				if ok && target.Report == body.Report && (body.Table == "" || body.Table == item["table"]) {
					key = str(item["table"])
					break
				}
			}
			if key == "" {
				return fail(403, "报表入口未发布或不可访问")
			}
			body.Table = key
		} else if e := a.allowFavorite(r, body.Table); e != nil {
			return e
		}
		if _, e := a.db(r.Context()).Exec(r.Context(), "insert into xhsky_favorite(user_id,table_name) values($1,$2) ON CONFLICT DO NOTHING",
			current(r).ID, body.Table); e != nil {
			return e
		}
		write(w, 200, map[string]bool{"ok": true})
		return nil
	}
	if r.Method == "DELETE" {
		tx, e := a.db(r.Context()).Begin(r.Context())
		if e != nil {
			return e
		}
		defer tx.Rollback(r.Context())
		if _, e = tx.Exec(r.Context(), "delete from xhsky_favorite where user_id=$1 and table_name=$2", current(r).ID, r.PathValue("table")); e != nil {
			return e
		}
		if _, e = tx.Exec(r.Context(), `delete from ad_user_pref where sys_user_id=$1
 and module='t_menu_favorite' and name=$2`, current(r).ID, r.PathValue("table")); e != nil {
			return e
		}
		if e = tx.Commit(r.Context()); e != nil {
			return e
		}
		write(w, 200, map[string]bool{"ok": true})
		return nil
	}
	rows, e := a.db(r.Context()).Query(r.Context(), favoritesSQL, current(r).ID)
	if e != nil {
		return e
	}
	defer rows.Close()
	data := []map[string]string{}
	for rows.Next() {
		var name string
		if e = rows.Scan(&name); e != nil {
			return e
		}
		data = append(data, map[string]string{"table": name})
	}
	if e = rows.Err(); e != nil {
		return e
	}
	rows.Close()
	items, e := a.visibleMenu(r)
	if e != nil {
		return e
	}
	labels := map[string]string{}
	for _, item := range items {
		labels[item["table"].(string)] = item["label"].(string)
	}
	metadata := map[string]favoriteEntry{}
	prefRows, err := a.db(r.Context()).Query(r.Context(), "select name,value from ad_user_pref where sys_user_id=$1 and module='t_menu_favorite'", current(r).ID)
	if err != nil {
		return err
	}
	for prefRows.Next() {
		var name, raw string
		if err = prefRows.Scan(&name, &raw); err != nil {
			prefRows.Close()
			return err
		}
		var entry favoriteEntry
		if err = json.Unmarshal([]byte(raw), &entry); err != nil {
			prefRows.Close()
			return err
		}
		metadata[name] = entry
	}
	err = prefRows.Err()
	prefRows.Close()
	if err != nil {
		return err
	}
	visible := []map[string]string{}
	for _, v := range data {
		if label, ok := labels[v["table"]]; ok {
			v["label"] = label
			if entry, ok := metadata[v["table"]]; ok {
				if !entry.Active {
					continue
				}
				v["label"] = entry.Name
			}
			visible = append(visible, v)
		}
	}
	sort.SliceStable(visible, func(i, j int) bool { return metadata[visible[i]["table"]].Order < metadata[visible[j]["table"]].Order })
	write(w, 200, visible)
	return nil
}

func (a *App) allowFavorite(r *http.Request, table string) error {
	items, err := a.visibleMenu(r)
	if err != nil {
		return err
	}
	for _, item := range items {
		if item["table"] == table {
			return nil
		}
	}
	return fail(403, "收藏入口未发布或不可访问")
}

func (a *App) views(w http.ResponseWriter, r *http.Request) error {
	m, e := a.loadViewForm(r)
	if e != nil {
		return e
	}
	var body struct {
		View          Layout `json:"view"`
		Default       bool   `json:"default"`
		DefaultID     *int64 `json:"default_id"`
		Mode          string `json:"mode"`
		Expected      string `json:"expected"`
		SystemDefault bool   `json:"system_default"`
	}
	if e = decode(w, r, &body); e != nil {
		return e
	}
	if body.View.ID > 0 || body.SystemDefault {
		w.Header().Set("X-XHSKY-Metadata-Draft", "true")
	}
	if body.Mode != "" && body.Mode != "create" && body.Mode != "update" && body.Mode != "delete" {
		return fail(422, "视图操作无效")
	}
	tx, e := a.db(r.Context()).Begin(r.Context())
	if e != nil {
		return e
	}
	defer tx.Rollback(r.Context())
	var id int64
	if body.DefaultID != nil {
		id = *body.DefaultID
		valid := false
		for _, l := range m.Layouts {
			if l.ID == id {
				valid = true
			}
		}
		var exists bool
		const statement = `select exists(select 1 from ` + runtimeUserViews + ` v
 join xhsky_user owner on owner.id=v.user_id join xhsky_user me on me.id=$1
 where v.table_name=$2 and -v.id=$3 and
 (v.user_id=$1 or (v.config->>'shared'='true' and owner.sys_client_id=me.sys_client_id)))`
		if e = tx.QueryRow(r.Context(), statement, current(r).ID, m.Name, id).Scan(&exists); e != nil {
			return e
		}
		if !valid && !exists {
			return fail(422, "默认视图不存在")
		}
	} else {
		v := &body.View
		if body.Mode == "delete" {
			if e = a.deleteView(r, tx, m, v.ID, body.Expected); e != nil {
				return e
			}
			if e = tx.Commit(r.Context()); e != nil {
				return e
			}
			write(w, 200, map[string]any{"id": m.DefaultLayout})
			return nil
		}
		if strings.TrimSpace(v.Name) == "" || v.Name == "DEFAULT" || len([]rune(v.Name)) > 255 || len(v.Selections) == 0 {
			return fail(422, "视图名称和列表字段必填")
		}
		// querydef.jsp: column links come from the field tree, including reference
		// chains (TABLE.COL;COL2); each must compile for this user.
		for _, items := range [][]Selection{v.Conditions, v.Selections} {
			seen := map[string]bool{}
			for i := range items {
				key, ok := a.viewItemKey(r, m, items[i].C)
				if !ok || seen[key] || strings.TrimSpace(items[i].D) == "" {
					return fail(422, "视图字段未发布、重复或引用不匹配")
				}
				items[i].Key = key
				seen[key] = true
			}
		}
		for _, o := range v.Orders {
			if _, ok := a.viewItemKey(r, m, o.C); !ok {
				return fail(422, "视图排序字段未发布")
			}
		}
		if v.Shared || (body.Mode == "update" && v.ID > 0) {
			excludeID := int64(0)
			if body.Mode == "update" {
				excludeID = v.ID
			}
			if e = a.uniqueSharedViewName(r, tx, m, v.Name, excludeID); e != nil {
				return e
			}
		}
		if body.Mode == "update" {
			id, e = a.updateView(r, tx, m, *v, body.Expected)
			if e != nil {
				return e
			}
		} else {
			if v.Shared {
				if e = a.sharedViewPermission(r, m); e != nil {
					return e
				}
			}
			v.ID = 0
			v.Revision = ""
			b, e := json.Marshal(v)
			if e != nil {
				return e
			}
			const statement = `insert into xhsky_user_view(user_id,table_name,config)
	values($1,$2,$3) returning -id`
			if e = tx.QueryRow(r.Context(), statement, current(r).ID, m.Name, string(b)).Scan(&id); e != nil {
				return e
			}
			if v.Shared {
				if e = security.Bump(r.Context(), tx); e != nil {
					return e
				}
			}
		}
	}
	if body.SystemDefault {
		if e = a.systemViewDefault(r, tx, m, id); e != nil {
			return e
		}
	}
	if body.Default || body.DefaultID != nil {
		if _, e = tx.Exec(r.Context(), defaultViewSQL, current(r).ID, m.Name, id); e != nil {
			return e
		}
	}
	if e = tx.Commit(r.Context()); e != nil {
		return e
	}
	write(w, 200, map[string]any{"id": id})
	return nil
}

const runtimeUserViews = `public.xhsky_user_view`

func (a *App) personalViews(r *http.Request, m *Model) error {
	rows, e := a.db(r.Context()).Query(r.Context(), `select -v.id,v.config from `+runtimeUserViews+` v
 join public.xhsky_user owner on owner.id=v.user_id join public.xhsky_user me on me.id=$1
 where v.table_name=$2 and (v.user_id=$1 or (v.config->>'shared'='true' and owner.sys_client_id=me.sys_client_id))
 order by v.id`, current(r).ID, m.Name)
	if e != nil {
		return e
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var b []byte
		var l Layout
		if e = rows.Scan(&id, &b); e != nil {
			return e
		}
		if e = json.Unmarshal(b, &l); e != nil {
			return e
		}
		l.ID = id
		l.Revision = viewRevision(l)
		if m.SourceKey != "" {
			for _, items := range [][]Selection{l.Conditions, l.Selections} {
				for i := range items {
					if key, ok := a.viewItemKey(r, m, items[i].C); ok {
						items[i].Key = key
					}
				}
			}
		}
		m.applyRefLabels(&l)
		m.Layouts = append(m.Layouts, l)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	e = a.db(r.Context()).QueryRow(r.Context(), "select view_id from xhsky_default_view where user_id=$1 and table_name=$2",
		current(r).ID, m.Name).Scan(&m.DefaultLayout)
	if e == pgx.ErrNoRows {
		if len(m.Layouts) > 0 {
			m.DefaultLayout = m.Layouts[0].ID
		}
		return nil
	}
	if e == nil {
		m.DefaultSource = "personal"
	}
	return e
}

func viewRevision(v Layout) string {
	v.ID = 0
	v.Revision = ""
	v.Conditions = append([]Selection{}, v.Conditions...)
	for i := range v.Conditions {
		v.Conditions[i].Key = ""
	}
	v.Selections = append([]Selection{}, v.Selections...)
	for i := range v.Selections {
		v.Selections[i].Key = ""
	}
	b, _ := json.Marshal(v)
	hash := sha256.Sum256(b)
	return hex.EncodeToString(hash[:])
}
