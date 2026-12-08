package workflow

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"
)

func lockedPhase(ctx context.Context, tx pgx.Tx, phase int64) (map[string]any, map[string]any, map[string]any, error) {
	r, err := jsonRow(ctx, tx, `select to_jsonb(r) from d_workflow_round r join au_phaseinstance i on i.round_id=r.id where i.id=$1`, phase)
	if err != nil {
		return nil, nil, nil, err
	}
	doc, err := document(ctx, tx, textValue(r["document_table"]), intValue(r["document_id"]), true)
	if err != nil {
		return nil, nil, nil, err
	}
	p, err := jsonRow(ctx, tx, "select to_jsonb(i) from au_phaseinstance i where id=$1 for update", phase)
	return r, doc, p, err
}
func (s *Runtime) phaseCommand(ctx context.Context, tx pgx.Tx, actor int64, c Command) (Result, error) {
	r, doc, p, err := lockedPhase(ctx, tx, c.PhaseID)
	if err != nil {
		return Result{}, err
	}
	if err = checkVersion(p, c.Version); err != nil {
		return Result{}, err
	}
	if textValue(p["state"]) != "W" || intValue(doc["status"]) != 3 || intValue(doc["au_pi_id"]) != c.PhaseID {
		return Result{}, conflict("待办已处理或单据不在审核状态")
	}
	var slots []int64
	message := ""
	if c.Action == "assign" || c.Action == "cancel_assign" {
		slots, err = s.assign(ctx, tx, actor, c)
		message = assignmentMessage(c.Action)
	} else {
		state := "A"
		if c.Action == "reject" {
			state = "R"
		}
		slots, err = s.vote(ctx, tx, actor, c, r, state)
		if err == nil {
			message, err = s.evaluate(ctx, tx, actor, r, doc, p)
		}
	}
	if err != nil {
		return Result{}, err
	}
	_, err = tx.Exec(ctx, "update au_phaseinstance set version=version+1,modifierid=$2,modifieddate=now() where id=$1", c.PhaseID, actor)
	if err != nil {
		return Result{}, err
	}
	out, err := s.result(ctx, tx, actor, textValue(r["document_table"]), intValue(doc["id"]), intValue(r["id"]), message)
	out.Slots = slots
	return out, err
}
func (s *Runtime) vote(ctx context.Context, tx pgx.Tx, actor int64, c Command, r map[string]any, state string) ([]int64, error) {
	sub, err := workflowBusinessSubject(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `update au_pi_user set state=$3,comments=$4,actor_id=$2,modifierid=$2,modifieddate=now(),version=version+1
 where au_pi_id=$1 and state='W' and sys_client_id=$5 and coalesce(assignee_id,sys_user_id)=$2 returning id,sys_user_id,sys_org_id`,
		c.PhaseID, actor, state, c.Comments, sub.ClientID)
	if err != nil {
		return nil, err
	}
	type slot struct {
		id, original int64
		org          *int64
	}
	slots := []slot{}
	for rows.Next() {
		var u slot
		if err = rows.Scan(&u.id, &u.original, &u.org); err != nil {
			rows.Close()
			return nil, err
		}
		slots = append(slots, u)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	if len(slots) == 0 {
		return nil, &Error{403, "没有可处理的待办或已转派给他人", ""}
	}
	prefix := "(批准)"
	if state == "R" {
		prefix = "(驳回)"
	}
	ids := []int64{}
	for _, u := range slots {
		_, err = tx.Exec(ctx, `insert into au_comments(tablename,record_id,content,ownerid,modifierid,actor_id,opinion_id,sys_client_id,sys_org_id)
 values($1,$2,$3,$4,$5,$5,$6,$7,$8)`, textValue(r["document_table"]), intValue(r["document_id"]), prefix+c.Comments,
			u.original, actor, u.id, sub.ClientID, u.org)
		if err != nil {
			return nil, err
		}
		ids = append(ids, u.id)
	}
	_, err = tx.Exec(ctx, "update au_phaseinstance set last_comments=$2 where id=$1", c.PhaseID, prefix+c.Comments)
	return ids, err
}
func (s *Runtime) evaluate(ctx context.Context, tx pgx.Tx, actor int64, r, doc, p map[string]any) (string, error) {
	h := p["definition"].(map[string]any)
	var a, b, n int64
	err := tx.QueryRow(ctx, `select count(*) filter(where state='A'),count(*) filter(where state='R'),count(*)
 from au_pi_user where au_pi_id=$1`, intValue(p["id"])).Scan(&a, &b, &n)
	if err != nil {
		return "", err
	}
	var reject *int64
	if h["reject_num"] != nil {
		v := intValue(h["reject_num"])
		reject = &v
	}
	state := EvaluateThresholds(a, b, n, intValue(h["permit_num"]), reject)
	return s.finishPhase(ctx, tx, actor, r, doc, p, state)
}
func (s *Runtime) finishPhase(ctx context.Context, tx pgx.Tx, actor int64, r, doc, p map[string]any, state string) (string, error) {
	phase := intValue(p["id"])
	id := intValue(doc["id"])
	table := textValue(r["document_table"])
	round := intValue(r["id"])
	if _, err := tx.Exec(ctx, "update au_phaseinstance set state=$2 where id=$1", phase, state); err != nil {
		return "", err
	}
	if state == "W" {
		if err := syncDocument(ctx, tx, table, id, phase, actor, "W"); err != nil {
			return "", err
		}
		return "当前阶段仍需要审核", nil
	}
	if state == "R" {
		return s.rejectRound(ctx, tx, actor, table, id, round, phase, "单据被驳回，可修改后重新提交")
	}
	raw, _ := json.Marshal(r["snapshot"])
	def, err := parseSnapshot(raw)
	if err != nil {
		return "", err
	}
	doc["au_pi_id"] = phase
	return s.advance(ctx, tx, actor, table, doc, round, def, int(intValue(p["position"]))+1)
}
func (s *Runtime) addComment(ctx context.Context, tx pgx.Tx, actor int64, c Command) (Result, error) {
	if c.Comments == "" {
		return Result{}, invalid("comments", "请输入批注内容")
	}
	_, err := document(ctx, tx, c.Table, c.ID, true)
	if err != nil {
		return Result{}, err
	}
	sub, err := workflowBusinessSubject(ctx, tx, actor)
	if err != nil {
		return Result{}, err
	}
	_, err = tx.Exec(ctx, `insert into au_comments(tablename,record_id,content,ownerid,modifierid,actor_id,sys_client_id,sys_org_id)
 values($1,$2,$3,$4,$4,$4,$5,$6)`, c.Table, c.ID, c.Comments, actor, sub.ClientID, sub.OrgID)
	return Result{Message: "批注已添加", DocumentID: c.ID, Table: c.Table}, err
}
