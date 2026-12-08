package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
	"xh-sky/server/internal/formrules"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
)

type DefinitionSnapshot struct {
	Process map[string]any   `json:"process"`
	Phases  []map[string]any `json:"phases"`
}

func parseSnapshot(raw []byte) (DefinitionSnapshot, error) {
	var d DefinitionSnapshot
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	err := dec.Decode(&d)
	return d, err
}
func (s *Runtime) submit(ctx context.Context, tx pgx.Tx, actor int64, c Command) (Result, error) {
	row, err := document(ctx, tx, c.Table, c.ID, true)
	if err != nil {
		return Result{}, err
	}
	if err = checkVersion(row, c.Version); err != nil {
		return Result{}, err
	}
	if intValue(row["status"]) != 1 || textValue(row["isactive"]) != "Y" {
		return Result{}, conflict("单据已提交、待审批或已作废")
	}
	if eid := intValue(row["execution_id"]); eid > 0 {
		var state string
		if err = tx.QueryRow(ctx, "select state from d_business_execution where id=$1", eid).Scan(&state); err != nil {
			return Result{}, err
		}
		if state == "failed" {
			return Result{}, conflict("审批已通过，请重试原提交程序，不要重新提交审批")
		}
	}
	def, revision, err := s.matchProcess(ctx, tx, c.Table, c.ID)
	if err != nil {
		return Result{}, err
	}
	subject, err := workflowTenantSubject(ctx, tx, actor)
	if err != nil {
		return Result{}, err
	}
	if tenant := intValue(row["sys_client_id"]); tenant != 0 && tenant != subject.ClientID {
		return Result{}, &Error{403, "不能提交其他租户的单据", ""}
	}
	if err = formrules.Check(ctx, tx, actor, c.Table, c.ID, "submit"); err != nil {
		return Result{}, err
	}
	if s.BeforeSubmit != nil {
		if err = s.BeforeSubmit(ctx, tx, actor, c.Table, c.ID); err != nil {
			return Result{}, err
		}
	}
	raw, _ := json.Marshal(def)
	var round int64
	err = tx.QueryRow(ctx, `insert into d_workflow_round(document_table,document_id,round_no,process_id,revision_id,snapshot,state,initiator_id,tenant_id)
 values($1,$2,$3,nullif($4,0),nullif($5,0),$6,'W',$7,$8) returning id`,
		c.Table, c.ID, intValue(row["round_no"])+1, intValue(def.Process["id"]), revision, raw, actor, subject.ClientID).Scan(&round)
	if err != nil {
		return Result{}, err
	}
	err = writeDocument(ctx, tx, c.Table, "{round_no}={round_no}+1,{execution_id}=null", c.ID)
	if err != nil {
		return Result{}, err
	}
	if s.ManagedEvent != nil {
		if err = s.ManagedEvent(ctx, tx, actor, c.Table, c.ID, "submit", fmt.Sprint(round)); err != nil {
			return Result{}, err
		}
	}
	message, err := s.advance(ctx, tx, actor, c.Table, row, round, def, 0)
	if err != nil {
		return Result{}, err
	}
	// A direct business failure is a failed submit transaction; a voted approval
	// retains the approval facts and exposes an independent failed execution.
	out, err := s.result(ctx, tx, actor, c.Table, c.ID, round, message)
	if err == nil && len(def.Phases) == 0 && out.Execution == "failed" {
		return Result{}, invalid("submit", out.Message)
	}
	return out, err
}
func (s *Runtime) matchProcess(ctx context.Context, tx pgx.Tx, table string, id int64) (DefinitionSnapshot, int64, error) {
	var empty DefinitionSnapshot
	doc, err := document(ctx, tx, table, id, false)
	if err != nil {
		return empty, 0, err
	}
	rows, err := tx.Query(ctx, `with recursive ancestors(id,depth,visited) as (
		select $3::bigint,0,array[$3::bigint] where $3<>0 and not exists(select from public.sys_org where id=$3 and sys_client_id<>$2)
		union all
		select parent.id,a.depth+1,a.visited || parent.id from ancestors a
		join public.sys_org o on o.id=a.id and o.sys_client_id=$2
		join public.sys_org parent on parent.id=o.parent_org_id and parent.sys_client_id=$2
		where not (parent.id=any(a.visited))
	)
	select p.id,array(select id from ancestors) from xhsky_meta_runtime.au_process p left join ancestors a on a.id=p.sys_org_id
	where p.sys_table_id=$1 and (coalesce(p.sys_client_id,0)=0 or p.sys_client_id=$2)
	and (coalesce(p.sys_org_id,0)=0 or a.id is not null) and p.isactive='Y' and p.archived_at is null
	order by a.depth asc nulls last,p.priority desc,p.id`, runtimeTableID(tx, table), intValue(doc["sys_client_id"]), intValue(doc["sys_org_id"]))
	if err != nil {
		return empty, 0, err
	}
	ids := []int64{}
	var ancestors []int64
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id, &ancestors); err != nil {
			rows.Close()
			return empty, 0, err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return empty, 0, err
	}
	for _, pid := range ids {
		var rawProcess []byte
		err := tx.QueryRow(ctx, "select to_jsonb(p) from xhsky_meta_runtime.au_process p where id=$1", pid).Scan(&rawProcess)
		var p map[string]any
		if err == nil {
			err = json.Unmarshal(rawProcess, &p)
		}
		if err != nil {
			return empty, 0, err
		}
		if textValue(p["isactive"]) != "Y" || intValue(p["sys_table_id"]) != runtimeTableID(tx, table) {
			continue
		}
		match, err := matches(ctx, tx, table, id, textValue(p["filterobj"]))
		if err != nil {
			return empty, 0, err
		}
		if !match {
			continue
		}
		var revision int64
		var raw []byte
		err = tx.QueryRow(ctx, "select id,snapshot from xhsky_meta_runtime.au_definition_revision where process_id=$1 and version=$2",
			pid, intValue(p["version"])).Scan(&revision, &raw)

		if err != nil {
			return empty, 0, err
		}
		d, err := parseSnapshot(raw)
		if err != nil {
			return empty, 0, err
		}
		phases := []map[string]any{}
		for _, h := range d.Phases {
			if textValue(h["isactive"]) != "Y" || !snapshotRowVisible(h, intValue(doc["sys_client_id"]), ancestors) {
				continue
			}
			if intValue(h["orderno"]) < 1 || intValue(h["permit_num"]) < 1 || h["reject_num"] != nil && intValue(h["reject_num"]) < 1 {
				return empty, 0, invalid("phase", "阶段序号或人数配置无效")
			}
			if err = ValidateCondition(ctx, tx, runtimeTableID(tx, table), textValue(h["filterobj"])); err != nil {
				return empty, 0, err
			}
			for _, prefix := range []string{"succ", "fail", "timeout"} {
				if textValue(h[prefix+"_action"]) == "P" && s.Programs[textValue(h[prefix+"_program"])] == nil {
					b, e := stageBinding(ctx, tx, runtimeTableID(tx, table), textValue(h[prefix+"_program"]), false)
					if e != nil {
						return empty, 0, e
					}
					h[prefix+"_action_id"], h[prefix+"_result"] = b.ActionID, b.Result
				}
			}
			users, _ := h["users"].([]any)
			visible := make([]any, 0, len(users))
			for _, entry := range users {
				user, ok := entry.(map[string]any)
				if !ok {
					return empty, 0, invalid("users", "人员快照无效")
				}
				if snapshotRowVisible(user, intValue(doc["sys_client_id"]), ancestors) {
					visible = append(visible, user)
				}
			}
			h["users"] = visible
			phases = append(phases, h)
		}
		if len(phases) == 0 {
			return empty, 0, invalid("phase", "工作流未配置有效阶段")
		}
		d.Phases = phases
		return d, revision, nil
	}
	return empty, 0, nil
}

