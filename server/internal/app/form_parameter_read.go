package app

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/security"
)

// businessParameter returns the published value of a form parameter to a user
// with query permission on the form. Only parameters whose definition sets
// business_readable are exposed; tenant parameters resolve with the caller's
// own tenant and organization, never with a tenant chosen by the request.
func (a *App) businessParameter(w http.ResponseWriter, r *http.Request) error {
	table, code := strings.ToLower(r.PathValue("table")), r.PathValue("code")
	if err := a.allow(r, table, "Q"); err != nil {
		return err
	}
	typ, value, err := a.formParameterValue(r, table, code)
	if err != nil {
		return err
	}
	write(w, 200, map[string]any{"code": code, "type": typ, "value": value})
	return nil
}

// formParameterValue is a business-readable form parameter's effective value
// for the caller. The caller checks Q.
func (a *App) formParameterValue(r *http.Request, table, code string) (string, string, error) {
	ctx := r.Context()
	db := a.db(ctx)
	var form int64
	var raw []byte
	// A logical form stores its parameters on the backing form (see calcDraft).
	err := db.QueryRow(ctx, `select p.sys_table_id,p.definition from xhsky_meta_runtime.sys_table t
		join xhsky_meta_runtime.sys_form_parameter p on p.sys_table_id=case when coalesce(t.realtable_id,0)=0 then t.id else t.realtable_id end
		where lower(t.name)=$1 and p.code=$2`, table, code).Scan(&form, &raw)
	if err == pgx.ErrNoRows {
		return "", "", fail(404, "参数不存在或不可读取")
	}
	if err != nil {
		return "", "", err
	}
	var def struct {
		Type            string `json:"type"`
		Value           string `json:"value"`
		TenantParameter string `json:"tenant_parameter"`
		Readable        bool   `json:"business_readable"`
	}
	if err = json.Unmarshal(raw, &def); err != nil {
		return "", "", err
	}
	if !def.Readable {
		return "", "", fail(404, "参数不存在或不可读取")
	}
	value := def.Value
	if def.TenantParameter != "" {
		subject, err := security.LoadSubject(ctx, db, current(r).ID)
		if err != nil {
			return "", "", err
		}
		var org *int64
		if subject.OrgID != 0 {
			org = &subject.OrgID
		}
		if err = db.QueryRow(ctx, "select xhsky_calc.parameter_value($1,$2,$3,$4)", form, code, subject.ClientID, org).Scan(&value); err != nil {
			return "", "", fail(422, "参数未配置或不可用")
		}
	}
	return def.Type, value, nil
}
