package workflow

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"strings"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

type DocumentKey struct {
	Table string
	ID    int64
}
type DocumentState struct {
	Name       string `json:"name"`
	Status     int64  `json:"status"`
	PhaseID    int64  `json:"au_pi_id"`
	NameColumn string `json:"name_column"`
	Round      int64  `json:"round_no"`
}

// LabelProjection contains the same permission-filtered fields used by the reference picker.
type LabelProjection struct {
	Columns string
	Keys    []string
	Args    []any
}

const StateReadLimit = 200

// DocumentStates reads current handles by persistent table key and ID. The caller
// evaluates phase and round membership separately for current and historical events.
func (s *Runtime) DocumentStates(ctx context.Context, tx pgx.Tx, actor int64, keys []DocumentKey) (map[DocumentKey]DocumentState, error) {
	if len(keys) > StateReadLimit {
		return nil, invalid("documents", "一次最多读取 200 个单据状态")
	}
	out := map[DocumentKey]DocumentState{}
	grouped := map[string][]int64{}
	for _, k := range keys {
		if runtimeTable(tx, k.Table) && k.ID > 0 {
			grouped[k.Table] = append(grouped[k.Table], k.ID)
		}
	}
	for table, ids := range grouped {
		if err := s.readDocumentGroup(ctx, tx, actor, table, ids, out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Runtime) readDocumentGroup(ctx context.Context, tx pgx.Tx, actor int64, table string, ids []int64, out map[DocumentKey]DocumentState) error {
	// Template workflow state lives in public even while its definition is published.
	if IsDefinition(table) {
		ctx = meta.WithDraftData(ctx)
	}
	subject, err := security.LoadSubject(ctx, tx, actor)
	if err != nil {
		return err
	}
	service := security.Service{DB: tx, RelatedRows: func(ctx context.Context, db security.DB, s security.Subject, requested string) ([]int64, error) {
		if requested != table {
			return nil, nil
		}
		return participantIDs(ctx, db, s, table, ids)
	}}
	decision, err := service.Authorize(ctx, subject, security.Resource{Table: table}, security.Query)
	if err != nil {
		return err
	}
	if !decision.Allowed {
		return nil
	}
	projection := LabelProjection{Columns: "id"}
	if s.DocumentLabels != nil {
		projection, err = s.DocumentLabels(ctx, tx, actor, table, decision)
		if err != nil {
			return err
		}
	}
	idParam := fmt.Sprintf("$%d", len(projection.Args)+1)
	where, args, err := service.Where(ctx, subject, table, decision, len(projection.Args)+1)
	if err != nil {
		return err
	}
	labelParts := []string{}
	labelCases := []string{}
	for _, key := range projection.Keys {
		value := "nullif(" + meta.Quote(key) + "::text,'')"
		labelParts = append(labelParts, value)
		labelCases = append(labelCases, "when "+value+" is not null then '"+strings.ReplaceAll(key, "'", "''")+"'")
	}
	labelKey := "'id'::text"
	if len(labelCases) > 0 {
		labelKey = "case " + strings.Join(labelCases, " ") + " else 'id' end"
	}
	label := "coalesce(" + strings.Join(append(labelParts, "id::text"), ",") + ")"
	roles := boundRegistry(tx).WorkflowRoles(table)
	column := func(role string) string {
		if k := roles[role]; k != "" {
			return meta.Quote(k)
		}
		return meta.Quote(role)
	}
	q := "select id," + label + "," + labelKey + ",_wf_status,_wf_phase,_wf_round from (select " + projection.Columns + ",coalesce(" + column("status") + ",0) _wf_status,coalesce(" + column("au_pi_id") + ",0) _wf_phase,coalesce(" + column("round_no") + ",0) _wf_round from public." + meta.Quote(table) + " where id=any(" + idParam + ") and (" + where + ")) current_doc"
	params := append(projection.Args, ids)
	rows, err := tx.Query(ctx, q, append(params, args...)...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var d DocumentState
		if err = rows.Scan(&id, &d.Name, &d.NameColumn, &d.Status, &d.PhaseID, &d.Round); err != nil {
			return err
		}
		out[DocumentKey{table, id}] = d
	}
	return rows.Err()
}
