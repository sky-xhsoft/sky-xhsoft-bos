package app

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/formrules"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

var stateDraftTables = map[string]string{"model": "sys_state_model", "transitions": "sys_transition", "locks": "sys_state_lock", "workflow": "sys_workflow_binding"}

func (a *App) stateRoutes() {
	for _, method := range []string{"GET", "PUT", "DELETE"} {
		a.route(method+" /api/forms/{id}/state/{kind}", true, a.calcDraft)
	}
	for _, method := range []string{"GET", "POST"} {
		a.route(method+" /api/data/{table}/{id}/transitions", true, a.stateTransition)
	}
}

type edgeChoice struct {
	RoleAllowed  bool   `json:"-"`
	Code         string `json:"code"`
	Target       string `json:"target"`
	Confirmation string `json:"confirmation,omitempty"`
	Predicate    string `json:"-"`
	Arguments    []byte `json:"-"`
	Action       int64  `json:"-"`
	// H4: fields written with the transition and the G1 follow-up actions.
	InputFields    []stateInputField `json:"input_fields"`
	AfterID        int64             `json:"-"`
	OnRejectID     int64             `json:"-"`
	AfterAction    *followUp         `json:"after_action,omitempty" db:"-"`
	OnRejectAction *followUp         `json:"on_reject_action,omitempty" db:"-"`
}

type stateInputField struct {
	Field    string `json:"field"`
	Required bool   `json:"required,omitempty"`
	Label    string `json:"label,omitempty"`
	Hint     string `json:"hint,omitempty"`
}

// followUp is a G1 action the page offers after a transition or a rejection.
type followUp struct {
	ID    int64  `json:"id"`
	Label string `json:"label"`
}

// blockedEdge is an edge whose condition is not met, with its remedy action.
type blockedEdge struct {
	Code           string    `json:"code"`
	Target         string    `json:"target"`
	OnRejectAction *followUp `json:"on_reject_action,omitempty"`
}
type stateView struct {
	bound   bool
	Source  string        `json:"source"`
	Version string        `json:"version"`
	Choices []edgeChoice  `json:"choices"`
	Blocked []blockedEdge `json:"blocked"`
}
type transitionInput struct {
	Target    string         `json:"target"`
	Source    string         `json:"source"`
	Version   string         `json:"version"`
	Code      string         `json:"code"`
	Confirmed bool           `json:"confirmed"`
	Inputs    map[string]any `json:"inputs"`
}

// The record is locked by every producer before it obtains executable choices.
func stateChoices(ctx context.Context, tx pgx.Tx, actor int64, table, field string, id int64, event string, lock bool) (stateView, error) {
	v := stateView{Choices: []edgeChoice{}, Blocked: []blockedEdge{}}
	q := "select coalesce(" + meta.Quote(field) + "::text,''),coalesce(to_jsonb(d)->>(select roles->>'version' from xhsky_state.binding where form_name=$2),xmin::text),coalesce(to_jsonb(d)->>'sys_client_id','') from public." + meta.Quote(table) + " d where id=$1"
	if lock {
		q += " for update"
	}
	var tenant string
	err := tx.QueryRow(ctx, q, id, table).Scan(&v.Source, &v.Version, &tenant)
	if err == pgx.ErrNoRows {
		return v, fail(404, "记录不存在")
	}
	if err != nil {
		return v, err
	}
	if tenant == "" {
		var scoped bool
		if err = tx.QueryRow(ctx, `select exists(select from xhsky_state.model where form_name=$1 and coalesce((dictionary->>'tenant')::boolean,false))`, table).Scan(&scoped); err != nil {
			return v, err
		}
		if scoped {
			return v, fail(422, "状态字典按租户配置，但记录缺少租户字段 sys_client_id")
		}
	}
	rows, err := tx.Query(ctx, `select (role_id=0 or exists(select from public.xhsky_group_user gu
        join public.xhsky_group g on g.id=gu.group_id join public.xhsky_user u on u.id=gu.user_id and u.sys_client_id=g.sys_client_id
        where gu.user_id=$4 and g.isactive and g.id=e.role_id)),code,coalesce(t.target_value,''),confirmation,predicate,arguments,action_id,
        coalesce(input_fields,'[]'::jsonb),coalesce(after_action_id,0),coalesce(on_reject_action_id,0)
        from xhsky_state.edge e join xhsky_state.targets($1,$2,$5) t on e.code=t.edge_code
        where form_name=$1 and event=$3 order by t.sort_order,code`, table, v.Source, event, actor, tenant)
	if err != nil {
		return v, err
	}
	edges, err := pgx.CollectRows(rows, pgx.RowToStructByPos[edgeChoice])
	if err != nil {
		return v, err
	}
	v.bound = len(edges) > 0
	for _, e := range edges {
		if !e.RoleAllowed || e.Target == "" {
			continue
		}
		p := strings.ReplaceAll(e.Predicate, "($1)", "d")
		var allowed bool
		err = tx.QueryRow(ctx, "select coalesce(("+p+"),false) from public."+meta.Quote(table)+" d where d.id=$1 and $2::jsonb is not null", id, e.Arguments).Scan(&allowed)
		if err != nil {
			return v, err
		}
		if e.AfterID != 0 {
			if e.AfterAction, err = followUpAction(ctx, tx, e.AfterID); err != nil {
				return v, err
			}
		}
		if e.OnRejectID != 0 {
			if e.OnRejectAction, err = followUpAction(ctx, tx, e.OnRejectID); err != nil {
				return v, err
			}
		}
		if e.InputFields == nil {
			e.InputFields = []stateInputField{}
		}
		// An edge with input fields is offered first and checked again after
		// its inputs are written in the same transaction.
		if allowed || len(e.InputFields) > 0 {
			v.Choices = append(v.Choices, e)
		} else {
			v.Blocked = append(v.Blocked, blockedEdge{Code: e.Code, Target: e.Target, OnRejectAction: e.OnRejectAction})
		}
	}
	return v, nil
}

