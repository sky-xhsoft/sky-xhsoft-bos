package app

import (
	"github.com/jackc/pgx/v5"
	"net/http"
	"xh-sky/server/internal/security"
)

type printBinding struct {
	ID        int64  `json:"id"`
	Use       string `json:"use_kind"`
	Family    string `json:"template_kind"`
	Template  int64  `json:"template_id"`
	Relation  int64  `json:"relation_id"`
	Style     int64  `json:"style_ref"`
	Columns   string `json:"column_source"`
	Priority  int64  `json:"priority"`
	Default   bool   `json:"is_default"`
	Active    string `json:"isactive"`
	Inherited bool   `json:"inherited"`
	Global    bool   `json:"-"`
}
type printBindings []printBinding

func (a *App) publishedPrintBindings(r *http.Request, form int64) (printBindings, error) {
	// Include scoped candidates only in the owning tenant's choice set. An
	// inaccessible style remains a required dependency, checked by its loader.
	rows, err := a.db(r.Context()).Query(r.Context(), `select b.id,b.use_kind,b.template_kind,coalesce(b.template_id,0),coalesce(b.relation_id,0),coalesce(b.style_ref,0),b.column_source,b.priority,b.is_default,b.isactive,b.inherited,b.sys_table_id is null
      from xhsky_meta_runtime.sys_form_print_binding b join public.xhsky_user u on u.id=$2
      left join xhsky_meta_runtime.re_report t on b.template_kind='report' and b.template_id=t.id
      left join xhsky_meta_runtime.re_v_cxtab x on b.template_kind='cross' and b.template_id=x.id
      left join xhsky_meta_runtime.sys_refbytable r on r.id=b.relation_id
      cross join lateral (select coalesce(nullif(r.sys_client_id,0),t.sys_client_id,x.sys_client_id,0) as client,
        coalesce(nullif((to_jsonb(r)->>'sys_org_id')::bigint,0),nullif((to_jsonb(t)->>'sys_org_id')::bigint,0),(to_jsonb(x)->>'sys_org_id')::bigint,0) as org) scope
      where (b.sys_table_id=$1 or b.sys_table_id is null) and scope.client in (0,u.sys_client_id) and `+security.ConfigurationReadPredicate("scope.org", "u.sys_client_id", "u.sys_org_id")+`
      order by b.is_default desc,b.priority,b.id`, form, current(r).ID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[printBinding])
}

// Factory rows describe the imported candidates. A maintained list controls
// that use/family; a disabled entry still participates in the decision.
func (bs printBindings) choice(use, family string, template, relation int64) (printBinding, bool) {
	restricted := false
	var fallback printBinding
	for _, b := range bs {
		if b.Use != use || b.Family != family {
			continue
		}
		if b.Global {
			fallback = b
			continue
		}
		if use == "child" && b.Relation != 0 && b.Relation != relation {
			restricted = restricted || b.Template == template
			continue
		}
		if use == "generate" || b.Template == template {
			return b, b.Active == "Y"
		}
		restricted = restricted || !b.Inherited
	}
	fallback.ID = 0
	return fallback, !restricted && fallback.Active == "Y"
}
