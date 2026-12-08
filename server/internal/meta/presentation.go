package meta

import "context"

// Published UI declarations carry no data or authorization. Layout selection
// and field projection are performed for the current user by the caller.
type UIBinding struct {
	Slot      string         `json:"slot"`
	Component string         `json:"component_key"`
	Props     map[string]any `json:"props"`
}

func PublishedUI(ctx context.Context, db Querier, id int64) ([]UIBinding, error) {
	var bindings []UIBinding
	err := db.QueryRow(ctx, `select coalesce(jsonb_agg(to_jsonb(b) order by priority,id),'[]')
 from xhsky_meta_runtime.sys_form_ui_binding b where sys_table_id=$1 and isactive='Y'`, id).Scan(&bindings)
	return bindings, err
}
