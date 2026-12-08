package app

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/security"
	"xh-sky/server/migrations"
)

var validStudioIdent = regexp.MustCompile(`^[a-z][a-z0-9_]{1,62}$`)

func (a *App) registerStudioRoutes() {
	a.route("GET /api/studio/apps", true, a.studioListApps)
	a.route("POST /api/studio/apps", true, a.studioCreateApp)
	a.route("GET /api/studio/apps/{appKey}/checklist", true, a.studioAppChecklist)
	a.route("GET /api/studio/apps/{appKey}/forms", true, a.studioListForms)
	a.route("POST /api/studio/apps/{appKey}/forms", true, a.studioCreateForm)
	a.route("GET /api/studio/apps/{appKey}/forms/{table}/validate", true, a.studioValidateForm)
	a.route("GET /api/studio/apps/{appKey}/permissions", true, a.studioGetPermissions)
	a.route("PUT /api/studio/apps/{appKey}/permissions", true, a.studioSavePermissions)
	a.route("POST /api/studio/apps/{appKey}/simulate-permission", true, a.studioSimulatePermission)
	a.route("GET /api/studio/apps/{appKey}/preflight", true, a.studioPreflight)
	a.route("POST /api/studio/apps/{appKey}/apply-ddl", true, a.studioApplyDDL)
	a.route("GET /api/studio/apps/{appKey}/diff", true, a.studioAppDiff)
	a.route("POST /api/studio/apps/{appKey}/publish", true, a.studioAppPublish)
	a.route("GET /api/studio/apps/{appKey}/export-package", true, a.studioExportPackage)
	a.route("POST /api/studio/packages/preview-import", true, a.studioPreviewPackageImport)
	a.route("POST /api/studio/packages/import-draft", true, a.studioImportPackageDraft)
	a.route("POST /api/studio/apps/{appKey}/debug-field-load", true, a.studioDebugFieldLoad)
	a.route("POST /api/studio/apps/{appKey}/test-hook", true, a.studioTestHook)
	a.route("GET /api/studio/extensions/catalog", true, a.studioExtensionsCatalog)
	a.route("POST /api/studio/apps/{appKey}/forms/{table}/enable-workflow", true, a.studioEnableWorkflow)
	a.route("POST /api/studio/apps/{appKey}/workflows/{id}/simulate", true, a.studioSimulateWorkflow)
	a.route("GET /api/studio/apps/{appKey}/preview-model", true, a.studioPreviewModel)
}

func (a *App) requireStudioAccess(r *http.Request) error {
	if err := security.Capability(r.Context(), a.db(r.Context()), security.Subject{UserID: current(r).ID}, "permission.manage"); err != nil {
		return fail(403, "需要系统管理/开发平台权限")
	}
	return nil
}

func bumpAppRevision(ctx context.Context, tx pgx.Tx, subsystemID int64) error {
	_, err := tx.Exec(ctx, `update public.sys_subsystem set draft_revision=coalesce(draft_revision,1)+1 where id=$1`, subsystemID)
	return err
}