func (a *App) stateTransition(w http.ResponseWriter, r *http.Request) error {
	m, err := a.load(r, "M")
	if err != nil {
		return err
	}
	field := m.StateField
	if field == "" {
		return fail(404, "表单未配置状态流转")
	}
	id, err := rowID(r.PathValue("id"))
	if err != nil {
		return err
	}
	d, err := a.decision(r, m.Name, "M", &id)
	if err != nil {
		return err
	}
	f := m.field(field)
	if !d.Allowed || !d.Fields[field].Allowed || f == nil || !(bit(f.Mask, 4) || bit(f.Mask, 6)) {
		return fail(403, "没有此记录的状态流转权限")
	}
	if err = a.authorizeRecord(r, m.Name, "Q", id); err != nil {
		return err
	}
	tx := a.db(r.Context()).(pgx.Tx)
	actor := current(r).ID
	writeAction := r.Method == "POST"
	storage := m.Name
	if m.RealTable != "" {
		storage = m.RealTable
	}
	parent, err := a.detailParent(r, tx, m.Name)
	if err != nil {
		return err
	}
	parentID, err := parent.rowID(r, tx, id)
	if err != nil {
		return err
	}
	if writeAction {
		if err = a.lockWritableParent(r, tx, parent.table, parentID); err != nil {
			return err
		}
	}
	v, err := stateChoices(r.Context(), tx, actor, storage, field, id, "", writeAction)
	if err != nil {
		return err
	}
	// Only offer reference targets the actor may actually select.
	if f := m.field(field); f != nil && f.Reference != 0 {
		target := meta.TableName(f.Reference)
		visible := v.Choices[:0]
		for _, edge := range v.Choices {
			n, _ := strconv.ParseInt(edge.Target, 10, 64)
			d, e := a.decision(r, target, "Q", &n)
			if e != nil {
				return e
			}
			if d.Allowed {
				visible = append(visible, edge)
			}
		}
		v.Choices = visible
	}
	if !writeAction {
		write(w, 200, v)
		return nil
	}
	var input transitionInput
	if err = decode(w, r, &input); err != nil {
		return err
	}
	if input.Version != v.Version || input.Source != v.Source {
		return fail(409, "源状态或记录版本已变化，请刷新")
	}
	for _, edge := range v.Choices {
		if edge.Code == input.Code {
			if input.Target != edge.Target {
				return fail(409, "目标状态已变化，请刷新")
			}
			if edge.Confirmation != "" && !input.Confirmed {
				return fail(422, "请确认此流转")
			}
			if err = a.writeTransitionInputs(r, tx, m, storage, id, edge, input.Inputs); err != nil {
				return err
			}
			if err = a.applyStateEdge(r.Context(), tx, actor, storage, field, id, v, edge, v.Version); err != nil {
				return err
			}
			if err = a.authorizeWritten(r, m.Name, "M", id); err != nil {
				return err
			}
			out := map[string]any{"state": edge.Target}
			if edge.AfterAction != nil {
				out["after_action"] = edge.AfterAction
			}
			write(w, 200, out)
			return nil
		}
	}
	return fail(422, "当前状态、条件或角色不允许此流转")
}