// Old snapshots can omit both isolation fields on global rows.
func snapshotRowVisible(row map[string]any, tenant int64, ancestors []int64) bool {
	client, org := row["sys_client_id"], row["sys_org_id"]
	if client != nil && textValue(client) != "0" && (intValue(client) <= 0 || intValue(client) != tenant) {
		return false
	}
	return org == nil || textValue(org) == "0" || intValue(org) > 0 && slices.Contains(ancestors, intValue(org))
}

// matches shares R0's published filter shape. Every identifier is validated and
// every literal is bound; legacy SQL/XML is never interpreted.
func matches(ctx context.Context, tx pgx.Tx, table string, id int64, raw string) (bool, error) {
	if strings.TrimSpace(raw) == "" {
		return true, nil
	}
	tid := runtimeTableID(tx, table)
	if err := ValidateCondition(ctx, tx, tid, raw); err != nil {
		return false, err
	}
	filters := map[string]any{}
	if err := json.Unmarshal([]byte(raw), &filters); err != nil {
		return false, err
	}
	keys := []string{}
	for k := range filters {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	clauses := []string{"id=$1"}
	args := []any{id}
	for _, key := range keys {
		v := filters[key]
		if v == nil || v == "" {
			continue
		}
		var typ string
		var reference, option int64
		err := tx.QueryRow(ctx, `select coltype,coalesce((xhsky_source->>'reference_table')::bigint,0),coalesce(sys_limitvalue_group_id,0)
 from xhsky_meta_runtime.sys_column where sys_table_id=$1 and lower(dbname)=$2 and isactive='Y'`, tid, key).Scan(&typ, &reference, &option)
		if err != nil {
			return false, err
		}
		expr := meta.Quote(key)
		add := func(op string, value any) {
			args = append(args, value)
			clauses = append(clauses, expr+op+fmt.Sprintf("$%d", len(args)))
		}
		if rng, ok := v.(map[string]any); ok {
			if ids, ok := rng["ids"].([]any); ok {
				marks := []string{}
				for _, x := range ids {
					args = append(args, intValue(x))
					marks = append(marks, fmt.Sprintf("$%d", len(args)))
				}
				if len(marks) > 0 {
					op := " IN "
					if rng["exclude"] == true {
						op = " NOT IN "
					}
					term := expr + op + "(" + strings.Join(marks, ",") + ")"
					if rng["exclude"] == true {
						term = "(" + term + " OR " + expr + " IS NULL)"
					}
					clauses = append(clauses, term)
				}
			} else {
				for _, bound := range []string{"min", "max"} {
					if x, ok := rng[bound]; ok && x != nil && x != "" {
						op := ">="
						if bound == "max" {
							op = "<="
						}
						if bound == "max" && meta.Type(typ) == "date" && len(textValue(x)) == 10 {
							args = append(args, x)
							clauses = append(clauses, expr+fmt.Sprintf(" < ($%d::date + interval '1 day')", len(args)))
						} else {
							add(op, x)
						}
					}
				}
			}
		} else if meta.Type(typ) == "text" && reference == 0 && option == 0 {
			escaped := strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(textValue(v))
			add(" ILIKE ", "%"+escaped+"%")
		} else {
			add("=", v)
		}
	}
	var match bool
	err := tx.QueryRow(ctx, "select exists(select 1 from "+meta.Quote(table)+" where "+strings.Join(clauses, " AND ")+")", args...).Scan(&match)
	return match, err
}
func (s *Runtime) advance(ctx context.Context, tx pgx.Tx, actor int64, table string, doc map[string]any,
	round int64, def DefinitionSnapshot, start int,
) (string, error) {
	id := intValue(doc["id"])
	phaseID := intValue(doc["au_pi_id"])
	if start == 0 {
		phaseID = 0
	}
	for i := start; i < len(def.Phases); i++ {
		h := def.Phases[i]
		raw, _ := json.Marshal(h)
		brief, err := phaseSummary(ctx, tx, doc, h)
		if err != nil {
			return "", err
		}
		now := s.Now().UTC()
		deadline := now.Add(time.Duration(intValue(h["waittime"])) * 24 * time.Hour)
		err = tx.QueryRow(ctx, `insert into au_phaseinstance(au_process_id,au_phase_id,state,round_id,position,definition,deadline,brief,creationdate,modifierid)
 values($1,$2,'W',$3,$4,$5,$6,$7,$8,$9) returning id`,
			intValue(def.Process["id"]), intValue(h["id"]), round, i, raw, deadline, brief, now, actor).Scan(&phaseID)
		if err != nil {
			return "", err
		}
		n, err := s.createSlots(ctx, tx, actor, table, doc, phaseID, h)
		if err != nil {
			return "", err
		}
		match, err := matches(ctx, tx, table, id, textValue(h["filterobj"]))
		if err != nil {
			return "", err
		}
		prefix := "fail"
		if match {
			prefix = "succ"
		}
		state, err := s.phaseAction(ctx, tx, actor, phaseID, h, prefix)
		if err != nil {
			return "", err
		}
		message := "单据待审批"
		if state == "W" && n < intValue(h["permit_num"]) {
			state = "R"
			message = "审核人数不足，单据被驳回"
		}
		if _, err = tx.Exec(ctx, "update au_phaseinstance set state=$2,last_comments=$3 where id=$1", phaseID, state, message); err != nil {
			return "", err
		}
		if err = syncDocument(ctx, tx, table, id, phaseID, actor, state); err != nil {
			return "", err
		}
		if state == "W" {
			if textValue(h["timeout_action"]) != "W" {
				if err = s.Tasks.EnqueueTx(ctx, tx, TimeoutTask{PhaseID: phaseID, Deadline: deadline, RunAs: actor}); err != nil {
					return "", err
				}
			}
			if err = s.notice(ctx, tx, actor, table, id, round, phaseID, "AUDITING", "", ""); err != nil {
				return "", err
			}
			return message, nil
		}
		if state == "R" {
			return s.rejectRound(ctx, tx, actor, table, id, round, phaseID, message)
		}
	}
	if _, err := tx.Exec(ctx, "update d_workflow_round set state='A' where id=$1", round); err != nil {
		return "", err
	}
	if err := syncDocument(ctx, tx, table, id, phaseID, actor, "A"); err != nil {
		return "", err
	}
	if err := s.notice(ctx, tx, actor, table, id, round, phaseID, "WORKFLOW_APPROVED", "", ""); err != nil {
		return "", err
	}
	if err := s.executeBusiness(ctx, tx, actor, table, id, round, false); err != nil {
		return "", err
	}
	return "审批已通过，提交程序执行完成", nil
}
func (s *Runtime) rejectRound(ctx context.Context, tx pgx.Tx, actor int64, table string, id, round, phase int64, message string) (string, error) {
	if _, err := tx.Exec(ctx, "update d_workflow_round set state='R' where id=$1", round); err != nil {
		return "", err
	}
	if err := syncDocument(ctx, tx, table, id, phase, actor, "R"); err != nil {
		return "", err
	}
	if err := s.notice(ctx, tx, actor, table, id, round, phase, "REJECT", "", ""); err != nil {
		return "", err
	}
	if message == "单据待审批" {
		message = "单据被驳回"
	}
	return message, nil
}
func phaseSummary(ctx context.Context, tx pgx.Tx, doc, h map[string]any) (string, error) {
	doc = physicalDocument(doc)
	parts := []string{}
	for i := 1; i <= 3; i++ {
		fid := intValue(h[fmt.Sprintf("sys_column%d_id", i)])
		if fid == 0 {
			continue
		}
		var key string
		var ref int64
		err := tx.QueryRow(ctx, `select lower(dbname),coalesce((xhsky_source->>'reference_table')::bigint,0) from xhsky_meta_runtime.sys_column where id=$1`, fid).
			Scan(&key, &ref)
		if err != nil {
			return "", err
		}
		value := textValue(doc[key])
		if ref == 10085 && intValue(doc[key]) > 0 {
			if err = tx.QueryRow(ctx, "select display_name from xhsky_user where id=$1", intValue(doc[key])).Scan(&value); err != nil {
				return "", err
			}
		}
		parts = append(parts, value)
	}
	runes := []rune(strings.Join(parts, " / "))
	if len(runes) > 500 {
		runes = runes[:500]
	}
	return string(runes), nil
}

type PhaseProgram func(context.Context, pgx.Tx, int64) (string, error)

func LocalPrograms() map[string]PhaseProgram {
	result := map[string]PhaseProgram{}
	for key, state := range meta.KernelStagePrograms() {
		result[key] = func(context.Context, pgx.Tx, int64) (string, error) { return state, nil }
	}
	return result
}
func (s *Runtime) phaseAction(ctx context.Context, tx pgx.Tx, actor, id int64, h map[string]any, prefix string) (string, error) {
	state := textValue(h[prefix+"_action"])
	if state == "P" {
		program := s.Programs[textValue(h[prefix+"_program"])]
		if program == nil {
			return s.runStageBinding(ctx, tx, actor, id, h, prefix)
		}
		var err error
		state, err = program(ctx, tx, id)
		if err != nil {
			return "", err
		}
	}
	if state != "A" && state != "R" && state != "W" {
		return "", invalid("program", "阶段程序返回了无效状态")
	}
	return state, nil
}

// EvaluateThresholds preserves legacy approval-first, original-slot counting.
func EvaluateThresholds(accept, reject, total, permit int64, rejectNum *int64) string {
	if accept >= permit {
		return "A"
	}
	if reject > total-permit || rejectNum != nil && reject >= *rejectNum {
		return "R"
	}
	return "W"
}