func (a *App) studioListApps(w http.ResponseWriter, r *http.Request) error {
	if err := a.requireStudioAccess(r); err != nil {
		return err
	}
	rows, err := a.db(r.Context()).Query(r.Context(), `
		select s.id, coalesce(s.app_key, 'app_'||s.id::text), coalesce(s.name,''),
			coalesce(s.app_type,'business'), s.owner_id, coalesce(s.table_prefix,''),
			coalesce(s.draft_revision,1), coalesce(s.is_published,'N'),
			(select count(*) from public.sys_table t where t.subsystem_id=s.id and coalesce(t.isactive,'Y')='Y')
		from public.sys_subsystem s
		where coalesce(s.isactive,'Y')='Y'
		order by coalesce(s.orderno, 999), s.id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	apps := []map[string]any{}
	for rows.Next() {
		var id, rev, tableCount int64
		var ownerID *int64
		var key, name, appType, prefix, pub string
		if err = rows.Scan(&id, &key, &name, &appType, &ownerID, &prefix, &rev, &pub, &tableCount); err != nil {
			return err
		}
		apps = append(apps, map[string]any{
			"id": id, "app_key": key, "name": name, "app_type": appType,
			"owner_id": ownerID, "table_prefix": prefix,
			"draft_revision": rev, "is_published": pub == "Y", "table_count": tableCount,
		})
	}
	if err = rows.Err(); err != nil {
		return err
	}
	write(w, 200, map[string]any{"apps": apps})
	return nil
}

func (a *App) studioCreateApp(w http.ResponseWriter, r *http.Request) error {
	if err := a.requireStudioAccess(r); err != nil {
		return err
	}
	var body struct {
		Name        string `json:"name"`
		AppKey      string `json:"app_key"`
		TablePrefix string `json:"table_prefix"`
		AppType     string `json:"app_type"`
		OwnerID     *int64 `json:"owner_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		return fail(400, "请求参数无效")
	}
	body.AppKey = strings.ToLower(strings.TrimSpace(body.AppKey))
	body.Name = strings.TrimSpace(body.Name)
	body.TablePrefix = strings.ToLower(strings.TrimSpace(body.TablePrefix))
	if body.Name == "" || !validStudioIdent.MatchString(body.AppKey) {
		return fail(422, "应用名称与英文标识（小写字母开头）必填")
	}
	if body.TablePrefix == "" {
		body.TablePrefix = body.AppKey + "_"
	}
	if body.AppType != "system" {
		body.AppType = "business"
	}
	tx, err := a.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context())

	var dup bool
	if err = tx.QueryRow(r.Context(), `select exists(select 1 from public.sys_subsystem where app_key=$1 or name=$2)`,
		body.AppKey, body.Name).Scan(&dup); err != nil {
		return err
	}
	if dup {
		return fail(409, "应用标识或名称已存在")
	}
	var id int64
	err = tx.QueryRow(r.Context(), `insert into public.sys_subsystem(
		name, app_key, app_type, owner_id, table_prefix, draft_revision, is_published, isactive, orderno)
		values($1, $2, $3, $4, $5, 1, 'N', 'Y', 100) returning id`,
		body.Name, body.AppKey, body.AppType, body.OwnerID, body.TablePrefix).Scan(&id)
	if err != nil {
		return err
	}
	if err = tx.Commit(r.Context()); err != nil {
		return err
	}
	write(w, 201, map[string]any{
		"id": id, "app_key": body.AppKey, "name": body.Name,
		"table_prefix": body.TablePrefix, "draft_revision": 1, "is_published": false,
	})
	return nil
}

func (a *App) studioAppChecklist(w http.ResponseWriter, r *http.Request) error {
	if err := a.requireStudioAccess(r); err != nil {
		return err
	}
	appKey := r.PathValue("appKey")
	var subID, rev int64
	var pub string
	err := a.db(r.Context()).QueryRow(r.Context(),
		`select id, coalesce(draft_revision,1), coalesce(is_published,'N') from public.sys_subsystem where app_key=$1`, appKey).
		Scan(&subID, &rev, &pub)
	if err != nil {
		return fail(404, "应用不存在")
	}
	var tables, cols, menus, perms int64
	_ = a.db(r.Context()).QueryRow(r.Context(),
		`select count(*) from public.sys_table where subsystem_id=$1 and coalesce(isactive,'Y')='Y'`, subID).Scan(&tables)
	_ = a.db(r.Context()).QueryRow(r.Context(),
		`select count(*) from public.sys_column c join public.sys_table t on t.id=c.sys_table_id
		 where t.subsystem_id=$1 and coalesce(c.isactive,'Y')='Y'`, subID).Scan(&cols)
	_ = a.db(r.Context()).QueryRow(r.Context(),
		`select count(*) from public.sys_directory d join public.sys_table t on t.id=d.sys_table_id
		 where t.subsystem_id=$1 and coalesce(d.isactive,'Y')='Y'`, subID).Scan(&menus)
	_ = a.db(r.Context()).QueryRow(r.Context(),
		`select count(*) from public.sys_groupperm_draft where subsystem_id=$1 and permission > 0`, subID).Scan(&perms)

	steps := []map[string]any{
		{"step": 1, "key": "forms", "title": "创建业务表单", "done": tables > 0, "count": tables},
		{"step": 2, "key": "fields", "title": "完善字段与控件", "done": cols > 0, "count": cols},
		{"step": 3, "key": "layouts", "title": "配置列表与双栏布局", "done": tables > 0, "count": tables},
		{"step": 4, "key": "menus", "title": "挂载导航菜单与默认首页", "done": menus > 0, "count": menus},
		{"step": 5, "key": "permissions", "title": "配置角色授权草稿", "done": perms > 0, "count": perms},
		{"step": 6, "key": "publish", "title": "预检建表并发布上线", "done": pub == "Y", "count": rev},
	}
	write(w, 200, map[string]any{"app_key": appKey, "draft_revision": rev, "is_published": pub == "Y", "steps": steps})
	return nil
}

