package app

// Stream D integration seams. Keep domain logic in modules/d for coordinated merging.
import (
	"github.com/jackc/pgx/v5"
	"net/http"
	"strings"
	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/workflow"
)

func (m *Model) workflowDefinition() bool {
	return m.formRole == "workflow.definition" || m.formRole == "workflow.template"
}
func (a *App) registerWorkflow() {
	a.route("POST /api/d/templates/{id}/generate", true, a.generateWorkflow)
	a.route("POST /api/d/templates/{id}/submit", true, a.generateWorkflow)
	a.route("POST /api/d/templates/{id}/void", true, a.voidWorkflowTemplate)
}
func (a *App) authorizeTemplate(r *http.Request, actions string) error {
	m, err := a.model(r.Context(), "au_process_tpl")
	if err != nil {
		return err
	}
	if m.SubmitCapability != "workflow.template.submit" {
		return fail(403, "缺少流程模板角色")
	}
	for _, action := range actions {
		if !strings.Contains(m.Mask, string(action)) {
			return fail(403, "表规则不允许此操作")
		}
		if err = a.allow(r, "au_process_tpl", string(action)); err != nil {
			return err
		}
	}
	return nil
}
func (a *App) generateWorkflow(w http.ResponseWriter, r *http.Request) error {
	actions := "QMS"
	if r.Pattern == "POST /api/d/templates/{id}/submit" {
		actions = "QS"
	}
	if err := a.authorizeTemplate(r, actions); err != nil {
		return err
	}
	id, err := rowID(r.PathValue("id"))
	if err != nil {
		return err
	}
	var body struct {
		Version int64 `json:"version"`
	}
	if err = decode(w, r, &body); err != nil {
		return err
	}
	if actions == "QS" {
		out, err := a.workflowFor(r).Execute(r.Context(), current(r).ID, workflow.Command{
			Action: "submit", Table: "au_process_tpl", ID: id, Version: body.Version,
		}, r.Header.Get("Idempotency-Key"))
		if err != nil {
			return err
		}
		write(w, 200, out)
		return nil
	}
	result, err := workflow.GenerateFromTemplate(r.Context(), a.db(r.Context()), id, body.Version, current(r).ID, r.Header.Get("Idempotency-Key"))
	if err != nil {
		return err
	}
	write(w, 200, result)
	return nil
}
func (a *App) voidWorkflowTemplate(w http.ResponseWriter, r *http.Request) error {
	if err := a.authorizeTemplate(r, "QV"); err != nil {
		return err
	}
	id, err := rowID(r.PathValue("id"))
	if err != nil {
		return err
	}
	var body struct {
		Version int64 `json:"version"`
	}
	if err = decode(w, r, &body); err != nil {
		return err
	}
	if err = a.authorizeRecord(r, "au_process_tpl", "V", id); err != nil {
		return err
	}
	tag, err := a.db(r.Context()).Exec(r.Context(), `update au_process_tpl set isactive='N',version=version+1,modifierid=$3,modifieddate=now()
  where id=$1 and version=$2 and status=1 and isactive='Y'
 and not exists(select 1 from d_business_execution e where e.id=au_process_tpl.execution_id and e.state='failed')`, id, body.Version, current(r).ID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fail(409, "模板已变更或不是未提交状态，请刷新")
	}
	write(w, 200, map[string]string{"message": "已作废", "uiEffect": "refresh"})
	return nil
}
func (a *App) deleteWorkflow(w http.ResponseWriter, r *http.Request, tx pgx.Tx, m *Model, id int64) (bool, error) {
	table := m.Name
	if !m.workflowDefinition() {
		return false, nil
	}
	if err := workflow.AuthorizeParents(r.Context(), tx, current(r).ID, table, id, nil); err != nil {
		return true, err
	}
	effect, err := workflow.DeleteDefinition(r.Context(), tx, table, id, current(r).ID)
	if err != nil {
		return true, err
	}
	if err = catalog.AfterDelete(r.Context(), tx, current(r).ID, table, id); err != nil {
		return true, err
	}
	if err = tx.Commit(r.Context()); err != nil {
		return true, err
	}
	message := "删除成功"
	if effect == "archived" {
		message = "已归档，运行历史已保留"
	}
	write(w, 200, map[string]any{"ok": true, "effect": effect, "message": message})
	return true, nil
}
