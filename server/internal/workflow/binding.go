package workflow

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
)

// Policy transactions (including worker savepoints) carry their committed registry.
func boundRegistry(db meta.Querier) *meta.Registry {
	if tx, ok := db.(interface{ MetadataRegistry() *meta.Registry }); ok {
		return tx.MetadataRegistry()
	}
	return meta.Current()
}

// Only internal constant assignment templates may be passed here.
func writeDocument(ctx context.Context, tx pgx.Tx, table, assignments string, id int64, values ...any) error {
	roles := boundRegistry(tx).WorkflowRoles(table)
	for _, role := range []string{"status", "au_state", "au_pi_id", "round_no", "execution_id", "isactive", "version"} {
		key := role
		if roles[role] != "" {
			key = roles[role]
		}
		assignments = strings.ReplaceAll(assignments, "{"+role+"}", meta.Quote(key))
	}
	if roles != nil {
		if _, err := tx.Exec(ctx, "select set_config('xhsky_state.workflow',$1,true)", fmt.Sprintf("%s/%d", table, id)); err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx, "update public."+meta.Quote(table)+" set "+assignments+" where id=$1", append([]any{id}, values...)...)
	if err == nil && roles != nil {
		_, err = tx.Exec(ctx, "select set_config('xhsky_state.workflow','',true)")
	}
	return err
}

func physicalDocument(doc map[string]any) map[string]any {
	if original, ok := doc["_workflow_original"].(map[string]any); ok {
		return original
	}
	return doc
}
