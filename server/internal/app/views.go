package app

import (
	"encoding/json"
	"net/http"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/security"
)

func (a *App) sharedViewPermission(r *http.Request, m *Model) error {
	sub, err := security.LoadSubject(r.Context(), a.db(r.Context()), current(r).ID)
	if err != nil {
		return err
	}
	if err = security.Capability(r.Context(), a.db(r.Context()), sub, "metadata.publish"); err != nil {
		return err
	}
	return a.authorizeRecord(r, "sys_table", "M", m.ID)
}
func (a *App) updateView(r *http.Request, tx pgx.Tx, m *Model, v Layout, expected string) (int64, error) {
	id := v.ID
	if id == 0 {
		return 0, fail(422, "标准视图不能覆盖，请另存为")
	}
	var raw []byte
	var layouts []json.RawMessage
	index := -1
	if id < 0 {
		var owner int64
		err := tx.QueryRow(r.Context(), `select v.config,v.user_id from xhsky_user_view v
 join xhsky_user o on o.id=v.user_id join xhsky_user me on me.id=$3
 where v.id=$1 and v.table_name=$2 and o.sys_client_id=me.sys_client_id for update of v`,
			-id, m.Name, current(r).ID).Scan(&raw, &owner)
		if err == pgx.ErrNoRows {
			return 0, fail(404, "个人视图不存在")
		}
		if err != nil {
			return 0, err
		}
		var previous Layout
		if err = json.Unmarshal(raw, &previous); err != nil {
			return 0, err
		}
		if previous.Shared {
			if err = a.sharedViewPermission(r, m); err != nil {
				return 0, err
			}
		} else if owner != current(r).ID {
			return 0, fail(404, "个人视图不属于当前用户")
		}
		if v.Shared != previous.Shared {
			return 0, fail(422, "共享属性请通过另存为设置")
		}

	} else {
		if err := a.sharedViewPermission(r, m); err != nil {
			return 0, err
		}
		if err := tx.QueryRow(r.Context(), "select xhsky_layouts from sys_table where id=$1 for update", m.ID).Scan(&raw); err != nil {
			return 0, err
		}
		if err := json.Unmarshal(raw, &layouts); err != nil {
			return 0, err
		}
		for i, item := range layouts {
			var l Layout
			if err := json.Unmarshal(item, &l); err != nil {
				return 0, err
			}
			if l.ID == id {
				index = i
				raw = item
				break
			}
		}
		if index < 0 {
			return 0, fail(404, "共享视图不存在")
		}
	}
	var previous Layout
	if err := json.Unmarshal(raw, &previous); err != nil {
		return 0, err
	}
	if expected == "" || expected != viewRevision(previous) {
		return 0, fail(409, "视图已更新，请重新打开后修改")
	}
	v.Revision = ""
	v.ID = 0
	raw, _ = json.Marshal(v)
	if id < 0 {
		_, err := tx.Exec(r.Context(), "update xhsky_user_view set config=$1 where id=$2", raw, -id)
		if err != nil {
			return id, err
		}
		if v.Shared {
			return id, security.Bump(r.Context(), tx)
		}
		return id, nil
	}
	v.ID = id
	archived := map[string]json.RawMessage{}
	if err := json.Unmarshal(layouts[index], &archived); err != nil {
		return 0, err
	}
	updated, _ := json.Marshal(v)
	properties := map[string]json.RawMessage{}
	_ = json.Unmarshal(updated, &properties)
	for key, value := range properties {
		archived[key] = value
	}
	layouts[index], _ = json.Marshal(archived)
	raw, _ = json.Marshal(layouts)
	if _, err := tx.Exec(r.Context(), "update sys_table set xhsky_layouts=$1 where id=$2", raw, m.ID); err != nil {
		return 0, err
	}
	return id, security.Bump(r.Context(), tx)
}
func (a *App) deleteView(r *http.Request, tx pgx.Tx, m *Model, id int64, expected string) error {
	if id == 0 {
		return fail(422, "标准视图不能删除")
	}
	if id > 0 {
		return a.deleteSharedView(r, tx, m, id, expected)
	}
	var raw []byte
	var owner int64
	err := tx.QueryRow(r.Context(), `select v.config,v.user_id from xhsky_user_view v
 join xhsky_user o on o.id=v.user_id join xhsky_user me on me.id=$3
 where v.id=$1 and v.table_name=$2 and o.sys_client_id=me.sys_client_id for update of v`,
		-id, m.Name, current(r).ID).Scan(&raw, &owner)
	if err == pgx.ErrNoRows {
		return fail(404, "个人视图不存在")
	}
	if err != nil {
		return err
	}
	var previous Layout
	if err = json.Unmarshal(raw, &previous); err != nil {
		return err
	}
	if previous.Shared {
		if err = a.sharedViewPermission(r, m); err != nil {
			return err
		}
	} else if owner != current(r).ID {
		return fail(404, "个人视图不属于当前用户")
	}

	if expected == "" || expected != viewRevision(previous) {
		return fail(409, "视图已更新，请重新打开")
	}
	if _, err = tx.Exec(r.Context(), "delete from xhsky_default_view where user_id=$1 and table_name=$2 and view_id=$3", current(r).ID, m.Name, id); err != nil {
		return err
	}
	if previous.Shared {
		if _, err = tx.Exec(r.Context(), "delete from xhsky_default_view where table_name=$1 and view_id=$2", m.Name, id); err != nil {
			return err
		}
		if _, err = tx.Exec(r.Context(), `update b_display_binding set default_layout=0,revision=revision+1
 where table_name=$1 and default_layout=$2`, m.Name, id); err != nil {
			return err
		}
	}
	_, err = tx.Exec(r.Context(), "delete from xhsky_user_view where id=$1", -id)
	if err != nil {
		return err
	}
	if previous.Shared {
		return security.Bump(r.Context(), tx)
	}
	return nil
}
func (a *App) systemViewDefault(r *http.Request, tx pgx.Tx, m *Model, id int64) error {
	if id == 0 {
		return fail(422, "标准视图不能设为系统默认")
	}
	if id < 0 {
		var shared bool
		if err := tx.QueryRow(r.Context(), `select coalesce((config->>'shared')::boolean,false)
 from xhsky_user_view where id=$1 and table_name=$2`, -id, m.Name).Scan(&shared); err != nil {
			return err
		}
		if !shared {
			return fail(422, "系统默认不能使用个人视图")
		}
	}
	if err := a.sharedViewPermission(r, m); err != nil {
		return err
	}
	_, err := tx.Exec(r.Context(), `insert into b_display_binding(table_name,default_layout) values($1,$2)
 on conflict(table_name) do update set default_layout=excluded.default_layout,revision=b_display_binding.revision+1`, m.Name, id)
	if err != nil {
		return err
	}
	return security.Bump(r.Context(), tx)
}

