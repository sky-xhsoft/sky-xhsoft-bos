package app

import (
	"encoding/json"
	"net/http"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/published"
	"xh-sky/server/internal/security"
)

type uiDraft struct {
	ID        int64          `json:"id"`
	Slot      string         `json:"slot"`
	Component string         `json:"component_key"`
	Priority  int            `json:"priority"`
	Props     map[string]any `json:"props"`
	Active    string         `json:"isactive"`
	Version   string         `json:"version"`
}

func (a *App) formUIBindings(w http.ResponseWriter, r *http.Request) error {
	id, err := rowID(r.PathValue("id"))
	if err != nil {
		return err
	}
	ctx := meta.WithDraftData(r.Context())
	r = r.WithContext(ctx)
	tx := a.db(ctx).(pgx.Tx)
	if err = security.Capability(ctx, tx, security.Subject{UserID: current(r).ID}, "metadata.publish"); err != nil {
		return err
	}
	op := "Q"
	if r.Method == http.MethodPut {
		op = "M"
	}
	if err = a.authorizeRecord(r, "sys_table", op, id); err != nil {
		return err
	}
	if r.Method == http.MethodGet {
		var rows json.RawMessage
		err = tx.QueryRow(ctx, `select coalesce(jsonb_agg(to_jsonb(b)||jsonb_build_object('version',b.xmin::text) order by priority,id),'[]')
    from sys_form_ui_binding b where sys_table_id=$1`, id).Scan(&rows)
		if err != nil {
			return err
		}
		var role, name, source string
		var realID int64
		err = tx.QueryRow(ctx, `select t.name,coalesce(t.realtable_id,0),coalesce(r.role_key,''),coalesce(t.source_key,'')
   from public.sys_table t left join public.sys_form_role r on r.sys_table_id=t.id and r.enabled where t.id=$1`, id).Scan(&name, &realID, &role, &source)
		if err != nil {
			return err
		}
		role = meta.UIHostRole(id, name, realID, role)
		if source != "" {
			role = source
		}
		choices := map[string]string{}
		for key, c := range meta.UIContracts {
			if c.AllowsRole(role) {
				choices[key] = c.Slots
			}
		}
		write(w, 200, map[string]any{"bindings": rows, "components": choices})
		return nil
	}
	var b uiDraft
	if err = decode(w, r, &b); err != nil {
		return err
	}
	if _, ok := meta.UIContracts[b.Component]; !ok || (b.Active != "Y" && b.Active != "N") {
		return fail(422, "未知组件或启用状态")
	}
	if err = meta.ValidateUIProps(b.Component, b.Props); err != nil {
		return fail(422, err.Error())
	}
	for key, raw := range b.Props {
		var table string
		switch key {
		case "source_id", "target_id":
			table = "sys_table"
		case "relation_id":
			table = "sys_refbytable"
		case "title_id", "link_id", "icon_id", "active_id", "sort_id":
			table = "sys_column"
		default:
			continue
		}
		if err = a.authorizeRecord(r, table, "Q", number(raw)); err != nil {
			return err
		}
	}
	if b.ID == 0 {
		err = tx.QueryRow(ctx, `insert into public.sys_form_ui_binding(sys_table_id,slot,component_key,priority,props,isactive)
   values($1,$2,$3,$4,$5,$6) on conflict do nothing returning id`, id, b.Slot, b.Component, b.Priority, b.Props, b.Active).Scan(&b.ID)
	} else {
		err = tx.QueryRow(ctx, `update public.sys_form_ui_binding set priority=$5,props=$6,isactive=$7
    where sys_table_id=$1 and id=$2 and slot=$3 and component_key=$4 and xmin::text=$8 returning id`, id, b.ID, b.Slot, b.Component, b.Priority, b.Props, b.Active, b.Version).Scan(&b.ID)
	}
	if err == pgx.ErrNoRows {
		return fail(409, "该绑定已存在或已变更，请刷新")
	}
	if err != nil {
		return err
	}
	if err = published.CheckFormUI(ctx, tx, id); err != nil {
		return err
	}
	return a.bindingSaved(w, r, "form.ui.draft", b.ID)
}