func (a *App) studioListForms(w http.ResponseWriter, r *http.Request) error {
	if err := a.requireStudioAccess(r); err != nil {
		return err
	}
	appKey := r.PathValue("appKey")
	rows, err := a.db(r.Context()).Query(r.Context(), `
		select t.id, coalesce(t.name,''), coalesce(t.aliasname, t.name,''),
			coalesce(t.is_virtual,'N'), coalesce(t.isactive,'Y'),
			(select count(*) from public.sys_column c where c.sys_table_id=t.id)
		from public.sys_table t
		join public.sys_subsystem s on s.id=t.subsystem_id
		where s.app_key=$1
		order by coalesce(t.orderno, 999), t.id`, appKey)
	if err != nil {
		return err
	}
	defer rows.Close()
	forms := []map[string]any{}
	for rows.Next() {
		var id, colCount int64
		var name, alias, isVirt, active string
		if err = rows.Scan(&id, &name, &alias, &isVirt, &active, &colCount); err != nil {
			return err
		}
		forms = append(forms, map[string]any{
			"id": id, "name": name, "aliasname": alias,
			"is_virtual": isVirt == "Y", "isactive": active == "Y", "column_count": colCount,
		})
	}
	write(w, 200, map[string]any{"forms": forms})
	return rows.Err()
}