func (a *App) deleteSharedView(r *http.Request, tx pgx.Tx, m *Model, id int64, expected string) error {
	if err := a.sharedViewPermission(r, m); err != nil {
		return err
	}
	var raw []byte
	if err := tx.QueryRow(r.Context(), "select xhsky_layouts from sys_table where id=$1 for update", m.ID).Scan(&raw); err != nil {
		return err
	}
	var layouts []json.RawMessage
	if err := json.Unmarshal(raw, &layouts); err != nil {
		return err
	}
	found := false
	remaining := []json.RawMessage{}
	for _, item := range layouts {
		var layout Layout
		if err := json.Unmarshal(item, &layout); err != nil {
			return err
		}
		if layout.ID != id {
			remaining = append(remaining, item)
			continue
		}
		found = true
		if expected == "" || expected != viewRevision(layout) {
			return fail(409, "视图已更新，请重新打开")
		}
	}
	if !found {
		return fail(404, "共享视图不存在")
	}
	if len(remaining) == 0 {
		return fail(422, "至少保留一个系统视图")
	}
	raw, _ = json.Marshal(remaining)
	if _, err := tx.Exec(r.Context(), "update sys_table set xhsky_layouts=$1 where id=$2", raw, m.ID); err != nil {
		return err
	}
	if _, err := tx.Exec(r.Context(), "delete from xhsky_default_view where table_name=$1 and view_id=$2", m.Name, id); err != nil {
		return err
	}
	if _, err := tx.Exec(r.Context(), `update b_display_binding set default_layout=0,revision=revision+1
 where table_name=$1 and default_layout=$2`, m.Name, id); err != nil {
		return err
	}
	return security.Bump(r.Context(), tx)
}

// AD_QUERYLIST's original unique key is (NAME, SYS_TABLE_ID). Private namespaces
// remain compatible with R0; publication keeps the original table-wide uniqueness.
func (a *App) uniqueSharedViewName(r *http.Request, tx pgx.Tx, m *Model, name string, exclude int64) error {
	var duplicate bool
	err := tx.QueryRow(r.Context(), `select exists(select 1 from sys_table t,
 lateral jsonb_array_elements(t.xhsky_layouts) l where t.id=$1 and l->>'name'=$2 and (l->>'id')::bigint<>$3)
 or exists(select 1 from xhsky_user_view v join xhsky_user o on o.id=v.user_id join xhsky_user me on me.id=$4
 where v.table_name=$5 and v.config->>'shared'='true' and v.config->>'name'=$2
 and -v.id<>$3 and o.sys_client_id=me.sys_client_id)`, m.ID, name, exclude, current(r).ID, m.Name).Scan(&duplicate)
	if err != nil {
		return err
	}
	if duplicate {
		return fail(409, "当前表已存在同名共享视图")
	}
	return nil
}
