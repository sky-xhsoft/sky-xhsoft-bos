package app

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"xh-sky/server/internal/meta"
)

func (a *App) loadViewForm(r *http.Request) (*Model, error) {
	if meta.FavoriteSource(r.PathValue("table")) == "" {
		return a.load(r, "Q")
	}
	return a.loadFavoriteForm(r, r.PathValue("table"), "Q")
}

func (a *App) loadFavoriteForm(r *http.Request, table, action string) (*Model, error) {
	m, err := a.model(r.Context(), table)
	if err != nil {
		return nil, err
	}
	if m.SourceKey == "" || !strings.Contains(m.Mask, "Q") || !strings.Contains(m.Mask, action) {
		return nil, fail(403, "收藏表单未开放此操作")
	}
	if err = a.resolveDefaults(r, m); err != nil {
		return nil, err
	}
	return m, nil
}

// Legacy clients send the service kind directly. Published forms additionally
// supply their form name and must use its current source and operation mask.
func (a *App) favoriteFormRequest(r *http.Request, kind, action string) (*Model, error) {
	form := r.URL.Query().Get("form")
	if form == "" {
		return nil, nil
	}
	if meta.FavoriteSource(form) != "favorites."+kind {
		return nil, fail(422, "收藏来源与表单不匹配")
	}
	return a.loadFavoriteForm(r, form, action)
}

func validateFavoriteInputs(m *Model, keys []string, creating bool) error {
	if m == nil {
		return nil
	}
	_, create, update := meta.FavoriteFields(m.SourceKey)
	allowed := update
	if creating {
		allowed = create
	}
	for _, key := range keys {
		f := m.field(key)
		if !slices.Contains(strings.Fields(allowed), key) || f == nil ||
			creating && !bit(f.Mask, 1) || !creating && (!bit(f.Mask, 3) || !f.Modifiable) {
			return fail(422, "收藏字段不可写："+key)
		}
	}
	return nil
}

// A published form submits a patch. Read the current owner's row and merge
// server-side, so made-up owner, link, version or hidden input values cannot be
// smuggled in as unchanged fields. The service rechecks the version when writing.
func (a *App) favoriteWriteValues(r *http.Request, m *Model, body *favoriteWrite) error {
	menu := m.SourceKey == meta.MenuFavoriteSource
	if body.Delete {
		return nil
	}
	if body.Create && (body.ID != 0 || body.Version != 0) || !menu && !body.Create && body.ID <= 0 {
		return fail(422, "收藏记录标识无效")
	}
	if err := validateFavoriteInputs(m, slices.Collect(maps.Keys(body.Values)), body.Create); err != nil {
		return err
	}
	row := favoriteEntry{ID: body.ID, Table: body.Table, Version: body.Version}
	if body.Create {
		_, create, _ := meta.FavoriteFields(m.SourceKey)
		for _, key := range strings.Fields(create) {
			f := m.field(key)
			if _, sent := body.Values[key]; !sent && f != nil && f.Default != nil {
				value, err := json.Marshal(f.Default)
				if err != nil {
					return err
				}
				if body.Values == nil {
					body.Values = map[string]json.RawMessage{}
				}
				body.Values[key] = value
			}
		}
	} else {
		var raw string
		var err error
		if menu {
			err = a.db(r.Context()).QueryRow(r.Context(), `select coalesce(p.value,'') from xhsky_favorite f
 left join ad_user_pref p on p.sys_user_id=f.user_id and p.module='t_menu_favorite' and p.name=f.table_name
 where f.user_id=$1 and f.table_name=$2 and coalesce(p.version,0)=$3`, current(r).ID, body.Table, body.Version).Scan(&raw)
			if err == nil && raw == "" {
				row.Active = true
				items, e := a.visibleMenu(r)
				if e != nil {
					return e
				}
				for _, item := range items {
					if item["table"] == body.Table {
						row.Name, _ = item["label"].(string)
						break
					}
				}
			}
		} else {
			err = a.db(r.Context()).QueryRow(r.Context(), `select value from ad_user_pref where id=$1 and sys_user_id=$2
 and module='t_link_favorite' and version=$3`, body.ID, current(r).ID, body.Version).Scan(&raw)
		}
		if err == pgx.ErrNoRows {
			return fail(409, "收藏不存在、不属于当前用户或已修改")
		}
		if err != nil {
			return err
		}
		if raw != "" {
			if err = json.Unmarshal([]byte(raw), &row); err != nil {
				return err
			}
		}
		row.ID, row.Table, row.Version = body.ID, body.Table, body.Version
	}
	raw, err := json.Marshal(body.Values)
	if err != nil {
		return err
	}
	if row.Target == "" && !menu {
		row.Target = "_self"
	}
	if string(raw) != "null" && json.Unmarshal(raw, &row) != nil {
		return fail(422, "收藏字段值类型无效")
	}
	for key, raw := range body.Values {
		f := m.field(key)
		var value string
		if f.MaxLength > 0 && json.Unmarshal(raw, &value) == nil && utf8.RuneCountInString(value) > f.MaxLength {
			return fail(422, "收藏字段长度超出限制："+key)
		}
	}
	body.favoriteEntry = row
	return nil
}

type favoriteOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

func (a *App) favoriteOptions(r *http.Request, m *Model) error {
	m.SourceOptions = map[string][]favoriteOption{}
	for _, key := range []string{"type", "target"} {
		if f := m.field(key); f != nil && f.OptionGroup != 0 {
			rows, err := a.db(r.Context()).Query(r.Context(), `select value,coalesce(description,value)
 from xhsky_meta_runtime.sys_limitvalue where sys_limitvalue_group_id=$1 and isactive='Y' order by orderno,id`, f.OptionGroup)
			if err != nil {
				return err
			}
			opts, err := pgx.CollectRows(rows, pgx.RowToStructByPos[favoriteOption])
			if err != nil {
				return err
			}
			m.SourceOptions[key] = opts
		}
	}
	return nil
}
