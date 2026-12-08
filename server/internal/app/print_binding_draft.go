package app

import (
	"encoding/json"
	"net/http"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/published"
	"xh-sky/server/internal/security"
)

var printFamilyTables = map[string]string{"cross": "re_v_cxtab", "report": "re_report", "grid": "re_print_template"}

func (a *App) formPrintBindings(w http.ResponseWriter, r *http.Request) error {
	id, err := rowID(r.PathValue("id"))
	if err != nil {
		return err
	}
	ctx := meta.WithDraftData(r.Context())
	r = r.WithContext(ctx)
	tx := a.db(ctx).(pgx.Tx)
	if err = security.Capability(ctx, tx, security.Subject{UserID: current(r).ID}, "metadata.publish"); err != nil {
		return err
	}
	op := "Q"
	if r.Method != http.MethodGet {
		op = "M"
	}
	if err = a.authorizeRecord(r, "sys_table", op, id); err != nil {
		return err
	}
	if r.Method == http.MethodGet {
		var rows []json.RawMessage
		var nav json.RawMessage
		err = tx.QueryRow(ctx, `select array(select (to_jsonb(b)-'sys_table_id')||jsonb_build_object('version',xmin::text) from public.sys_form_print_binding b
        where sys_table_id=$1 order by use_kind,priority,id), (select (to_jsonb(n)-array['id','report_form_id','catalog_id','category_form_id','source_key','template_use'])||jsonb_build_object('version',xmin::text)
        from public.sys_report_navigation n where report_form_id=$1)`, id).Scan(&rows, &nav)
		if err != nil {
			return err
		}
		visible := []json.RawMessage{}
		for _, row := range rows {
			var b printBinding
			if err = json.Unmarshal(row, &b); err != nil {
				return err
			}
			if err = a.checkPrintReferences(r, b); err != nil {
				if managedDenied(err) {
					continue
				}
				return err
			}
			visible = append(visible, row)
		}
		fields := map[string]Field{}
		choices, err := tx.Query(ctx, `select id,lower(name),description from xhsky_meta_runtime.sys_table
        where lower(name)=any($1) and isactive='Y'`, []string{"re_v_cxtab", "re_report", "re_print_template", "sys_refbytable", "sys_subsystem", "sys_directory"})
		if err != nil {
			return err
		}
		for choices.Next() {
			var f Field
			if err = choices.Scan(&f.Reference, &f.ReferenceName, &f.Label); err != nil {
				choices.Close()
				return err
			}
			f.Key = f.ReferenceName
			f.Type = "number"
			f.Modifiable = true
			fields[f.Key] = f
		}
		choices.Close()
		if err = choices.Err(); err != nil {
			return err
		}
		for key, f := range fields {
			if err = a.authorizeRecord(r, "sys_table", "Q", f.Reference); err == nil {
				err = a.allow(r, key, "Q")
			}
			if managedDenied(err) {
				delete(fields, key)
			} else if err != nil {
				return err
			}
		}
		if len(nav) > 0 {
			var n navigationDraft
			if err = json.Unmarshal(nav, &n); err != nil {
				return err
			}
			if err = a.readNavigationTargets(r, n); managedDenied(err) {
				nav = nil
			} else if err != nil {
				return err
			}
		}
		write(w, 200, map[string]any{"bindings": visible, "navigation": nav, "references": fields})
		return nil
	}
	if r.Method == http.MethodPatch {
		return a.saveReportNavigation(w, r, tx, id)
	}
	var draft struct {
		printBinding
		Version string `json:"version"`
	}
	if err = decode(w, r, &draft); err != nil {
		return err
	}
	b := draft.printBinding
	if printFamilyTables[b.Family] == "" || (b.Active != "Y" && b.Active != "N") || b.Priority < 0 || b.Template < 0 || b.Style < 0 || b.Relation < 0 ||
		(b.Columns != "published" && b.Columns != "template") {
		return fail(422, "打印绑定参数无效")
	}
	if err = a.checkPrintReferences(r, b); err != nil {
		return err
	}
	// Lock this host across editors, including first insert and default changes.
	var host int64
	if err = tx.QueryRow(ctx, "select id from public.sys_table where id=$1 for update", id).Scan(&host); err != nil {
		return err
	}
	args := []any{id, b.Use, b.Family, b.Template, b.Relation, b.Style, b.Columns, b.Priority, b.Default, b.Active}
	if b.ID != 0 {
		// An invisible existing row must not be overwritten by guessing its ID.
		var old printBinding
		var raw []byte
		if err = tx.QueryRow(ctx, "select to_jsonb(b) from public.sys_form_print_binding b where id=$1 and sys_table_id=$2 and xmin::text=$3", b.ID, id, draft.Version).Scan(&raw); err == pgx.ErrNoRows {
			return fail(409, "绑定已变更，请刷新")
		} else if err != nil {
			return err
		}
		if err = json.Unmarshal(raw, &old); err != nil {
			return err
		}
		if err = a.checkPrintReferences(r, old); err != nil {
			return err
		}
	}
	if b.Default && b.Active == "Y" {
		// Require an explicit edit to replace another default, including a
		// default owned by another scope. Never mutate a hidden binding.
		var conflict bool
		err = tx.QueryRow(ctx, `select exists(select from public.sys_form_print_binding where sys_table_id=$1 and use_kind=$2 and coalesce(relation_id,0)=$3 and is_default and isactive='Y' and id<>$4)`, id, b.Use, b.Relation, b.ID).Scan(&conflict)
		if err != nil {
			return err
		}
		if conflict {
			return fail(422, "请先取消同用途的原默认模板")
		}
	}
	if b.ID == 0 {
		err = tx.QueryRow(ctx, `insert into public.sys_form_print_binding(sys_table_id,use_kind,template_kind,template_id,relation_id,style_ref,column_source,priority,is_default,isactive)
        values($1,$2,$3,nullif($4::bigint,0),nullif($5::bigint,0),nullif($6::bigint,0),$7,$8,$9,$10) on conflict do nothing returning id`, args...).Scan(&b.ID)
	} else {
		err = tx.QueryRow(ctx, `update public.sys_form_print_binding set use_kind=$2,template_kind=$3,template_id=nullif($4::bigint,0),relation_id=nullif($5::bigint,0),style_ref=nullif($6::bigint,0),
        column_source=$7,priority=$8,is_default=$9,isactive=$10,inherited=false where sys_table_id=$1 and id=$11 and xmin::text=$12 returning id`, append(args, b.ID, draft.Version)...).Scan(&b.ID)
	}
	if err == pgx.ErrNoRows {
		return fail(409, "绑定已存在或已变更，请刷新")
	}
	if err != nil {
		return err
	}
	if err = published.CheckPrintBindingDraft(ctx, tx, id); err != nil {
		return err
	}
	return a.bindingSaved(w, r, "form.print.draft", b.ID)
}

