package workflow

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
)

// Resolve a configured program once, before persisting the round snapshot.
func stageBinding(ctx context.Context, tx pgx.Tx, target int64, key string, draft bool) (meta.StageBinding, error) {
	schema := "xhsky_meta_runtime"
	if draft {
		schema = "public"
	}
	var b meta.StageBinding
	err := tx.QueryRow(ctx, "select p->>'key',(p->>'action_id')::bigint,p->>'result' from "+schema+
		".sys_workflow_binding b cross join lateral jsonb_array_elements(b.definition->'programs') p where b.sys_table_id=$1 and p->>'key'=$2", target, key).Scan(&b.Key, &b.ActionID, &b.Result)
	if err == pgx.ErrNoRows || err == nil && !b.Valid() {
		return b, invalid("program", "阶段程序未注册")
	}
	return b, err
}

func (s *Runtime) runStageBinding(ctx context.Context, tx pgx.Tx, actor, phase int64, h map[string]any, prefix string) (string, error) {
	program := textValue(h[prefix+"_program"])
	b := meta.StageBinding{Key: program, ActionID: intValue(h[prefix+"_action_id"]), Result: textValue(h[prefix+"_result"])}
	if s.StageAction == nil {
		return "", invalid(prefix+"_program", "阶段程序未注册")
	}
	var table string
	var id int64
	if err := tx.QueryRow(ctx, `select r.document_table,r.document_id from au_phaseinstance i join d_workflow_round r on r.id=i.round_id where i.id=$1`, phase).Scan(&table, &id); err != nil {
		return "", err
	}
	// Pre-1039 phases stored the program key alone. Resolve only the registration
	// on the same published document, retaining any pin that the snapshot carries.
	_, hasID := h[prefix+"_action_id"]
	_, hasResult := h[prefix+"_result"]
	if !hasID && !hasResult {
		var err error
		b, err = stageBinding(ctx, tx, runtimeTableID(tx, table), program, false)
		if err != nil {
			return "", err
		}
	}
	if !b.Valid() {
		return "", invalid(prefix+"_program", "阶段程序绑定无效")
	}
	return b.Result, s.StageAction(ctx, tx, actor, table, id, b.ActionID, fmt.Sprintf("%d/%s", phase, prefix))
}