func (a *App) applyStateEdge(ctx context.Context, tx pgx.Tx, actor int64, table, field string, id int64, v stateView, e edgeChoice, occurrence string) error {
	if err := formrules.Check(ctx, tx, actor, table, id, "action"); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, "select set_config('xhsky_state.edge',jsonb_build_array($1::text,$2::text,$3::text,$4::text)::text,true)", table, strconv.FormatInt(id, 10), v.Source, e.Target)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "update public."+meta.Quote(table)+" set "+meta.Quote(field)+"=$2,modifierid=$3,modifieddate=now() where id=$1", id, e.Target, actor)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "select set_config('xhsky_state.edge','',true)"); err != nil {
		return err
	}
	if e.Action != 0 {
		key := fmt.Sprintf("transition-%x", sha256.Sum256([]byte(fmt.Sprintf("%s/%d/%s/%s/%d", table, id, e.Code, occurrence, e.Action))))
		if _, err = a.ExecuteManagedAction(ctx, tx, actor, table, e.Action, catalog.ActionInput{IDs: []int64{id}, RequestKey: key, Confirmed: true}); err != nil {
			return err
		}
	}
	return security.AuditEvent(ctx, tx, actor, "state.transition", id, map[string]any{"table": table, "code": e.Code, "source": v.Source, "target": e.Target, "occurrence": occurrence})
}

func (a *App) stateOutcome(ctx context.Context, tx pgx.Tx, actor int64, table string, id int64, event, occurrence string) error {
	registry, err := meta.TransactionRegistry(ctx, tx)
	if err != nil {
		return err
	}
	field := registry.StateField(table)
	if field == "" {
		return nil
	}
	v, err := stateChoices(ctx, tx, actor, table, field, id, event, true)
	if err != nil {
		return err
	}
	if len(v.Choices) == 0 {
		if v.bound {
			return fail(422, "审批结果流转的条件或执行角色不满足")
		}
		return nil
	}
	if len(v.Choices) != 1 {
		return fail(422, "审批结果匹配到多个目标")
	}
	return a.applyStateEdge(ctx, tx, actor, table, field, id, v, v.Choices[0], occurrence)
}

func followUpAction(ctx context.Context, tx pgx.Tx, id int64) (*followUp, error) {
	f := followUp{ID: id}
	err := tx.QueryRow(ctx, `select coalesce(description,name) from xhsky_meta_runtime.sys_action where id=$1 and isactive='Y'`, id).Scan(&f.Label)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &f, nil
}

// writeTransitionInputs saves the edge's declared input fields through the
// ordinary record write path (field permissions, rules and locks apply), then
// re-evaluates the edge condition on the saved record.
func (a *App) writeTransitionInputs(r *http.Request, tx pgx.Tx, m *Model, table string, id int64, edge edgeChoice, inputs map[string]any) error {
	if len(edge.InputFields) == 0 {
		if len(inputs) > 0 {
			return fail(422, "此流转不接受输入字段")
		}
		return nil
	}
	declared := map[string]bool{}
	for _, f := range edge.InputFields {
		declared[f.Field] = true
	}
	for k := range inputs {
		if !declared[k] {
			return fail(422, "输入字段 "+k+" 未在此流转中声明")
		}
	}
	for _, f := range edge.InputFields {
		if !f.Required {
			continue
		}
		v, ok := inputs[f.Field]
		if ok && v != nil && fmt.Sprint(v) != "" {
			continue
		}
		var saved string
		q := "select coalesce(" + meta.Quote(f.Field) + "::text,'') from public." + meta.Quote(table) + " where id=$1"
		if err := tx.QueryRow(r.Context(), q, id).Scan(&saved); err != nil {
			return err
		}
		if saved == "" || ok {
			label := f.Label
			if label == "" {
				label = f.Field
			}
			return fail(422, label+"为必填项")
		}
	}
	if len(inputs) > 0 {
		if _, err := a.saveWithinTx(r, tx, m, id, inputs, nil, 0, mutationOptions{}); err != nil {
			return err
		}
	}
	p := strings.ReplaceAll(edge.Predicate, "($1)", "d")
	var allowed bool
	q := "select coalesce((" + p + "),false) from public." + meta.Quote(table) + " d where d.id=$1 and $2::jsonb is not null"
	if err := tx.QueryRow(r.Context(), q, id, edge.Arguments).Scan(&allowed); err != nil {
		return err
	}
	if !allowed {
		return fail(422, "当前状态、条件或角色不允许此流转")
	}
	return nil
}
