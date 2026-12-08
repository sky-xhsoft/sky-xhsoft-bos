package published

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/fieldcalc"
	"xh-sky/server/internal/formrules"
	"xh-sky/server/internal/managedaction"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

type stateValue struct {
	Value    string `json:"value"`
	Sort     int    `json:"sort"`
	Terminal bool   `json:"terminal"`
}
type stateModel struct {
	Field      string
	Dictionary *stateDictionary `json:"dictionary"`
	States     []stateValue
}
type stateDictionary struct{ Code, Sort, Terminal string }
type stateTransition struct {
	Source, Target, Condition, Confirmation, Event string
	RoleID                                         int64 `json:"role_id"`
	ActionID                                       int64 `json:"action_id"`
	// H4: fields written with the transition, and G1 follow-up actions the
	// page offers after success or after a rejection.
	InputFields      []StateInputField `json:"input_fields"`
	AfterActionID    int64             `json:"after_action_id"`
	OnRejectActionID int64             `json:"on_reject_action_id"`
}

// StateInputField is a field the actor fills while executing a transition.
type StateInputField struct {
	Field    string `json:"field"`
	Required bool   `json:"required,omitempty"`
	Label    string `json:"label,omitempty"`
	Hint     string `json:"hint,omitempty"`
}

// followUpAction is a G1 action of the same form that a page can render as a button.
func followUpAction(a map[string]any, table string, id int64, forms FormLookup) bool {
	if a["isactive"] != "Y" || integer(a["sys_table_id"]) != id {
		return false
	}
	switch a["actiontype"] {
	case "managed":
		return true
	case "ui":
		effect, ok := uiScriptEffect(a, table)
		return ok && !effect.Pending
	}
	return configuredButton != nil && configuredButton(a, table, forms)
}

func (edge stateTransition) inputIssue(f formrules.Form, stateField string, roles map[string]bool, calc map[string]bool, table string) string {
	if len(edge.InputFields) > 12 {
		return "流转输入字段最多 12 个"
	}
	seen := map[string]bool{}
	for _, in := range edge.InputFields {
		col, ok := f.Fields[in.Field]
		if !ok || col.Kind == "" || seen[in.Field] || in.Field == stateField || in.Field == "isactive" || in.Field == "id" ||
			managedaction.Protected(in.Field) || roles[in.Field] || calc[table+"."+in.Field] || meta.IsIsolationColumn(in.Field) {
			return "流转输入字段须为本表可写的普通字段，且不能重复或为状态、审批、计算字段"
		}
		if in.Label != "" && !meta.UIPlainText(in.Label, 60) || in.Hint != "" && !meta.UIPlainText(in.Hint, 200) {
			return "流转输入字段的标题或说明无效"
		}
		seen[in.Field] = true
	}
	return ""
}

type stateLock struct{ State, Field, Child, Operation string }

type statePlan struct {
	table string
	sql   string
	args  []any
}

func textState(kind string) bool { return slices.Contains([]string{"text", "varchar", "bpchar"}, kind) }

func (m stateModel) validate(f formrules.Form) (string, error) {
	col := f.Fields[m.Field]
	if managedaction.Protected(m.Field) || m.Field == "isactive" || (!textState(col.Kind) && col.Kind != "number") || len(m.States) == 0 {
		return "", fmt.Errorf("状态字段须为已登记的文本、数字或字典引用，且至少配置一个进行状态")
	}
	values, positions := map[string]bool{}, map[int]bool{}
	var initial *stateValue
	for i := range m.States {
		v := &m.States[i]
		if strings.TrimSpace(v.Value) == "" || values[v.Value] || positions[v.Sort] {
			return "", fmt.Errorf("状态值和排序必须唯一且状态值非空")
		}
		if col.Kind == "number" {
			n, e := strconv.ParseInt(v.Value, 10, 64)
			if e != nil || strconv.FormatInt(n, 10) != v.Value || col.Target != "" && n <= 0 {
				return "", fmt.Errorf("数字状态须为规范整数，字典 ID 必须为正数")
			}
		}
		values[v.Value], positions[v.Sort] = true, true
		if !v.Terminal && (initial == nil || v.Sort < initial.Sort) {
			initial = v
		}
	}
	if initial == nil {
		return "", fmt.Errorf("缺少初始进行状态")
	}
	return initial.Value, nil
}
func (m stateModel) state(value string) (stateValue, bool) {
	for _, s := range m.States {
		if s.Value == value {
			return s, true
		}
	}
	return stateValue{}, false
}

