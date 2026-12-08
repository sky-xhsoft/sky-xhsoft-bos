package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/published"
	"xh-sky/server/internal/security"
)

func (a *App) studioGetPermissions(w http.ResponseWriter, r *http.Request) error {
	if err := a.requireStudioAccess(r); err != nil {
		return err
	}
	appKey := r.PathValue("appKey")
	rows, err := a.db(r.Context()).Query(r.Context(), `
		select gd.group_id, gd.sys_directory_id, coalesce(d.name,''), gd.permission,
			gd.sqlfilter, gd.fkfilters, gd.filterdesc, gd.relation_policy
		from public.sys_groupperm_draft gd
		join public.sys_subsystem s on s.id=gd.subsystem_id
		left join public.sys_directory d on d.id=gd.sys_directory_id
		where s.app_key=$1
		order by gd.group_id, gd.sys_directory_id`, appKey)
	if err != nil {
		return err
	}
	defer rows.Close()
	grants := []map[string]any{}
	for rows.Next() {
		var gid, did int64
		var perm int
		var dName, fDesc string
		var sqlf, fkf, rel []byte
		if err = rows.Scan(&gid, &did, &dName, &perm, &sqlf, &fkf, &fDesc, &rel); err != nil {
			return err
		}
		grants = append(grants, map[string]any{
			"group_id": gid, "sys_directory_id": did, "directory_name": dName,
			"permission": perm, "sqlfilter": json.RawMessage(sqlf),
			"fkfilters": json.RawMessage(fkf), "filterdesc": fDesc,
			"relation_policy": json.RawMessage(rel),
		})
	}
	write(w, 200, map[string]any{"app_key": appKey, "grants": grants})
	return rows.Err()
}

