package app

import (
	"encoding/json"
	"net/http"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

type formSourceDraft struct {
	Key     string          `json:"source_key"`
	Props   json.RawMessage `json:"source_props"`
	Version string          `json:"version"`
}

func (a *App) formSourceSettings(w http.ResponseWriter, r *http.Request) error {
	id, err := rowID(r.PathValue("id"))
	if err != nil {
		return err
	}
	ctx := meta.WithDraftData(r.Context())
	r = r.WithContext(ctx)
	tx := a.db(ctx)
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
	var name string
	var existing formSourceDraft
	err = tx.QueryRow(ctx, `select lower(name),coalesce(source_key,''),source_props,xmin::text from public.sys_table where id=$1`, id).
		Scan(&name, &existing.Key, &existing.Props, &existing.Version)
	if err != nil {
		return err
	}
	expected := meta.FavoriteSource(name)
	if r.Method == http.MethodGet {
		var choice *favoriteOption
		if expected != "" {
			choice = &favoriteOption{Value: expected, Label: expected}
			err = tx.QueryRow(ctx, `select coalesce(o.description,o.value) from public.sys_limitvalue o
 join public.sys_limitvalue_group g on g.id=o.sys_limitvalue_group_id where g.name='FORM_VIRTUAL_SOURCE'
 and o.value=$1 and g.isactive='Y' and o.isactive='Y'`, expected).Scan(&choice.Label)
			if err != nil && err != pgx.ErrNoRows {
				return err
			}
		}
		write(w, 200, map[string]any{"draft": existing, "registered_source": choice})
		return nil
	}
	var draft formSourceDraft
	if err = decode(w, r, &draft); err != nil {
		return err
	}
	if draft.Key != expected || !meta.ValidSourceProps(draft.Key, draft.Props) {
		return fail(422, "数据源与表单契约不相容")
	}
	err = tx.QueryRow(ctx, `update public.sys_table set source_key=nullif($2,''),source_props=nullif($3::jsonb,'null'::jsonb)
 where id=$1 and xmin::text=$4 returning id`, id, draft.Key, draft.Props, draft.Version).Scan(&id)
	if err == pgx.ErrNoRows {
		return fail(409, "表单已修改，请刷新")
	}
	if err != nil {
		return err
	}
	return a.bindingSaved(w, r, "form.source.draft", id)
}
