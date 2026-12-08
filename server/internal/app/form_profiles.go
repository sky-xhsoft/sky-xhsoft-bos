package app

import (
	"encoding/json"
	"net/http"
	"regexp"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

type profileChoice struct {
	Value int64  `json:"value"`
	Label string `json:"label"`
}

type formProfile struct {
	ID       int64          `json:"id"`
	Key      string         `json:"profile_key"`
	Parent   *int64         `json:"directory_parent_id"`
	Defaults map[string]any `json:"display_defaults"`
	Enabled  bool           `json:"enabled"`
	Version  string         `json:"version"`
}

var profileKey = regexp.MustCompile(`^[a-z][a-z0-9_.-]{0,63}$`)

func (a *App) formSettings(w http.ResponseWriter, r *http.Request) error {
	id, err := rowID(r.PathValue("id"))
	if err != nil {
		return err
	}
	ctx := meta.WithDraftData(r.Context())
	r = r.WithContext(ctx)
	tx := a.db(ctx).(pgx.Tx)
	actor := current(r).ID
	if err = security.Capability(ctx, tx, security.Subject{UserID: actor}, "metadata.publish"); err != nil {
		return err
	}
	op := "Q"
	if r.Method != http.MethodGet {
		op = "M"
	}
	if err = a.authorizeRecord(r, "sys_table", op, id); err != nil {
		return err
	}
	if r.Method == http.MethodGet {
		var role, profiles json.RawMessage
		var selected *int64
		err = tx.QueryRow(ctx, `select t.form_profile_id,
   (select jsonb_build_object('key',c.role_key,'form',c.form_name,'inputs',c.inputs,'parent',c.parent_form,'minimum_access',c.minimum_access,
     'operations',case when c.role_key='catalog.table_sql' then 'AM · 表 SQL 生成'
       else (select string_agg(event||' · '||program,', ' order by event,program) from public.xhsky_form_callback_contract cb where cb.role_key=c.role_key) end,
     'foreign_key',c.foreign_key,'relation_id',r.relation_id,'enabled',r.enabled)
    from public.xhsky_form_role_contract c left join public.sys_form_role r on r.sys_table_id=t.id and r.role_key=c.role_key
    where c.form_name=lower(t.name)),
   (select coalesce(jsonb_agg(to_jsonb(p)||jsonb_build_object('version',p.xmin::text) order by p.profile_key),'[]')
    from public.sys_form_profile p)
   from public.sys_table t where t.id=$1`, id).Scan(&selected, &role, &profiles)
		if err != nil {
			return err
		}
		write(w, 200, map[string]any{"role": role, "profiles": profiles, "selected": selected})
		return nil
	}
	// A profile affects all forms selecting it, so editing its contents requires
	// authority over the system form definition as well as the inspected row.
	if err = a.authorizeRecord(r, "sys_table", "M", 10010); err != nil {
		return err
	}
	var p formProfile
	if err = decode(w, r, &p); err != nil {
		return err
	}
	if !profileKey.MatchString(p.Key) {
		return fail(422, "模板键须为小写字母开头的 1 至 64 位标识")
	}
	if err = meta.ValidateDisplayDefaults(p.Defaults); err != nil {
		return fail(422, err.Error())
	}
	if p.Parent != nil {
		if err = a.authorizeRecord(r, "sys_tablecategory", "Q", *p.Parent); err != nil {
			return err
		}
		var active bool
		if err = tx.QueryRow(ctx, "select exists(select from public.sys_tablecategory where id=$1 and isactive='Y')", *p.Parent).Scan(&active); err != nil {
			return err
		}
		if !active {
			return fail(422, "候选目录上级类别不存在或已停用")
		}
	}
	if p.ID == 0 {
		err = tx.QueryRow(ctx, `insert into public.sys_form_profile(profile_key,directory_parent_id,display_defaults,enabled)
   values($1,$2,$3,$4) on conflict(profile_key) do nothing returning id`, p.Key, p.Parent, p.Defaults, p.Enabled).Scan(&p.ID)
	} else {
		err = tx.QueryRow(ctx, `update public.sys_form_profile set directory_parent_id=$3,display_defaults=$4,enabled=$5
   where id=$1 and profile_key=$2 and xmin::text=$6 returning id`, p.ID, p.Key, p.Parent, p.Defaults, p.Enabled, p.Version).Scan(&p.ID)
	}
	if err == pgx.ErrNoRows {
		return fail(409, "模板键已存在或模板已变更，请刷新")
	}
	if err != nil {
		return err
	}
	if err = security.AuditEvent(ctx, tx, actor, "form.profile.draft", p.ID, map[string]any{"key": p.Key}); err != nil {
		return err
	}
	w.Header().Set("X-XHSKY-Metadata-Draft", "true")
	write(w, 200, map[string]any{"id": p.ID})
	return nil
}

// Apply only to the directory and columns created by this AC. Ordinary saves,
// explicit shared directories, grants and the physical definitions are untouched.
func (a *App) applyFormProfile(r *http.Request, tx pgx.Tx, id int64) error {
	var chosen, parent *int64
	var defaults map[string]any
	ctx := r.Context()
	err := tx.QueryRow(ctx, `select t.form_profile_id,p.directory_parent_id,p.display_defaults
  from public.sys_table t left join xhsky_meta_runtime.sys_form_profile p on p.enabled
    and (case when t.form_profile_id is null then p.profile_key='standard' else p.id=t.form_profile_id end)
  where t.id=$1`, id).Scan(&chosen, &parent, &defaults)
	if err != nil {
		return err
	}
	if defaults == nil {
		if chosen != nil {
			return fail(422, "新建默认值模板尚未发布或已停用")
		}
		return nil
	}
	if err = meta.ValidateDisplayDefaults(defaults); err != nil {
		return fail(422, err.Error())
	}
	if parent != nil {
		if err = a.authorizeRecord(r, "sys_tablecategory", "Q", *parent); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `update public.sys_directory d set sys_tablecategory_id=$2 from public.sys_table t
    where t.id=$1 and d.id=t.sys_directory_id and d.sys_table_id=t.id`, id, *parent)
		if err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, `update public.sys_column c set description=coalesce(v->>'description',c.description),
  displaywidth=coalesce((v->>'displaywidth')::integer,c.displaywidth),displayrows=coalesce((v->>'displayrows')::integer,c.displayrows),
  displaycols=coalesce((v->>'displaycols')::integer,c.displaycols)
  from jsonb_each($2::jsonb) as field(k,v) where c.sys_table_id=$1 and
   (lower(c.dbname)=k or (k='log' and c.displaytype='hr'))`, id, defaults)
	return err
}
