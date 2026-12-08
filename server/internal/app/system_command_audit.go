package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/published"
	"xh-sky/server/internal/security"

	"github.com/jackc/pgx/v5"
)

type commandAudit struct {
	At         time.Time       `json:"at"`
	Actor      string          `json:"actor"`
	HTTPStatus int             `json:"status"`
	Parameters json.RawMessage `json:"parameters"`
}

func commandHistory(ctx context.Context, db security.DB, client, commandID int64, limit int) ([]commandAudit, error) {
	rows, err := db.Query(ctx, `select created_at, details->>'actor', (details->>'status')::integer, details->'parameters'
 from b_audit where operation='system.command' and target_id=$1 and details->>'client'=$2
 order by id desc limit $3`, commandID, strconv.FormatInt(client, 10), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []commandAudit{}
	for rows.Next() {
		var event commandAudit
		if err = rows.Scan(&event.At, &event.Actor, &event.HTTPStatus, &event.Parameters); err != nil {
			return nil, err
		}
		out = append(out, event)
	}
	return out, rows.Err()
}

func (a *App) systemCommandAudit(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	db := a.db(ctx)
	command, ok := catalog.SystemCommandByName(r.PathValue("command"))
	if !ok {
		return security.Missing("未注册的系统命令")
	}
	subject, err := security.LoadSubject(ctx, db, current(r).ID)
	if err != nil {
		return err
	}
	if err = catalog.AuthorizeSystemCommand(ctx, db, subject, command); err != nil {
		return err
	}
	events, err := commandHistory(ctx, db, subject.ClientID, command.ID, 20)
	if err != nil {
		return err
	}
	write(w, 200, events)
	return nil
}

// Catalog publication routes return their error after the request transaction
// rolls back. Record that rejected attempt in the same history as RELOAD_SCHEMA.
func (a *App) auditRejectedPublication(r *http.Request, validation *published.ValidationError) error {
	actor := current(r)
	subject, err := security.LoadSubject(r.Context(), a.DB, actor.ID)
	if err != nil {
		return err
	}
	cmd, _ := catalog.SystemCommandByName("RELOAD_SCHEMA")
	return catalog.AuditSystemCommand(r.Context(), a.DB, subject, actor.Name, cmd.ID, validation.StatusCode(),
		map[string]any{"issues": len(validation.Issues), "validation_errors": validation.Issues})
}

// Run command work in a savepoint so failed attempts are recorded after all
// changes are rolled back. The surrounding policy transaction commits the audit
// and any successful changes before the response is sent.
func (a *App) runAuditedCommand(
	w http.ResponseWriter, r *http.Request, command catalog.SystemCommand, subject security.Subject,
	execute func(http.ResponseWriter, *http.Request, map[string]any) error,
) error {
	ctx := r.Context()
	db := a.db(ctx)
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	out := &bufferedResponse{header: http.Header{}}
	parameters := map[string]any{}
	err = execute(out, r.WithContext(context.WithValue(ctx, transactionKey{}, tx)), parameters)
	if err != nil {
		if rollbackErr := tx.Rollback(ctx); rollbackErr != nil && !errors.Is(rollbackErr, pgx.ErrTxClosed) {
			return rollbackErr
		}
		out = &bufferedResponse{header: http.Header{}}
		writeRequestError(out, r, err)
	} else if err = tx.Commit(ctx); err != nil {
		return err
	}
	if err = catalog.AuditSystemCommand(ctx, db, subject, current(r).Name, command.ID, out.status, parameters); err != nil {
		return err
	}
	for key, values := range out.header {
		w.Header()[key] = values
	}
	w.WriteHeader(out.status)
	_, err = w.Write(out.body.Bytes())
	return err
}
