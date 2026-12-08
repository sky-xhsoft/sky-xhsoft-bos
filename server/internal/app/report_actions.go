package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/report"
	"xh-sky/server/internal/security"
)

type reportActionInput struct {
	Revision int64  `json:"revision"`
	Name     string `json:"name"`
	Private  bool   `json:"private"`
	OwnerID  int64  `json:"owner_id"`
	XML      string `json:"xml"`
	Apply    bool   `json:"apply"`
}

func (a *App) registerBAActions() {
	a.route("POST /api/e/config/templates/{id}/actions/{action}", true, a.reportAction)
}
func (a *App) reportAction(w http.ResponseWriter, r *http.Request) error {
	id, err := rowID(r.PathValue("id"))
	if err != nil {
		return err
	}
	var input reportActionInput
	if err = decode(w, r, &input); err != nil {
		return err
	}
	action := r.PathValue("action")
	if action != "copy" && action != "assign" && action != "recognize" && action != "generate" && action != "package" && action != "clear" {
		return fail(404, "报表动作不存在")
	}
	tx, err := a.db(r.Context()).Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context())
	r = r.WithContext(context.WithValue(r.Context(), transactionKey{}, tx))
	op := "M"
	if action == "copy" || action == "package" {
		op = "Q"
	}
	if err = a.reportDefinitionAccess(r, id, "Q"); err != nil {
		return err
	}
	if op == "M" {
		if _, err = a.reportModel(r, reportTemplate, "M"); err != nil {
			return err
		}
		if err = a.authorizeRecord(r, reportTemplate, "M", id); err != nil {
			return err
		}
	}
	var revision int64
	if err = tx.QueryRow(r.Context(), "select ba_revision from public.re_v_cxtab where id=$1 for update", id).Scan(&revision); err != nil {
		return err
	}
	if input.Revision <= 0 || input.Revision != revision {
		return fail(409, "报表配置已修改，请重新加载")
	}
	v, err := a.reportReadDefinition(r, id)
	if err != nil {
		return err
	}
	var result any
	switch action {
	case "copy":
		result, err = a.reportCopy(r, tx, id, input)
	case "assign":
		result, err = a.reportAssign(r, tx, id, input.OwnerID)
	case "recognize":
		result, err = a.reportRecognize(r, tx, id, input)
	case "clear":
		err = a.reportClearPackages(r, tx, id)
		result = map[string]any{"id": id, "notice": "生成包已清除"}
	case "generate", "package":
		result, err = a.reportPackage(r, tx, id, v, action == "generate")
	}
	if err != nil {
		return err
	}
	if err = security.AuditEvent(r.Context(), tx, current(r).ID, "ba:"+action, id, map[string]any{"revision": revision}); err != nil {
		return err
	}

	if err = tx.Commit(r.Context()); err != nil {
		return err
	}
	write(w, 200, result)
	return nil
}

// Clone only registered columns after checking their capabilities. The supplied
// overrides are server-created; no request keys enter SQL identifiers.
func (a *App) reportCloneRow(r *http.Request, tx pgx.Tx, table string, id int64, overrides map[string]any, internal []string) (int64, error) {
	m, err := a.reportModel(r, table, "A")
	if err != nil {
		return 0, err
	}
	if err = a.authorizeRecord(r, table, "Q", id); err != nil {
		return 0, err
	}
	d, err := a.decision(r, table, "Q", nil)
	if err != nil {
		return 0, err
	}
	keys := []string{}
	for _, key := range meta.Columns(table) {
		if key == "id" {
			continue
		}
		cap, ok := d.Fields[key]
		if !ok {
			continue
		} // Inactive legacy fields are not copied.
		if !cap.Allowed {
			return 0, fail(403, "复制包含不可访问的配置字段："+key)
		}
		keys = append(keys, key)
	}
	keys = append(keys, internal...)
	sort.Strings(keys)
	overrides["ownerid"], overrides["modifierid"] = current(r).ID, current(r).ID
	raw, err := json.Marshal(overrides)
	if err != nil {
		return 0, err
	}
	quoted := []string{}
	for _, key := range keys {
		quoted = append(quoted, meta.Quote(key))
	}
	var newID int64
	err = tx.QueryRow(r.Context(), "insert into "+meta.Quote(table)+" ("+strings.Join(quoted, ",")+") select "+strings.Join(quoted, ",")+
		" from jsonb_populate_record(null::"+meta.Quote(table)+",(select to_jsonb(t)||$2::jsonb from "+meta.Quote(table)+" t where id=$1)) returning id",
		id,
		raw).Scan(&newID)
	if err != nil {
		return 0, err
	}
	if _, err = tx.Exec(r.Context(), "update "+meta.Quote(table)+" set creationdate=now(),modifieddate=now() where id=$1", newID); err != nil {
		return 0, err
	}
	if err = a.authorizeRecord(r, table, "A", newID); err != nil {
		return 0, err
	}
	if err = a.recordObjectLog(r, tx, m, newID, "A"); err != nil {
		return 0, err
	}
	return newID, nil
}

