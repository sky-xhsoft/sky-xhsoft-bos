package workflow

import (
	"context"
	"encoding/json"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

func (s *Runtime) createSlots(ctx context.Context, tx pgx.Tx, actor int64, table string, doc map[string]any, phase int64, h map[string]any) (int64, error) {
	ids := map[int64]bool{}
	var rule struct {
		IDs []int64 `json:"ids"`
	}
	if raw := textValue(h["userfilter"]); raw != "" {
		if err := json.Unmarshal([]byte(raw), &rule); err != nil {
			return 0, invalid("userfilter", "审批人条件无效")
		}
		for _, id := range rule.IDs {
			ids[id] = true
		}
	}
	users, _ := h["users"].([]any)
	for _, u := range users {
		row, ok := u.(map[string]any)
		if !ok {
			return 0, invalid("users", "人员快照无效")
		}
		if textValue(row["isactive"]) != "Y" {
			continue
		}
		if id := intValue(row["sys_user_id"]); id > 0 {
			ids[id] = true
		}
		if gid := intValue(row["groupid"]); gid > 0 {
			rows, err := tx.Query(ctx, "select user_id from public.xhsky_group_user where group_id=$1 order by user_id", gid)
			if err != nil {
				return 0, err
			}
			for rows.Next() {
				var id int64
				if err = rows.Scan(&id); err != nil {
					rows.Close()
					return 0, err
				}
				ids[id] = true
			}
			err = rows.Err()
			rows.Close()
			if err != nil {
				return 0, err
			}
		}
		if link := textValue(row["userlink"]); link != "" {
			id, err := resolveLink(ctx, tx, table, doc, link)
			if err != nil {
				return 0, err
			}
			if id > 0 {
				ids[id] = true
			}
		}
	}
	sorted := []int64{}
	for id := range ids {
		sorted = append(sorted, id)
	}
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	subject, err := workflowBusinessSubject(ctx, tx, actor)
	if err != nil {
		return 0, err
	}
	if len(sorted) == 0 {
		return 0, nil
	}
	org, err := slotOrganization(ctx, tx, subject, table, doc)
	if err != nil {
		return 0, err
	}
	var count int64
	for _, id := range sorted {
		user, err := security.LoadSubject(ctx, tx, id)
		if err != nil || user.ClientID != subject.ClientID {
			continue
		}
		var slot int64
		err = tx.QueryRow(ctx, `insert into au_pi_user(au_pi_id,sys_user_id,state,assign_cnt,ownerid,modifierid,sys_client_id,sys_org_id)
 values($1,$2,'W',0,$3,$3,$4,$5) returning id`, phase, id, actor, subject.ClientID, org).Scan(&slot)
		if err != nil {
			return 0, err
		}
		count++
		if textValue(h["auto_assign"]) == "Y" {
			path, err := delegation(ctx, tx, id, 0, nil)
			if err != nil {
				return 0, err
			}
			if len(path) > 1 {
				if err = writeAssignment(ctx, tx, slot, actor, path[1:], 0, "auto"); err != nil {
					return 0, err
				}
			}
		}
	}
	return count, nil
}
func resolveLink(ctx context.Context, tx pgx.Tx, table string, doc map[string]any, link string) (int64, error) {
	doc = physicalDocument(doc)
	target := runtimeTableID(tx, table)
	if err := validateUserLink(ctx, tx, target, link); err != nil {
		return 0, err
	}
	row := doc
	keys := strings.Split(strings.ToLower(link), ";")
	for i, key := range keys {
		id := intValue(row[key])
		if id == 0 {
			return 0, nil
		}
		var next int64
		err := tx.QueryRow(ctx, `select (xhsky_source->>'reference_table')::bigint from xhsky_meta_runtime.sys_column
 where sys_table_id=$1 and lower(dbname)=$2 and isactive='Y'`, target, key).Scan(&next)
		if err != nil {
			return 0, err
		}
		if i == len(keys)-1 {
			return id, nil
		}
		table := meta.TableName(next)
		if table == "" {
			return 0, invalid("userlink", "动态引用目标未发布")
		}
		row, err = jsonRow(ctx, tx, "select to_jsonb(t) from "+meta.RuntimeRelation(table)+" t where id=$1", id)
		if err != nil {
			return 0, err
		}
		target = next
	}
	return 0, nil
}

// All setting mutations and chain resolution share a short transaction lock;
// concurrent A→B and B→A settings cannot both pass their cycle checks.
func delegation(ctx context.Context, tx pgx.Tx, start int64, used int64, visited map[int64]bool) ([]int64, error) {
	if _, err := tx.Exec(ctx, "select pg_advisory_xact_lock(130003,1)"); err != nil {
		return nil, err
	}
	if visited == nil {
		visited = map[int64]bool{}
	}
	path := []int64{}
	current := start
	for {
		if visited[current] {
			return nil, invalid("targetId", "代理链存在循环")
		}
		if err := activeUser(ctx, tx, current); err != nil {
			return nil, invalid("targetId", "代理人不存在或已停用")
		}
		visited[current] = true
		path = append(path, current)
		if int64(len(path)-1)+used > 10 {
			return nil, invalid("targetId", "达到最大指派次数(10)")
		}
		var out bool
		var target int64
		err := tx.QueryRow(ctx, "select is_out,coalesce(assignee_id,0) from d_workflow_settings where user_id=$1", current).Scan(&out, &target)
		if err == pgx.ErrNoRows || err == nil && !out {
			return path, nil
		}
		if err != nil {
			return nil, err
		}
		current = target
	}
}
func writeAssignment(ctx context.Context, tx pgx.Tx, slot, actor int64, path []int64, prior int64, action string) error {
	if len(path) == 0 || prior+int64(len(path)) > 10 {
		return invalid("targetId", "达到最大指派次数(10)")
	}
	note := ""
	for i, id := range path {
		var name string
		err := tx.QueryRow(ctx, `select u.username from xhsky_user u join au_pi_user slot on slot.sys_client_id=u.sys_client_id
 where slot.id=$2 and u.id=$1`, id, slot).Scan(&name)
		if err == pgx.ErrNoRows {
			return invalid("targetId", "代理人必须与待办同租户")
		}
		if err != nil {
			return err
		}
		arrow := "=>"
		if i == 0 && action == "assign" {
			arrow = "->"
		}
		note += arrow + name
	}
	_, err := tx.Exec(ctx, `update au_pi_user set assignee_id=$2,assign_cnt=$3,assign_note=right(coalesce(assign_note,'')||$4,700),
 modifierid=$5,modifieddate=now(),version=version+1 where id=$1`, slot, path[len(path)-1], prior+int64(len(path)), note, actor)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "insert into d_assignment_event(slot_id,actor_id,action,path) values($1,$2,$3,$4)", slot, actor, action, path)
	return err
}
func (s *Runtime) setOut(ctx context.Context, tx pgx.Tx, actor int64, c Command) (Result, error) {
	var out Result
	if _, err := tx.Exec(ctx, "select pg_advisory_xact_lock(130003,1)"); err != nil {
		return out, err
	}
	if _, err := tx.Exec(ctx, "insert into d_workflow_settings(user_id) values($1) on conflict do nothing", actor); err != nil {
		return out, err
	}
	var version int64
	if err := tx.QueryRow(ctx, "select version from d_workflow_settings where user_id=$1 for update", actor).Scan(&version); err != nil {
		return out, err
	}
	if c.Version != version {
		return out, conflict("外出设置已变更，请刷新")
	}
	target := int64(0)
	if c.IsOut {
		if c.TargetID < 1 {
			return out, invalid("targetId", "请选择代办人")
		}
		if c.TargetID == actor {
			return out, invalid("targetId", "代办人不能是自己")
		}
		if _, err := delegation(ctx, tx, c.TargetID, 1, map[int64]bool{actor: true}); err != nil {
			return out, err
		}
		target = c.TargetID
	}
	_, err := tx.Exec(ctx, "update d_workflow_settings set is_out=$2,assignee_id=nullif($3,0),version=version+1 where user_id=$1", actor, c.IsOut, target)
	out.Version = version + 1
	out.Message = "已取消外出；已有指派保持不变"
	if c.IsOut {
		out.Message = "已置为外出；之后生成的任务将自动指派"
	}
	return out, err
}
func (s *Runtime) assign(ctx context.Context, tx pgx.Tx, actor int64, c Command) ([]int64, error) {
	query := `select to_jsonb(u) from au_pi_user u where au_pi_id=$1 and state='W' and sys_client_id=(select sys_client_id from xhsky_user where id=$2)
 and coalesce(assignee_id,sys_user_id)=$2 order by id for update`
	if c.Action == "cancel_assign" {
		query = `select to_jsonb(u) from au_pi_user u where au_pi_id=$1 and state='W' and sys_client_id=(select sys_client_id from xhsky_user where id=$2)
 and sys_user_id=$2 and assignee_id is not null order by id for update`
	}
	rows, err := tx.Query(ctx, query, c.PhaseID, actor)
	if err != nil {
		return nil, err
	}
	slots := []map[string]any{}
	for rows.Next() {
		var b []byte
		if err = rows.Scan(&b); err != nil {
			rows.Close()
			return nil, err
		}
		var r map[string]any
		if err = json.Unmarshal(b, &r); err != nil {
			rows.Close()
			return nil, err
		}
		slots = append(slots, r)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	if len(slots) == 0 {
		return nil, &Error{403, "没有可处理的待办槽", ""}
	}
	if c.SlotID == 0 && len(slots) > 1 {
		return nil, invalid("slotId", "此阶段有多个代理槽，请明确选择要转派的审核人")
	}
	chosen := slots[0]
	if c.SlotID > 0 {
		chosen = nil
		for _, slot := range slots {
			if intValue(slot["id"]) == c.SlotID {
				chosen = slot
				break
			}
		}
		if chosen == nil {
			return nil, &Error{403, "不能操作该审核人槽", ""}
		}
	}
	sid := intValue(chosen["id"])
	if c.Action == "cancel_assign" {
		_, err = tx.Exec(ctx, `update au_pi_user set assignee_id=null,assign_cnt=0,assign_note=right(coalesce(assign_note,'')||'<-*',700),
 modifierid=$2,modifieddate=now(),version=version+1 where id=$1`, sid, actor)
		if err == nil {
			_, err = tx.Exec(ctx, "insert into d_assignment_event(slot_id,actor_id,action,path) values($1,$2,'cancel',$3)", sid, actor, []int64{actor})
		}
	} else {
		if c.TargetID <= 0 {
			return nil, invalid("targetId", "请选择代办人")
		}
		if c.TargetID == actor {
			return nil, invalid("targetId", "代办人不能是自己")
		}
		visited := map[int64]bool{actor: true, intValue(chosen["sys_user_id"]): true}
		// The append-only path, rather than the truncated human note, detects loops.
		history, e := tx.Query(ctx, `select path from d_assignment_event where slot_id=$1
 and id>coalesce((select max(id) from d_assignment_event where slot_id=$1 and action='cancel'),0)`, sid)
		if e != nil {
			return nil, e
		}
		for history.Next() {
			var path []int64
			if e = history.Scan(&path); e != nil {
				history.Close()
				return nil, e
			}
			for _, id := range path {
				visited[id] = true
			}
		}
		e = history.Err()
		history.Close()
		if e != nil {
			return nil, e
		}
		prior := intValue(chosen["assign_cnt"])
		path, e := delegation(ctx, tx, c.TargetID, prior+1, visited)
		if e != nil {
			return nil, e
		}
		err = writeAssignment(ctx, tx, sid, actor, path, prior, "assign")
	}
	return []int64{sid}, err
}
func assignmentMessage(action string) string {
	if action == "cancel_assign" {
		return "已取消指派，恢复原审核人待办"
	}
	return "转派完成"
}
func slotOwnerSQL() string { return "coalesce(assignee_id,sys_user_id)" }
