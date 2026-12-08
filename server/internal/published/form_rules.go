package published

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/formrules"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
	"xh-sky/server/migrations"
)

type compiledRule struct {
	formrules.Plan
	Rule                  formrules.Rule
	Source, Name, Storage string
	ID                    int64
	FormID                int64
	Observed              map[string]string
}

func ruleForms(ctx context.Context, db security.DB, s Snapshot) (map[string]formrules.Form, error) {
	// Type decisions use PostgreSQL's column types, including for logical forms.
	rows, err := db.Query(ctx, `select c.relname,a.attname,c.relkind in ('r','p'),
        case when t.typcategory='N' then 'number' when t.typname in ('date','timestamp','timestamptz') then 'date'
        else t.typname end from pg_catalog.pg_class c join pg_catalog.pg_namespace n on n.oid=c.relnamespace
        join pg_catalog.pg_attribute a on a.attrelid=c.oid join pg_catalog.pg_type t on t.oid=a.atttypid
        where n.nspname='public' and c.relkind in ('p','r','v','m','f') and a.attnum>0 and not a.attisdropped`)
	if err != nil {
		return nil, err
	}
	physical := map[string]map[string]string{}
	base := map[string]bool{}
	defer rows.Close()
	for rows.Next() {
		var name, key, kind string
		var ordinary bool
		if err = rows.Scan(&name, &key, &ordinary, &kind); err != nil {
			return nil, err
		}
		if physical[name] == nil {
			physical[name] = map[string]string{}
		}
		physical[name][key] = kind
		base[name] = ordinary
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	tables, columns := index(s["sys_table"]), index(s["sys_column"])
	forms := map[string]formrules.Form{}
	for _, t := range tables {
		name := strings.ToLower(text(t["name"]))
		if t["isactive"] != "Y" || !meta.ValidIdentifier(name) || migrations.ForbiddenTable(name) || physical[name]["id"] == "" {
			continue
		}
		storage := name
		if !base[name] {
			storage = strings.ToLower(text(tables[integer(t["realtable_id"])]["name"]))
			if !base[storage] || !meta.ValidIdentifier(storage) {
				storage = ""
			}
		}
		forms[name] = formrules.Form{Name: name, Storage: storage, Tenant: physical[name]["sys_client_id"] != "", Fields: map[string]formrules.Field{}}
	}
	for _, c := range columns {
		name := strings.ToLower(text(tables[integer(c["sys_table_id"])]["name"]))
		f, ok := forms[name]
		key, valid := meta.PhysicalColumn(text(c["dbname"]))
		if !ok || !valid || c["isactive"] != "Y" || physical[name][key] == "" || migrations.SensitiveColumn(key) {
			continue
		}
		col := formrules.Field{Kind: physical[name][key], Display: strings.ToLower(text(c["displaytype"]))}
		ref := columns[integer(c["ref_column_id"])]
		if ref != nil && ref["isactive"] == "Y" && strings.EqualFold(text(ref["dbname"]), "id") {
			target := strings.ToLower(text(tables[integer(ref["sys_table_id"])]["name"]))
			if _, ok := forms[target]; ok {
				col.Target = target
			}
		}
		f.Fields[key] = col
	}
	return forms, nil
}

func compileFormRules(ctx context.Context, db security.DB, s Snapshot) ([]compiledRule, []Issue, error) {
	if len(s[formrules.Validation])+len(s[formrules.Unique]) == 0 {
		return nil, nil, nil
	}
	forms, err := ruleForms(ctx, db, s)
	if err != nil {
		return nil, nil, err
	}
	tables := index(s["sys_table"])
	dependencies := map[string][]string{}
	var plans []compiledRule
	var issues []Issue
	for _, source := range []string{formrules.Validation, formrules.Unique} {
		for _, row := range s[source] {
			fid := integer(row["sys_table_id"])
			name := strings.ToLower(text(tables[fid]["name"]))
			definition := make(map[string]any, len(row))
			for k, v := range row {
				if k != "id" && k != "sys_table_id" {
					definition[k] = v
				}
			}
			raw, err := json.Marshal(definition)
			if err != nil {
				return nil, nil, err
			}
			var rule formrules.Rule
			decoder := json.NewDecoder(bytes.NewReader(raw))
			decoder.DisallowUnknownFields()
			if err = decoder.Decode(&rule); err != nil {
				issues = append(issues, formRuleIssue(row, name, "fields", "规则参数结构无效"))
				continue
			}
			plan, err := formrules.Compile(forms, name, source, rule)
			if err != nil {
				field := "fields"
				if e, ok := err.(*formrules.ConfigError); ok {
					field = e.Field
				}
				issues = append(issues, formRuleIssue(row, name, field, err.Error()))
				continue
			}
			p := compiledRule{Plan: plan, Rule: rule, Source: source, Name: name, Storage: forms[name].Storage, ID: integer(row["id"]), FormID: fid, Observed: map[string]string{}}
			if p.Event == "save" {
				targets := []string{}
				if p.Storage != name || rule.Assertion == "sum_limit" || rule.Assertion == "count_limit" && len(rule.Path) > 0 {
					targets = append(targets, name)
				}
				if len(rule.Path) > 0 {
					p.Serialize = true
					target := forms[name].Fields[rule.Path[0]].Target
					if !meta.IsConfiguration(target) || meta.IsConfiguration(name) {
						targets = append(targets, target)
					}
				}
				for _, target := range targets {
					if _, ok := dependencies[target]; !ok {
						dependencies[target], err = ruleDependencies(ctx, db, target)
						if err != nil {
							return nil, nil, err
						}
					}
					for _, base := range dependencies[target] {
						query := p.Scan
						if p.GroupScan != "" {
							query = p.GroupScan
						}
						p.Observed[base] = query
					}
				}
			}
			plans = append(plans, p)
		}
	}
	return plans, issues, nil
}

func formRulesNeedRebuild(ctx context.Context, tx pgx.Tx, s Snapshot, plans []compiledRule) (bool, error) {
	if _, ok := s[formrules.Validation]; !ok {
		return false, nil
	}
	type planKey struct {
		Source string `json:"source"`
		ID     int64  `json:"rule_id"`
		Name   string `json:"form_name"`
	}
	keys := make([]planKey, 0, len(plans))
	for _, p := range plans {
		keys = append(keys, planKey{p.Source, p.ID, p.Name})
	}
	var rebuild bool
	err := tx.QueryRow(ctx, `select coalesce(current_setting('xhsky_validation.rebuild',true)='on',false) or exists (
		select from xhsky_validation.plan p full join jsonb_to_recordset($1::jsonb)
			as wanted(source text,rule_id bigint,form_name text) using(source,rule_id,form_name)
		where p.rule_id is null or wanted.rule_id is null
	)`, keys).Scan(&rebuild)
	return rebuild, err
}

// Replace only compiler-owned triggers, inside the same publication transaction.
// Published rule removal or a renamed logical mapping must also release its old binding.
func installFormRules(ctx context.Context, tx pgx.Tx, s Snapshot, plans []compiledRule) error {
	if _, ok := s[formrules.Validation]; !ok {
		return nil
	}
	rows, err := tx.Query(ctx, `select c.relname,t.tgname from pg_catalog.pg_trigger t
        join pg_catalog.pg_class c on c.oid=t.tgrelid join pg_catalog.pg_namespace n on n.oid=c.relnamespace
        where n.nspname='public' and not t.tgisinternal and t.tgparentid=0 and t.tgfoid in ('xhsky_validation.after_write()'::regprocedure,'xhsky_validation.after_change()'::regprocedure)
        order by c.relname,t.tgname`)
	if err != nil {
		return err
	}
	type binding struct{ table, trigger string }
	prior, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (binding, error) {
		var b binding
		err := row.Scan(&b.table, &b.trigger)
		return b, err
	})
	if err != nil {
		return err
	}
	for _, b := range prior {
		if _, err = tx.Exec(ctx, "drop trigger "+pgx.Identifier{b.trigger}.Sanitize()+" on "+pgx.Identifier{"public", b.table}.Sanitize()); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(ctx, "delete from xhsky_validation.plan"); err != nil {
		return err
	}
	installed := map[string]bool{}
	observed := map[string]bool{}
	slices.SortFunc(plans, func(a, b compiledRule) int { return strings.Compare(a.Storage, b.Storage) })
	for _, p := range plans {
		if _, err = tx.Exec(ctx, `insert into xhsky_validation.guard values($1) on conflict do nothing`, p.Name); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `insert into xhsky_validation.plan(source,rule_id,form_name,storage_name,event,predicate,arguments,error_field,message,serialize,reference_checks,preview_sql)
            values($1,$2,$3,nullif($4,''),$5,$6,$7,$8,$9,$10,$11,$12)`, p.Source, p.ID, p.Name, p.Storage, p.Event, p.Predicate, p.Rule, p.Rule.ErrorField, p.Rule.Message, p.Serialize, p.References, p.Preview); err != nil {
			return err
		}
		if p.Event == "save" && p.Storage != "" && !installed[p.Name] {
			trigger := meta.Quote("xhsky_check_form_" + strconv.FormatInt(p.FormID, 10))
			// Form names have already passed ValidIdentifier.
			stmt := fmt.Sprintf("create trigger %s after insert or update on public.%s for each row execute function xhsky_validation.after_write('%s')", trigger, meta.Quote(p.Storage), p.Name)
			if _, err = tx.Exec(ctx, stmt); err != nil {
				return err
			}
			installed[p.Name] = true
		}
		for base, query := range p.Observed {
			if _, err = tx.Exec(ctx, "insert into xhsky_validation.observer values($1,$2,$3,$4)", base, p.Source, p.ID, query); err != nil {
				return err
			}
			if !observed[base] {
				stmt := "create trigger xhsky_form_rule_dependents after insert or update or delete on " + pgx.Identifier{"public", base}.Sanitize() + " for each statement execute function xhsky_validation.after_change()"
				if _, err = tx.Exec(ctx, stmt); err != nil {
					return err
				}
				observed[base] = true
			}
		}
		// Validate existing keys when the constraint becomes active. A grouped scan
		// avoids a correlated uniqueness probe per record on the first publication.
		if p.Event == "save" && (p.GroupScan != "" || len(p.Observed) > 0 || len(p.Rule.Path) > 0) {
			scan := p.GroupScan
			if scan == "" {
				scan = p.Scan
			}
			var duplicate bool
			if err = tx.QueryRow(ctx, scan, p.Rule).Scan(&duplicate); err != nil {
				return err
			}
			if duplicate {
				return &ValidationError{[]Issue{{Table: p.Name, Field: p.Rule.ErrorField, Reason: p.Rule.Code + "：已有记录违反约束：" + p.Rule.Message, RecordTable: "sys_table", RecordID: p.FormID}}}
			}
		}
	}
	return nil
}

// Descend through PostgreSQL view definitions to observe writes via every base
// table, even when an action updates another projection of the same records.
func ruleDependencies(ctx context.Context, db security.DB, name string) ([]string, error) {
	rows, err := db.Query(ctx, `with recursive sources(oid) as (
        select to_regclass('public.'||quote_ident($1))::oid
        union
        select d.refobjid from sources s join pg_class v on v.oid=s.oid and v.relkind='v'
        join pg_rewrite rw on rw.ev_class=v.oid and rw.rulename='_RETURN'
        join pg_depend d on d.classid='pg_rewrite'::regclass and d.objid=rw.oid
            and d.refclassid='pg_class'::regclass and d.refobjid<>v.oid
    ) select distinct c.relname from sources s join pg_class c on c.oid=s.oid
    join pg_namespace n on n.oid=c.relnamespace where n.nspname='public' and c.relkind in ('p','r') order by c.relname`, name)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func formRuleIssue(row map[string]any, name, field, reason string) Issue {
	return Issue{Table: name, Field: field, Reason: text(row["code"]) + "：" + reason, RecordTable: "sys_table", RecordID: integer(row["sys_table_id"])}
}
