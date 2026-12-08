package app

import (
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"net/http"
	"strings"

	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

func (a *App) reportPackageConfig(r *http.Request, id int64) (map[string]any, []string, error) {
	m, err := a.reportModel(r, reportTemplate, "Q")
	if err != nil {
		return nil, nil, err
	}
	keys := []string{"name", "description", "reporttype", "ispublic", "maxrows", "user_dims", "orderno", "isactive", "re_cxtab_category_id"}
	quoted := []string{}
	for _, key := range keys {
		if f := m.field(key); f == nil || f.Expr == "" {
			return nil, nil, fail(403, "配置包字段不可访问："+key)
		}
		quoted = append(quoted, meta.Quote(key))
	}
	var data []byte
	if err = a.db(r.Context()).QueryRow(r.Context(),
		"select to_jsonb(t) from (select "+strings.Join(quoted,
			",")+" from public.re_v_cxtab where id=$1) t",
		id).Scan(&data); err != nil {
		return nil, nil, err
	}
	var values map[string]any
	if err = json.Unmarshal(data, &values); err != nil {
		return nil, nil, err
	}
	refs, err := a.reportModel(r, "re_cxtab_reftable", "Q")
	if err != nil {
		return nil, nil, err
	}
	if f := refs.field("sys_table_id"); f == nil || f.Expr == "" {
		return nil, nil, fail(403, "引用表字段不可访问")
	}
	if err = a.reportCheckDefinitionRows(r, id, "re_cxtab_reftable", "Q"); err != nil {
		return nil, nil, err
	}
	rows, err := a.db(r.Context()).Query(r.Context(), "select sys_table_id from public.re_cxtab_reftable where re_cxtab_id=$1 and isactive='Y' order by id", id)
	if err != nil {
		return nil, nil, err
	}
	tables := []string{}
	for rows.Next() {
		var tid int64
		if err = rows.Scan(&tid); err != nil {
			rows.Close()
			return nil, nil, err
		}
		tables = append(tables, meta.TableName(tid))
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, nil, err
	}
	for _, table := range tables {
		if table == "" {
			return nil, nil, fail(422, "未迁移：引用表尚未发布")
		}
		if err = a.allow(r, table, "Q"); err != nil {
			return nil, nil, err
		}
	}
	return values, tables, nil
}

// Generated packages are reproducible service output. Their read-only generic
// tabs cannot delete them; this explicit parent-authorized action can.
func (a *App) reportClearPackages(r *http.Request, tx pgx.Tx, id int64) error {
	if err := a.authorizeRecord(r, reportTemplate, "M", id); err != nil {
		return err
	}
	ctx := r.Context()
	subject, err := security.LoadSubject(ctx, tx, current(r).ID)
	if err != nil {
		return err
	}
	packages := []struct {
		table, key string
		ids        []int64
	}{{table: "re_cxtab_sql", key: "insert_sql"}, {table: "re_cxtab_dexp", key: "e_sql"}}
	for i, pkg := range packages {
		table, key := pkg.table, pkg.key
		m, err := a.reportModel(r, table, "Q")
		if err != nil {
			return err
		}
		if f := m.field(key); f == nil || f.Expr == "" {
			return fail(403, "生成包字段不可访问")
		}
		decision, err := a.decision(r, table, "Q", nil)
		if err != nil {
			return err
		}
		// The parent action grants deletion of generated output. Preserve the
		// child's read grant/filter and apply its stricter write boundaries.
		decision.RequiredPermission = security.Write
		where, args, err := (security.Service{DB: tx}).Where(ctx, subject, table, decision, 1)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, "select id,("+where+") is true from public."+meta.Quote(table)+" where re_cxtab_id=$1 order by id for update",
			append([]any{id}, args...)...)
		if err != nil {
			return err
		}
		packages[i].ids, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (int64, error) {
			var child int64
			var allowed bool
			if err := row.Scan(&child, &allowed); err != nil {
				return 0, err
			}
			if !allowed {
				return 0, fail(403, "无权清除该组织的生成包")
			}
			return child, nil
		})
		if err != nil {
			return err
		}
	}
	for _, pkg := range packages {
		if _, err = tx.Exec(ctx, "delete from public."+meta.Quote(pkg.table)+" where id=any($1)", pkg.ids); err != nil {
			return err
		}
	}
	return nil
}