func (a *App) studioCreateForm(w http.ResponseWriter, r *http.Request) error {
	if err := a.requireStudioAccess(r); err != nil {
		return err
	}
	appKey := r.PathValue("appKey")
	var body struct {
		SourceMode string `json:"source_mode"`
		Name       string `json:"name"`
		AliasName  string `json:"aliasname"`
		IsTree     bool   `json:"is_tree"`
		IsVirtual  bool   `json:"is_virtual"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		return fail(400, "请求参数无效")
	}
	body.Name = strings.ToLower(strings.TrimSpace(body.Name))
	body.AliasName = strings.TrimSpace(body.AliasName)
	if !validStudioIdent.MatchString(body.Name) || body.AliasName == "" {
		return fail(422, "物理表名（小写字母开头）与显示名称必填")
	}
	if migrations.ForbiddenTable(body.Name) {
		return fail(422, "表名为系统保留名称")
	}
	tx, err := a.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context())

	var subID int64
	var prefix, appType string
	err = tx.QueryRow(r.Context(),
		`select id, coalesce(table_prefix,''), coalesce(app_type,'business') from public.sys_subsystem where app_key=$1`,
		appKey).Scan(&subID, &prefix, &appType)
	if err != nil {
		return fail(404, "应用不存在")
	}
	if appType == "business" && prefix != "" && !strings.HasPrefix(body.Name, prefix) {
		return fail(422, "业务应用表名必须以 "+prefix+" 开头")
	}
	var exists bool
	if err = tx.QueryRow(r.Context(), `select exists(select 1 from public.sys_table where lower(name)=$1)`, body.Name).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return fail(409, "表名已存在")
	}

	virtFlag := "N"
	if body.IsVirtual {
		virtFlag = "Y"
	}
	var tableID int64
	err = tx.QueryRow(r.Context(), `insert into public.sys_table(
		name, aliasname, description, mask, subsystem_id, is_virtual, isactive, orderno)
		values($1, $2, $2, 'QAMDS', $3, $4, 'Y', 100) returning id`,
		strings.ToUpper(body.Name), body.AliasName, subID, virtFlag).Scan(&tableID)
	if err != nil {
		return err
	}

	// Generate the 9 standard columns aligned with form_sql.go & security.ServerOwned.
	stdCols := []struct {
		dbName, desc, colType, mask, obtain, def, nullable, isDK string
		order                                                    int
	}{
		{"id", "主键", "number", "0000000000", "pk", "", "N", "N", 10},
		{"sys_client_id", "所属公司", "number", "0000000000", "byPage", "", "N", "N", 20},
		{"sys_org_id", "所属组织", "number", "0000000000", "byPage", "", "N", "N", 30},
		{"name", "名称", "varchar", "1111111110", "byPage", "", "N", "Y", 40},
		{"ownerid", "创建人", "number", "0010100000", "operate", "", "Y", "N", 50},
		{"modifierid", "修改人", "number", "0010100000", "operate", "", "Y", "N", 60},
		{"creationdate", "创建时间", "date", "0010100000", "sysdate", "", "N", "N", 70},
		{"modifieddate", "修改时间", "date", "0010100000", "sysdate", "", "N", "N", 80},
		{"isactive", "可用", "varchar", "1111101000", "byPage", "Y", "N", "N", 90},
	}
	var pkID, dkID int64
	for _, c := range stdCols {
		var colID int64
		err = tx.QueryRow(r.Context(), `insert into public.sys_column(
			sys_table_id, dbname, name, description, coltype, mask, obtainmanner,
			defaultvalue, nullable, modifiable, isdk, isactive, orderno)
			values($1, $2, $3, $4, $5, $6, $7, $8, $9, 'Y', $10, 'Y', $11) returning id`,
			tableID, strings.ToUpper(c.dbName), strings.ToUpper(body.Name+"."+c.dbName),
			c.desc, c.colType, c.mask, c.obtain, c.def, c.nullable, c.isDK, c.order).Scan(&colID)
		if err != nil {
			return err
		}
		if c.dbName == "id" {
			pkID = colID
		} else if c.dbName == "name" {
			dkID = colID
		}
	}
	if _, err = tx.Exec(r.Context(), `update public.sys_table set pk_column_id=$2, dk_column_id=$3 where id=$1`,
		tableID, pkID, dkID); err != nil {
		return err
	}
	if err = bumpAppRevision(r.Context(), tx, subID); err != nil {
		return err
	}
	if err = tx.Commit(r.Context()); err != nil {
		return err
	}
	write(w, 201, map[string]any{"id": tableID, "name": body.Name, "aliasname": body.AliasName, "columns_created": 9})
	return nil
}

func (a *App) studioValidateForm(w http.ResponseWriter, r *http.Request) error {
	if err := a.requireStudioAccess(r); err != nil {
		return err
	}
	table := strings.ToLower(r.PathValue("table"))
	var id int64
	var pk, dk *int64
	err := a.db(r.Context()).QueryRow(r.Context(),
		`select id, pk_column_id, dk_column_id from public.sys_table where lower(name)=$1`, table).Scan(&id, &pk, &dk)
	if err != nil {
		return fail(404, "表单不存在")
	}
	blocking := []string{}
	if pk == nil || *pk == 0 {
		blocking = append(blocking, "缺少主键字段 (pk_column_id)")
	}
	if dk == nil || *dk == 0 {
		blocking = append(blocking, "缺少主显示字段 (dk_column_id)")
	}
	write(w, 200, map[string]any{"valid": len(blocking) == 0, "blocking": blocking, "warnings": []string{}})
	return nil
}
