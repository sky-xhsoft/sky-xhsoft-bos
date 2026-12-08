package catalog

import (
	"context"
	_ "embed"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"xh-sky/server/internal/managedaction"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/published"
	"xh-sky/server/internal/security"
)

//go:embed ui_worker.js
var uiWorkerSource string

func serveUIWorker(w http.ResponseWriter, _ *http.Request) error {
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-eval'; connect-src 'none'; worker-src 'none'")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-cache")
	_, err := io.WriteString(w, uiWorkerSource)
	return err
}

const effectRegisteredUI = 10

// uiEffect is the registered effect of a ui action's script on its host.
func uiEffect(a Action, table string) (managedaction.UIEffect, bool) {
	if a.Type != "ui" {
		return managedaction.UIEffect{}, false
	}
	_, effect, ok := managedaction.ScriptUIEffect(a.Script, table)
	return effect, ok
}

// resolveUIEffect fills the derived effect key. Only a ui action sends its
// script to the browser.
func resolveUIEffect(a *Action, table string) {
	if a.Type == "ui" {
		if s, err := managedaction.ParseUIScript(a.Script); err == nil {
			a.UIEffects = s.Effects
			if len(s.Effects) == 1 {
				a.UIEffect = s.Effects[0]
			}
		}
		return
	}
	a.Script = ""
	a.UIEffect, _ = managedaction.HandlerUIEffect(a.Content, table)
}

// A draft UI runs without a saved record, so its effect has no target.
func uiTarget(ids []int64) string {
	if len(ids) != 1 {
		return ""
	}
	return strconv.FormatInt(ids[0], 10)
}

func init() { published.RegisterButtonResolver(bindableAction) }

func bindableAction(row map[string]any, table string, forms published.FormLookup) bool {
	content := value(row["content"])
	if content == "" {
		content = value(row["scripts"])
	}
	a := Action{
		Table: table, Name: value(row["name"]), Placement: value(row["displaytype"]),
		Type: value(row["actiontype"]), Script: value(row["scripts"]), Content: content, Target: value(row["urltarget"]),
	}
	resolveUIEffect(&a, table)
	// Url actions that open a form are judged against the publication being
	// validated, not the process registry (empty in a command line publish).
	if a.Type == "url" && placements[a.Placement] {
		if target, ok := strings.CutPrefix(a.Content, "table:"); ok {
			return forms.HasTable(target)
		}
		if strings.HasPrefix(a.Content, "new:") || strings.HasPrefix(a.Content, "list:") {
			_, _, _, ok := relatedTarget(a.Content, forms)
			return ok
		}
	}
	return canBind(a)
}

func canBind(a Action) bool {
	_, ok := handlerFor(a)
	return ok && placements[a.Placement] && actionTypes[a.Type]
}

func uiActionRowContext(ctx context.Context, a Action) context.Context {
	// The expression check reads a saved timer draft. The action and field
	// binding still come from the published configuration.
	if a.Type == "ui" && (slices.Contains(a.UIEffects, "jobs.trigger.check") || slices.Contains(a.UIEffects, "jobs.trigger.preview")) {
		return meta.WithDraftData(ctx)
	}
	return ctx
}

// Candidate IDs narrow the ordinary scoped reference query. The caller still
// applies row, label and field policies to all returned options.
func ButtonActionIDs(ctx context.Context, db security.DB, form int64) ([]int64, error) {
	rows, err := db.Query(ctx, `select a.id,lower(t.name),coalesce(a.name,''),coalesce(a.displaytype,''),coalesce(a.actiontype,''),coalesce(a.scripts,''),
 coalesce(nullif(a.content,''),a.scripts,''),coalesce(a.urltarget,'') from public.sys_action a join public.sys_table t on t.id=a.sys_table_id
 where a.sys_table_id=$1 and a.isactive='Y' and t.isactive='Y'`, form)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var a Action
		if err = rows.Scan(&a.ID, &a.Table, &a.Name, &a.Placement, &a.Type, &a.Script, &a.Content, &a.Target); err != nil {
			return nil, err
		}
		resolveUIEffect(&a, a.Table)
		if canBind(a) {
			ids = append(ids, a.ID)
		}
	}
	return ids, rows.Err()
}

func buttonPermission(ctx context.Context, db security.DB, subject security.Subject, table string, id int64, a Action) error {
	effect, ok := uiEffect(a, table)
	if (a.Type == "ui" && !ok) || id <= 0 {
		return security.Deny("界面动作或来源不可用")
	}
	authorize := func(table string, row *int64, operation security.Operation) (security.Decision, error) {
		d, err := (security.Service{DB: db}).Authorize(ctx, subject, security.Resource{Table: table, ObjectID: row}, operation)
		if err == nil && !d.Allowed {
			err = security.Deny(d.Reason)
		}
		return d, err
	}
	d, err := authorize(table, &id, security.Query)
	if err != nil {
		return err
	}
	if a.Placement == "fieldbutton" {
		visible := false
		for _, field := range a.BoundFields {
			cap := d.Fields[strings.ToLower(field)]
			if cap.Allowed && len(cap.Mask) == 10 && cap.Mask[2] == '1' {
				visible = true
				break
			}
		}
		if !visible {
			return security.Deny("按钮字段未绑定或不可见")
		}
	}
	if a.Type != "ui" || effect.Pending {
		return nil
	}
	for _, key := range a.UIEffects {
		e, _ := managedaction.LookupUIEffect(key, table)
		op := e.Operation
		// The listing hides an effect without its capability; execution checks it again.
		if e.Capability != "" {
			if err := security.Capability(ctx, db, subject, e.Capability); err != nil {
				return err
			}
		}
		if key == "identity.password" && id != subject.UserID {
			if err := security.Capability(ctx, db, subject, "user.resetPassword"); err != nil {
				return err
			}
			op = security.Modify
		}
		if op != security.Query {
			if _, err := authorize(table, &id, op); err != nil {
				return err
			}
		}
		if key == "jobs.instance.create" {
			if _, err := authorize("sys_pinstance", nil, security.Create); err != nil {
				return err
			}
		}
	}
	return err
}
