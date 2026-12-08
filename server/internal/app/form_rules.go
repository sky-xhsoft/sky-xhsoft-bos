package app

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"xh-sky/server/migrations"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/formrules"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

type ruleDraft struct {
	ID      int64          `json:"id"`
	Version string         `json:"version"`
	Source  string         `json:"source"`
	Rule    formrules.Rule `json:"rule"`
}

// Field maintenance is a scoped view of the same drafts as form maintenance.
func (a *App) formRules(w http.ResponseWriter, r *http.Request) error {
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
	formID := id
	field := ""
	if strings.HasPrefix(r.URL.Path, "/api/fields/") {
		if err = a.authorizeRecord(r, "sys_column", op, id); err != nil {
			return err
		}
		if err = tx.QueryRow(ctx, "select sys_table_id,lower(dbname) from public.sys_column where id=$1", id).Scan(&formID, &field); err != nil {
			return err
		}
	}
	if err = a.authorizeRecord(r, "sys_table", op, formID); err != nil {
		return err
	}
	if r.Method == "GET" {
		out := []ruleDraft{}
		for _, src := range []string{formrules.Validation, formrules.Unique} {
			rows, err := tx.Query(ctx, "select id,xmin::text,to_jsonb(d) from public."+meta.Quote(src)+" d where sys_table_id=$1 and ($2='' or error_field=$2) order by code", formID, field)
			if err != nil {
				return err
			}
			drafts, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (ruleDraft, error) {
				d := ruleDraft{Source: src}
				err := row.Scan(&d.ID, &d.Version, &d.Rule)
				return d, err
			})
			if err != nil {
				return err
			}
			out = append(out, drafts...)
		}
		var fields []string
		scope, args, err := a.scope(r, "sys_column", "Q", 1)
		if err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `select coalesce(array_agg(lower(dbname) order by dbname),'{}') from public.sys_column where sys_table_id=$1 and isactive='Y' and dbname~'^[A-Za-z][A-Za-z0-9_]*$' and `+scope, append([]any{formID}, args...)...).Scan(&fields)
		if err != nil {
			return err
		}
		fields = slices.DeleteFunc(fields, migrations.SensitiveColumn)
		write(w, 200, map[string]any{"rules": out, "field": field, "fields": fields})
		return nil
	}
	var input ruleDraft
	if err = decode(w, r, &input); err != nil {
		return err
	}
	if input.Source != formrules.Validation && input.Source != formrules.Unique {
		return fail(422, "未知规则类型")
	}
	if input.ID < 0 || (input.ID == 0) != (input.Version == "") {
		return fail(422, "规则版本无效")
	}
	table := "public." + meta.Quote(input.Source)
	filter := " where sys_table_id=$1 and id=$2 and xmin::text=$3 and ($4='' or error_field=$4)"
	if r.Method == "DELETE" {
		if input.ID <= 0 {
			return fail(422, "请指定要删除的规则")
		}
		tag, err := tx.Exec(ctx, "delete from "+table+filter, formID, input.ID, input.Version, field)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return fail(409, "规则已更改，请重新载入")
		}
	} else {
		rule := input.Rule
		if field != "" && rule.ErrorField != field {
			return fail(422, "字段页规则的错误字段须为当前字段")
		}
		if rule.Code == "" || rule.Message == "" || rule.ErrorField == "" {
			return fail(422, "请填写规则编码、错误字段与文案")
		}
		if input.Source == formrules.Unique && (rule.Assertion != "" || rule.Event != "" || len(rule.Path) > 0 || rule.Options.Min != "" || rule.Options.Max != "" || rule.Options.ExclusiveMin || rule.Options.ExclusiveMax || len(rule.Options.MIME) > 0) {
			return fail(422, "唯一规则包含不适用的参数")
		}
		cols := []string{"code", "fields", "partition_keys", "condition", "error_field", "message"}
		if input.Source == formrules.Validation {
			cols = append(cols, "event", "assertion", "reference_path", "options")
		}
		if rule.Fields == nil {
			rule.Fields = []string{}
		}
		if rule.Partition == nil {
			rule.Partition = []string{}
		}
		if rule.Condition == nil {
			rule.Condition = []formrules.Condition{}
		}
		if rule.Path == nil {
			rule.Path = []string{}
		}
		raw, err := json.Marshal(rule)
		if err != nil {
			return err
		}
		names := strings.Join(cols, ",")
		if input.ID == 0 {
			err = tx.QueryRow(ctx, "insert into "+table+"(sys_table_id,"+names+") select $1,"+names+" from jsonb_populate_record(null::"+table+",$2::jsonb) returning id", formID, raw).Scan(&input.ID)
		} else {
			tag, e := tx.Exec(ctx, "update "+table+" set ("+names+")=(select "+names+" from jsonb_populate_record(null::"+table+",$5::jsonb))"+filter, formID, input.ID, input.Version, field, raw)
			if e != nil {
				return e
			}
			if tag.RowsAffected() != 1 {
				return fail(409, "规则已更改，请重新载入")
			}
		}
		if err != nil {
			return err
		}
	}
	if err = security.AuditEvent(ctx, tx, actor, "form.rules.draft", formID, map[string]any{"rule": input.ID, "source": input.Source, "method": r.Method}); err != nil {
		return err
	}
	w.Header().Set("X-XHSKY-Metadata-Draft", "true")
	write(w, 200, map[string]any{"id": input.ID})
	return nil
}