func validateWorkflowRoles(f formrules.Form, roles map[string]string, modelField string) error {
	required := []string{"status", "au_state", "au_pi_id", "round_no", "execution_id", "version", "isactive"}
	if len(roles) != len(required) {
		return fmt.Errorf("审批必须完整映射七个运行角色")
	}
	seen := map[string]bool{}
	for _, role := range required {
		k := roles[role]
		col := f.Fields[k]
		if seen[k] || !meta.ValidIdentifier(k) || k == modelField || k != role && (managedaction.Protected(k) || k == "isactive") || col.Target != "" {
			return fmt.Errorf("审批角色 %s 的字段无效、重复或受保护", role)
		}
		numeric := role != "isactive" && role != "au_state"
		if numeric && col.Kind != "number" || !numeric && !textState(col.Kind) {
			return fmt.Errorf("审批角色 %s 的字段类型不符", role)
		}
		seen[k] = true
	}
	return nil
}

func writableRoleColumns(ctx context.Context, db security.DB, table string, roles map[string]string) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `select count(*)=7 and bool_and(a.attgenerated='' and a.attidentity=''
        and (r.key not in ('au_state','au_pi_id','execution_id') or not a.attnotnull)
        and (r.key in ('au_state','isactive') or a.atttypid in ('int2'::regtype,'int4'::regtype,'int8'::regtype,'numeric'::regtype)))
        from jsonb_each_text($2::jsonb) r join pg_attribute a on a.attname=r.value and a.attrelid=to_regclass('public.'||quote_ident($1)) and not a.attisdropped`, table, roles).Scan(&ok)
	return ok, err
}

