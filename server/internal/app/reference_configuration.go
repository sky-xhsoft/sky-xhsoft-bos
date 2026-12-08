package app

import (
	"encoding/json"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"

	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
	"xh-sky/server/migrations"
)

func (a *App) referenceConfigRequest(r *http.Request, table string) (pgx.Tx, int64, error) {
	id, err := rowID(r.PathValue("id"))
	if err != nil {
		return nil, 0, err
	}
	ctx := meta.WithDraftData(r.Context())
	r = r.WithContext(ctx)
	tx := a.db(ctx).(pgx.Tx)
	if err = security.Capability(ctx, tx, security.Subject{UserID: current(r).ID}, "metadata.publish"); err != nil {
		return nil, 0, err
	}
	op := "Q"
	if r.Method != http.MethodGet {
		op = "M"
	}
	return tx, id, a.authorizeRecord(r, table, op, id)
}

func (a *App) referenceLabelSettings(w http.ResponseWriter, r *http.Request) error {
	tx, id, err := a.referenceConfigRequest(r, "sys_table")
	if err != nil {
		return err
	}
	ctx := r.Context()
	type settings struct {
		Configured bool    `json:"configured"`
		Fields     []int64 `json:"fields"`
		Version    string  `json:"version"`
	}
	var current settings
	err = tx.QueryRow(ctx, `select coalesce(reference_label_configured,false), xmin::text,
		array(select sys_column_id::bigint from public.sys_reference_label_field where sys_table_id=$1 order by position)
		from public.sys_table where id=$1`, id).Scan(&current.Configured, &current.Version, &current.Fields)
	if err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `select c.id::bigint, concat(c.description,' (',lower(c.dbname),')'), lower(c.dbname)
		from public.sys_table t left join public.sys_table real on real.id=t.realtable_id
		join public.sys_column c on c.sys_table_id=t.id and c.isactive='Y'
		join pg_attribute a on a.attrelid=to_regclass(format('public.%I',lower(coalesce(real.name,t.name))))
		  and a.attname=lower(c.dbname) and a.attnum>0 and not a.attisdropped
		where t.id=$1 order by c.orderno,c.id`, id)
	if err != nil {
		return err
	}
	choices := []profileChoice{}
	for rows.Next() {
		var item profileChoice
		var key string
		if err = rows.Scan(&item.Value, &item.Label, &key); err != nil {
			rows.Close()
			return err
		}
		if meta.ValidIdentifier(key) && !migrations.SensitiveColumn(key) {
			choices = append(choices, item)
		}
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if r.Method == http.MethodGet {
		write(w, 200, struct {
			settings
			Choices []profileChoice `json:"choices"`
		}{current, choices})
		return nil
	}
	var input settings
	if err = decode(w, r, &input); err != nil {
		return err
	}
	if !input.Configured && len(input.Fields) != 0 {
		return fail(422, "使用出厂顺序时不能同时指定标签字段")
	}
	seen := map[int64]bool{}
	for _, field := range input.Fields {
		if seen[field] || !slices.ContainsFunc(choices, func(choice profileChoice) bool { return choice.Value == field }) {
			return fail(422, "请选择本表不同的物理字段")
		}
		seen[field] = true
	}
	result, err := tx.Exec(ctx, `update public.sys_table set reference_label_configured=$2 where id=$1 and xmin::text=$3`,
		id, input.Configured, input.Version)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return fail(409, "引用显示已变更，请刷新后重试")
	}
	if input.Fields == nil {
		input.Fields = []int64{}
	}
	if _, err = tx.Exec(ctx, "delete from public.sys_reference_label_field where sys_table_id=$1 and not(sys_column_id=any($2))", id, input.Fields); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `insert into public.sys_reference_label_field(sys_table_id,sys_column_id,position)
		select $1,f.id,f.position from unnest($2::bigint[]) with ordinality f(id,position)
		on conflict(sys_table_id,sys_column_id) do update set position=excluded.position`, id, input.Fields)
	if err != nil {
		return err
	}
	return a.referenceConfigSaved(w, r, tx, "form.reference_labels", id)
}