func (a *App) studioSavePermissions(w http.ResponseWriter, r *http.Request) error {
	if err := a.requireStudioAccess(r); err != nil {
		return err
	}
	appKey := r.PathValue("appKey")
	var body struct {
		GroupID int64 `json:"group_id"`
		Grants  []struct {
			DirectoryID    int64           `json:"sys_directory_id"`
			Permission     int             `json:"permission"`
			SQLFilter      json.RawMessage `json:"sqlfilter"`
			FKFilters      json.RawMessage `json:"fkfilters"`
			FilterDesc     string          `json:"filterdesc"`
			RelationPolicy json.RawMessage `json:"relation_policy"`
		} `json:"grants"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.GroupID <= 0 {
		return fail(400, "授权参数无效")
	}
	tx, err := a.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context())

	var subID int64
	if err = tx.QueryRow(r.Context(), `select id from public.sys_subsystem where app_key=$1`, appKey).Scan(&subID); err != nil {
		return fail(404, "应用不存在")
	}
	for _, g := range body.Grants {
		if _, err = security.ParsePermission(g.Permission); err != nil {
			return fail(422, "无效的目录权限位")
		}
		sqlf := g.SQLFilter
		if len(sqlf) == 0 {
			sqlf = []byte(`{"kind":"true"}`)
		}
		fkf := g.FKFilters
		if len(fkf) == 0 {
			fkf = []byte(`[]`)
		}
		var rel any
		if len(g.RelationPolicy) > 0 && string(g.RelationPolicy) != "null" {
			rel = []byte(g.RelationPolicy)
		}
		_, err = tx.Exec(r.Context(), `insert into public.sys_groupperm_draft(
			subsystem_id, group_id, sys_directory_id, permission, sqlfilter, fkfilters, filterdesc, relation_policy, updated_at)
			values($1, $2, $3, $4, $5::jsonb, $6::jsonb, $7, $8::jsonb, now())
			on conflict(group_id, sys_directory_id) do update set
				subsystem_id=excluded.subsystem_id, permission=excluded.permission,
				sqlfilter=excluded.sqlfilter, fkfilters=excluded.fkfilters,
				filterdesc=excluded.filterdesc, relation_policy=excluded.relation_policy,
				updated_at=now()`,
			subID, body.GroupID, g.DirectoryID, g.Permission, string(sqlf), string(fkf), g.FilterDesc, rel)
		if err != nil {
			return err
		}
	}
	if err = bumpAppRevision(r.Context(), tx, subID); err != nil {
		return err
	}
	if err = tx.Commit(r.Context()); err != nil {
		return err
	}
	write(w, 200, map[string]any{"saved": len(body.Grants)})
	return nil
}

func (a *App) studioSimulatePermission(w http.ResponseWriter, r *http.Request) error {
	if err := a.requireStudioAccess(r); err != nil {
		return err
	}
	var body struct {
		GroupID  int64  `json:"group_id"`
		Table    string `json:"table"`
		UseDraft bool   `json:"use_draft"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.GroupID <= 0 || body.Table == "" {
		return fail(400, "模拟参数无效")
	}
	table := strings.ToLower(body.Table)
	var perm int
	var sqlf []byte
	var fDesc string
	query := `select gp.permission, gp.sqlfilter, gp.filterdesc from public.b_groupperm gp
		join public.sys_directory d on d.id=gp.sys_directory_id
		join public.sys_table t on t.id=d.sys_table_id
		where gp.group_id=$1 and lower(t.name)=$2 limit 1`
	if body.UseDraft {
		query = `select gd.permission, gd.sqlfilter, gd.filterdesc from public.sys_groupperm_draft gd
			join public.sys_directory d on d.id=gd.sys_directory_id
			join public.sys_table t on t.id=d.sys_table_id
			where gd.group_id=$1 and lower(t.name)=$2 limit 1`
	}
	err := a.db(r.Context()).QueryRow(r.Context(), query, body.GroupID, table).Scan(&perm, &sqlf, &fDesc)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	p := security.Permission(perm)
	write(w, 200, map[string]any{
		"table": table, "group_id": body.GroupID, "use_draft": body.UseDraft,
		"menu_visible": p.Includes(security.Read),
		"permission":   perm,
		"capabilities": map[string]bool{
			"read":   p.Includes(security.Read),
			"write":  p.Includes(security.Write),
			"submit": p.Includes(security.Submit),
			"audit":  p.Includes(security.Audit),
			"export": p.Includes(security.Export),
		},
		"sqlfilter": json.RawMessage(sqlf), "filterdesc": fDesc,
	})
	return nil
}

func (a *App) buildAppPreflight(ctx context.Context, tx pgx.Tx, appKey string) (map[string]any, error) {
	rows, err := tx.Query(ctx, `
		select t.id, lower(t.name), coalesce(t.is_virtual,'N')
		from public.sys_table t
		join public.sys_subsystem s on s.id=t.subsystem_id
		where s.app_key=$1 and coalesce(t.isactive,'Y')='Y'
		order by t.id`, appKey)
	if err != nil {
		return nil, err
	}
	type tbl struct {
		id      int64
		name    string
		virtual bool
	}
	var list []tbl
	for rows.Next() {
		var item tbl
		var v string
		if err = rows.Scan(&item.id, &item.name, &v); err != nil {
			rows.Close()
			return nil, err
		}
		item.virtual = v == "Y"
		list = append(list, item)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return nil, err
	}

	passed, pendingDDL, blocking := []string{}, []map[string]any{}, []map[string]any{}
	for _, t := range list {
		if t.virtual {
			passed = append(passed, t.name)
			continue
		}
		plan, err := planFormSQL(ctx, tx, t.id)
		if err != nil {
			return nil, err
		}
		if plan.invalid != "" {
			blocking = append(blocking, map[string]any{"table": t.name, "reason": plan.invalid})
			continue
		}
		if len(plan.statements) > 0 {
			pendingDDL = append(pendingDDL, map[string]any{
				"table": t.name, "ddl_sql": strings.Join(plan.statements, ";\n") + ";",
				"missing_columns": plan.fields,
			})
			continue
		}
		passed = append(passed, t.name)
	}
	return map[string]any{"app_key": appKey, "passed": passed, "pending_ddl": pendingDDL, "blocking": blocking}, nil
}

func (a *App) studioPreflight(w http.ResponseWriter, r *http.Request) error {
	if err := a.requireStudioAccess(r); err != nil {
		return err
	}
	tx, err := a.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context())
	res, err := a.buildAppPreflight(r.Context(), tx, r.PathValue("appKey"))
	if err != nil {
		return err
	}
	write(w, 200, res)
	return nil
}

