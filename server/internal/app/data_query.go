package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/system"
)

// controlledScreen answers a first-screen request for a virtual source form
// (sys_table.source_key) with its published model only. The client registers
// the adapter by model.source_key and reads through it, whichever entry point
// (menu, link, home widget) opened the form.
func (a *App) controlledScreen(w http.ResponseWriter, r *http.Request) (bool, error) {
	if r.URL.Query().Get("screen") != "1" || meta.FavoriteSource(r.PathValue("table")) == "" {
		return false, nil
	}
	m, e := a.loadViewForm(r)
	if e != nil {
		return true, e
	}
	if e = a.presentModel(r, m); e != nil {
		return true, e
	}
	write(w, 200, map[string]any{"model": m, "controlled": true})
	return true, nil
}

func (a *App) list(w http.ResponseWriter, r *http.Request) error {
	r, e := a.screenSnapshot(r)
	if e != nil {
		return e
	}
	if done, e := a.controlledScreen(w, r); done {
		return e
	}
	m, e := a.load(r, "Q")
	if e != nil {
		return e
	}
	screen := r.URL.Query().Get("screen") == "1"
	var initial *listScreenQuery
	if screen {
		if e = a.presentModel(r, m); e != nil {
			return e
		}
		r, initial, e = initialListRequest(r, m)
		if e != nil {
			return e
		}
		if r.URL.Query().Get("custom_page") == "1" && m.Page != "" {
			write(w, 200, map[string]any{"model": m, "query": initial, "rows": []any{}, "total": 0})
			return nil
		}
	}
	tree, e := treeRequested(r, m)
	if e != nil {
		return e
	}
	query, e := a.prepareListQuery(r, m)
	if e != nil {
		return e
	}
	where, args, order, page, size := query.where, query.args, query.order, query.page, query.size
	// AjaxController: a big table (SYS_TABLE.ISBIG) is not queried without a filter; a child
	// list (fixed columns) always has one.
	if big, err := a.bigTableWithoutFilter(r, m); err != nil {
		return err
	} else if big {
		out := map[string]any{"rows": []any{}, "total": 0, "page": 1, "page_size": size, "start": 0, "message": bigTableMessage}
		if screen {
			out["model"], out["query"] = m, initial
		}
		write(w, 200, out)
		return nil
	}
	// Automatic totals use the identical authorized query, without a second count/page/decorate.
	// Keep subtotal=1 for older clients that request rows and totals together.
	if r.URL.Query().Get("subtotal") == "only" {
		totals, err := a.fullRangeSubtotal(r, m, where, query.args)
		if err != nil {
			return err
		}
		write(w, 200, map[string]any{"subtotal": totals})
		return nil
	}
	writable := "FALSE"
	if strings.Contains(m.Mask, "M") {
		var more []any
		writable, more, e = a.scope(r, m.Name, "M", len(args))
		if e != nil {
			return e
		}
		args = append(args, more...)
	}
	scene := 4
	if r.URL.Query().Get("parent_table") != "" {
		scene = 5
	}
	projection := project(m) + ",(" + writable + ") AS _writable" + lifecycleProjection(m)
	if k := m.WorkflowRoles["version"]; k != "" {
		projection += "," + meta.Quote(k) + " AS _version"
	} else if f := m.field("version"); f != nil && f.Physical && f.Expr != "" {
		projection += "," + f.Expr + " AS _version"
	}
	var count int64
	countSQL := "select count(*) from (select " + projection + " from " + meta.DataRelation(r.Context(), m.Name) +
		" where " + where + " order by " + order + ") count_q"
	if e = a.db(r.Context()).QueryRow(r.Context(), countSQL, args...).Scan(&count); e != nil {
		return e
	}
	if tree {
		if count > treeRowLimit {
			return treeLimitError()
		}
		page, size, query.start = 1, treeRowLimit+1, 0
	}
	offset := (page - 1) * size
	if query.start != -2 {
		// Original end button: start = total - range (not page aligned); never past the data.
		offset = query.start
		if offset == -1 || offset >= int(count) {
			offset = int(count) - size
		}
		if offset < 0 {
			offset = 0
		}
		page = offset/size + 1
	}
	// Copy receipts affect ordering only within the authorized, filtered result.
	if raw := r.URL.Query()["first_id"]; len(raw) > 0 {
		if len(raw) > 20 {
			return fail(400, "最多置顶20条复制记录")
		}
		ids := make([]int64, 0, len(raw))
		for _, value := range raw {
			id, err := rowID(value)
			if err != nil {
				return err
			}
			ids = append(ids, id)
		}
		args = append(args, ids)
		order = fmt.Sprintf("array_position($%d::bigint[],id::bigint) ASC NULLS LAST, ", len(args)) + order
	}
	args = append(args, size, offset)
	sql := "(select " + projection +
		" from " + meta.DataRelation(r.Context(), m.Name) + " where " + where +
		" order by " + order + " limit " +
		fmt.Sprintf("$%d offset $%d", len(args)-1, len(args)) + ") q"
	if query.referencePicker {
		sql = "(select q.*, " + safeReferenceLabel(m) + " as _reference_label from " + sql + ") q"
	}
	sql = "select row_to_json(q) from " + sql
	rows, e := a.db(r.Context()).Query(r.Context(), sql, args...)
	if e != nil {
		return e
	}
	defer rows.Close()
	data := []map[string]any{}
	for rows.Next() {
		var b []byte
		if e = rows.Scan(&b); e != nil {
			return e
		}
		row := map[string]any{}
		if e = json.Unmarshal(b, &row); e != nil {
			return e
		}
		if locks := recordLocks(m, row); locks["M"] != nil {
			row["_writable"] = false
		}
		projectRow(m, row, scene)
		data = append(data, row)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	if tree && len(data) > treeRowLimit {
		return treeLimitError()
	}
	if e = a.decorate(r, m, data); e != nil {
		return e
	}
	out := map[string]any{"rows": data, "total": count, "page": page, "page_size": size, "start": offset}
	if tree {
		out["page_size"], out["tree"] = treeRowLimit, true
	}
	// QueryResultImpl.prepareFullRangeSubTotal: SUMMETHOD=sum fields over the whole query.
	if r.URL.Query().Get("subtotal") == "1" {
		totals, err := a.fullRangeSubtotal(r, m, where, query.args)
		if err != nil {
			return err
		}
		out["subtotal"] = totals
	}
	if r.URL.Query().Get("subtotal") == "optional" {
		totals, err := a.isolatedSubtotal(r, m, where, query.args)
		if err == nil {
			out["subtotal"] = totals
		} else {
			out["subtotal_unavailable"] = true
		}
	}
	if screen {
		out["model"], out["query"] = m, initial
	}
	write(w, 200, out)
	return nil
}

func (a *App) get(w http.ResponseWriter, r *http.Request) error {
	r, e := a.screenSnapshot(r)
	if e != nil {
		return e
	}
	if done, e := a.controlledScreen(w, r); done {
		return e
	}
	m, e := a.load(r, "Q")
	if e != nil {
		return e
	}
	id, e := rowID(r.PathValue("id"))
	if e != nil {
		return e
	}
	var b []byte
	scope, args, e := a.scope(r, m.Name, "Q", len(m.Args)+1)
	if e != nil {
		return e
	}
	args = append(append(append([]any{}, m.Args...), id), args...)
	parent, pid, e := a.parent(r, m)
	if e != nil {
		return e
	}
	if parent != nil {
		args = append(args, pid)
		scope += " AND " + parent.Expr + fmt.Sprintf("=$%d", len(args))
	}
	projection := project(m)
	source := meta.DataRelation(r.Context(), m.Name)
	projection += lifecycleProjection(m)
	if k := m.WorkflowRoles["version"]; k != "" {
		projection += "," + meta.Quote(k) + " AS _version"
	}
	e = a.db(r.Context()).QueryRow(r.Context(), "select row_to_json(q) from (select "+projection+" from "+source+
		fmt.Sprintf(" where id=$%d AND ", len(m.Args)+1)+scope+") q", args...).Scan(&b)
	if e == pgx.ErrNoRows {
		return fail(404, "记录不存在")
	}
	if e != nil {
		return e
	}
	row := map[string]any{}
	if e = json.Unmarshal(b, &row); e != nil {
		return e
	}
	projectRow(m, row, 6)
	if e = a.decorate(r, m, []map[string]any{row}); e != nil {
		return e
	}
	permissions := map[string]bool{}
	for _, action := range []string{"M", "D", "V"} {
		d, e := a.decision(r, m.Name, action, &id)
		if e != nil {
			return e
		}
		permissions[action] = d.Allowed
	}
	for key := range recordLocks(m, row) {
		if key == "M" || key == "D" {
			permissions[key] = false
		}
	}
	row["_permissions"] = permissions
	if r.URL.Query().Get("screen") == "1" {
		if e = a.presentModel(r, m); e != nil {
			return e
		}
		out := map[string]any{"model": m, "record": row}
		if parent != nil {
			out["parent_key"] = parent.Key
		}
		write(w, 200, out)
	} else {
		write(w, 200, row)
	}
	return nil
}

func lifecycleProjection(m *Model) string {
	if m.SubmitCapability == "workflow.template.submit" {
		return `,(select jsonb_strip_nulls(jsonb_build_object('M',xhsky_state.workflow_lock('au_process_tpl','{"status":"status","round_no":"round_no","execution_id":"execution_id"}',to_jsonb(t),'M'),'D','快速工作流定义不允许删除')) from public.au_process_tpl t where t.id=au_process_tpl.id) AS _state_locks`
	}
	if m.SubmitCapability == "notice.submit" {
		return ",status AS _notice_status"
	}
	if m.lockStorage == "" {
		return ""
	}
	doc := "to_jsonb(" + meta.Quote(m.Name) + ")"
	if m.lockStorage != m.Name {
		doc = "(select to_jsonb(base) from public." + meta.Quote(m.lockStorage) + " base where base.id=" + meta.Quote(m.Name) + ".id)"
	}
	return ",xhsky_state.record_locks('" + m.lockStorage + "'," + doc + ") AS _state_locks"
}

func recordLocks(m *Model, row map[string]any) map[string]any {
	locks, _ := row["_state_locks"].(map[string]any)
	if status, found := row["_notice_status"]; found {
		locks = map[string]any{}
		for _, op := range []string{"M", "D"} {
			if reason := system.RecordStatusLock(m.Name, status, op); reason != "" {
				locks[op] = reason
			}
		}
		row["_state_locks"] = locks
		delete(row, "_notice_status")
	}
	for key := range locks {
		if field, ok := strings.CutPrefix(key, "field."); ok && m.field(field) == nil {
			delete(locks, key)
		}
		if strings.HasPrefix(key, "child.") {
			visible := false
			for _, tab := range m.Tabs {
				if strings.HasPrefix(key, "child."+tab.Table+"."+tab.ForeignKey+".") {
					visible = true
					break
				}
			}
			if !visible {
				delete(locks, key)
			}
		}
	}
	return locks
}
