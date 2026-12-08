package app

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"
)

func multipleOptions(f Field) bool {
	return f.Multiple || f.DisplayType == "checkbox-group" || f.DisplayType == "multiselect"
}

// Normalize using the published option order, never the order of user clicks.
func normalizeOptions(ctx context.Context, tx pgx.Tx, f Field, value any) (string, error) {
	selected := map[string]bool{}
	for _, key := range strings.Split(str(value), ",") {
		if key == "" {
			return "", fail(422, f.Label+"不是有效选项")
		}
		selected[key] = true
	}
	rows, err := tx.Query(ctx, `select value from xhsky_meta_runtime.sys_limitvalue
 where sys_limitvalue_group_id=$1 and isactive='Y' order by orderno nulls last,id`, f.OptionGroup)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	values := []string{}
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return "", err
		}
		if selected[key] {
			values = append(values, key)
			delete(selected, key)
		}
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	if len(selected) > 0 {
		return "", fail(422, f.Label+"不是有效选项")
	}
	return strings.Join(values, ","), nil
}