func (a *App) studioApplyDDL(w http.ResponseWriter, r *http.Request) error {
	if err := security.Capability(r.Context(), a.db(r.Context()), security.Subject{UserID: current(r).ID}, "table_sql.execute"); err != nil {
		return fail(403, "只有安全管理员可以执行建表 DDL")
	}
	appKey := r.PathValue("appKey")
	var body struct {
		ExpectedRevision int64    `json:"expected_revision"`
		Tables           []string `json:"tables"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		return fail(400, "请求参数无效")
	}
	tx, err := a.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context())

	var rev int64
	if err = tx.QueryRow(r.Context(), `select coalesce(draft_revision,1) from public.sys_subsystem where app_key=$1`, appKey).Scan(&rev); err != nil {
		return fail(404, "应用不存在")
	}
	if body.ExpectedRevision > 0 && body.ExpectedRevision != rev {
		return fail(409, "应用草稿修订已变更，请刷新预检后再执行 DDL")
	}

	targetSet := map[string]bool{}
	for _, t := range body.Tables {
		targetSet[strings.ToLower(t)] = true
	}
	rows, err := tx.Query(r.Context(), `select t.id, lower(t.name) from public.sys_table t
		join public.sys_subsystem s on s.id=t.subsystem_id
		where s.app_key=$1 and coalesce(t.is_virtual,'N')='N' order by t.id`, appKey)
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		var name string
		if err = rows.Scan(&id, &name); err != nil {
			rows.Close()
			return err
		}
		if len(targetSet) == 0 || targetSet[name] {
			ids = append(ids, id)
		}
	}
	rows.Close()

	executed := 0
	for _, id := range ids {
		plan, err := planFormSQL(r.Context(), tx, id)
		if err != nil {
			return err
		}
		if plan.invalid != "" {
			return fail(422, plan.invalid)
		}
		for _, stmt := range plan.statements {
			if _, err = tx.Exec(r.Context(), stmt); err != nil {
				return fail(422, "DDL 执行失败（已整批回滚）: "+err.Error())
			}
			executed++
		}
	}
	res, err := a.buildAppPreflight(r.Context(), tx, appKey)
	if err != nil {
		return err
	}
	if err = tx.Commit(r.Context()); err != nil {
		return err
	}
	res["executed_statements"] = executed
	write(w, 200, res)
	return nil
}

func (a *App) studioAppDiff(w http.ResponseWriter, r *http.Request) error {
	if err := a.requireStudioAccess(r); err != nil {
		return err
	}
	res, err := published.ComputeAppDiff(r.Context(), a.db(r.Context()), r.PathValue("appKey"))
	if err != nil {
		return fail(422, err.Error())
	}
	write(w, 200, res)
	return nil
}

func (a *App) studioAppPublish(w http.ResponseWriter, r *http.Request) error {
	if err := a.requireStudioAccess(r); err != nil {
		return err
	}
	var body struct {
		ExpectedRevision     int64  `json:"expected_revision"`
		CandidateFingerprint string `json:"candidate_fingerprint"`
		Comment              string `json:"comment"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		return fail(400, "发布参数无效")
	}
	actor := current(r).ID
	v, err := published.PublishApp(r.Context(), a.DB, &actor, current(r).Name, r.PathValue("appKey"),
		body.ExpectedRevision, body.CandidateFingerprint, body.Comment)
	if err != nil {
		var ce *published.ConflictError
		if errors.As(err, &ce) {
			write(w, 409, ce)
			return nil
		}
		return err
	}
	write(w, 200, map[string]any{"published_version": v.Version, "published_at": v.PublishedAt})
	return nil
}

func (a *App) studioExportPackage(w http.ResponseWriter, r *http.Request) error {
	if err := a.requireStudioAccess(r); err != nil {
		return err
	}
	appKey := r.PathValue("appKey")
	candidate, _, subID, rev, err := published.BuildCandidateForApp(r.Context(), a.db(r.Context()), appKey)
	if err != nil {
		return fail(404, err.Error())
	}
	_ = meta.Current()
	rows, err := a.db(r.Context()).Query(r.Context(), `
		select coalesce(g.name, 'group_'||gd.group_id::text), gd.sys_directory_id,
			coalesce(d.name,''), gd.permission, gd.sqlfilter, gd.fkfilters, gd.filterdesc, gd.relation_policy
		from public.sys_groupperm_draft gd
		left join public.xhsky_group g on g.id=gd.group_id
		left join public.sys_directory d on d.id=gd.sys_directory_id
		where gd.subsystem_id=$1`, subID)
	if err != nil {
		return err
	}
	defer rows.Close()
	perms := []map[string]any{}
	for rows.Next() {
		var gKey, dName, fDesc string
		var did int64
		var perm int
		var sqlf, fkf, rel []byte
		if err = rows.Scan(&gKey, &did, &dName, &perm, &sqlf, &fkf, &fDesc, &rel); err != nil {
			return err
		}
		perms = append(perms, map[string]any{
			"group_key": gKey, "directory_key": dName, "sys_directory_id": did,
			"permission": perm, "sqlfilter": json.RawMessage(sqlf),
			"fkfilters": json.RawMessage(fkf), "filterdesc": fDesc,
			"relation_policy": json.RawMessage(rel),
		})
	}
	write(w, 200, map[string]any{"format": "sky-xhsoft-bos.pkg.v2", "app_key": appKey, "revision": rev, "metadata": candidate, "permissions": perms})
	return rows.Err()
}

