package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/formrules"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
	"xh-sky/server/internal/system"
	"xh-sky/server/internal/timerule"
)

type timePlan struct {
	ID, Version, After int64
	Plan               timerule.Plan
}
type timeSlot struct {
	Occurrence      string
	Version         int64
	Base            time.Time
	Offset, Ordinal int
	Due             *time.Time
	RowVersion      string
	Recipient       int64
}
type timeSource struct {
	Anchor   time.Time
	Offset   int
	Version  string
	Eligible bool
}
type timeScan struct {
	app *App
	tx  pgx.Tx
	sub system.Subject
	now time.Time
	// preview evaluates rules for a reader (H5 upcoming): the same checks without row locks.
	preview bool
}

// lock drops the scan's row locks when the rules are only previewed.
func (s timeScan) lock(clause string) string {
	if s.preview {
		return ""
	}
	return clause
}

type timeRuleHandler struct{ localJob }

const scheduledPlans = ` from xhsky_time.plan p left join xhsky_time.scan s on s.rule_id=p.rule_id and s.actor_id=$1 and s.tenant_id=$2
 where (coalesce(p.definition->>'event_key','')='' or exists(select from xhsky_time.receipt r
 where r.version=p.version and r.actor_id=$1 and r.tenant_id=$2 and r.event_org_id=$3 and r.status='no_recipient'
 and r.event_occurrence is not null and r.updated_at<=now()-interval '5 minutes')) `
const scanOrder = " order by s.scanned_at nulls first,p.rule_id limit 4"

// Pin the four selected versions when the server enqueues a new run. A retry
// of that run cannot acquire work from a later publication.
func (timeRuleHandler) SnapshotRun(ctx context.Context, tx pgx.Tx, sub system.Subject, run string) error {
	_, err := tx.Exec(ctx, `insert into xhsky_time.run_plan(run_id,versions) select $4,array(select p.version`+scheduledPlans+scanOrder+")", sub.UserID, sub.TenantID, sub.OrgID, run)
	return err
}

// The worker holds the policy lock and queue fence until its effects and scan cursors commit.
func (a *App) timeRuleJob(ctx context.Context, tx pgx.Tx, rc system.RunContext) (system.JobResult, error) {
	sub, err := taskSubject(ctx, tx, rc.Subject.UserID)
	if err != nil {
		return system.JobResult{}, err
	}
	if sub != rc.Subject || sub.TenantID <= 0 {
		return system.JobResult{}, security.Deny("执行身份范围已变化")
	}
	scan := timeScan{a, tx, sub, time.Time{}, false}
	if err = tx.QueryRow(ctx, "select now()").Scan(&scan.now); err != nil {
		return system.JobResult{}, err
	}
	rows, err := tx.Query(ctx, `select p.rule_id,p.version,coalesce(s.after_id,0),p.definition`+scheduledPlans+
		`and (not exists(select from xhsky_time.run_plan where run_id=nullif($4,'')::bigint) or p.version in
 (select unnest(versions) from xhsky_time.run_plan where run_id=nullif($4,'')::bigint))`+scanOrder, sub.UserID, sub.TenantID, sub.OrgID, rc.RunID)
	if err != nil {
		return system.JobResult{}, err
	}
	plans, err := pgx.CollectRows(rows, pgx.RowToStructByPos[timePlan])
	if err != nil {
		return system.JobResult{}, err
	}
	count := 0
	for _, p := range plans {
		if p.Plan.EventKey != "" {
			n, err := scan.retryEventRecipients(ctx, p)
			if err != nil {
				return system.JobResult{}, err
			}
			count += n
			continue
		}
		n, err := scan.page(ctx, p)
		if err != nil {
			return system.JobResult{}, err
		}
		count += n
		if err = scan.deliverDue(ctx, p); err != nil {
			return system.JobResult{}, err
		}
	}
	receipt, _ := json.Marshal(map[string]int{"rules": len(plans), "scanned": count})
	return system.JobResult{Receipt: receipt, Message: fmt.Sprintf("已扫描 %d 条规则、%d 条记录", len(plans), count)}, nil
}

