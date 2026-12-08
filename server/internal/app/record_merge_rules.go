package app

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

func (a *App) recordMergeRoutes() {
	for _, scope := range []string{"forms", "fields"} {
		for _, method := range []string{"GET", "PUT", "DELETE"} {
			a.route(method+" /api/"+scope+"/{id}/duplicate-rules/{kind}", true, a.duplicateDraft)
		}
	}
	a.route("POST /api/duplicates/{table}/match", true, a.matchRecords)
	a.route("POST /api/duplicates/{table}/preview", true, a.mergeRecords)
	a.route("POST /api/duplicates/{table}/execute", true, a.mergeRecords)
}

type duplicateRuleDraft struct {
	Definition json.RawMessage `json:"definition"`
	Version    string          `json:"version"`
}

func (a *App) duplicateDraft(w http.ResponseWriter, r *http.Request) error {
	ctx := meta.WithDraftData(r.Context())
	r = r.WithContext(ctx)
	tx := a.db(ctx).(pgx.Tx)
	id, err := rowID(r.PathValue("id"))
	if err != nil {
		return err
	}
	kind := r.PathValue("kind")
	if kind != "match" && kind != "merge" {
		return fail(404, "未知规则")
	}
	table := "public.sys_" + kind + "_rule"
	actor := current(r).ID
	if err = security.Capability(ctx, tx, security.Subject{UserID: actor}, "metadata.publish"); err != nil {
		return err
	}
	op := "M"
	if r.Method == "GET" {
		op = "Q"
	}
	if strings.Contains(r.Pattern, "/fields/") {
		if err = a.authorizeRecord(r, "sys_column", op, id); err != nil {
			return err
		}
		if err = tx.QueryRow(ctx, "select sys_table_id from public.sys_column where id=$1", id).Scan(&id); err != nil {
			return err
		}
	}
	if err = a.authorizeRecord(r, "sys_table", op, id); err != nil {
		return err
	}
	var d duplicateRuleDraft
	if r.Method == "GET" {
		err = tx.QueryRow(ctx, "select definition,xmin::text from "+table+" where sys_table_id=$1", id).Scan(&d.Definition, &d.Version)
		if err != nil && err != pgx.ErrNoRows {
			return err
		}
		write(w, 200, d)
		return nil
	}
	if err = decode(w, r, &d); err != nil {
		return err
	}
	var sql string
	args := []any{id, d.Version}
	if r.Method == "DELETE" {
		sql = "delete from " + table + " where sys_table_id=$1 and xmin::text=$2"
	} else {
		var obj map[string]any
		if json.Unmarshal(d.Definition, &obj) != nil || obj == nil {
			return fail(422, "请输入规则对象")
		}
		if d.Version == "" {
			sql = "insert into " + table + "(sys_table_id,definition) values($1,$2) on conflict do nothing"
			args = []any{id, d.Definition}
		} else {
			sql = "update " + table + " set definition=$3 where sys_table_id=$1 and xmin::text=$2"
			args = append(args, d.Definition)
		}
	}
	tag, err := tx.Exec(ctx, sql, args...)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return fail(409, "草稿已更改，请刷新")
	}
	if err = security.AuditEvent(ctx, tx, actor, "form.duplicate_rule", id, map[string]any{"kind": kind, "method": r.Method}); err != nil {
		return err
	}
	w.Header().Set("X-XHSKY-Metadata-Draft", "true")
	write(w, 200, map[string]any{"id": id})
	return nil
}