func compileStateWorkflow(ctx context.Context, db security.DB, s Snapshot) ([]statePlan, []Issue, error) {
	stageIssues := validatePhaseProgramRefs(s)
	kinds := []string{"sys_state_model", "sys_workflow_binding", "sys_transition", "sys_state_lock"}
	if len(s[kinds[0]])+len(s[kinds[1]])+len(s[kinds[2]])+len(s[kinds[3]]) == 0 {
		return nil, stageIssues, nil
	}
	forms, err := ruleForms(ctx, db, s)
	if err != nil {
		return nil, nil, err
	}
	tables, actions := index(s["sys_table"]), index(s["sys_action"])
	candidate := formsOf(s)
	calcFields := map[string]bool{}
	columns := index(s["sys_column"])
	groups := map[string]int64{}
	for _, c := range columns {
		table := strings.ToLower(text(tables[integer(c["sys_table_id"])]["name"]))
		groups[table+"."+strings.ToLower(text(c["dbname"]))] = integer(c["sys_limitvalue_group_id"])
	}
	for _, row := range s["sys_field_calc"] {
		c := columns[integer(row["sys_column_id"])]
		table := strings.ToLower(text(tables[integer(c["sys_table_id"])]["name"]))
		calcFields[table+"."+strings.ToLower(text(c["dbname"]))] = true
	}
	params := map[int64]map[string]fieldcalc.Parameter{}
	for _, row := range s["sys_form_parameter"] {
		id := integer(row["sys_table_id"])
		var p fieldcalc.Parameter
		if calcDefinition(row["definition"], &p) == nil {
			if params[id] == nil {
				params[id] = map[string]fieldcalc.Parameter{}
			}
			params[id][text(row["code"])] = p
		}
	}
	models := map[string]stateModel{}
	bindings := map[string]bool{}
	workflowFields := map[string]map[string]bool{}
	var plans []statePlan
	issues := stageIssues
	events := map[string]bool{}
	for _, kind := range kinds {
		for _, row := range s[kind] {
			id := integer(row["sys_table_id"])
			name := strings.ToLower(text(tables[id]["name"]))
			f := forms[name]
			m := models[name]
			issue := func(reason string) {
				issues = append(issues, Issue{Table: name, Field: kind, Reason: reason, RecordTable: "sys_table", RecordID: id})
			}
			add := func(table, sql string, args ...any) { plans = append(plans, statePlan{table, sql, args}) }
			if f.Storage != name || f.Name == "" || !meta.OrdinaryLogicalTarget(name) {
				issue("状态与审批需要可写的业务实体表单")
				continue
			}
			def := row["definition"]
			if obj, ok := def.(map[string]any); ok {
				invalid := false
				for k := range obj {
					if strings.ToLower(k) != k {
						invalid = true
					}
				}
				if invalid {
					issue("配置属性名必须使用小写")
					continue
				}
			}
			code := text(row["code"])
			if (kind == "sys_transition" || kind == "sys_state_lock") && !meta.ValidIdentifier(code) {
				issue("配置编码必须是小写数据库标识符")
				continue
			}
			switch kind {
			case "sys_state_model":
				if e := calcDefinition(def, &m); e != nil {
					issue(e.Error())
					continue
				}
				var initial string
				var dict any
				var e error
				if d := m.Dictionary; d != nil {
					ref := forms[f.Fields[m.Field].Target]
					if len(m.States) != 0 || managedaction.Protected(m.Field) || ref.Name == "" || !meta.OrdinaryLogicalTarget(ref.Name) || !textState(ref.Fields[d.Code].Kind) || ref.Fields[d.Sort].Kind != "number" || (!textState(ref.Fields[d.Terminal].Kind) && ref.Fields[d.Terminal].Kind != "bool") || !textState(ref.Fields["isactive"].Kind) || ref.Tenant && !f.Tenant {
						e = fmt.Errorf("字典模式需要已登记的引用、编码、数字排序、终态和启用字段")
					} else {
						dict = map[string]any{"table": ref.Name, "tenant": ref.Tenant, "code": d.Code, "sort": d.Sort, "terminal": d.Terminal}
					}
				} else if f.Fields[m.Field].Target != "" {
					e = fmt.Errorf("引用状态字段需要配置字典属性")
				} else {
					initial, e = m.validate(f)
				}
				if e != nil {
					issue(e.Error())
					continue
				}
				if calcFields[name+"."+m.Field] {
					issue("状态字段不能同时作为 G4 计算目标")
					continue
				}
				if group := groups[name+"."+m.Field]; group != 0 {
					allowed := map[string]bool{}
					for _, r := range s["sys_limitvalue"] {
						if integer(r["sys_limitvalue_group_id"]) == group && r["isactive"] == "Y" {
							allowed[text(r["value"])] = true
						}
					}
					if slices.ContainsFunc(m.States, func(v stateValue) bool { return !allowed[v.Value] }) {
						issue("状态值必须属于字段的启用选项")
						continue
					}
				}
				models[name] = m
				add(name, "insert into xhsky_state.model values($1,$2,$3,$4)", name, m.Field, initial, dict)
			case "sys_workflow_binding":
				var b meta.BindingDefinition
				if e := calcDefinition(def, &b); e != nil {
					issue(e.Error())
					continue
				}
				if e := validateWorkflowRoles(f, b.Roles, m.Field); e != nil {
					issue(e.Error())
					continue
				}
				seen := map[string]bool{}
				for _, program := range b.Programs {
					a := actions[program.ActionID]
					var o managedaction.Options
					if a["managed_options"] != nil && calcDefinition(a["managed_options"], &o) != nil {
						issue("阶段动作选项无效")
					}
					if !program.Valid() || meta.KernelStagePrograms()[program.Key] != "" || seen[program.Key] || a["isactive"] != "Y" || a["actiontype"] != "managed" || integer(a["sys_table_id"]) != id ||
						slices.ContainsFunc(o.Parameters, func(p managedaction.Parameter) bool { return p.Required }) {
						issue("阶段程序须有唯一编码、有效结论及本表无需交互参数的受管动作")
					}
					seen[program.Key] = true
				}
				computed := false
				for _, k := range b.Roles {
					if calcFields[name+"."+k] {
						computed = true
					}
				}
				if computed {
					issue("审批角色字段不能同时作为 G4 计算目标")
					continue
				}
				valid, e := writableRoleColumns(ctx, db, name, b.Roles)
				if e != nil {
					return nil, nil, e
				}
				if !valid {
					issue("审批角色必须使用可写物理列，阶段、结论及执行 ID 必须允许空值")
					continue
				}
				bindings[name] = true
				workflowFields[name] = map[string]bool{}
				for _, k := range b.Roles {
					workflowFields[name][k] = true
				}
				add(name, "insert into xhsky_state.binding values($1,$2)", name, b.Roles)
			case "sys_transition":
				var edge stateTransition
				if e := calcDefinition(def, &edge); e != nil {
					issue(e.Error())
					continue
				}
				source, ok := m.state(edge.Source)
				target, found := m.state(edge.Target)
				if m.Dictionary != nil {
					ok = edge.Source != "" && (!strings.HasPrefix(edge.Source, "$") || edge.Source == "$open" || edge.Source == "$last")
					found = edge.Target != "" && (!strings.HasPrefix(edge.Target, "$") || edge.Target == "$next")
				}
				if !ok || !found || source.Terminal || edge.Source == edge.Target {
					issue("流转需要有效且不同的源、目标，终态不能作为源")
					continue
				}
				if edge.Event != "" {
					eventKey := name + "/" + edge.Source + "/" + edge.Event
					if !bindings[name] || !slices.Contains([]string{"pending", "approve", "reject", "withdraw", "unsubmit"}, edge.Event) || events[eventKey] || edge.Confirmation != "" ||
						len(edge.InputFields) != 0 || edge.AfterActionID != 0 || edge.OnRejectActionID != 0 {
						issue("审批结果流转须有绑定、唯一来源和事件，不能要求交互确认、输入或后续动作")
						continue
					}
					events[eventKey] = true
				}
				if reason := edge.inputIssue(f, m.Field, workflowFields[name], calcFields, name); reason != "" {
					issue(reason)
					continue
				}
				if edge.AfterActionID != 0 && !followUpAction(actions[edge.AfterActionID], name, id, candidate) ||
					edge.OnRejectActionID != 0 && !followUpAction(actions[edge.OnRejectActionID], name, id, candidate) {
					issue("后续动作须为本表启用且可执行的 G1 动作")
					continue
				}
				if edge.RoleID != 0 {
					var exists bool
					if err := db.QueryRow(ctx, "select exists(select from public.xhsky_group where id=$1 and isactive and (coalesce($2::bigint,0)=0 or sys_client_id=$2))", edge.RoleID, integer(tables[id]["sys_client_id"])).Scan(&exists); err != nil {
						return nil, nil, err
					}
					if !exists {
						issue("执行角色不存在、已停用或租户不匹配")
						continue
					}
				}
				if edge.ActionID != 0 {
					a := actions[edge.ActionID]
					if a["isactive"] != "Y" || a["actiontype"] != "managed" || integer(a["sys_table_id"]) != id {
						issue("动作须为本表启用的 G1 受管动作")
						continue
					}
					var opts managedaction.Options
					if a["managed_options"] != nil {
						if e := calcDefinition(a["managed_options"], &opts); e != nil {
							issue(e.Error())
							continue
						}
					}
					if slices.ContainsFunc(opts.Parameters, func(p managedaction.Parameter) bool { return p.Required }) {
						issue("流转绑定的动作不能要求额外的交互参数")
						continue
					}
				}
				predicate := "true"
				args := []string{}
				if edge.Condition != "" {
					var e error
					predicate, args, e = fieldcalc.CompileCondition(f, id, params[id], edge.Condition)
					if e != nil {
						issue(e.Error())
						continue
					}
				}
				if args == nil {
					args = []string{}
				}
				inputs := edge.InputFields
				if inputs == nil {
					inputs = []StateInputField{}
				}
				add(name, `insert into xhsky_state.edge(form_name,code,source,target,position,predicate,arguments,role_id,confirmation,action_id,event,
 input_fields,after_action_id,on_reject_action_id) values($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`, name, code, edge.Source, edge.Target, target.Sort, predicate, args,
					edge.RoleID, edge.Confirmation, edge.ActionID, edge.Event, inputs, edge.AfterActionID, edge.OnRejectActionID)
			case "sys_state_lock":
				var l stateLock
				if e := calcDefinition(def, &l); e != nil {
					issue(e.Error())
					continue
				}
				_, ok := m.state(l.State)
				if m.Dictionary != nil {
					ok = l.State != "" && (!strings.HasPrefix(l.State, "$") || l.State == "$terminal")
				}
				if !ok || !slices.Contains([]string{"insert", "update", "delete"}, l.Operation) {
					issue("锁定状态或操作无效")
					continue
				}
				if l.Child == "" {
					if l.Operation == "insert" || l.Field != "" && (l.Operation != "update" || f.Fields[l.Field].Kind == "") {
						issue("单头支持字段修改锁、整行修改锁和整行删除锁")
						continue
					}
				} else if c := forms[l.Child]; c.Name == "" || c.Storage != l.Child || !meta.OrdinaryLogicalTarget(l.Child) || c.Fields[l.Field].Target != name {
					issue("明细锁必须指定指向本表主键的已登记实体外键")
					continue
				}
				table := name
				if l.Child != "" {
					table = l.Child
				}
				add(table, "insert into xhsky_state.lock_rule values($1,$2,$3,$4,$5)", name, l.State, l.Field, l.Child, l.Operation)
			}
		}
	}
	return plans, issues, nil
}