func (s timeScan) page(ctx context.Context, p timePlan) (int, error) {
	// Scan only this instance's tenant. Authorization is repeated on the locked record.
	args := []any{p.After, s.sub.TenantID, p.ID, s.sub.UserID}
	filter := ""
	if p.Plan.Tenant {
		filter = " and sys_client_id=$2"
	}
	rows, err := s.tx.Query(ctx, "(select id from public."+meta.Quote(p.Plan.Form)+" where id>$1"+filter+" order by id limit 24) union (select distinct record_id from xhsky_time.slot where record_id>$1 and tenant_id=$2 and rule_id=$3 and actor_id=$4 order by record_id limit 24) order by 1 limit 24", args...)
	if err != nil {
		return 0, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		src, err := s.source(ctx, p.Plan, id)
		if err != nil {
			return 0, err
		}
		for _, kind := range p.kinds() {
			if _, err = s.reconcile(ctx, p, id, kind, src); err != nil {
				return 0, err
			}
		}
	}
	var after int64
	if len(ids) == 24 {
		after = ids[len(ids)-1]
	}
	_, err = s.tx.Exec(ctx, `insert into xhsky_time.scan(rule_id,actor_id,after_id,tenant_id,scanned_at) values($1,$2,$3,$4,clock_timestamp())
        on conflict(rule_id,actor_id,tenant_id) do update set after_id=excluded.after_id,scanned_at=excluded.scanned_at`, p.ID, s.sub.UserID, after, s.sub.TenantID)
	return len(ids), err
}
func (p timePlan) kinds() []string {
	var kinds []string
	if p.Plan.Recipient != "" {
		kinds = append(kinds, "remind")
	}
	if p.Plan.EscalateTo != "" {
		kinds = append(kinds, "escalate")
	}
	if p.Plan.ActionID != 0 {
		kinds = append(kinds, "action")
	}
	return kinds
}
func (s timeScan) canRead(ctx context.Context, user int64, table string, id int64, fields []string) (bool, error) {
	d, err := (security.Service{DB: s.tx}).Authorize(ctx, security.Subject{UserID: user}, security.Resource{Table: table, ObjectID: &id}, security.Query)
	if timeAccessRevoked(err) {
		return false, nil
	}
	if err != nil || !d.Allowed {
		return false, err
	}
	for _, f := range fields {
		if !d.Fields[f].Visible {
			return false, nil
		}
	}
	return true, nil
}
func (s timeScan) source(ctx context.Context, p timerule.Plan, id int64) (timeSource, error) {
	var src timeSource
	table := "public." + meta.Quote(p.Form)
	storage := "public." + meta.Quote(p.Storage)
	filter := "id=$1"
	args := []any{id}
	if p.Tenant {
		filter += " and sys_client_id=$2"
		args = append(args, s.sub.TenantID)
	}
	err := s.tx.QueryRow(ctx, "select xmin::text from "+storage+" where "+filter+s.lock(" for update"), args...).Scan(&src.Version)
	if err == pgx.ErrNoRows {
		return src, nil
	}
	if err != nil {
		return src, err
	}
	ok, err := s.canRead(ctx, s.sub.UserID, p.Form, id, p.Fields)
	if !ok || err != nil {
		return src, err
	}
	for path, tableName := range p.References {
		foreign, key, _ := strings.Cut(path, ".")
		var target int64
		err = s.tx.QueryRow(ctx, "select l.id from "+table+" d join public."+meta.Quote(tableName)+" l on l.id=d."+meta.Quote(foreign)+" where d.id=$1"+s.lock(" for share of l"), id).Scan(&target)
		if err == pgx.ErrNoRows {
			return src, nil
		}
		if err != nil {
			return src, err
		}
		ok, err = s.canRead(ctx, s.sub.UserID, tableName, target, []string{key})
		if err != nil || !ok {
			return src, err
		}
	}
	condition := strings.ReplaceAll(p.Predicate, "($1)", "d")
	if p.Active != "" {
		condition += " and lower(d." + meta.Quote(p.Active) + "::text) in ('y','true','1')"
	}
	var date, offset *string
	var multi []*string
	// A path offset is read below, hop by hop with per-row authorization; the local fallback is only a placeholder.
	offsetField, offsetConstant := p.OffsetField, strconv.Itoa(p.Offset)
	if len(p.OffsetPath) > 0 {
		offsetField, offsetConstant = "", "0"
	}
	err = s.tx.QueryRow(ctx, "select coalesce(("+condition+"),false),coalesce(to_jsonb(d)->>$3,nullif($4,'')),coalesce(to_jsonb(d)->>$5,case when $5='' then $6::text end),"+
		"coalesce((select jsonb_agg(to_jsonb(d)->>k order by n) from unnest($7::text[]) with ordinality u(k,n)),'[]') from "+table+" d where id=$1 and $2::jsonb is not null",
		id, jsonArgs(p.Arguments), p.AnchorField, p.AnchorDate, offsetField, offsetConstant, append([]string{}, p.AnchorFields...)).Scan(&ok, &date, &offset, &multi)
	if err == nil && ok && p.EventKey != "" {
		src.Eligible = true
		return src, nil
	}
	if len(p.AnchorFields) > 0 && err == nil && ok {
		// The later/earlier of several date fields; empty fields are ignored.
		loc, e := time.LoadLocation(p.Zone)
		if e != nil {
			return src, e
		}
		picked, found, e := timerule.PickAnchor(multi, p.AnchorPick, loc)
		if e != nil || !found {
			return src, nil
		}
		text := picked.Format(time.RFC3339Nano)
		date = &text
	}
	if err == nil && ok && len(p.OffsetPath) > 0 {
		if offset, err = s.pathOffset(ctx, p, id); err != nil {
			return src, err
		}
	}
	if err != nil || !ok || date == nil || offset == nil {
		return src, err
	}
	// Numeric fields may carry a decimal scale. Fractional offsets are ineligible.
	whole, fraction, _ := strings.Cut(*offset, ".")
	n, err := strconv.Atoi(whole)
	if err != nil || n < 0 || n > 100000 || strings.Trim(fraction, "0") != "" {
		return src, nil
	}
	src.Offset = n
	loc, err := time.LoadLocation(p.Zone)
	if err != nil {
		return src, err
	}
	src.Anchor, err = timerule.ParseAnchor(*date, loc)
	if err != nil {
		return src, nil
	}
	src.Eligible = true
	return src, nil
}

