package published

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/fieldcalc"
	"xh-sky/server/internal/formrules"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

func calcDefinition(v any, dst any) error {
	if v == nil {
		return fmt.Errorf("缺少计算定义")
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	return d.Decode(dst)
}

func compileFieldCalculations(ctx context.Context, db security.DB, s Snapshot) ([]fieldcalc.Plan, []Issue, error) {
	if len(s["sys_field_calc"])+len(s["sys_form_parameter"]) == 0 {
		return nil, nil, nil
	}
	forms, err := ruleForms(ctx, db, s)
	if err != nil {
		return nil, nil, err
	}
	tables, cols := index(s["sys_table"]), index(s["sys_column"])
	name := func(id int64) string { return strings.ToLower(text(tables[id]["name"])) }
	params := map[int64]map[string]fieldcalc.Parameter{}
	var issues []Issue
	var plans []fieldcalc.Plan
	for _, row := range s["sys_form_parameter"] {
		id, code := integer(row["sys_table_id"]), text(row["code"])
		var p fieldcalc.Parameter
		err := calcDefinition(row["definition"], &p)
		if err == nil {
			err = p.Validate(code, forms[name(id)])
		}
		if err == nil && p.TenantParameter != "" {
			var available bool
			tenant := integer(tables[id]["sys_client_id"])
			shared, _ := meta.CrossTenantShared(text(tables[id]["props"]))
			if shared {
				tenant = 0
			}
			err = db.QueryRow(ctx, `select exists(select from public.sys_param where name=$1 and valuetype=$2 and isactive='Y' and is_show='Y' and ($3::bigint=0 or sys_client_id=$3))`, p.TenantParameter, p.Type, tenant).Scan(&available)
			if err != nil {
				return nil, nil, err
			}
			if !available {
				err = fmt.Errorf("表单所属租户缺少同类型的启用参数")
			}
		}
		if err != nil {
			issues = append(issues, Issue{Table: name(id), Field: code, Reason: err.Error(), RecordTable: "sys_table", RecordID: id})
			continue
		}
		if params[id] == nil {
			params[id] = map[string]fieldcalc.Parameter{}
		}
		params[id][code] = p
	}
	locations := map[string]Issue{}
	for _, row := range s["sys_field_calc"] {
		colID := integer(row["sys_column_id"])
		col := cols[colID]
		fid := integer(col["sys_table_id"])
		form := name(fid)
		key := strings.ToLower(text(col["dbname"]))
		loc := Issue{Table: form, Field: key, RecordTable: "sys_column", RecordID: colID}
		var r fieldcalc.Definition
		var plan fieldcalc.Plan
		err := calcDefinition(row["definition"], &r)
		if err == nil {
			plan, err = fieldcalc.Compile(forms, fid, form, key, r, params[fid])
		}
		if err == nil {
			var integerType string
			err = db.QueryRow(ctx, `select case atttypid when 'int2'::regtype then 'smallint'
                when 'int4'::regtype then 'integer' when 'int8'::regtype then 'bigint' else '' end
                from pg_catalog.pg_attribute where attrelid=to_regclass('public.'||quote_ident($1)) and attname=$2
                and attgenerated='' and attidentity='' and not attisdropped`, form, key).Scan(&integerType)
			switch {
			case err == pgx.ErrNoRows:
				err = fmt.Errorf("数据库生成列不能作为计算目标")
			case err != nil:
				return nil, nil, err
			case integerType != "":
				plan.ValueSQL = "(" + plan.ValueSQL + ")::" + integerType
			}
		}
		if err != nil {
			loc.Reason = err.Error()
			issues = append(issues, loc)
			continue
		}
		locations[plan.Key()] = loc
		plans = append(plans, plan)
	}
	if len(issues) > 0 {
		return nil, issues, nil
	}
	plans, err = fieldcalc.Order(plans)
	if err != nil {
		var dep *fieldcalc.DependencyError
		if !errors.As(err, &dep) {
			return nil, nil, err
		}
		loc := locations[dep.Target]
		loc.Reason = err.Error()
		return nil, []Issue{loc}, nil
	}
	return plans, nil, nil
}

func installFieldCalculations(ctx context.Context, tx pgx.Tx, s Snapshot, plans []fieldcalc.Plan) error {
	if _, ok := s["sys_field_calc"]; !ok {
		return nil
	}
	rows, err := tx.Query(ctx, `select c.relname,t.tgname from pg_catalog.pg_trigger t join pg_catalog.pg_class c on c.oid=t.tgrelid
    join pg_catalog.pg_namespace n on n.oid=c.relnamespace where n.nspname='public' and not t.tgisinternal and t.tgparentid=0
    and t.tgfoid in ('xhsky_calc.before_write()'::regprocedure,'xhsky_calc.after_detail()'::regprocedure) order by c.relname,t.tgname`)
	if err != nil {
		return err
	}
	type binding struct{ Table, Trigger string }
	old, err := pgx.CollectRows(rows, pgx.RowToStructByPos[binding])
	if err != nil {
		return err
	}
	for _, b := range old {
		if _, err = tx.Exec(ctx, "drop trigger "+pgx.Identifier{b.Trigger}.Sanitize()+" on "+pgx.Identifier{"public", b.Table}.Sanitize()); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(ctx, "delete from xhsky_calc.plan"); err != nil {
		return err
	}
	triggers := map[string]string{}
	for i, p := range plans {
		if _, err = tx.Exec(ctx, `insert into xhsky_calc.plan(position,form_name,target,mode,source_form,relation_key,watched,tenant_bound,timing,allow_override,query_sql,arguments)
        values($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, i, p.Form, p.Target, p.Mode, p.SourceForm, p.Relation, p.Watched, p.TenantBound, p.Timing, p.AllowOverride, "select to_jsonb("+p.ValueSQL+")", p.Arguments); err != nil {
			return err
		}
		table := "public." + meta.Quote(p.Form)
		triggers[table+"/before"] = "create trigger xhsky_calc_values before insert or update on " + table + " for each row execute function xhsky_calc.before_write('" + p.Form + "')"
		if p.Mode == "aggregate" {
			table = "public." + meta.Quote(p.SourceForm)
			triggers[table+"/after"] = "create trigger xhsky_calc_parents after insert or update or delete on " + table + " for each row execute function xhsky_calc.after_detail('" + p.SourceForm + "')"
		}
	}
	for _, key := range slices.Sorted(maps.Keys(triggers)) {
		if _, err = tx.Exec(ctx, triggers[key]); err != nil {
			return err
		}
	}
	return nil
}

// A required calculated column is a server-side output. Use the normal G2
// deferred required check so an action can insert first and finish it later.
func compileSaveRules(ctx context.Context, db security.DB, s Snapshot) ([]compiledRule, []Issue, error) {
	plans, issues, err := compileFormRules(ctx, db, s)
	if err != nil || len(s["sys_field_calc"]) == 0 {
		return plans, issues, err
	}
	cols := index(s["sys_column"])
	var required []map[string]any
	for _, r := range s["sys_field_calc"] {
		col := cols[integer(r["sys_column_id"])]
		if col["nullable"] != "N" {
			continue
		}
		key := strings.ToLower(text(col["dbname"]))
		required = append(required, map[string]any{"id": r["id"], "sys_table_id": col["sys_table_id"],
			"code": "calc_required_" + strconv.FormatInt(integer(r["id"]), 10), "event": "save", "assertion": "required",
			"fields": []string{key}, "error_field": key, "message": key + "为必填计算字段"})
	}
	if len(required) == 0 {
		return plans, issues, nil
	}
	subset := Snapshot{"sys_table": s["sys_table"], "sys_column": s["sys_column"], formrules.Validation: required}
	extra, more, err := compileFormRules(ctx, db, subset)
	for i := range extra {
		extra[i].Source = "sys_field_calc"
	}
	return append(plans, extra...), append(issues, more...), err
}
