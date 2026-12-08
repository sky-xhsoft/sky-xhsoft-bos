package app

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"net/http"
	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/meta"

	"xh-sky/server/internal/security"
	"xh-sky/server/internal/workflow"
)

func (a *App) registerWorkflowRuntime() {
	a.route("POST /api/d/actions/batch", true, func(w http.ResponseWriter, r *http.Request) error {
		var body struct {
			Items []workflow.Command `json:"items"`
		}
		if err := decode(w, r, &body); err != nil {
			return err
		}
		out, err := a.workflowFor(r).Batch(r.Context(), current(r).ID, body.Items, r.Header.Get("Idempotency-Key"))
		if err != nil {
			return err
		}
		write(w, 200, map[string]any{"items": out})
		return nil
	})
	a.route("POST /api/d/actions", true, a.workflowAction)
	a.route("GET /api/d/inbox", true, a.workflowInbox)
	a.route("GET /api/d/settings", true, func(w http.ResponseWriter, r *http.Request) error {
		out, err := a.workflowFor(r).Settings(r.Context(), current(r).ID)
		if err != nil {
			return err
		}
		write(w, 200, out)
		return nil
	})
	a.route("GET /api/d/phases/{id}", true, a.workflowDetail)
	a.route("GET /api/d/documents/{table}/{id}", true, a.workflowDetail)
}
func (a *App) workflowAction(w http.ResponseWriter, r *http.Request) error {
	var c workflow.Command
	if err := decode(w, r, &c); err != nil {
		return err
	}
	out, err := a.workflowFor(r).Execute(r.Context(), current(r).ID, c, r.Header.Get("Idempotency-Key"))
	if err != nil {
		return err
	}
	write(w, 200, out)
	return nil
}
func (a *App) workflowInbox(w http.ResponseWriter, r *http.Request) error {
	page, err := bound(r.URL.Query().Get("page"), 1, 1000000)
	if err != nil {
		return err
	}
	size, err := bound(r.URL.Query().Get("page_size"), 10, 100)
	if err != nil {
		return err
	}
	assigned := r.URL.Query().Get("assigned") == "true"
	out, err := a.workflowFor(r).Inbox(r.Context(), current(r).ID, assigned, page, size)
	if err != nil {
		return err
	}
	write(w, 200, out)
	return nil
}
func (a *App) workflowDetail(w http.ResponseWriter, r *http.Request) error {
	id, err := rowID(r.PathValue("id"))
	if err != nil {
		return err
	}
	phase := int64(0)
	if r.Pattern == "GET /api/d/phases/{id}" {
		phase = id
		id = 0
	}
	out, err := a.workflowFor(r).Detail(r.Context(), current(r).ID, r.PathValue("table"), id, phase)
	if err != nil {
		return err
	}
	write(w, 200, out)
	return nil
}

// Clone only the request-local DB handle; registered programs and ports are immutable.
func (a *App) workflowFor(r *http.Request) *workflow.Runtime {
	runtime := *a.Workflow
	runtime.DB = a.db(r.Context())
	return &runtime
}

func workflowRequest(ctx context.Context, tx pgx.Tx, actor int64) *http.Request {
	ctx = context.WithValue(context.WithValue(ctx, transactionKey{}, tx), userKey, identity{ID: actor})
	r, _ := http.NewRequestWithContext(ctx, http.MethodGet, "/", nil)
	return r
}

func (a *App) workflowChecks(ctx context.Context, tx pgx.Tx, actor int64, table string, id int64) error {
	var raw string
	if err := tx.QueryRow(ctx, "select case when b.definition->>'managed_submit'='true' then '' else coalesce(t.props,'') end from xhsky_meta_runtime.sys_table t left join xhsky_meta_runtime.sys_workflow_binding b on b.sys_table_id=t.id where lower(t.name)=$1", table).Scan(&raw); err != nil {
		return err
	}
	m := Model{Name: table}
	m.applyTableProps(raw)
	return a.submitChecks(workflowRequest(ctx, tx, actor), tx, &m, id)
}

func (a *App) workflowPhaseLabels(ctx context.Context, tx pgx.Tx, actor int64, ids []int64) (map[int64]string, error) {
	out := map[int64]string{}
	if len(ids) == 0 {
		return out, nil
	}
	r := workflowRequest(ctx, tx, actor)
	if err := a.allow(r, "au_pi_user", "Q"); err != nil {
		if managedDenied(err) {
			return out, nil
		}
		return nil, err
	}
	m, err := a.model(r.Context(), "au_pi_user")
	if err != nil {
		return nil, err
	}
	if err = a.secureModel(r, m); err != nil {
		return nil, err
	}
	f := m.field("au_pi_id")
	if f == nil || f.referenceSource != meta.PhaseInstanceSource || !readableScene(*f) {
		return out, nil
	}
	refs, err := a.phaseReferences(r, f, nil, "", len(ids), ids)
	for _, ref := range refs {
		out[ref.ID] = ref.Label
	}
	return out, err
}

func (a *App) workflowStageAction(ctx context.Context, tx pgx.Tx, actor int64, table string, id, action int64, occurrence string) error {
	_, err := a.ExecuteManagedAction(ctx, tx, actor, table, action, catalog.ActionInput{IDs: []int64{id}, Confirmed: true, RequestKey: fmt.Sprintf("stage/%s/%d", occurrence, action)})
	return err
}

func (a *App) workflowDocumentLabels(ctx context.Context, tx pgx.Tx, actor int64, table string, d security.Decision) (workflow.LabelProjection, error) {
	r := workflowRequest(ctx, tx, actor)
	m, err := a.model(r.Context(), table)
	if err != nil {
		return workflow.LabelProjection{}, err
	}
	if err = a.secureFields(r, m, d); err != nil {
		return workflow.LabelProjection{}, err
	}
	return workflow.LabelProjection{Columns: project(m), Keys: referenceLabelKeys(m), Args: m.Args}, nil
}