func (a *App) reportCopy(r *http.Request, tx pgx.Tx, id int64, input reportActionInput) (any, error) {
	if (input.Private && strings.TrimSpace(input.Name) == "") || len([]rune(input.Name)) > 255 {
		return nil, fail(422, "新模板名称为必填项且最多255字")
	}
	// Serialize names per owner, so two private saves cannot silently duplicate.
	if _, err := tx.Exec(r.Context(), "select pg_advisory_xact_lock(170100,$1::int)", current(r).ID); err != nil {
		return nil, err
	}
	if strings.TrimSpace(input.Name) == "" {
		// Reserve space for the largest suffix while keeping Oracle's NAME limit.
		err := tx.QueryRow(r.Context(), `select left(source.name,249)||'#'||n
 from public.re_v_cxtab source cross join generate_series(1,10000) n
 where source.id=$1 and not exists (select 1 from public.re_v_cxtab copy
   where copy.ownerid=$2 and copy.name=left(source.name,249)||'#'||n)
 order by n limit 1`, id, current(r).ID).Scan(&input.Name)
		if err == pgx.ErrNoRows {
			return nil, fail(409, "自动编号已用完，请输入新模板名称")
		}
		if err != nil {
			return nil, err
		}
	}
	var exists bool
	if err := tx.QueryRow(r.Context(),
		"select exists(select 1 from public.re_v_cxtab where ownerid=$1 and name=$2)",
		current(r).ID,
		input.Name).Scan(&exists); err != nil {
		return nil, err
	}
	if exists {
		return nil, fail(409, "已存在同名模板")
	}
	var parent int64
	var kind string
	if err := tx.QueryRow(r.Context(), "select coalesce(ba_parent_id,id),reporttype from public.re_v_cxtab where id=$1", id).Scan(&parent, &kind); err != nil {
		return nil, err
	}
	overrides := map[string]any{"name": input.Name, "ba_parent_id": nil, "ba_revision": 1}
	printTemplate := kind == "L" || kind == "P"
	if printTemplate {
		overrides["attr2"] = nil
	}
	if input.Private {
		overrides["ispublic"] = "N"
		overrides["ba_parent_id"] = parent
	}
	newID, err := a.reportCloneRow(r, tx, reportTemplate, id, overrides, []string{"ba_options", "ba_parent_id"})
	if err != nil {
		return nil, err
	}
	if printTemplate {
		var attached bool
		if err = tx.QueryRow(r.Context(), "select exists(select 1 from bc_ba_template_file where cxtab_id=$1)", id).Scan(&attached); err != nil {
			return nil, err
		}
		if attached {
			source := printCrossSource()
			filename, raw, err := a.printReadSource(r, source, id)
			if err != nil {
				return nil, err
			}
			if _, err = a.printSaveFile(r, source, newID, filename, raw, false); err != nil {
				return nil, err
			}
		}
	}
	for _, table := range []string{"re_cxtab_dimension", "re_cxtab_fact", "re_cxtab_jpara", "re_cxtab_reftable"} {
		if err = a.reportCheckDefinitionRows(r, id, table, "Q"); err != nil {
			return nil, err
		}
		rows, err := tx.Query(r.Context(), "select id from "+meta.Quote(table)+" where re_cxtab_id=$1 order by id", id)
		if err != nil {
			return nil, err
		}
		ids := []int64{}
		for rows.Next() {
			var child int64
			if err = rows.Scan(&child); err != nil {
				rows.Close()
				return nil, err
			}
			ids = append(ids, child)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
		for _, child := range ids {
			internal := []string{}
			if table == "re_cxtab_dimension" {
				internal = append(internal, "ba_bucket")
			}
			if _, err = a.reportCloneRow(r, tx, table, child, map[string]any{"re_cxtab_id": newID}, internal); err != nil {
				return nil, err
			}
		}
	}
	return map[string]any{"id": newID, "name": input.Name, "private": input.Private}, nil
}

func (a *App) reportPackage(r *http.Request, tx pgx.Tx, id int64, v report.DefinitionView, generate bool) (any, error) {
	if err := a.authorizeRecord(r, reportTemplate, "X", id); err != nil {
		return nil, err
	}
	configuration, references, err := a.reportPackageConfig(r, id)
	if err != nil {
		return nil, err
	}
	payload := map[string]any{"configuration": configuration,
		"references":   references,
		"version":      1,
		"engine":       "controlled-cxtab",
		"name":         v.Name,
		"source_table": v.SourceTable,

		"definition": v.Definition, "parameters": v.Parameters, "warnings": v.Warnings, "notice": "结构化配置包，不含可执行SQL；旧服务器路径、PRE与JRXML版式不迁移。"}
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(data)
	result := map[string]any{"payload": json.RawMessage(data), "sha256": hex.EncodeToString(digest[:])}
	if generate {
		if err = a.reportClearPackages(r, tx, id); err != nil {
			return nil, err
		}
		for table, key := range map[string]string{"re_cxtab_sql": "insert_sql", "re_cxtab_dexp": "e_sql"} {
			if _, err = a.reportModel(r, table, "Q"); err != nil {
				return nil, err
			}
			if _,
				err = tx.Exec(r.Context(),
				"insert into "+meta.Quote(table)+"(re_cxtab_id,sys_client_id,sys_org_id,"+meta.Quote(key)+",ownerid,modifierid,creationdate,modifieddate) "+
					"select id,sys_client_id,sys_org_id,$2,$3,$3,now(),now() from public.re_v_cxtab where id=$1", id, string(data), current(r).ID); err != nil {
				return nil, err
			}
		}
	}
	return result, nil
}
