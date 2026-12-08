package app

import (
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"net/http"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

func (a *App) notificationSettings(w http.ResponseWriter, r *http.Request) error {
	ctx := meta.WithDraftData(r.Context())
	r = r.WithContext(ctx)
	db := a.db(ctx)
	if err := security.Capability(ctx, db, security.Subject{UserID: current(r).ID}, "metadata.publish"); err != nil {
		return err
	}
	if r.Method == "GET" {
		rows, err := db.Query(ctx, `select id,source_key,provider_key,category_key,label,empty_text,order_no,template_ref,isactive,xmin::text from public.sys_notification_source order by order_no,id`)
		if err != nil {
			return err
		}
		src, err := pgx.CollectRows(rows, pgx.RowToStructByPos[meta.NotificationSource])
		if err != nil {
			return err
		}
		rows, err = db.Query(ctx, `select events,id,template_key,kind,subject,body,recipient,channel,isactive,xmin::text from public.sys_notification_template order by template_key`)
		if err != nil {
			return err
		}
		templates, err := pgx.CollectRows(rows, pgx.RowToStructByPos[meta.NotificationTemplate])
		if err != nil {
			return err
		}
		write(w, 200, map[string]any{"sources": src, "templates": templates, "events": meta.NotificationEvents})
		return nil
	}
	var id int64
	var err error
	kind := r.PathValue("kind")
	switch kind {
	case "sources":
		var d meta.NotificationSource
		if err = decode(w, r, &d); err != nil {
			return err
		}
		if err = d.Validate(); err != nil {
			return fail(422, err.Error())
		}
		var valid bool
		if err = db.QueryRow(ctx, "select exists(select from public.sys_notification_template where id=$1 and kind='feed' and (isactive='Y' or $2='N'))", d.Template, d.Active).Scan(&valid); err != nil {
			return err
		}
		if !valid {
			return fail(422, "请选择相容的通知来源模板")
		}
		if d.ID == 0 && d.Version == "" {
			err = db.QueryRow(ctx, `insert into public.sys_notification_source(source_key,provider_key,category_key,label,order_no,template_ref,isactive,empty_text)
 values($1,$2,$3,$4,$5,$6,$7,$8) on conflict do nothing returning id`, d.Key, d.Provider, d.Category, d.Label, d.Order, d.Template, d.Active, d.Empty).Scan(&id)
		} else {
			err = db.QueryRow(ctx, `update public.sys_notification_source set label=$3,order_no=$4,template_ref=$5,isactive=$6,category_key=$9,empty_text=$10
 where id=$1 and xmin::text=$2 and source_key=$7 and provider_key=$8 returning id`, d.ID, d.Version, d.Label, d.Order, d.Template, d.Active, d.Key, d.Provider, d.Category, d.Empty).Scan(&id)
		}
	case "templates":
		var d meta.NotificationTemplate
		if err = decode(w, r, &d); err != nil {
			return err
		}
		if err = d.Validate(); err != nil {
			return fail(422, err.Error())
		}
		if d.Events == nil {
			d.Events = map[string]meta.NotificationText{}
		}
		if d.ID == 0 && d.Version == "" {
			err = db.QueryRow(ctx, `insert into public.sys_notification_template(template_key,kind,subject,body,recipient,channel,isactive,events) values($1,$2,$3,$4,$5,$6,$7,$8) on conflict do nothing returning id`, d.Key, d.Kind, d.Subject, d.Body, d.Recipient, d.Channel, d.Active, d.Events).Scan(&id)
		} else {
			err = db.QueryRow(ctx, `update public.sys_notification_template set subject=$3,body=$4,recipient=$5,channel=$6,isactive=$7,events=$10
 where id=$1 and xmin::text=$2 and template_key=$8 and kind=$9 returning id`, d.ID, d.Version, d.Subject, d.Body, d.Recipient, d.Channel, d.Active, d.Key, d.Kind, d.Events).Scan(&id)
		}
	default:
		return fail(404, "未登记的配置类型")
	}
	var conflict *pgconn.PgError
	if err == pgx.ErrNoRows || errors.As(err, &conflict) && conflict.Code == "23505" {
		return fail(409, "配置已存在或已变更，请刷新")
	}
	if err != nil {
		return err
	}
	return a.bindingSaved(w, r, "notification."+kind+".draft", id)
}
