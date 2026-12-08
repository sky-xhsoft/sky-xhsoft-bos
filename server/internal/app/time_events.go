package app

import (
	"context"
	"crypto/sha256"
	"fmt"
	"github.com/jackc/pgx/v5"
	"time"
	"xh-sky/server/internal/catalog"
)

// The producer transaction already owns the policy fence. Lock the source
// before reading receipts so concurrent retries see the committed occurrence.
func (a *App) runEventRules(ctx context.Context, tx pgx.Tx, actor int64, table string, id int64, event, occurrence string) error {
	rows, err := tx.Query(ctx, `select rule_id,version,0::bigint,definition from xhsky_time.plan
 where definition->>'Form'=$1 and definition->>'event_key'=$2 order by rule_id`, table, event)
	if err != nil {
		return err
	}
	plans, err := pgx.CollectRows(rows, pgx.RowToStructByPos[timePlan])
	if err != nil || len(plans) == 0 {
		return err
	}
	sub, err := taskSubject(ctx, tx, actor)
	if err != nil {
		return err
	}
	scan := timeScan{app: a, tx: tx, sub: sub}
	if err = tx.QueryRow(ctx, "select now()").Scan(&scan.now); err != nil {
		return err
	}
	for _, p := range plans {
		src, err := scan.source(ctx, p.Plan, id)
		if err != nil {
			return err
		}
		if !src.Eligible {
			continue
		}
		for _, kind := range p.kinds() {
			if err = scan.eventEffect(ctx, p, src, id, kind, occurrence); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s timeScan) eventEffect(ctx context.Context, p timePlan, src timeSource, id int64, kind, occurrence string) error {
	digest := sha256.Sum256([]byte(p.Plan.EventKey + "/" + occurrence))
	receiptKind := fmt.Sprintf("%s:%s:%x", p.Plan.EventKey, kind, digest)
	key := fmt.Sprintf("rule-%x", sha256.Sum256([]byte(fmt.Sprintf("%d/%d/%d/%s", s.sub.TenantID, p.ID, id, receiptKind))))
	// Keep the first due time when a recipient becomes available later.
	var previous string
	var due time.Time
	err := s.tx.QueryRow(ctx, `select status,due_at from xhsky_time.receipt where tenant_id=$1 and rule_id=$2 and record_id=$3 and kind=$4 and event_occurrence=$5
 and (status in ('sent','executed') or version=$6) order by (status in ('sent','executed')) desc,due_at limit 1`, s.sub.TenantID, p.ID, id, receiptKind, occurrence, p.Version).Scan(&previous, &due)
	if err != nil && err != pgx.ErrNoRows {
		return err
	}
	if previous == "sent" || previous == "executed" || previous == "cancelled" {
		return nil
	}
	if due.IsZero() {
		due = s.now
	}
	slot := timeSlot{Occurrence: occurrence, Due: &due, Version: p.Version, RowVersion: src.Version}
	if !src.Eligible {
		return s.record(ctx, p.ID, id, receiptKind, slot, "cancelled")
	}
	status := "executed"
	if kind == "action" {
		_, err = s.app.ExecuteManagedAction(ctx, s.tx, s.sub.UserID, p.Plan.Form, p.Plan.ActionID, catalog.ActionInput{IDs: []int64{id}, RequestKey: key, Confirmed: true})
	} else {
		slot.Recipient, err = s.recipient(ctx, p.Plan, id, kind)
		status = "no_recipient"
		if err == nil && slot.Recipient != 0 {
			status = "sent"
			err = s.notify(ctx, s.tx, p, id, kind, key, slot)
		}
	}
	if err != nil {
		return err
	}
	return s.record(ctx, p.ID, id, receiptKind, slot, status)
}

// Only retry an undelivered reminder in its original execution scope. The
// source, condition and recipient are resolved again under the policy lock.
func (s timeScan) retryEventRecipients(ctx context.Context, p timePlan) (int, error) {
	rows, err := s.tx.Query(ctx, `select record_id,event_occurrence from xhsky_time.receipt
 where version=$1 and tenant_id=$2 and actor_id=$3 and event_org_id=$4 and event_occurrence is not null
 and status='no_recipient' and updated_at<=now()-interval '5 minutes' order by updated_at,record_id,kind limit 32`, p.Version, s.sub.TenantID, s.sub.UserID, s.sub.OrgID)
	if err != nil {
		return 0, err
	}
	type pending struct {
		Record     int64
		Occurrence string
	}
	work, err := pgx.CollectRows(rows, pgx.RowToStructByPos[pending])
	if err != nil {
		return 0, err
	}
	for _, item := range work {
		src, err := s.source(ctx, p.Plan, item.Record)
		if err != nil {
			return 0, err
		}
		if err = s.eventEffect(ctx, p, src, item.Record, "remind", item.Occurrence); err != nil {
			return 0, err
		}
	}
	_, err = s.tx.Exec(ctx, `insert into xhsky_time.scan(rule_id,actor_id,tenant_id,scanned_at) values($1,$2,$3,clock_timestamp())
 on conflict(rule_id,actor_id,tenant_id) do update set scanned_at=excluded.scanned_at`, p.ID, s.sub.UserID, s.sub.TenantID)
	return len(work), err
}