type commandDraft struct {
	ID          int64  `json:"id"`
	Key         string `json:"command_key"`
	Directory   int64  `json:"directory_id"`
	Label       string `json:"label"`
	Description string `json:"description"`
	Order       int    `json:"order_no"`
	Active      string `json:"isactive"`
	Version     string `json:"version"`
}

func (a *App) commandBindings(w http.ResponseWriter, r *http.Request) error {
	ctx := meta.WithDraftData(r.Context())
	r = r.WithContext(ctx)
	db := a.db(ctx)
	if err := security.Capability(ctx, db, security.Subject{UserID: current(r).ID}, "metadata.publish"); err != nil {
		return err
	}
	if r.Method == http.MethodGet {
		rows, err := db.Query(ctx, `select id,command_key,directory_id,label,description,order_no,isactive,xmin::text
     from public.sys_command_binding order by order_no,id`)
		if err != nil {
			return err
		}
		bindings, err := pgx.CollectRows(rows, pgx.RowToStructByPos[commandDraft])
		if err != nil {
			return err
		}
		visible := []commandDraft{}
		for _, b := range bindings {
			cmd, ok := catalog.SystemCommandByName(b.Key)
			if !ok {
				continue
			}
			if err = a.authorizeRecord(r, "sys_directory", "Q", cmd.ID); err != nil {
				if managedDenied(err) {
					continue
				}
				return err
			}
			if err = a.authorizeRecord(r, "sys_directory", "Q", b.Directory); err != nil {
				if managedDenied(err) {
					continue
				}
				return err
			}
			visible = append(visible, b)
		}
		write(w, 200, map[string]any{"bindings": visible})
		return nil
	}
	var b commandDraft
	if err := decode(w, r, &b); err != nil {
		return err
	}
	cmd, ok := catalog.SystemCommandByName(b.Key)
	if !ok || !meta.UIPlainText(b.Label, 120) || !meta.UIPlainText(b.Description, 1000) || (b.Active != "N" && b.Active != "Y") {
		return fail(422, "命令键、文案或状态无效")
	}
	if err := a.authorizeRecord(r, "sys_directory", "M", cmd.ID); err != nil {
		return err
	}
	if err := a.authorizeRecord(r, "sys_directory", "Q", b.Directory); err != nil {
		return err
	}
	var valid bool
	if err := db.QueryRow(ctx, `select exists(select from public.sys_directory d where id=$1 and coalesce((to_jsonb(d)->>'sys_client_id')::bigint,0)=0
    and coalesce((to_jsonb(d)->>'sys_org_id')::bigint,0)=0 and (isactive='Y' or $2='N'))`, b.Directory, b.Active).Scan(&valid); err != nil {
		return err
	}
	if !valid {
		return fail(422, "需要相容的系统目录")
	}
	err := db.QueryRow(ctx, `update public.sys_command_binding set directory_id=$3,label=$4,description=$5,order_no=$6,isactive=$7
 where id=$1 and command_key=$2 and xmin::text=$8 returning id`, b.ID, b.Key, b.Directory, b.Label, b.Description, b.Order, b.Active, b.Version).Scan(&b.ID)
	if err == pgx.ErrNoRows {
		return fail(409, "入口已变更，请刷新")
	}
	if err != nil {
		return err
	}
	return a.bindingSaved(w, r, "command.binding.draft", b.ID)
}

func (a *App) bindingSaved(w http.ResponseWriter, r *http.Request, kind string, id int64) error {
	if err := security.AuditEvent(r.Context(), a.db(r.Context()), current(r).ID, kind, id, map[string]any{}); err != nil {
		return err
	}
	w.Header().Set("X-XHSKY-Metadata-Draft", "true")
	write(w, 200, map[string]any{"id": id})
	return nil
}
