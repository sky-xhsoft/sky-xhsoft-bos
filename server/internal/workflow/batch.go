package workflow

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/security"
)

type BatchItem struct {
	PhaseID int64   `json:"phaseId"`
	Result  *Result `json:"result,omitempty"`
	Error   string  `json:"error,omitempty"`
}

// Votes use one savepoint per document after the common stale precheck.
// Assign/cancel operations are atomic for the whole selected batch.
func (s *Runtime) Batch(ctx context.Context, actor int64, commands []Command, key string) ([]BatchItem, error) {
	if len(commands) < 1 || len(commands) > 20 || len(key) < 1 || len(key) > 128 {
		return nil, invalid("items", "请选择1至20张单据，并提供幂等键")
	}
	action := commands[0].Action
	if action != "accept" && action != "reject" && action != "assign" && action != "cancel_assign" {
		return nil, invalid("action", "此操作不支持待办批量处理")
	}
	seen := map[int64]bool{}
	for _, c := range commands {
		if c.Action != action || seen[c.PhaseID] {
			return nil, invalid("items", "批量动作须相同且阶段不能重复")
		}
		seen[c.PhaseID] = true
	}
	tx, err := security.BeginPolicy(ctx, s.DB, true)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if err = activeUser(ctx, tx, actor); err != nil {
		return nil, err
	}
	if _, err = tx.Exec(ctx, "select pg_advisory_xact_lock(hashtextextended($1,130005))", fmt.Sprint(actor)+":"+key); err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(commands)
	sum := sha256.Sum256(raw)
	hash := hex.EncodeToString(sum[:])
	var saved string
	err = tx.QueryRow(ctx, "select request_hash,result from d_workflow_batch_operation where actor_id=$1 and idempotency_key=$2", actor, key).Scan(&saved, &raw)
	if err == nil {
		if saved != hash {
			return nil, conflict("幂等键已用于不同的批量请求")
		}
		var result []BatchItem
		if err = json.Unmarshal(raw, &result); err != nil {
			return nil, err
		}
		for _, item := range result {
			if item.Result != nil {
				if err = s.authorizePhase(ctx, tx, actor, item.PhaseID); err != nil {
					return nil, err
				}
			}
		}
		return result, nil
	}
	if err != pgx.ErrNoRows {
		return nil, err
	}
	// Lock documents in a stable order before prechecking every selected phase.
	type ref struct {
		table string
		id    int64
	}
	refs := []ref{}
	for _, c := range commands {
		var d ref
		err = tx.QueryRow(ctx, `select r.document_table,r.document_id from d_workflow_round r
 join au_phaseinstance i on i.round_id=r.id where i.id=$1`, c.PhaseID).Scan(&d.table, &d.id)
		if err == pgx.ErrNoRows {
			return nil, conflict("所选待办已变更，请刷新")
		}
		if err != nil {
			return nil, err
		}
		refs = append(refs, d)
	}
	sort.Slice(refs, func(i, j int) bool {
		if refs[i].table != refs[j].table {
			return refs[i].table < refs[j].table
		}
		return refs[i].id < refs[j].id
	})
	for _, d := range refs {
		if _, err = document(ctx, tx, d.table, d.id, true); err != nil {
			return nil, err
		}
	}
	for _, c := range commands {
		_, doc, p, e := lockedPhase(ctx, tx, c.PhaseID)
		if e != nil {
			return nil, e
		}
		if checkVersion(p, c.Version) != nil || textValue(p["state"]) != "W" || intValue(doc["status"]) != 3 {
			return nil, conflict("所选待办已变更，本批尚未执行，请刷新")
		}
	}
	results := []BatchItem{}
	for i, c := range commands {
		sub, e := tx.Begin(ctx)
		if e != nil {
			return nil, e
		}
		out, e := s.executeTx(ctx, sub, actor, c, fmt.Sprintf("batch:%s:%d", key, i))
		item := BatchItem{PhaseID: c.PhaseID}
		if e != nil {
			if err = sub.Rollback(ctx); err != nil {
				return nil, err
			}
			if action == "assign" || action == "cancel_assign" {
				return nil, e
			}
			item.Error = e.Error()
		} else {
			if err = sub.Commit(ctx); err != nil {
				return nil, err
			}
			item.Result = &out
		}
		results = append(results, item)
	}
	raw, _ = json.Marshal(results)
	if _, err = tx.Exec(ctx, "insert into d_workflow_batch_operation(actor_id,idempotency_key,request_hash,result) values($1,$2,$3,$4)",
		actor, key, hash, raw); err != nil {
		return nil, err
	}
	err = tx.Commit(ctx)
	return results, err
}
