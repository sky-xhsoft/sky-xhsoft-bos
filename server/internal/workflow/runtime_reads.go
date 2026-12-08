package workflow

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"xh-sky/server/internal/security"
)

func (s *Runtime) canReadDocument(ctx context.Context, tx pgx.Tx, actor int64, table string, id int64) error {
	if !runtimeTable(tx, table) {
		return invalid("table", "单据未注册")
	}
	d, err := readDecision(ctx, tx, actor, table, id)
	if err != nil {
		return err
	}
	if !d.Allowed {
		return &Error{403, d.Reason, ""}
	}
	return nil
}

func maps(ctx context.Context, tx pgx.Tx, q string, args ...any) ([]map[string]any, error) {
	rows, err := tx.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []map[string]any{}
	for rows.Next() {
		var b []byte
		if err = rows.Scan(&b); err != nil {
			return nil, err
		}
		var row map[string]any
		if err = json.Unmarshal(b, &row); err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	return result, rows.Err()
}
func (s *Runtime) Inbox(ctx context.Context, actor int64, assigned bool, page, size int) (map[string]any, error) {
	if page < 1 || size < 1 || size > 100 {
		return nil, invalid("page", "分页参数无效")
	}
	return s.inbox(ctx, actor, assigned, page, size, nil)
}

// RecentInbox collects notification counts from every visible pending phase and
// projects full details only for the newest requested rows.
func (s *Runtime) RecentInbox(ctx context.Context, actor int64, size int, visit func(int64)) (map[string]any, error) {
	if size < 1 || size > StateReadLimit || visit == nil {
		return nil, invalid("limit", "消息数量无效")
	}
	return s.inbox(ctx, actor, false, 1, size, visit)
}

func (s *Runtime) inbox(ctx context.Context, actor int64, assigned bool, page, size int, visit func(int64)) (map[string]any, error) {
	tx, err := security.BeginPolicy(ctx, s.DB, false)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	subject, err := workflowTenantSubject(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	where := `i.state='W' and r.state='W' and r.tenant_id=$2 and exists(select 1 from au_pi_user u` +
		` where u.au_pi_id=i.id and u.sys_client_id=$2 and u.state='W' and `
	if assigned {
		where += "u.sys_user_id=$1 and u.assignee_id is not null)"
	} else {
		where += "coalesce(u.assignee_id,u.sys_user_id)=$1)"
	}
	from := ` from au_phaseinstance i join d_workflow_round r on r.id=i.round_id
 where ` + where
	query := `select jsonb_build_object('id',i.id,'version',i.version,'documentId',r.document_id,'table',r.document_table,
 'process',r.snapshot->'process'->>'name','phase',i.definition->>'name',
 'brief',i.brief,'createdAt',i.creationdate,'deadline',i.deadline,'round',r.round_no,
 'slots',(select coalesce(jsonb_agg(jsonb_build_object('id',u.id,'original',b.display_name,'originalId',u.sys_user_id,
 'assigneeId',u.assignee_id) order by u.id),'[]'::jsonb) from au_pi_user u join xhsky_user b on b.id=u.sys_user_id
 where u.au_pi_id=i.id and u.sys_client_id=$2 and u.state='W' and (coalesce(u.assignee_id,u.sys_user_id)=$1 or u.sys_user_id=$1)))` + from
	if visit == nil {
		query += " order by i.creationdate,i.id"
	} else {
		query += " order by i.creationdate desc,i.id desc"
	}
	visible := []map[string]any{}
	count := 0
	for offset := 0; ; offset += StateReadLimit {
		data, e := maps(ctx, tx, query+" limit $3 offset $4", actor, subject.ClientID, StateReadLimit, offset)
		if e != nil {
			return nil, e
		}
		keys := make([]DocumentKey, len(data))
		for i, item := range data {
			keys[i] = DocumentKey{textValue(item["table"]), intValue(item["documentId"])}
		}
		states, e := s.DocumentStates(ctx, tx, actor, keys)
		if e != nil {
			return nil, e
		}
		for i, item := range data {
			d, ok := states[keys[i]]
			if !ok || d.Status != 3 || d.PhaseID != intValue(item["id"]) || d.Round != intValue(item["round"]) {
				continue
			}
			count++
			if visit != nil {
				visit(d.PhaseID)
			}
			if count <= (page-1)*size || len(visible) >= size {
				continue
			}
			item["name"] = d.Name
			doc, e := document(ctx, tx, keys[i].Table, keys[i].ID, false)
			if e != nil {
				return nil, e
			}
			if item["brief"], e = safeBrief(ctx, tx, actor, keys[i].Table, d.PhaseID, doc); e != nil {
				return nil, e
			}
			visible = append(visible, item)
		}
		if len(data) < StateReadLimit {
			break
		}
	}
	if err = inboxLabels(ctx, tx, actor, visible); err != nil {
		return nil, err
	}
	if s.PhaseLabels != nil {
		ids := make([]int64, len(visible))
		for i, item := range visible {
			ids[i] = intValue(item["id"])
		}
		labels, e := s.PhaseLabels(ctx, tx, actor, ids)
		if e != nil {
			return nil, e
		}
		for _, item := range visible {
			item["phase"] = labels[intValue(item["id"])]
		}
	}
	return map[string]any{"rows": visible, "total": count, "page": page, "page_size": size}, nil
}
func (s *Runtime) Settings(ctx context.Context, actor int64) (map[string]any, error) {
	tx, err := security.BeginPolicy(ctx, s.DB, false)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var out bool
	var target, version int64
	err = tx.QueryRow(ctx, "select is_out,coalesce(assignee_id,0),version from d_workflow_settings where user_id=$1", actor).Scan(&out, &target, &version)
	if err == pgx.ErrNoRows {
		version = 1
	} else if err != nil {
		return nil, err
	}
	users, err := visibleUsers(ctx, tx, actor)
	return map[string]any{"isOut": out, "targetId": target, "version": version, "users": users}, err
}
func (s *Runtime) Detail(ctx context.Context, actor int64, table string, id, phase int64) (map[string]any, error) {
	tx, err := security.BeginPolicy(ctx, s.DB, false)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var roundNo int64
	if phase > 0 {
		err = tx.QueryRow(ctx, `select r.document_table,r.document_id,r.round_no from d_workflow_round r
 join au_phaseinstance i on i.round_id=r.id where i.id=$1`, phase).Scan(&table, &id, &roundNo)
		if err == pgx.ErrNoRows {
			return nil, &Error{404, "审批实例不存在", ""}
		}
		if err != nil {
			return nil, err
		}
	}
	if err = s.canReadDocument(ctx, tx, actor, table, id); err != nil {
		return nil, err
	}
	doc, err := document(ctx, tx, table, id, false)
	if err != nil {
		return nil, err
	}
	if phase == 0 {
		phase = intValue(doc["au_pi_id"])
		roundNo = intValue(doc["round_no"])
	}
	subject, err := workflowTenantSubject(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	phases, err := maps(ctx, tx, `select jsonb_build_object('id',i.id,'version',i.version,'name',i.definition->>'name',
 'state',i.state,'round',r.round_no,'createdAt',i.creationdate,'deadline',i.deadline,'lastComments',i.last_comments,
 'slots',(select coalesce(jsonb_agg(to_jsonb(u)||jsonb_build_object('originalName',b.display_name,'assigneeName',a.display_name,
 'actorName',v.display_name,'events',(select coalesce(jsonb_agg(to_jsonb(e) order by e.id),'[]'::jsonb)
 from d_assignment_event e where e.slot_id=u.id)) order by u.id),'[]'::jsonb)
 from au_pi_user u join xhsky_user b on b.id=u.sys_user_id left join xhsky_user a on a.id=u.assignee_id
 left join xhsky_user v on v.id=u.actor_id where u.au_pi_id=i.id and u.sys_client_id=$3))
 from au_phaseinstance i join d_workflow_round r on r.id=i.round_id where r.document_table=$1 and r.document_id=$2
 and r.tenant_id=$3
 order by r.round_no,i.position`, table, id, subject.ClientID)
	if err != nil {
		return nil, err
	}
	comments, err := maps(ctx, tx, `select to_jsonb(c)||jsonb_build_object('originalName',o.display_name,'actorName',a.display_name)
 from au_comments c left join xhsky_user o on o.id=c.ownerid left join xhsky_user a on a.id=c.actor_id
 where c.tablename=$1 and c.record_id=$2 and c.sys_client_id=$3 order by c.id desc`, table, id, subject.ClientID)
	if err != nil {
		return nil, err
	}
	if err = historyFields(ctx, tx, actor, phases, comments); err != nil {
		return nil, err
	}
	var execution any
	receipt, err := jsonRow(ctx, tx, `select coalesce((select to_jsonb(e) from d_workflow_round r
 join d_business_execution e on e.round_id=r.id where r.document_table=$1 and r.document_id=$2
 and r.round_no=$3 and r.tenant_id=$4),'null'::jsonb)`, table, id, roundNo, subject.ClientID)
	if err != nil {
		return nil, err
	}
	if receipt != nil {
		execution = receipt
	}
	var canDecide bool
	if phase > 0 && phase == intValue(doc["au_pi_id"]) && roundNo == intValue(doc["round_no"]) && intValue(doc["status"]) == 3 {
		err = tx.QueryRow(ctx, `select exists(select 1 from au_pi_user u join au_phaseinstance i on i.id=u.au_pi_id
 join d_workflow_round r on r.id=i.round_id and r.tenant_id=$3
 where i.id=$1 and i.state='W' and u.state='W' and u.sys_client_id=$3 and coalesce(u.assignee_id,u.sys_user_id)=$2)`,
			phase, actor, subject.ClientID).Scan(&canDecide)
		if err != nil {
			return nil, err
		}
	}
	actions := []string{}
	for _, a := range []string{"M", "S", "V", "U"} {
		if authorize(ctx, tx, actor, table, a, id) == nil {
			actions = append(actions, a)
		}
	}
	version := intValue(doc["version"])
	doc, err = projectDocument(ctx, tx, actor, table, doc)
	if err != nil {
		return nil, err
	}
	lifecycle := map[string]any{}
	for role, key := range boundRegistry(tx).WorkflowRoles(table) {
		if value, ok := doc[key]; ok {
			lifecycle[role] = value
		}
	}
	// Prefer the document's published field bindings, including mapped lifecycle roles.
	// Built-in groups also cover workflow history and documents without a field binding.
	var labels map[string]map[string]string
	err = tx.QueryRow(ctx, `with roles(role,field_name,factory) as (values
 ('status',$2::text,'workflow.status'),('au_state',$3::text,'workflow.approval'),('execution',null,'workflow.execution')),
 choices as (select r.role, jsonb_object_agg(v.value,v.description order by v.orderno,v.id) words
 from roles r left join xhsky_meta_runtime.sys_column c on c.sys_table_id=(select id from xhsky_meta_runtime.sys_table where lower(name)=$1)
 and lower(c.dbname)=coalesce(nullif(r.field_name,''),r.role) and c.isactive='Y' and r.role<>'execution'
 join xhsky_meta_runtime.sys_limitvalue_group g on g.id=coalesce(c.sys_limitvalue_group_id,
 (select id from xhsky_meta_runtime.sys_limitvalue_group where name=r.factory order by id limit 1)) and g.isactive='Y'
 join xhsky_meta_runtime.sys_limitvalue v on v.sys_limitvalue_group_id=g.id and v.isactive='Y' group by r.role)
 select coalesce(jsonb_object_agg(role,words),'{}') from choices`, table,
		boundRegistry(tx).WorkflowRoles(table)["status"], boundRegistry(tx).WorkflowRoles(table)["au_state"]).Scan(&labels)
	if err != nil {
		return nil, err
	}
	return map[string]any{"document": doc, "lifecycle": lifecycle, "labels": labels, "version": version, "table": table, "phaseId": phase, "phases": phases, "comments": comments,
		"execution": execution, "canDecide": canDecide, "actions": actions}, nil
}