type referenceSourceSettings struct {
	Key     string `json:"key"`
	Target  int64  `json:"target_id"`
	Parent  int64  `json:"parent_id"`
	Version string `json:"version"`
}

func (a *App) referenceSourceSettings(w http.ResponseWriter, r *http.Request) error {
	tx, id, err := a.referenceConfigRequest(r, "sys_column")
	if err != nil {
		return err
	}
	ctx := r.Context()
	if r.Method == http.MethodGet {
		var result referenceSourceSettings
		var targets, parents []byte
		err = tx.QueryRow(ctx, `select coalesce(c.reference_source_key,''),coalesce(c.reference_target_table_id,0)::bigint,
			coalesce(c.reference_parent_column_id,0)::bigint,c.xmin::text,
			(select coalesce(jsonb_object_agg(lower(name),id),'{}') from public.sys_table
			 where lower(name) in ('sys_table','sys_column','au_phase') and isactive='Y'),
			(select coalesce(jsonb_agg(jsonb_build_object('value',p.id,'label',p.description) order by p.orderno,p.id),'[]')
			 from public.sys_column p left join public.sys_column ref on ref.id=p.ref_column_id
			 join public.sys_table t on t.id=coalesce(ref.sys_table_id,p.reference_target_table_id,(p.xhsky_source->>'reference_table')::bigint)
			   and lower(t.name)='sys_table' and t.isactive='Y'
			 where p.sys_table_id=c.sys_table_id and p.id<>c.id and p.isactive='Y')
			from public.sys_column c where c.id=$1`, id).Scan(&result.Key, &result.Target, &result.Parent, &result.Version, &targets, &parents)
		if err != nil {
			return err
		}
		write(w, 200, struct {
			referenceSourceSettings
			Targets json.RawMessage `json:"targets"`
			Parents json.RawMessage `json:"parents"`
		}{result, targets, parents})
		return nil
	}
	var input referenceSourceSettings
	if err = decode(w, r, &input); err != nil {
		return err
	}
	if input.Key == "" {
		if input.Target != 0 || input.Parent != 0 {
			return fail(422, "普通引用使用字段本身的引用定义")
		}
	} else {
		expected := meta.ReferenceSourceTarget(input.Key)
		if expected == "" || (input.Parent > 0) != (input.Key == meta.GradeColumnSource) || input.Target <= 0 {
			return fail(422, "候选来源参数不相容")
		}
		var valid bool
		err = tx.QueryRow(ctx, `select exists(select from public.sys_table where id=$1 and isactive='Y' and lower(name)=$2)
			and ($3::bigint=0 or exists(
			    select from public.sys_column p join public.sys_column c on c.sys_table_id=p.sys_table_id
			    left join public.sys_column ref on ref.id=p.ref_column_id
			    join public.sys_table t on t.id=coalesce(ref.sys_table_id,p.reference_target_table_id,(p.xhsky_source->>'reference_table')::bigint)
			      and lower(t.name)='sys_table' and t.isactive='Y'
			    where p.id=$3 and c.id=$4 and p.id<>c.id and p.isactive='Y'))`,
			input.Target, expected, input.Parent, id).Scan(&valid)
		if err != nil {
			return err
		}
		if !valid {
			return fail(422, "候选来源的目标表或父字段无效")
		}
	}
	result, err := tx.Exec(ctx, `update public.sys_column set reference_source_key=nullif($2,''),
			reference_target_table_id=nullif($3::bigint,0),reference_parent_column_id=nullif($4::bigint,0)
			where id=$1 and xmin::text=$5`, id, input.Key, input.Target, input.Parent, input.Version)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return fail(409, "候选来源已变更，请刷新后重试")
	}
	return a.referenceConfigSaved(w, r, tx, "field.reference_source", id)
}

func (a *App) referenceConfigSaved(w http.ResponseWriter, r *http.Request, tx pgx.Tx, action string, id int64) error {
	if err := security.AuditEvent(r.Context(), tx, current(r).ID, action, id, map[string]any{}); err != nil {
		return err
	}
	write(w, 200, map[string]bool{"saved": true})
	return nil
}
