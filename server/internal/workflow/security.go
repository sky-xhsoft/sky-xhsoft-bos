package workflow

import (
	"context"
	"fmt"
	"xh-sky/server/internal/meta"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/security"
)

// Opinions and comments are business records even when the reviewed document
// is a configuration template owned by a summary organization.
func workflowBusinessSubject(ctx context.Context, tx pgx.Tx, actor int64) (security.Subject, error) {
	s, err := workflowTenantSubject(ctx, tx, actor)
	if err != nil {
		return s, err
	}
	return s, security.CheckBusinessOrganization(ctx, tx, s.ClientID, s.OrgID)
}

func workflowTenantSubject(ctx context.Context, tx pgx.Tx, actor int64) (security.Subject, error) {
	s, err := security.LoadSubject(ctx, tx, actor)
	if err != nil {
		return s, err
	}
	if s.ClientID <= 0 {
		return s, security.Invalid("审批参与人必须归属有效租户")
	}
	return s, nil
}

// Shared documents have no tenant boundary of their own. Each stage is
// created by a validated participant, and only its tenant can act on its slots.
func slotOrganization(ctx context.Context, tx pgx.Tx, actor security.Subject, table string, doc map[string]any) (any, error) {
	client, org := intValue(doc["sys_client_id"]), intValue(doc["sys_org_id"])
	if client == 0 {
		return actor.OrgID, nil
	}
	if client != actor.ClientID {
		return nil, security.Deny("不能为其他租户的单据创建审批待办")
	}
	if org == 0 {
		return doc["sys_org_id"], nil
	}
	summary, err := security.BusinessOrganizationIsSummary(ctx, tx, client, org)
	if err != nil {
		return nil, err
	}
	if summary {
		if table == "au_process_tpl" {
			return actor.OrgID, nil
		}
		return nil, security.Invalid("业务数据必须归属本租户的非汇总组织")
	}
	return org, nil
}

// Child changes update parent revisions. Authorize both the existing parent and
// the proposed parent before moving a child, using B's object-specific scope.
func AuthorizeParents(ctx context.Context, tx pgx.Tx, actor int64, table string, id int64, vals map[string]any) error {
	if table != "au_phase" && table != "au_phase_user" {
		return nil
	}
	rows := []map[string]any{}
	combined := map[string]any{}
	if id > 0 {
		row, err := readRow(ctx, tx, table, id, false)
		if err != nil {
			return err
		}
		rows = append(rows, row)
		for k, v := range row {
			combined[k] = v
		}
	}
	for k, v := range vals {
		combined[k] = v
	}
	rows = append(rows, combined)
	for _, row := range rows {
		pid := intValue(row["au_process_id"])
		if table == "au_phase_user" {
			phase := intValue(row["au_phase_id"])
			if err := authorize(ctx, tx, actor, "au_phase", "M", phase); err != nil {
				return err
			}
			if err := tx.QueryRow(ctx, "select au_process_id from public.au_phase where id=$1", phase).Scan(&pid); err != nil {
				return err
			}
		}
		if err := authorize(ctx, tx, actor, "au_process", "M", pid); err != nil {
			return err
		}
	}
	return nil
}

// D owns task participation; B owns the resulting object authorization, tenant
// boundary, matrix revocation, logical filter and field capabilities.
func participantRead(ctx context.Context, db security.DB, subject security.Subject, resource security.Resource) (bool, error) {
	if !runtimeTable(db, resource.Table) || resource.ObjectID == nil {
		return false, nil
	}
	ids, err := participantIDs(ctx, db, subject, resource.Table, []int64{*resource.ObjectID})
	return len(ids) > 0, err
}

