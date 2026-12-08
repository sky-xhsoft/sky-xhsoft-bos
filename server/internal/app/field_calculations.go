package app

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

type calculationDraft struct {
	ID         int64           `json:"id"`
	Version    string          `json:"version"`
	Code       string          `json:"code,omitempty"`
	Definition json.RawMessage `json:"definition"`
}

func (a *App) calcRoutes() {
	a.route("GET /api/form-parameters/{table}/{code}", true, a.businessParameter)
	for _, method := range []string{"GET", "PUT", "DELETE"} {
		a.route(method+" /api/fields/{id}/calculation", true, a.calcDraft)
		a.route(method+" /api/forms/{id}/time-rules", true, a.calcDraft)
		a.route(method+" /api/forms/{id}/parameters", true, a.calcDraft)
	}
	a.upcomingRoutes()
}
func (a *App) calcDraft(w http.ResponseWriter, r *http.Request) error {
	id, err := rowID(r.PathValue("id"))
	if err != nil {
		return err
	}
	ctx := meta.WithDraftData(r.Context())
	r = r.WithContext(ctx)
	tx := a.db(ctx).(pgx.Tx)
	actor := current(r).ID
	if err = security.Capability(ctx, tx, security.Subject{UserID: actor}, "metadata.publish"); err != nil {
		return err
	}
	op := "Q"
	if r.Method != "GET" {
		op = "M"
	}
	field := strings.HasSuffix(r.Pattern, "/calculation")
	table, key, code := "public.sys_form_parameter", "sys_table_id", "code"
	event := "form.calculation.draft"
	single := field
	if strings.HasSuffix(r.Pattern, "/time-rules") {
		table, event = "public.sys_time_rule", "form.time_rule.draft"
	}
	if kind, ok := stateDraftTables[r.PathValue("kind")]; ok {
		table = "public." + kind
		single = kind == "sys_state_model" || kind == "sys_workflow_binding"
		if single {
			code = "''"
		}
		event = "form.state.draft"
	} else if r.PathValue("kind") != "" {
		return fail(404, "未知状态配置")
	}
	formID := id
	if field {
		table, key, code = "public.sys_field_calc", "sys_column_id", "''"
		if err = a.authorizeRecord(r, "sys_column", op, id); err != nil {
			return err
		}
		if err = tx.QueryRow(ctx, "select sys_table_id from public.sys_column where id=$1", id).Scan(&formID); err != nil {
			return err
		}
	}
	if err = a.authorizeRecord(r, "sys_table", op, formID); err != nil {
		return err
	}
	// A stored value has one definition even when several logical forms edit it.
	// Both the logical entry and its backing definition require authorization.
	var real int64
	if err = tx.QueryRow(ctx, "select coalesce(realtable_id,0) from public.sys_table where id=$1", formID).Scan(&real); err != nil {
		return err
	}
	if real != 0 && real != formID {
		if err = a.authorizeRecord(r, "sys_table", op, real); err != nil {
			return err
		}
		if field {
			err = tx.QueryRow(ctx, `select b.id from public.sys_column b join public.sys_column c
				on lower(b.dbname)=lower(c.dbname) where c.id=$1 and b.sys_table_id=$2 and b.isactive='Y'`, id, real).Scan(&id)
			if err == pgx.ErrNoRows {
				return fail(422, "逻辑字段没有对应的存储字段")
			}
			if err != nil {
				return err
			}
			if err = a.authorizeRecord(r, "sys_column", op, id); err != nil {
				return err
			}
		} else if table != "public.sys_time_rule" {
			id = real
		}
		if table != "public.sys_time_rule" {
			formID = real
		}
	}
	if r.Method == "GET" {
		if table == "public.sys_time_rule" && r.URL.Query().Get("view") == "receipts" {
			return a.timeReceipts(w, r, id)
		}
		rows, err := tx.Query(ctx, "select id,xmin::text,"+code+",definition from "+table+" where "+key+"=$1 order by id", id)
		if err != nil {
			return err
		}
		drafts, err := pgx.CollectRows(rows, pgx.RowToStructByPos[calculationDraft])
		if err != nil {
			return err
		}
		write(w, 200, drafts)
		return nil
	}
	var d calculationDraft
	if err = decode(w, r, &d); err != nil {
		return err
	}
	if d.ID < 0 || (d.ID == 0) != (d.Version == "") {
		return fail(422, "草稿版本无效")
	}
	filter := " where " + key + "=$1 and id=$2 and xmin::text=$3"
	if r.Method == "DELETE" {
		if d.ID == 0 {
			return fail(422, "请选择草稿")
		}
		tag, e := tx.Exec(ctx, "delete from "+table+filter, id, d.ID, d.Version)
		if e != nil {
			return e
		}
		if tag.RowsAffected() != 1 {
			return fail(409, "草稿已更改，请刷新")
		}
	} else {
		var obj map[string]json.RawMessage
		if json.Unmarshal(d.Definition, &obj) != nil || obj == nil || !single && d.Code == "" {
			return fail(422, "请填写配置内容与参数编码")
		}
		if d.ID == 0 {
			cols, values := key+",definition", "$1,$2"
			args := []any{id, d.Definition}
			if !single {
				cols += ",code"
				values += ",$3"
				args = append(args, d.Code)
			}
			err = tx.QueryRow(ctx, "insert into "+table+"("+cols+") values("+values+") returning id", args...).Scan(&d.ID)
			if err != nil {
				return err
			}
		} else {
			set := "definition=$4"
			args := []any{id, d.ID, d.Version, d.Definition}
			if !single {
				set += ",code=$5"
				args = append(args, d.Code)
			}
			tag, e := tx.Exec(ctx, "update "+table+" set "+set+filter, args...)
			if e != nil {
				return e
			}
			if tag.RowsAffected() != 1 {
				return fail(409, "草稿已更改，请刷新")
			}
		}
	}
	if err = security.AuditEvent(ctx, tx, actor, event, formID, map[string]any{"entry": key, "scope": id, "draft": d.ID, "method": r.Method}); err != nil {
		return err
	}
	w.Header().Set("X-XHSKY-Metadata-Draft", "true")
	write(w, 200, map[string]any{"id": d.ID})
	return nil
}