func (a *App) checkPrintReferences(r *http.Request, b printBinding) error {
	for _, ref := range []struct {
		table string
		id    int64
	}{{printFamilyTables[b.Family], b.Template}, {printFamilyTables[b.Family], b.Style}, {"sys_refbytable", b.Relation}} {
		if ref.id != 0 {
			if err := a.authorizeRecord(r, ref.table, "Q", ref.id); err != nil {
				return err
			}
		}
	}
	return nil
}

type navigationDraft struct {
	ID           int64  `json:"subsystem_id"`
	CategoryMode string `json:"category_mode"`
	Directory    int64  `json:"directory_id"`
	Sort         string `json:"sort_key"`
	Label        string `json:"label_key"`
	Category     string `json:"category_label"`
	Active       string `json:"isactive"`
	Version      string `json:"version"`
}

func (a *App) saveReportNavigation(w http.ResponseWriter, r *http.Request, tx pgx.Tx, host int64) error {
	var n navigationDraft
	if err := decode(w, r, &n); err != nil {
		return err
	}
	if (n.CategoryMode != "template" && n.CategoryMode != "directory") || (n.Sort != "id" && n.Sort != "name" && n.Sort != "orderno") || (n.Label != "name" && n.Label != "description") ||
		!meta.UIPlainText(n.Category, 120) || (n.Active != "Y" && n.Active != "N") {
		return fail(422, "报表排序、显示字段或启用状态无效")
	}
	if err := a.readNavigationTargets(r, n); err != nil {
		return err
	}
	var catalog int64
	err := tx.QueryRow(r.Context(), "select catalog_id from public.sys_report_navigation where report_form_id=$1 and xmin::text=$2 for update", host, n.Version).Scan(&catalog)
	if err == pgx.ErrNoRows {
		return fail(409, "导航绑定已变更，请刷新")
	}
	if err != nil {
		return err
	}
	if err = a.authorizeRecord(r, "sys_directory", "M", catalog); err != nil {
		return err
	}
	var ok bool
	err = tx.QueryRow(r.Context(), `select exists(select from public.sys_subsystem s, public.sys_directory d join public.sys_tablecategory c on c.id=d.sys_tablecategory_id join public.sys_subsystem dm on dm.id=c.sys_subsystem_id where s.id=$1 and d.id=$2
        and coalesce((to_jsonb(s)->>'sys_client_id')::bigint,0)=0 and coalesce((to_jsonb(d)->>'sys_client_id')::bigint,0)=0
        and coalesce((to_jsonb(s)->>'sys_org_id')::bigint,0)=0 and coalesce((to_jsonb(d)->>'sys_org_id')::bigint,0)=0
        and coalesce((to_jsonb(c)->>'sys_client_id')::bigint,0)=0 and coalesce((to_jsonb(dm)->>'sys_client_id')::bigint,0)=0
        and coalesce((to_jsonb(c)->>'sys_org_id')::bigint,0)=0 and coalesce((to_jsonb(dm)->>'sys_org_id')::bigint,0)=0
        and ($3='N' or (s.isactive='Y' and d.isactive='Y' and c.isactive='Y' and dm.isactive='Y')))`, n.ID, n.Directory, n.Active).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return fail(422, "需要已启用的系统子系统和目录")
	}
	_, err = tx.Exec(r.Context(), `update public.sys_report_navigation set subsystem_id=$2,category_mode=$8,directory_id=$3,sort_key=$4,label_key=$5,category_label=$6,isactive=$7 where report_form_id=$1`, host, n.ID, n.Directory, n.Sort, n.Label, n.Category, n.Active, n.CategoryMode)
	if err != nil {
		return err
	}
	return a.bindingSaved(w, r, "report.navigation.draft", n.ID)
}

func (a *App) readNavigationTargets(r *http.Request, n navigationDraft) error {
	for _, ref := range []struct {
		table string
		id    int64
	}{{"sys_subsystem", n.ID}, {"sys_directory", n.Directory}} {
		if err := a.authorizeRecord(r, ref.table, "Q", ref.id); err != nil {
			return err
		}
	}
	return nil
}
