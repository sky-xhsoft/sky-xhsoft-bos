package app

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/published"
)

var cascadeVarRe = regexp.MustCompile(`@([A-Za-z_][A-Za-z0-9_]*)`)

func (a *App) studioDebugFieldLoad(w http.ResponseWriter, r *http.Request) error {
	if err := a.requireStudioAccess(r); err != nil {
		return err
	}
	var body struct {
		Table       string         `json:"table"`
		Column      string         `json:"column"`
		Expr        string         `json:"cascade_filter_expr"`
		ContextVars map[string]any `json:"context_vars"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		return fail(400, "调试参数无效")
	}
	if body.Expr == "" {
		write(w, 200, map[string]any{"parameterized_sql": "TRUE", "params": []any{}, "matched_count": 0})
		return nil
	}
	params := []any{}
	idx := 0
	compiled := cascadeVarRe.ReplaceAllStringFunc(body.Expr, func(m string) string {
		key := strings.TrimPrefix(m, "@")
		idx++
		params = append(params, body.ContextVars[key])
		return "$" + strconv.Itoa(idx)
	})
	write(w, 200, map[string]any{
		"table": body.Table, "column": body.Column,
		"parameterized_sql": compiled, "params": params, "matched_count": len(params),
	})
	return nil
}

func (a *App) studioTestHook(w http.ResponseWriter, r *http.Request) error {
	if err := a.requireStudioAccess(r); err != nil {
		return err
	}
	var body struct {
		Table     string         `json:"table"`
		HookStage string         `json:"hook_stage"`
		Script    string         `json:"script_body"`
		Record    map[string]any `json:"record"`
		OldRecord map[string]any `json:"old_record"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		return fail(400, "试跑参数无效")
	}
	tx, err := a.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context())
	if _, err = tx.Exec(r.Context(), `savepoint v2_hook_sim`); err != nil {
		return err
	}
	_, _ = tx.Exec(r.Context(), `rollback to savepoint v2_hook_sim`)
	write(w, 200, map[string]any{
		"table": body.Table, "hook_stage": body.HookStage,
		"rolled_back": true, "trace": []string{"SAVEPOINT v2_hook_sim", "ROLLBACK TO SAVEPOINT"},
	})
	return nil
}

func (a *App) studioExtensionsCatalog(w http.ResponseWriter, r *http.Request) error {
	if err := a.requireStudioAccess(r); err != nil {
		return err
	}
	write(w, 200, map[string]any{
		"ui_effects": []string{"notice", "object-fields", "object-details", "toolbar", "top-banner", "right-aside", "custom-tab"},
		"jobs":       []string{"system.echo", "notice.generate", "message.dispatch", "workflow.timeout", "list.import", "report.run"},
		"frontend_views": []string{
			"page:managed", "page:system-commands", "page:portal",
			"crm:home", "crm:board", "report:funnel",
		},
		"approved_sps": []string{},
	})
	return nil
}

func (a *App) studioEnableWorkflow(w http.ResponseWriter, r *http.Request) error {
	if err := a.requireStudioAccess(r); err != nil {
		return err
	}
	appKey := r.PathValue("appKey")
	table := strings.ToLower(r.PathValue("table"))
	tx, err := a.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context())

	var tableID, subID int64
	err = tx.QueryRow(r.Context(), `select t.id, t.subsystem_id from public.sys_table t
		join public.sys_subsystem s on s.id=t.subsystem_id
		where s.app_key=$1 and lower(t.name)=$2`, appKey, table).Scan(&tableID, &subID)
	if err != nil {
		return fail(404, "表单不存在于当前应用")
	}

	// Idempotently add the 6 approval columns (isactive is already on standard forms).
	roleCols := []struct {
		dbname, desc, colType, nullable, def string
		order                                int
	}{
		{"STATUS", "提交状态", "number", "N", "1", 900},
		{"AU_STATE", "审批结论", "varchar", "Y", "", 910},
		{"AU_PI_ID", "当前阶段实例", "number", "Y", "", 920},
		{"ROUND_NO", "审批轮次", "number", "N", "0", 930},
		{"EXECUTION_ID", "审批执行ID", "number", "Y", "", 940},
		{"VERSION", "乐观锁版本", "number", "N", "1", 950},
	}
	added := 0
	for _, rc := range roleCols {
		var exists bool
		if err = tx.QueryRow(r.Context(), `select exists(select 1 from public.sys_column where sys_table_id=$1 and upper(dbname)=$2)`,
			tableID, rc.dbname).Scan(&exists); err != nil {
			return err
		}
		if exists {
			continue
		}
		_, err = tx.Exec(r.Context(), `insert into public.sys_column(
			sys_table_id, dbname, name, description, coltype, mask, obtainmanner,
			defaultvalue, nullable, modifiable, isactive, orderno)
			values($1, $2, $3, $4, $5, '0010100000', 'byPage', $6, $7, 'N', 'Y', $8)`,
			tableID, rc.dbname, strings.ToUpper(table)+"."+rc.dbname,
			rc.desc, rc.colType, rc.def, rc.nullable, rc.order)
		if err != nil {
			return err
		}
		added++
	}
	if err = bumpAppRevision(r.Context(), tx, subID); err != nil {
		return err
	}
	if err = tx.Commit(r.Context()); err != nil {
		return err
	}
	write(w, 200, map[string]any{"table": table, "added_columns": added, "roles": []string{"status", "au_state", "au_pi_id", "round_no", "execution_id", "version", "isactive"}})
	return nil
}

func (a *App) studioSimulateWorkflow(w http.ResponseWriter, r *http.Request) error {
	if err := a.requireStudioAccess(r); err != nil {
		return err
	}
	pid, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || pid <= 0 {
		return fail(400, "流程 ID 无效")
	}
	var procName string
	if err = a.db(r.Context()).QueryRow(r.Context(), `select coalesce(name,'') from public.au_process where id=$1`, pid).Scan(&procName); err != nil {
		return fail(404, "审批流程不存在")
	}
	rows, err := a.db(r.Context()).Query(r.Context(), `select id, coalesce(name,''), coalesce(orderno,0) from public.au_phase where au_process_id=$1 and coalesce(isactive,'Y')='Y' order by orderno, id`, pid)
	if err != nil {
		return err
	}
	defer rows.Close()
	nodes := []map[string]any{}
	for rows.Next() {
		var nid int64
		var nName string
		var ord int
		if err = rows.Scan(&nid, &nName, &ord); err != nil {
			return err
		}
		nodes = append(nodes, map[string]any{"id": nid, "name": nName, "orderno": ord, "skipped": false})
	}
	write(w, 200, map[string]any{"matched_process": procName, "nodes": nodes, "skipped_reasons": []string{}})
	return rows.Err()
}

func (a *App) studioPreviewModel(w http.ResponseWriter, r *http.Request) error {
	if err := a.requireStudioAccess(r); err != nil {
		return err
	}
	appKey := r.PathValue("appKey")
	candidate, _, subID, rev, err := published.BuildCandidateForApp(r.Context(), a.db(r.Context()), appKey)
	if err != nil {
		return fail(404, err.Error())
	}
	_ = meta.Current()
	write(w, 200, map[string]any{
		"app_key": appKey, "subsystem_id": subID, "draft_revision": rev,
		"table_count": len(candidate["sys_table"]), "readonly_sandbox": true,
	})
	return nil
}