// pathOffset follows the reference fields to the numeric offset. Every hop is share-locked and
// must be readable by the rule's subject; a missing or empty link makes the row ineligible (nil).
func (s timeScan) pathOffset(ctx context.Context, p timerule.Plan, id int64) (*string, error) {
	target := id
	for i, hop := range p.OffsetPath {
		var next *int64
		lock := s.lock(" for share")
		if i == 0 {
			lock = "" // The source storage row is already locked.
		}
		err := s.tx.QueryRow(ctx, "select "+meta.Quote(hop.Field)+" from public."+meta.Quote(hop.Table)+" where id=$1"+lock, target).Scan(&next)
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		ok, err := s.canRead(ctx, s.sub.UserID, hop.Table, target, []string{hop.Field})
		if !ok || err != nil || next == nil {
			return nil, err
		}
		target = *next
	}
	var value *string
	last := p.OffsetTarget
	err := s.tx.QueryRow(ctx, "select to_jsonb("+meta.Quote(last.Field)+") #>> '{}' from public."+meta.Quote(last.Table)+" where id=$1"+s.lock(" for share"), target).Scan(&value)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil || value == nil {
		return nil, err
	}
	ok, err := s.canRead(ctx, s.sub.UserID, last.Table, target, []string{last.Field})
	if !ok || err != nil {
		return nil, err
	}
	return value, nil
}

