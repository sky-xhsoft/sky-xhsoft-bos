package catalog

import (
	"context"
	"encoding/json"
	"strconv"

	"xh-sky/server/internal/security"
)

// ChangesFieldGrade runs after validation and before the write in its policy
// transaction. Structural property edits must not invalidate live permissions.
func ChangesFieldGrade(ctx context.Context, db security.DB, table string, id int64, values map[string]any) (bool, error) {
	if table != "sys_column" && table != "ad_v_column" {
		return false, nil
	}
	raw, present := values["props"]
	if !present {
		return false, nil
	}
	var props map[string]any
	if value(raw) != "" {
		if err := json.Unmarshal([]byte(value(raw)), &props); err != nil {
			return false, security.Invalid("字段属性 JSON 无效")
		}
	}
	next := 0
	if grade, ok := props["sgrade"]; ok {
		var err error
		next, err = strconv.Atoi(value(grade))
		if err != nil || next < 0 || next > 999 {
			return false, security.Invalid("字段级别无效")
		}
	}
	old := 0
	if id != 0 {
		if err := db.QueryRow(ctx, `select coalesce(nullif(props,'')::jsonb->>'sgrade','0')::int from sys_column where id=$1`, id).Scan(&old); err != nil {
			return false, err
		}
	}
	return old != next, nil
}
