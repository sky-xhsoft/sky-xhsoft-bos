package app

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
)

// The legacy object page checks required inputs even when unchanged. The row has
// already been authorized and locked by checkMutation; no other value rule runs here.
func (a *App) checkRetainedRequired(r *http.Request, tx pgx.Tx, m *Model, id int64, vals map[string]any) error {
	var record map[string]any
	for _, f := range m.Fields {
		if _, provided := vals[f.Key]; provided || !f.Required || !f.Physical || !f.Modifiable ||
			!bit(f.Mask, 2) || !bit(f.Mask, 3) || f.DisplayType == "check" ||
			f.Obtain == "trigger" || f.Obtain == "operate" || f.Obtain == "sysdate" || f.Obtain == "pk" {
			continue
		}
		if record == nil {
			var raw []byte
			if err := tx.QueryRow(r.Context(), "select row_to_json(t) from "+meta.Quote(m.Name)+" t where id=$1", id).Scan(&raw); err != nil {
				return err
			}
			if err := json.Unmarshal(raw, &record); err != nil {
				return err
			}
		}
		value := record[f.Key]
		empty := value == nil || (f.Type == "text" && strings.TrimSpace(str(value)) == "")
		if f.Multiple && f.Reference > 0 {
			var linked bool
			if err := tx.QueryRow(r.Context(), `select exists(select 1 from w_reference_link
 where column_id=$1 and owner_id=$2)`, f.ID, id).Scan(&linked); err != nil {
				return err
			}
			empty = !linked && number(value) <= 0
		}
		if empty {
			return fail(422, f.Label+"为必填项")
		}
	}
	return nil
}
