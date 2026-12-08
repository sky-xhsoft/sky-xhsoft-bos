package published

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"sort"
	"strings"

	"xh-sky/server/internal/managedaction"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
	"xh-sky/server/migrations"
)

// FormLookup answers whether a form and its field take part in a publication.
type FormLookup interface {
	HasTable(table string) bool
	HasColumn(table, key string) bool
}

// candidateForms are the active forms and fields of the snapshot being
// validated. Url action targets (table:/new:/list:) are judged against them, so
// a form added by the same publication counts and a process whose registry is
// not loaded (command line publish) judges the same way as the API.
type candidateForms map[string]map[string]bool

func (f candidateForms) HasTable(table string) bool       { return f[table] != nil }
func (f candidateForms) HasColumn(table, key string) bool { return f[table][key] }

func formsOf(s Snapshot) candidateForms {
	tables := index(s["sys_table"])
	forms := candidateForms{}
	for _, t := range tables {
		if t["isactive"] == "Y" {
			forms[strings.ToLower(text(t["name"]))] = map[string]bool{}
		}
	}
	for _, c := range s["sys_column"] {
		if fields := forms[strings.ToLower(text(tables[integer(c["sys_table_id"])]["name"]))]; fields != nil && c["isactive"] == "Y" {
			fields[strings.ToLower(text(c["dbname"]))] = true
		}
	}
	return forms
}

// Catalog supplies its configured-handler registry at process startup.
var configuredButton func(map[string]any, string, FormLookup) bool

func RegisterButtonResolver(resolve func(map[string]any, string, FormLookup) bool) {
	configuredButton = resolve
}

func buttonActionIssues(s Snapshot) []Issue {
	actions, tables := index(s["sys_action"]), index(s["sys_table"])
	forms := formsOf(s)
	name := func(id any) string { return strings.ToLower(text(tables[integer(id)]["name"])) }
	var issues []Issue
	for _, a := range actions {
		if a["actiontype"] == "ui" {
			if issue := uiScriptIssue(uiActionScript(a), name(a["sys_table_id"]), a["isactive"] == "Y"); issue != "" {
				issues = append(issues, recordIssue("sys_action", a, name(a["sys_table_id"]), "scripts", issue))
			}
		}
	}
	for _, c := range s["sys_column"] {
		n := name(c["sys_table_id"])
		if c["isactive"] != "Y" {
			continue
		}
		if id := integer(c["action_id"]); id > 0 {
			a := actions[id]
			effect, ui := uiScriptEffect(a, n)
			eligible := a["actiontype"] == "managed" && a["isactive"] == "Y" || a["actiontype"] == "ui" && ui && (a["isactive"] == "Y" || effect.Pending)
			if !eligible && a["isactive"] == "Y" && a["actiontype"] != "ui" && configuredButton != nil {
				eligible = configuredButton(a, n, forms)
			}
			if !eligible || integer(a["sys_table_id"]) != integer(c["sys_table_id"]) || strings.TrimPrefix(strings.ToLower(text(c["displaytype"])), "obj_") != "button" {
				issues = append(issues, recordIssue("sys_column", c, n, "action_id", "按钮须绑定本表启用的受管动作"))
			}
		}
	}
	return issues
}

// managedActionIssues checks the active managed actions (I2): the script
// (SYS_ACTION.SCRIPTS) compiles, errors naming the line and column; the
// options declare valid parameters, permission and events. Fields and targets
// are checked when the script runs, by the same paths as a form save.
func managedActionIssues(s Snapshot, _ fieldSet) []Issue {
	actions, tables := index(s["sys_action"]), index(s["sys_table"])
	issues := buttonActionIssues(s)
	forms := map[string]bool{}
	name := func(id any) string { return strings.ToLower(text(tables[integer(id)]["name"])) }
	for _, t := range tables {
		n := name(t["id"])
		if t["isactive"] == "Y" && meta.ValidIdentifier(n) && !migrations.ForbiddenTable(n) {
			forms[n] = true
		}
	}
	ids := make([]int64, 0, len(actions))
	for id := range actions {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		a := actions[id]
		if a["isactive"] != "Y" || a["actiontype"] != "managed" {
			continue
		}
		if _, err := security.ParseScope(text(a["filter"])); err != nil {
			issues = append(issues, recordIssue("sys_action", a, "动作", "filter", err.Error()))
		}
		if err := managedaction.CompileScript(text(a["scripts"])); err != nil {
			issues = append(issues, recordIssue("sys_action", a, "动作", "scripts", err.Error()))
		}
		var options managedaction.Options
		raw, _ := json.Marshal(a["managed_options"])
		err := json.Unmarshal(raw, &options)
		if err == nil {
			err = options.Validate(name(a["sys_table_id"]), forms)
		}
		if err != nil {
			issues = append(issues, recordIssue("sys_action", a, "动作", "managed_options", err.Error()))
		}
	}
	return issues
}

// dropManagedStepBindings removes the "执行步骤" panel (1037: managed-action-steps)
// from a publication made before 1065; the component no longer exists (I2).
func dropManagedStepBindings(s Snapshot) {
	rows := s["sys_form_ui_binding"]
	if rows == nil {
		return
	}
	kept := rows[:0]
	for _, b := range rows {
		if text(b["component_key"]) != "managed-action-steps" {
			kept = append(kept, b)
		}
	}
	s["sys_form_ui_binding"] = kept
}

func restoreButtonActions(ctx context.Context, tx pgx.Tx, snapshot Snapshot) (Snapshot, error) {
	var ready bool
	if _, modern := snapshot["button_bindings_1040"]; !modern {
		if err := tx.QueryRow(ctx, "select to_regprocedure('public.xhsky_button_compat(jsonb)') is not null").Scan(&ready); err != nil {
			return nil, err
		}
		if ready {
			var raw []byte
			if err := tx.QueryRow(ctx, "select public.xhsky_button_compat($1::jsonb)", snapshot).Scan(&raw); err != nil {
				return nil, err
			}
			var upgraded Snapshot
			if err := decodeSnapshot(raw, &upgraded); err != nil {
				return nil, err
			}
			snapshot = upgraded
		}
	}
	upgradeUIEffectScripts(snapshot)
	// A publication made before 1065 carries managed action steps; the
	// migration's converter writes them as the action's script.
	if _, steps := snapshot["sys_action_step"]; steps {
		if err := tx.QueryRow(ctx, "select to_regprocedure('public.xhsky_managed_script_compat(jsonb)') is not null").Scan(&ready); err != nil {
			return nil, err
		}
		if ready {
			var raw []byte
			if err := tx.QueryRow(ctx, "select public.xhsky_managed_script_compat($1::jsonb)", snapshot).Scan(&raw); err != nil {
				return nil, err
			}
			var upgraded Snapshot
			if err := decodeSnapshot(raw, &upgraded); err != nil {
				return nil, err
			}
			snapshot = upgraded
		}
	}
	if issues := buttonActionIssues(snapshot); len(issues) > 0 {
		return nil, &ValidationError{issues}
	}
	return snapshot, nil
}
