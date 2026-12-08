package app

import (
	"net/http"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

type Display struct {
	List   map[string]any `json:"list"`
	Object map[string]any `json:"object"`
}

// Presentation config never supplies fields, row filters or write capability.
// Those remain properties of the chosen QLC and the current security model.
func (a *App) presentation(r *http.Request, m *Model) error {
	bindings, err := meta.PublishedUI(r.Context(), a.db(r.Context()), m.ID)
	if err != nil {
		return err
	}
	if t, ok, parseErr := meta.ParseNavURL(m.Page); ok && parseErr == nil {
		target, err := a.formURLTarget(r, t)
		if err != nil {
			return err
		}
		m.PageTarget = &target
	}
	m.UI = map[string]any{}
	if m.SourceKey != "" {
		m.UI["controlled-source"] = true
	}
	for _, b := range bindings {
		switch b.Component {
		case "text":
			m.UI[b.Slot] = b.Props["text"]
		case "managed-page":
			if m.Page != "" {
				continue
			}
			var target navigationTarget
			err = a.db(r.Context()).QueryRow(r.Context(), `select lower(t.name) from xhsky_meta_runtime.sys_table t
     join xhsky_meta_runtime.sys_form_ui_binding native on native.sys_table_id=t.id and native.slot='page'
      and native.isactive='Y' and native.component_key<>'managed-page'
     where t.id=$1 and t.isactive='Y'`, number(b.Props["target_id"])).Scan(&target.Table)
			if err == pgx.ErrNoRows {
				return fail(404, "受管页面目标未启用")
			}
			if err != nil {
				return err
			}
			if err = a.allow(r, target.Table, "Q"); err != nil {
				return err
			}
			m.Page, m.PageTarget = meta.ManagedPage, &target
		case "bc-report-file", "ba-template-fields":
			// The attachment field comes from the binding, not from the component.
			if field, ok := b.Props["file_field"].(string); ok {
				m.UI["file_field"] = field
			}
		case "download-tools":
			var source map[string]string
			err = a.db(r.Context()).QueryRow(r.Context(), `select jsonb_build_object('table',lower(t.name)) ||
              (select jsonb_object_agg(replace(p.key,'_id',''),lower(c.dbname)) from jsonb_each_text($1::jsonb) p
               join xhsky_meta_runtime.sys_column c on c.id=p.value::bigint and c.sys_table_id=t.id where p.key<>'source_id')
              from xhsky_meta_runtime.sys_table t where t.id=($1::jsonb->>'source_id')::bigint`, b.Props).Scan(&source)
			if err != nil {
				return err
			}
			if err = a.allow(r, source["table"], "Q"); err != nil {
				if managedDenied(err) {
					continue
				}
				return err
			}
			m.DownloadSource = source
		}
		if b.Component != "text" && b.Slot != "page" {
			if _, exists := m.UI[b.Slot]; !exists {
				m.UI[b.Slot] = b.Component
			}
			if m.Extensions == nil {
				m.Extensions = map[string][]string{}
			}
			m.Extensions[b.Slot] = append(m.Extensions[b.Slot], b.Component)
		}
	}
	m.Display = Display{List: map[string]any{}, Object: map[string]any{"cols": 4, "defaultaction": "EDIT"}}
	var systemDefault, listID, objectID int64
	err = a.db(r.Context()).QueryRow(r.Context(), `select coalesce(b.default_layout,0),coalesce(b.list_ui_id,0),coalesce(t.sys_objuiconf_id,0)
 from xhsky_meta_runtime.sys_table t left join xhsky_meta_runtime.b_display_binding b on b.table_name=lower(t.name) where t.id=$1`, m.ID).
		Scan(&systemDefault, &listID, &objectID)
	if err != nil {
		return err
	}
	for _, entry := range []struct {
		table  string
		id     int64
		object bool
	}{{"sys_listuiconf", listID, false}, {"sys_objuiconf", objectID, true}} {
		if entry.id == 0 || a.authorizeRecord(r, entry.table, "Q", entry.id) != nil {
			continue
		}
		config, err := a.listopsEngine(r).Config(r.Context(), entry.table, str(entry.id))
		if err != nil {
			return err
		}
		if config.Values["isactive"] != "Y" {
			continue
		}
		if entry.object {
			m.Display.Object = config.Values
		} else {
			m.Display.List = config.Values
		}
	}
	valid := func(id int64) bool {
		for _, l := range m.Layouts {
			if l.ID == id && len(l.Selections) > 0 {
				return true
			}
		}
		return false
	}
	if m.DefaultSource == "personal" && valid(m.DefaultLayout) {
		return nil
	}
	if systemDefault != 0 && valid(systemDefault) {
		m.DefaultLayout = systemDefault
		m.DefaultSource = "system"
		return nil
	}
	m.DefaultSource = "fallback"
	for _, l := range m.Layouts {
		if l.ID >= 0 && len(l.Selections) > 0 {
			m.DefaultLayout = l.ID
			return nil
		}
	}
	if len(m.Layouts) > 0 {
		m.DefaultLayout = m.Layouts[0].ID
	}
	return nil
}

func (a *App) catalogLayoutBinding(w http.ResponseWriter, r *http.Request) error {
	m, err := a.load(r, "Q")
	if err != nil {
		return err
	}
	if r.Method == "GET" {
		var result struct {
			Default  int64 `json:"default_layout"`
			ListID   int64 `json:"list_ui_id"`
			Revision int64 `json:"revision"`
		}
		err = a.db(r.Context()).QueryRow(r.Context(), `select coalesce(b.default_layout,0),coalesce(b.list_ui_id,0),coalesce(b.revision,0)
 from sys_table t left join b_display_binding b on b.table_name=lower(t.name) where t.id=$1`, m.ID).
			Scan(&result.Default, &result.ListID, &result.Revision)
		if err != nil {
			return err
		}
		write(w, 200, result)
		return nil
	}
	subject, err := security.LoadSubject(r.Context(), a.db(r.Context()), current(r).ID)
	if err != nil {
		return err
	}
	if err = security.Capability(r.Context(), a.db(r.Context()), subject, "metadata.publish"); err != nil {
		return err
	}
	if err = a.authorizeRecord(r, "sys_table", "M", m.ID); err != nil {
		return err
	}
	var body struct {
		Default  int64 `json:"default_layout"`
		ListID   int64 `json:"list_ui_id"`
		Revision int64 `json:"revision"`
	}
	if err = decode(w, r, &body); err != nil {
		return err
	}
	if body.Default < 0 {
		if err = a.personalViews(r, m); err != nil {
			return err
		}
		pruneLayouts(m)
	}
	valid := body.Default == 0
	for _, l := range m.Layouts {
		if l.ID == body.Default && (l.ID >= 0 || l.Shared) && len(l.Selections) > 0 {
			valid = true
		}
	}
	if !valid {
		return fail(422, "系统默认视图必须属于本表，不能发布个人视图")
	}
	if body.ListID != 0 {
		if err = a.authorizeRecord(r, "sys_listuiconf", "Q", body.ListID); err != nil {
			return err
		}
	}
	var revision int64
	if err = a.db(r.Context()).QueryRow(r.Context(), `select coalesce((select revision from b_display_binding where table_name=$1),0)`,
		m.Name).Scan(&revision); err != nil {
		return err
	}
	if revision != body.Revision {
		return fail(409, "显示配置已更新，请刷新后重试")
	}
	_, err = a.db(r.Context()).Exec(r.Context(), `insert into b_display_binding(table_name,default_layout,list_ui_id) values($1,$2,nullif($3,0))
 on conflict(table_name) do update set default_layout=excluded.default_layout,list_ui_id=excluded.list_ui_id,revision=b_display_binding.revision+1`,
		m.Name, body.Default, body.ListID)
	if err != nil {
		return err
	}
	if err = security.Bump(r.Context(), a.db(r.Context())); err != nil {
		return err
	}
	write(w, 200, map[string]any{"revision": revision + 1})
	return nil
}