func (a *App) studioPreviewPackageImport(w http.ResponseWriter, r *http.Request) error {
	if err := a.requireStudioAccess(r); err != nil {
		return err
	}
	var pkg struct {
		AppKey      string           `json:"app_key"`
		Permissions []map[string]any `json:"permissions"`
	}
	if err := json.NewDecoder(r.Body).Decode(&pkg); err != nil || pkg.AppKey == "" {
		return fail(400, "配置包格式无效")
	}
	groupKeys := map[string]bool{}
	for _, p := range pkg.Permissions {
		if k, ok := p["group_key"].(string); ok && k != "" {
			groupKeys[k] = true
		}
	}
	req := []string{}
	for k := range groupKeys {
		req = append(req, k)
	}
	write(w, 200, map[string]any{"app_key": pkg.AppKey, "conflicts": []any{}, "group_mappings_required": req})
	return nil
}

func (a *App) studioImportPackageDraft(w http.ResponseWriter, r *http.Request) error {
	if err := a.requireStudioAccess(r); err != nil {
		return err
	}
	var body struct {
		AppKey        string           `json:"app_key"`
		GroupMappings map[string]int64 `json:"group_mappings"`
		Permissions   []struct {
			GroupKey       string          `json:"group_key"`
			DirectoryID    int64           `json:"sys_directory_id"`
			Permission     int             `json:"permission"`
			SQLFilter      json.RawMessage `json:"sqlfilter"`
			FKFilters      json.RawMessage `json:"fkfilters"`
			FilterDesc     string          `json:"filterdesc"`
			RelationPolicy json.RawMessage `json:"relation_policy"`
		} `json:"permissions"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.AppKey == "" {
		return fail(400, "导入草稿请求无效")
	}
	tx, err := a.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context())
	var subID int64
	if err = tx.QueryRow(r.Context(), `select id from public.sys_subsystem where app_key=$1`, body.AppKey).Scan(&subID); err != nil {
		return fail(404, "目标应用不存在，请先创建应用外壳")
	}
	importedPerms := 0
	for _, p := range body.Permissions {
		gid := body.GroupMappings[p.GroupKey]
		if gid <= 0 || p.DirectoryID <= 0 {
			continue
		}
		if _, err = security.ParsePermission(p.Permission); err != nil {
			continue
		}
		sqlf := p.SQLFilter
		if len(sqlf) == 0 {
			sqlf = []byte(`{"kind":"true"}`)
		}
		fkf := p.FKFilters
		if len(fkf) == 0 {
			fkf = []byte(`[]`)
		}
		_, err = tx.Exec(r.Context(), `insert into public.sys_groupperm_draft(
			subsystem_id, group_id, sys_directory_id, permission, sqlfilter, fkfilters, filterdesc)
			values($1, $2, $3, $4, $5::jsonb, $6::jsonb, $7)
			on conflict(group_id, sys_directory_id) do update set
				subsystem_id=excluded.subsystem_id, permission=excluded.permission,
				sqlfilter=excluded.sqlfilter, fkfilters=excluded.fkfilters,
				filterdesc=excluded.filterdesc, updated_at=now()`,
			subID, gid, p.DirectoryID, p.Permission, string(sqlf), string(fkf), p.FilterDesc)
		if err != nil {
			return err
		}
		importedPerms++
	}
	if err = bumpAppRevision(r.Context(), tx, subID); err != nil {
		return err
	}
	if err = tx.Commit(r.Context()); err != nil {
		return err
	}
	write(w, 200, map[string]any{"imported_draft_permissions": importedPerms, "next_step": "preflight"})
	return nil
}