func jsonArgs(args []string) []byte {
	if args == nil {
		return []byte("[]")
	}
	b, _ := json.Marshal(args)
	return b
}

func (s timeScan) recipient(ctx context.Context, p timerule.Plan, id int64, kind string) (int64, error) {
	path := p.RecipientPath
	if kind == "escalate" {
		path = p.EscalationPath
	}
	target := id
	for i, hop := range path {
		// Hold each referenced ownership row until the notification is recorded.
		var next *int64
		lock := " for share"
		if i == 0 {
			lock = ""
		} // The source storage row is already locked.
		err := s.tx.QueryRow(ctx, "select "+meta.Quote(hop.Field)+" from public."+meta.Quote(hop.Table)+" where id=$1"+lock, target).Scan(&next)
		if err == pgx.ErrNoRows {
			return 0, nil
		}
		if err != nil {
			return 0, err
		}
		ok, err := s.canRead(ctx, s.sub.UserID, hop.Table, target, []string{hop.Field})
		if !ok || err != nil || next == nil {
			return 0, err
		}
		target = *next
	}
	var valid bool
	err := s.tx.QueryRow(ctx, "select exists(select from public.xhsky_user where id=$1 and isactive and sys_client_id=$2)", target, s.sub.TenantID).Scan(&valid)
	if err != nil || !valid {
		return 0, err
	}
	ok, err := s.canRead(ctx, target, p.Form, id, nil)
	if err != nil || !ok {
		return 0, err
	}
	return target, nil
}

func (s timeScan) reconcile(ctx context.Context, p timePlan, id int64, kind string, src timeSource) (timeSlot, error) {
	var old timeSlot
	args := []any{p.ID, s.sub.UserID, id, kind, s.sub.TenantID}
	err := s.tx.QueryRow(ctx, `select version,base_at,offset_value,ordinal,due_at,record_version,recipient from xhsky_time.slot
        where rule_id=$1 and actor_id=$2 and record_id=$3 and kind=$4 and tenant_id=$5 for update`, args...).Scan(&old.Version, &old.Base, &old.Offset, &old.Ordinal, &old.Due, &old.RowVersion, &old.Recipient)
	if err != nil && err != pgx.ErrNoRows {
		return old, err
	}
	next := timeSlot{Version: p.Version, Base: src.Anchor, Offset: src.Offset, RowVersion: src.Version}
	if src.Eligible {
		same := old.Version == p.Version && old.Base.Equal(src.Anchor) && old.Offset == src.Offset
		if same {
			next.Ordinal = old.Ordinal
		}
		if !same || old.Due != nil {
			due := p.Plan.Occurrence(src.Anchor, src.Offset, next.Ordinal, kind)
			next.Due = &due
			if kind != "action" {
				next.Recipient, err = s.recipient(ctx, p.Plan, id, kind)
				if err != nil {
					return next, err
				}
			}
		}
	}
	if old.Due != nil && (next.Due == nil || !old.Due.Equal(*next.Due)) {
		if err = s.record(ctx, p.ID, id, kind, old, "cancelled"); err != nil {
			return next, err
		}
	}
	if !src.Eligible {
		if old.Version != 0 {
			_, err = s.tx.Exec(ctx, "delete from xhsky_time.slot where rule_id=$1 and actor_id=$2 and record_id=$3 and kind=$4 and tenant_id=$5", args...)
			return next, err
		}
		return next, nil
	}
	_, err = s.tx.Exec(ctx, `insert into xhsky_time.slot(rule_id,actor_id,record_id,kind,tenant_id,version,base_at,offset_value,ordinal,due_at,record_version,recipient)
        values($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
        on conflict(rule_id,actor_id,tenant_id,record_id,kind) do update set version=excluded.version,base_at=excluded.base_at,offset_value=excluded.offset_value,
        ordinal=excluded.ordinal,due_at=excluded.due_at,record_version=excluded.record_version,recipient=excluded.recipient,
        retry_at=case when xhsky_time.slot.record_version=excluded.record_version and xhsky_time.slot.due_at=excluded.due_at and xhsky_time.slot.recipient=excluded.recipient then xhsky_time.slot.retry_at end`,
		append(args, next.Version, next.Base, next.Offset, next.Ordinal, next.Due, next.RowVersion, next.Recipient)...)
	return next, err
}