// A live round is tied to its current document handles, including a failed
// business execution that may still be retried. Keep them readable across publish.
// Validate the phase and its target binding from the same candidate snapshot.
func validatePhaseProgramRefs(s Snapshot) []Issue {
	processes := index(s["au_process"])
	programs := map[int64]map[string]bool{}
	for _, row := range s["sys_workflow_binding"] {
		var binding meta.BindingDefinition
		if calcDefinition(row["definition"], &binding) != nil {
			continue
		}
		keys := map[string]bool{}
		for _, p := range binding.Programs {
			keys[p.Key] = true
		}
		programs[integer(row["sys_table_id"])] = keys
	}
	kernel := meta.KernelStagePrograms()
	var issues []Issue
	for _, phase := range s["au_phase"] {
		process := processes[integer(phase["au_process_id"])]
		if process["isactive"] != "Y" || phase["isactive"] == "N" {
			continue
		}
		for _, prefix := range []string{"succ", "fail", "timeout"} {
			key := text(phase[prefix+"_program"])
			if phase[prefix+"_action"] == "P" && kernel[key] == "" && !programs[integer(process["sys_table_id"])][key] {
				issues = append(issues, recordIssue("au_phase", phase, "au_phase", prefix+"_program", "阶段程序未登记到流程目标表："+key))
			}
		}
	}
	return issues
}

