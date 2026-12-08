package fieldcalc

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
)

// Recalculate refreshes a previously authorized record on the caller's transaction.
// Assigning the compiler-owned target to itself invokes the normal ordered pipeline.
func Recalculate(ctx context.Context, tx pgx.Tx, form string, id int64) error {
	if !meta.ValidIdentifier(form) || id <= 0 {
		return fmt.Errorf("无效的重算对象")
	}
	var target string
	err := tx.QueryRow(ctx, "select target from xhsky_calc.plan where form_name=$1 and mode<>'snapshot' order by position limit 1", form).Scan(&target)
	if err == pgx.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	col := meta.Quote(target)
	_, err = tx.Exec(ctx, "update public."+meta.Quote(form)+" set "+col+"="+col+" where id=$1", id)
	return err
}

// Preview overlays only derived fields on the validated draft for G2 preflight.
// Keep PostgreSQL decimals intact when passing the patch back into JSONB.
func Preview(ctx context.Context, tx pgx.Tx, form string, id int64, values map[string]any) error {
	var raw []byte
	if err := tx.QueryRow(ctx, "select xhsky_calc.preview($1,$2,$3)", form, id, values).Scan(&raw); err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	return dec.Decode(&values)
}

// Compensate repairs the record and its old and current parents, including after
// deletion. previous is the trusted, authorized pre-change row (or nil on insert).
func Compensate(ctx context.Context, tx pgx.Tx, form string, id int64, previous map[string]any) error {
	if err := Recalculate(ctx, tx, form, id); err != nil {
		return err
	}
	var prior any
	if previous != nil {
		prior = previous
	}
	_, err := tx.Exec(ctx, "select xhsky_calc.refresh_parents($1,$2,(select to_jsonb(r) from public."+meta.Quote(form)+" r where id=$3 for no key update),true)", form, prior, id)
	return err
}
