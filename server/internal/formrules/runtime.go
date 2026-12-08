package formrules

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

type Violation struct {
	Field, Message string
	Form           string
	RowID          int64
}

func (e *Violation) Error() string       { return e.Message }
func (e *Violation) SafeMessage() string { return e.Field + "：" + e.Message }
func (e *Violation) StatusCode() int     { return 422 }

func AsViolation(err error) *Violation {
	var v *Violation
	if errors.As(err, &v) {
		return v
	}
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "ZV422" && meta.ValidIdentifier(pe.ColumnName) {
		v := &Violation{Field: pe.ColumnName, Message: pe.Message}
		if pe.SchemaName == "xhsky_validation" {
			v.Form = pe.TableName
			v.RowID, _ = strconv.ParseInt(pe.Detail, 10, 64)
		}
		return v
	}
	return nil
}

// Check is called on an authorized event's existing transaction. Saves queue
// final-state checks; action and submit preconditions run before dispatch.
func Check(ctx context.Context, db security.DB, actor int64, form string, id int64, event string) error {
	if !meta.ValidIdentifier(form) || id <= 0 || event != "save" && event != "action" && event != "submit" {
		return fmt.Errorf("invalid rule target")
	}
	if _, ok := db.(pgx.Tx); !ok {
		return fmt.Errorf("form validation requires write transaction")
	}
	if event == "save" {
		var checkNow bool
		err := db.QueryRow(ctx, "select xhsky_validation.queue_row($1,$2)", form, id).Scan(&checkNow)
		if err != nil || !checkNow {
			return err
		}
	}
	if err := checkAccess(ctx, db, actor, form, id, event); err != nil || event == "save" {
		return err
	}
	_, err := db.Exec(ctx, "select xhsky_validation.check_row($1,$2,$3)", form, id, event)
	return err
}

func checkAccess(ctx context.Context, db security.DB, actor int64, form string, id int64, event string) error {
	rows, err := db.Query(ctx, `select reference_checks,arguments,coalesce(storage_name=form_name,false) from xhsky_validation.plan
        where form_name=$1 and event in ('save',$2) order by source,rule_id`, form, event)
	if err != nil {
		return err
	}
	type check struct {
		Refs   map[string]string
		Rule   Rule
		Stored bool
	}
	checks, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (check, error) {
		var c check
		err := row.Scan(&c.Refs, &c.Rule, &c.Stored)
		return c, err
	})
	if err != nil || len(checks) == 0 {
		return err
	}
	if event != "save" && checks[0].Stored {
		if _, err = db.Exec(ctx, "select id from public."+meta.Quote(form)+" where id=$1 for update", id); err != nil {
			return err
		}
	}
	service := security.Service{DB: db}
	for _, c := range checks {
		if c.Rule.Assertion == "attachment_type" {
			field := meta.Quote(c.Rule.Fields[0])
			// Shared forms without a tenant column must also prove that the
			// authenticated actor can read the uploaded file.
			sql := "select exists(select from public." + meta.Quote(form) + " r where r.id=$1 and $2::jsonb is not null and " + conditionSQL("r", c.Rule.Condition) +
				" and nullif(r." + field + ",'') is not null and not exists(select from public.xhsky_upload_file f join public.xhsky_user u on u.id=$3 and u.sys_client_id=f.sys_client_id where '/api/files/'||f.id=r." + field + "))"
			var denied bool
			if err = db.QueryRow(ctx, sql, id, c.Rule, actor).Scan(&denied); err != nil {
				return err
			}
			if denied {
				return &Violation{Field: c.Rule.ErrorField, Message: c.Rule.Message, Form: form, RowID: id}
			}
		}
		for key, target := range c.Refs {
			var ref *int64
			query := "select r." + meta.Quote(key) + " from public." + meta.Quote(form) + " r where r.id=$1 and $2::jsonb is not null and " + conditionSQL("r", c.Rule.Condition)
			err = db.QueryRow(ctx, query, id, c.Rule).Scan(&ref)
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
			if ref == nil {
				continue
			}
			decision, err := service.Authorize(ctx, security.Subject{UserID: actor}, security.Resource{Table: target, ObjectID: ref}, security.Query)
			if err != nil {
				return err
			}
			if !decision.Allowed {
				return &Violation{Field: key, Message: "关联记录不存在或无权访问", Form: form, RowID: id}
			}
		}
	}
	return nil
}

// TrackReferences records rows touched indirectly by registered SQL programs.
// With no published reference constraints the transaction allocates no queue.
func TrackReferences(ctx context.Context, tx pgx.Tx) (bool, error) {
	var track bool
	err := tx.QueryRow(ctx, `select case when exists(select from xhsky_validation.plan where event='save' and (reference_checks<>'{}' or arguments->>'assertion'='attachment_type'))
        then set_config('xhsky_validation.track','on',true)='on' else false end`).Scan(&track)
	return track, err
}

func CheckChangedReferences(ctx context.Context, tx pgx.Tx, actor int64) error {
	type changed struct {
		Form string
		ID   int64
	}
	rows, err := tx.Query(ctx, `with changed as (
		delete from xhsky_validation.changed_reference where xid=pg_current_xact_id_if_assigned() returning form_name,row_id
	) select form_name,row_id from changed order by form_name,row_id`)
	if err != nil {
		return err
	}
	changes, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (changed, error) {
		var c changed
		err := row.Scan(&c.Form, &c.ID)
		return c, err
	})
	if err != nil {
		return err
	}
	for _, c := range changes {
		if err = checkAccess(ctx, tx, actor, c.Form, c.ID, "save"); err != nil {
			return err
		}
	}
	return nil
}

// FlushSaves lets a batch record a violation within its data savepoint before
// rolling it back and committing the failure receipt.
func FlushSaves(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, "set constraints xhsky_validation.xhsky_validate_pending_save immediate"); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, "set constraints xhsky_validation.xhsky_validate_pending_save deferred")
	return err
}

// Preview uses the compiled save predicate without writing rows or taking the
// constraint lock. The final write always rechecks under the transaction guard.
func Preview(ctx context.Context, tx pgx.Tx, form string, id int64, values map[string]any) error {
	var violation Violation
	err := tx.QueryRow(ctx, "select field,message from xhsky_validation.preview($1,$2,$3)", form, id, values).Scan(&violation.Field, &violation.Message)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return &violation
}