func validateBindingChanges(ctx context.Context, db security.DB, previous, candidate Snapshot) ([]Issue, error) {
	if len(previous["sys_workflow_binding"])+len(candidate["sys_workflow_binding"]) == 0 {
		return nil, nil
	}
	roles := func(s Snapshot) map[int64]map[string]string {
		out := map[int64]map[string]string{}
		for _, row := range s["sys_workflow_binding"] {
			var b meta.BindingDefinition
			if calcDefinition(row["definition"], &b) == nil {
				out[integer(row["sys_table_id"])] = b.Roles
			}
		}
		return out
	}
	old, next := roles(previous), roles(candidate)
	ids := map[int64]bool{}
	for id := range old {
		ids[id] = true
	}
	for id := range next {
		ids[id] = true
	}
	tables := index(candidate["sys_table"])
	priorTables := index(previous["sys_table"])
	var issues []Issue
	for id := range ids {
		if maps.Equal(old[id], next[id]) {
			continue
		}
		name := strings.ToLower(text(priorTables[id]["name"]))
		if name == "" {
			name = strings.ToLower(text(tables[id]["name"]))
		}
		if _, migrated := priorTables[id]["lifecycle_migrated"]; !migrated && len(old[id]) == 0 && len(next[id]) == 7 {
			registered := map[string]bool{}
			for _, col := range previous["sys_column"] {
				if integer(col["sys_table_id"]) == id && text(col["isactive"]) == "Y" {
					registered[strings.ToLower(text(col["dbname"]))] = true
				}
			}
			canonical := true
			for role, key := range next[id] {
				if role != key || !registered[key] {
					canonical = false
				}
			}
			if canonical {
				continue
			}
		}
		var busy bool
		if err := db.QueryRow(ctx, `select exists(select from d_workflow_round r left join d_business_execution e on e.round_id=r.id
          where r.document_table=$1 and (r.state='W' or e.state='failed'))`, name).Scan(&busy); err != nil {
			return nil, err
		}
		if busy {
			issues = append(issues, Issue{Table: name, Field: "sys_workflow_binding", Reason: "表单仍有待审或待重试的轮次，不能更换审批映射", RecordTable: "sys_table", RecordID: id})
		}
	}
	return issues, nil
}

func installStateWorkflow(ctx context.Context, tx pgx.Tx, s Snapshot, plans []statePlan) error {
	if _, ok := s["sys_state_model"]; !ok {
		return nil
	}
	rows, err := tx.Query(ctx, `select c.relname from pg_trigger t join pg_class c on c.oid=t.tgrelid where t.tgfoid='xhsky_state.guard_row()'::regprocedure and t.tgparentid=0 order by c.relname`)
	if err != nil {
		return err
	}
	old, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	for _, name := range old {
		if _, err = tx.Exec(ctx, "drop trigger if exists xhsky_state_final on public."+meta.Quote(name)); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "drop trigger xhsky_state_guard on public."+meta.Quote(name)); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(ctx, "truncate xhsky_state.model,xhsky_state.edge,xhsky_state.lock_rule,xhsky_state.binding"); err != nil {
		return err
	}
	var tables []string
	for _, p := range plans {
		if _, err = tx.Exec(ctx, p.sql, p.args...); err != nil {
			return err
		}
		tables = append(tables, p.table)
	}
	slices.Sort(tables)
	for _, name := range slices.Compact(tables) {
		if _, err = tx.Exec(ctx, "create trigger xhsky_state_final after insert or update on public."+meta.Quote(name)+" for each row execute function xhsky_state.guard_final()"); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "create trigger xhsky_state_guard before insert or update or delete on public."+meta.Quote(name)+" for each row execute function xhsky_state.guard_row()"); err != nil {
			return err
		}
	}
	return nil
}