func (s timeScan) record(ctx context.Context, rule, id int64, kind string, slot timeSlot, status string) error {
	_, err := s.tx.Exec(ctx, `insert into xhsky_time.receipt(tenant_id,rule_id,version,record_id,kind,due_at,actor_id,record_version,recipient,status,first_missing_at,failed_attempts,event_occurrence,event_org_id)
        values($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,case when $10='no_recipient' then now() end,case when $10='failed' then 1 else 0 end,nullif($11,''),case when nullif($11,'') is not null then $12::bigint end)
        on conflict(tenant_id,rule_id,version,record_id,kind,due_at) do update set actor_id=excluded.actor_id,recipient=excluded.recipient,
        record_version=excluded.record_version,status=excluded.status,attempts=xhsky_time.receipt.attempts+1,updated_at=now()
         ,first_missing_at=coalesce(xhsky_time.receipt.first_missing_at,excluded.first_missing_at),failed_attempts=xhsky_time.receipt.failed_attempts+excluded.failed_attempts
        where xhsky_time.receipt.status in ('cancelled','failed') or xhsky_time.receipt.status='no_recipient' and (excluded.status<>'no_recipient' or excluded.event_occurrence is not null)`, s.sub.TenantID, rule, slot.Version, id, kind, slot.Due, s.sub.UserID, slot.RowVersion, slot.Recipient, status, slot.Occurrence, s.sub.OrgID)
	return err
}
func (s timeScan) deliverDue(ctx context.Context, p timePlan) error {
	rows, err := s.tx.Query(ctx, `select record_id,kind,due_at,record_version,recipient from xhsky_time.slot
        where rule_id=$1 and actor_id=$2 and tenant_id=$3 and due_at<=$4 and (retry_at is null or retry_at<=$4)
        order by last_served nulls first,due_at,record_id,kind limit 32`, p.ID, s.sub.UserID, s.sub.TenantID, s.now)
	if err != nil {
		return err
	}
	type item struct {
		ID         int64
		Kind       string
		Due        time.Time
		RowVersion string
		Recipient  int64
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[item])
	if err != nil {
		return err
	}
	for _, v := range items {
		src, err := s.source(ctx, p.Plan, v.ID)
		if err != nil {
			return err
		}
		slot, err := s.reconcile(ctx, p, v.ID, v.Kind, src)
		if err != nil {
			return err
		}
		if slot.Due == nil || !slot.Due.Equal(v.Due) || slot.RowVersion != v.RowVersion || slot.Recipient != v.Recipient {
			continue
		}
		var done bool
		err = s.tx.QueryRow(ctx, `select exists(select from xhsky_time.receipt where tenant_id=$1 and rule_id=$2 and record_id=$3 and kind=$4 and due_at=$5 and status in ('sent','executed'))`,
			s.sub.TenantID, p.ID, v.ID, v.Kind, v.Due).Scan(&done)
		if err != nil {
			return err
		}
		if !done {
			status, err := s.effect(ctx, p, v.ID, v.Kind, slot)
			if err != nil {
				return err
			}
			if err = s.record(ctx, p.ID, v.ID, v.Kind, slot, status); err != nil {
				return err
			}
			if status == "failed" || status == "no_recipient" && p.Plan.Period == "once" {
				_, err = s.tx.Exec(ctx, "update xhsky_time.slot set last_served=now(),retry_at=now()+interval '5 minutes' where rule_id=$1 and actor_id=$2 and record_id=$3 and kind=$4 and tenant_id=$5", p.ID, s.sub.UserID, v.ID, v.Kind, s.sub.TenantID)
				if err != nil {
					return err
				}
				continue
			}
		}
		var due *time.Time
		if p.Plan.Period != "once" {
			t := p.Plan.Occurrence(src.Anchor, src.Offset, slot.Ordinal+1, v.Kind)
			due = &t
		}
		_, err = s.tx.Exec(ctx, "update xhsky_time.slot set due_at=$5,ordinal=ordinal+1,retry_at=null,last_served=now() where rule_id=$1 and actor_id=$2 and record_id=$3 and kind=$4 and tenant_id=$6", p.ID, s.sub.UserID, v.ID, v.Kind, due, s.sub.TenantID)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s timeScan) effect(ctx context.Context, p timePlan, id int64, kind string, slot timeSlot) (string, error) {
	// Independent of run, execution identity, recipient and retry count.
	key := fmt.Sprintf("time:%d:%d:%d:%s:%d", s.sub.TenantID, p.ID, id, kind, slot.Due.UnixMicro())
	if kind != "action" && slot.Recipient == 0 {
		return "no_recipient", nil
	}
	status := "sent"
	err := pgx.BeginFunc(ctx, s.tx, func(tx pgx.Tx) error {
		var err error
		if kind == "action" {
			status = "executed"
			_, err = s.app.ExecuteManagedAction(ctx, tx, s.sub.UserID, p.Plan.Form, p.Plan.ActionID, catalog.ActionInput{IDs: []int64{id}, RequestKey: key, Confirmed: true})
		} else {
			err = s.notify(ctx, tx, p, id, kind, key, slot)
		}
		if err != nil {
			return err
		}
		return formrules.FlushSaves(ctx, tx)
	})
	var rejected *security.Error
	var pgErr *pgconn.PgError
	var problem interface{ StatusCode() int }
	if errors.As(err, &rejected) || formrules.AsViolation(err) != nil || errors.As(err, &problem) && problem.StatusCode() >= 400 && problem.StatusCode() < 500 {
		return "failed", nil
	}
	if errors.As(err, &pgErr) && (strings.HasPrefix(pgErr.Code, "23") || strings.HasPrefix(pgErr.Code, "22") || pgErr.Code == "ZB002") {
		return "failed", nil
	}
	return status, err
}

func (s timeScan) notify(ctx context.Context, tx pgx.Tx, p timePlan, id int64, kind, key string, slot timeSlot) error {
	loc, err := time.LoadLocation(p.Plan.Zone)
	if err != nil {
		return err
	}
	render := ruleMessageRenderer(id, slot.Due.In(loc), p.Plan.Code)
	message := render.Replace(p.Plan.Message)
	subject := render.Replace(p.Plan.Subject)
	err = s.app.System.RecordNotificationTx(ctx, tx, s.sub, system.Notification{Key: key, Kind: "TIME_RULE", Table: p.Plan.Form, DocumentID: id, Recipients: []int64{slot.Recipient}, Subject: subject, Message: message, Stage: kind})
	if err != nil {
		return err
	}
	if p.Plan.EventKey != "" {
		return s.app.runEventActions(ctx, tx, s.sub.UserID, p.Plan.Form, id, "notify", key)
	}
	return s.app.RunManagedEvent(ctx, tx, s.sub.UserID, p.Plan.Form, id, "notify", key)
}

func ruleMessageRenderer(id int64, due time.Time, rule string) *strings.Replacer {
	return strings.NewReplacer("{record}", strconv.FormatInt(id, 10), "{due}", due.Format(time.RFC3339), "{rule}", rule)
}
