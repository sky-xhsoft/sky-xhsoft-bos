package app

import (
	"github.com/jackc/pgx/v5"
	"net/http"
	"strings"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

// Validate the real model as well as the logical subset. This supplies omitted
// server/default fields, but never lets a logical default override a protected field.
func (a *App) realMutation(r *http.Request, tx pgx.Tx, m *Model, id int64, vals map[string]any,
	parent *Field, pid int64, preserveEmpty bool) (map[string]any, error) {
	real := genericLogicalTarget(m.RealTable)
	if real == "" {
		return vals, nil
	} // existing specialized views keep their domain adapter
	rm, err := a.model(r.Context(), real)
	if err != nil {
		return nil, err
	}
	allFields := append([]Field{}, rm.Fields...)
	if err = a.secureModel(r, rm); err != nil {
		return nil, err
	}
	// Hidden real fields still impose required/default/reference constraints. They
	// remain non-input fields and are never added to the logical response model.
	for _, f := range allFields {
		if rm.field(f.Key) == nil {
			f.Mask, f.Modifiable, f.Expr = "0000000000", false, ""
			rm.Fields = append(rm.Fields, f)
		}
	}
	body := map[string]any{}
	protected := map[string]any{}
	scene := 1
	if id != 0 {
		scene = 3
	}
	for key, value := range vals {
		f := rm.field(key)
		if f == nil {
			return nil, fail(403, "实际数据库表字段不可写："+key)
		}
		owned := key == "sys_client_id" || (key == "sys_org_id" && !meta.IsOrganizationConfiguration(real)) || f.Obtain == "operate" ||
			f.Obtain == "sysdate" || f.Obtain == "sheetNo"
		if owned {
			continue
		}
		if bit(f.Mask, scene) && (id == 0 || f.Modifiable) && strings.Contains("|byPage|select|object|password|", "|"+f.Obtain+"|") {
			body[key] = value
		} else {
			protected[key] = value
		}
	}
	rr := r.Clone(r.Context())
	rr.SetPathValue("table", real)
	var rp *Field
	if parent != nil {
		rp = rm.field(parent.Key)
	}
	result, err := a.prepareMutation(rr, tx, rm, id, body, rp, pid, preserveEmpty)
	if err != nil {
		return nil, err
	}
	for key, value := range protected {
		if str(value) != str(result[key]) {
			return nil, fail(422, "逻辑表默认值不能覆盖真实表受保护字段："+key)
		}
	}
	return result, nil
}

func (a *App) validatePublishedMapping(r *http.Request, id int64) error {
	var name string
	if err := a.db(r.Context()).QueryRow(r.Context(), "select lower(name) from sys_table where id=$1", id).Scan(&name); err != nil {
		return err
	}
	registry, err := meta.TransactionRegistry(r.Context(), a.db(r.Context()))
	if err != nil {
		return err
	}
	if !registry.HasTable(name) {
		return nil
	}
	var real string
	if err := a.db(r.Context()).QueryRow(r.Context(), `select coalesce(lower(r.name),'') from public.sys_table t
 left join public.sys_table r on r.id=t.realtable_id where t.id=$1`, id).Scan(&real); err != nil {
		return err
	}
	if real != registry.RealTable(name) {
		return security.Invalid("实际数据库表映射与已发布定义不一致，请通过受控迁移发布")
	}
	return nil
}