func participantIDs(ctx context.Context, db security.DB, subject security.Subject, table string, ids []int64) ([]int64, error) {
	rows, err := db.Query(ctx, `select distinct r.document_id from d_workflow_round r join au_phaseinstance i on i.round_id=r.id
 join au_pi_user u on u.au_pi_id=i.id where r.document_table=$1 and r.document_id=any($2) and r.tenant_id=$4 and u.sys_client_id=$4
 and (u.sys_user_id=$3 or u.assignee_id=$3 or u.actor_id=$3
 or exists(select 1 from d_assignment_event e where e.slot_id=u.id and $3=any(e.path)))`,
		table, ids, subject.UserID, subject.ClientID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}
func readDecision(ctx context.Context, tx pgx.Tx, actor int64, table string, id int64) (security.Decision, error) {
	if IsDefinition(table) {
		ctx = meta.WithDraftData(ctx)
	}
	return (security.Service{DB: tx, RelatedRead: participantRead}).Authorize(ctx, security.Subject{UserID: actor},
		security.Resource{Table: table, ObjectID: &id}, security.Query)
}
func projectDocument(ctx context.Context, tx pgx.Tx, actor int64, table string, doc map[string]any) (map[string]any, error) {
	doc = physicalDocument(doc)
	d, err := readDecision(ctx, tx, actor, table, intValue(doc["id"]))
	if err != nil {
		return nil, err
	}
	if !d.Allowed {
		return nil, &Error{403, d.Reason, ""}
	}
	result := map[string]any{}
	// Match object-view MASK, in addition to B's grade and credential checks.
	rows, err := tx.Query(ctx, `select lower(c.dbname) from xhsky_meta_runtime.sys_column c join xhsky_meta_runtime.sys_table t on t.id=c.sys_table_id
 where lower(t.name)=$1 and c.isactive='Y' and (lower(c.dbname)='id' or substring(c.mask,7,1)='1')`, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var key string
		if err = rows.Scan(&key); err != nil {
			return nil, err
		}
		if d.Fields[key].Allowed {
			if value, exists := doc[key]; exists {
				result[key] = value
			}
		}
	}
	return result, rows.Err()
}

func safeBrief(ctx context.Context, tx pgx.Tx, actor int64, table string, phase int64, doc map[string]any) (string, error) {
	visible, err := projectDocument(ctx, tx, actor, table, doc)
	if err != nil {
		return "", err
	}
	p, err := jsonRow(ctx, tx, "select jsonb_build_object('definition',definition) from au_phaseinstance where id=$1", phase)
	if err != nil {
		return "", err
	}
	h, ok := p["definition"].(map[string]any)
	if !ok {
		return "", nil
	}
	// The runtime formatter resolves user names; authorize those references first.
	for i := 1; i <= 3; i++ {
		fid := intValue(h[fmt.Sprintf("sys_column%d_id", i)])
		if fid == 0 {
			continue
		}
		var key string
		var ref int64
		err = tx.QueryRow(ctx, `select lower(dbname),coalesce((xhsky_source->>'reference_table')::bigint,0) from xhsky_meta_runtime.sys_column where id=$1`, fid).
			Scan(&key, &ref)
		if err != nil {
			return "", err
		}
		if ref == 10085 && intValue(visible[key]) > 0 {
			uid := intValue(visible[key])
			d, e := (security.Service{DB: tx}).Authorize(ctx, security.Subject{UserID: actor}, security.Resource{Table: "sys_users", ObjectID: &uid}, security.Query)
			if e != nil {
				return "", e
			}
			if !d.Allowed || !d.Fields["truename"].Visible {
				delete(visible, key)
			}
		}
	}
	return phaseSummary(ctx, tx, visible, h)
}

func (s *Runtime) authorizePhase(ctx context.Context, tx pgx.Tx, actor, phase int64) error {
	var table string
	var id int64
	err := tx.QueryRow(ctx, `select r.document_table,r.document_id from d_workflow_round r
 join au_phaseinstance i on i.round_id=r.id join xhsky_user u on u.id=$2 and u.sys_client_id=r.tenant_id
 where i.id=$1`, phase, actor).Scan(&table, &id)
	if err == pgx.ErrNoRows {
		return &Error{404, "审批实例不存在", ""}
	}
	if err != nil {
		return err
	}
	return s.canReadDocument(ctx, tx, actor, table, id)
}

func visibleUsers(ctx context.Context, tx pgx.Tx, actor int64) ([]map[string]any, error) {
	service := security.Service{DB: tx}
	subject, err := security.LoadSubject(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	d, err := service.Authorize(ctx, subject, security.Resource{Table: "sys_users"}, security.Query)
	if err != nil {
		return nil, err
	}
	if !d.Allowed {
		return []map[string]any{}, nil
	}
	scope, args, err := service.Where(ctx, subject, "sys_users", d, 0)
	if err != nil {
		return nil, err
	}
	label := "sys_users.id::text"
	if d.Fields["truename"].Visible {
		label = "sys_users.truename"
	} else if d.Fields["name"].Visible {
		label = "sys_users.name"
	}
	return maps(ctx, tx, "select jsonb_build_object('id',id,'label',"+label+") from sys_users where isactive='Y' AND "+scope+" order by id", args...)
}
