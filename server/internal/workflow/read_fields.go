package workflow

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/security"
)

// Task detail grants access to related history, but never bypasses B field grade
// or the object-view MASK of the published comments and opinion fields.
func historyFields(ctx context.Context, tx pgx.Tx, actor int64, phases, comments []map[string]any) error {
	subject, err := security.LoadSubject(ctx, tx, actor)
	if err != nil {
		return err
	}
	service := security.Service{DB: tx}
	opinions, err := objectHistoryFields(ctx, service, subject, "au_pi_user")
	if err != nil {
		return err
	}
	notes, err := objectHistoryFields(ctx, service, subject, "au_comments")
	if err != nil {
		return err
	}
	people, err := service.Fields(ctx, subject, "sys_users")
	if err != nil {
		return err
	}
	phaseFields, err := service.Fields(ctx, subject, "au_phase")
	if err != nil {
		return err
	}
	filter := func(row map[string]any, caps map[string]security.FieldCapability) {
		for key := range row {
			if key == "id" || key == "events" {
				continue
			}
			if strings.HasSuffix(key, "Name") {
				if !people["truename"].Visible {
					delete(row, key)
				}
				continue
			}
			if !caps[key].Visible {
				delete(row, key)
			}
		}
	}
	for _, phase := range phases {
		if !phaseFields["name"].Visible {
			delete(phase, "name")
		}
		if slots, ok := phase["slots"].([]any); ok {
			for _, value := range slots {
				if slot, ok := value.(map[string]any); ok {
					filter(slot, opinions)
				}
			}
		}
		if !opinions["comments"].Visible {
			delete(phase, "lastComments")
		}
	}
	for _, comment := range comments {
		filter(comment, notes)
	}
	return nil
}

func objectHistoryFields(ctx context.Context, service security.Service, subject security.Subject, table string) (map[string]security.FieldCapability, error) {
	caps, err := service.Fields(ctx, subject, table)
	if err != nil {
		return nil, err
	}
	rows, err := service.DB.Query(ctx, `select lower(c.dbname) from xhsky_meta_runtime.sys_column c join xhsky_meta_runtime.sys_table t on t.id=c.sys_table_id
 where lower(t.name)=$1 and substring(c.mask,7,1)<>'1'`, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var key string
		if err = rows.Scan(&key); err != nil {
			return nil, err
		}
		delete(caps, key)
	}
	return caps, rows.Err()
}

func inboxLabels(ctx context.Context, tx pgx.Tx, actor int64, items []map[string]any) error {
	subject, err := security.LoadSubject(ctx, tx, actor)
	if err != nil {
		return err
	}
	service := security.Service{DB: tx}
	process, err := service.Fields(ctx, subject, "au_process")
	if err != nil {
		return err
	}
	phase, err := service.Fields(ctx, subject, "au_phase")
	if err != nil {
		return err
	}
	users, err := service.Fields(ctx, subject, "sys_users")
	if err != nil {
		return err
	}
	for _, item := range items {
		if !process["name"].Visible {
			delete(item, "process")
		}
		if !phase["name"].Visible {
			delete(item, "phase")
		}
		if !users["truename"].Visible {
			if slots, ok := item["slots"].([]any); ok {
				for _, value := range slots {
					if slot, ok := value.(map[string]any); ok {
						delete(slot, "original")
					}
				}
			}
		}
	}
	return nil
}
