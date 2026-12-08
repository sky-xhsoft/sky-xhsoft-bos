package app

import (
	"cmp"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
	"xh-sky/server/internal/timerule"
)

// H5: due forecast for published time rules. The server evaluates each candidate with the
// production scan (timeScan.source, preview mode) as the caller, so anchors, offsets, conditions,
// field visibility and per-record authorization match what the scheduler would use.
const (
	upcomingMaxWindow = 90 * 24 * time.Hour
	upcomingMaxLimit  = 500
	upcomingMaxScan   = 2000 // candidates evaluated per request; beyond it the result is truncated
	upcomingPage      = 200
)

type upcomingQuery struct {
	Within time.Duration
	Limit  int
	// First reports only a record's first occurrence (ordinal 0) instead of the next one.
	First bool
	// Optional restriction of the candidates to rows whose field holds one of IDs.
	ScopeField string
	ScopeIDs   []int64
}

type upcomingItem struct {
	RuleID int64     `json:"rule_id"`
	Rule   string    `json:"rule"`
	Form   string    `json:"form"`
	Record int64     `json:"record_id"`
	Kind   string    `json:"kind"`
	Due    time.Time `json:"due"`
}

type upcomingResult struct {
	From      time.Time      `json:"from"`
	To        time.Time      `json:"to"`
	Truncated bool           `json:"truncated"`
	Items     []upcomingItem `json:"items"`
}

func (a *App) upcomingRoutes() {
	a.route("GET /api/time-rules/{id}/upcoming", true, a.timeRuleUpcoming)
	a.route("GET /api/forms/{id}/time-rules/upcoming", true, a.timeRuleUpcoming)
}

func (a *App) timeRuleUpcoming(w http.ResponseWriter, r *http.Request) error {
	id, err := rowID(r.PathValue("id"))
	if err != nil {
		return err
	}
	q, err := parseUpcomingQuery(r)
	if err != nil {
		return err
	}
	ctx, err := security.WithReadSnapshot(r.Context(), a.db(r.Context()), current(r).ID)
	if err != nil {
		return err
	}
	r = r.WithContext(ctx)
	code := r.URL.Query().Get("rule")
	byForm := strings.HasPrefix(r.Pattern, "GET /api/forms/")
	filter, args := "r.id=$1", []any{id}
	if byForm {
		filter, args = "r.sys_table_id=$1 and ($2='' or r.code=$2)", append(args, code)
	} else if code != "" {
		return fail(400, "按规则编号查询时不能再指定规则键")
	}
	rows, err := a.db(ctx).Query(ctx, `select p.rule_id,p.version,0::bigint,p.definition from xhsky_time.plan p
        join xhsky_meta_runtime.sys_time_rule r on r.id=p.rule_id where `+filter+` order by p.rule_id`, args...)
	if err != nil {
		return err
	}
	plans, err := pgx.CollectRows(rows, pgx.RowToStructByPos[timePlan])
	if err != nil {
		return err
	}
	if !byForm && len(plans) == 0 || byForm && code != "" && len(plans) == 0 {
		return fail(404, "时间规则未发布或已停用")
	}
	if !byForm && plans[0].Plan.EventKey != "" {
		return fail(422, "即时事件规则没有到期时间")
	}
	result, err := a.upcoming(r, plans, q)
	if err != nil {
		return err
	}
	write(w, 200, result)
	return nil
}

func parseUpcomingQuery(r *http.Request) (upcomingQuery, error) {
	v := r.URL.Query()
	q := upcomingQuery{Limit: 100, First: v.Get("occurrence") == "first"}
	if o := v.Get("occurrence"); o != "" && o != "first" && o != "next" {
		return q, fail(400, "occurrence 只能为 next 或 first")
	}
	within := v.Get("within")
	var err error
	if days, ok := strings.CutSuffix(within, "d"); ok {
		var n int
		if n, err = strconv.Atoi(days); err == nil {
			q.Within = time.Duration(n) * 24 * time.Hour
		}
	} else {
		q.Within, err = time.ParseDuration(within)
	}
	if within == "" || err != nil || q.Within <= 0 || q.Within > upcomingMaxWindow {
		return q, fail(400, "within 须为 1m–90d 的时长，如 72h、3d")
	}
	if s := v.Get("limit"); s != "" {
		if q.Limit, err = strconv.Atoi(s); err != nil || q.Limit < 1 || q.Limit > upcomingMaxLimit {
			return q, fail(400, "limit 须为 1–500")
		}
	}
	q.ScopeField = v.Get("scope_field")
	if raw := v.Get("scope_ids"); raw != "" || q.ScopeField != "" {
		if !meta.ValidIdentifier(q.ScopeField) || raw == "" {
			return q, fail(400, "scope_field 与 scope_ids 须同时提供")
		}
		for _, s := range strings.Split(raw, ",") {
			n, err := rowID(strings.TrimSpace(s))
			if err != nil {
				return q, err
			}
			q.ScopeIDs = append(q.ScopeIDs, n)
		}
		if len(q.ScopeIDs) > 1000 {
			return q, fail(400, "scope_ids 最多 1000 个")
		}
	}
	return q, nil
}

// upcoming returns the record IDs,
// expected trigger times and rule keys of the caller's visible records, ordered by due time.
func (a *App) upcoming(r *http.Request, plans []timePlan, q upcomingQuery) (upcomingResult, error) {
	ctx := r.Context()
	tx, ok := a.db(ctx).(pgx.Tx)
	if !ok {
		return upcomingResult{}, fmt.Errorf("upcoming requires a request transaction")
	}
	sub, err := taskSubject(ctx, tx, current(r).ID)
	if err != nil {
		return upcomingResult{}, err
	}
	scan := timeScan{app: a, tx: tx, sub: sub, preview: true}
	if err = tx.QueryRow(ctx, "select now()").Scan(&scan.now); err != nil {
		return upcomingResult{}, err
	}
	out := upcomingResult{From: scan.now, To: scan.now.Add(q.Within), Items: []upcomingItem{}}
	budget := upcomingMaxScan
	for _, p := range plans {
		if p.Plan.EventKey != "" {
			continue
		}
		d, err := a.decision(r, p.Plan.Form, "Q", nil)
		if err != nil {
			return out, err
		}
		if !d.Allowed {
			return out, fail(403, d.Reason)
		}
		if q.ScopeField != "" && !d.Fields[q.ScopeField].Visible {
			return out, fail(400, "scope_field 不是本表可读字段")
		}
		items, truncated, err := scan.upcomingPlan(r, p, q, out, &budget)
		if err != nil {
			return out, err
		}
		out.Items = append(out.Items, items...)
		out.Truncated = out.Truncated || truncated
	}
	slices.SortStableFunc(out.Items, func(x, y upcomingItem) int {
		if c := x.Due.Compare(y.Due); c != 0 {
			return c
		}
		if c := cmp.Compare(x.Record, y.Record); c != 0 {
			return c
		}
		return strings.Compare(x.Kind, y.Kind)
	})
	if len(out.Items) > q.Limit {
		out.Items, out.Truncated = out.Items[:q.Limit], true
	}
	return out, nil
}

func (s timeScan) upcomingPlan(r *http.Request, p timePlan, q upcomingQuery, window upcomingResult, budget *int) ([]upcomingItem, bool, error) {
	ctx := r.Context()
	loc, err := time.LoadLocation(p.Plan.Zone)
	if err != nil {
		return nil, false, err
	}
	var items []upcomingItem
	var after int64
	for {
		ids, err := s.upcomingCandidates(r, p.Plan, q, window, after)
		if err != nil {
			return nil, false, err
		}
		for _, id := range ids {
			if *budget == 0 {
				return items, true, nil
			}
			*budget--
			src, err := s.source(ctx, p.Plan, id)
			if err != nil {
				return nil, false, err
			}
			if !src.Eligible {
				continue
			}
			for _, kind := range p.kinds() {
				due, ok := nextOccurrence(p.Plan, src, kind, window.From, q.First)
				if ok && !due.After(window.To) {
					items = append(items, upcomingItem{RuleID: p.ID, Rule: p.Plan.Code, Form: p.Plan.Form, Record: id, Kind: kind, Due: due.In(loc)})
				}
			}
		}
		if len(ids) < upcomingPage {
			return items, false, nil
		}
		after = ids[len(ids)-1]
	}
}

// upcomingCandidates narrows the rows with the caller's list read scope and the rule's condition.
// For one-time rules on a single anchor field the window is applied by day with two days of slack
// (time zones, DST); every candidate is re-evaluated exactly by timeScan.source.
func (s timeScan) upcomingCandidates(r *http.Request, p timerule.Plan, q upcomingQuery, window upcomingResult, after int64) ([]int64, error) {
	args := []any{after, jsonArgs(p.Arguments)}
	where, more, err := s.app.scope(r, p.Form, "Q", len(args))
	if err != nil {
		return nil, err
	}
	args = append(args, more...)
	condition := strings.ReplaceAll(p.Predicate, "($1)", "d")
	if p.Active != "" {
		condition += " and lower(d." + meta.Quote(p.Active) + "::text) in ('y','true','1')"
	}
	sql := "select d.id from (select * from " + meta.DataRelation(r.Context(), p.Form) + " where " + where + ") d where d.id>$1 and $2::jsonb is not null and coalesce((" + condition + "),false)"
	if p.Tenant {
		args = append(args, s.sub.TenantID)
		sql += fmt.Sprintf(" and d.sys_client_id=$%d", len(args))
	}
	if q.ScopeField != "" {
		args = append(args, q.ScopeIDs)
		sql += fmt.Sprintf(" and d.%s=any($%d::bigint[])", meta.Quote(q.ScopeField), len(args))
	}
	if p.Period == "once" && p.AnchorField != "" && len(p.OffsetPath) == 0 {
		text := func(field string) string { return "(to_jsonb(d)->>'" + field + "')" }
		anchor := "case when " + text(p.AnchorField) + " ~ '^\\d{4}-\\d{2}-\\d{2}' then left(" + text(p.AnchorField) + ",10)::date end"
		offset := strconv.Itoa(p.Offset) + "::numeric"
		if p.OffsetField != "" {
			offset = "case when " + text(p.OffsetField) + " ~ '^\\d+(\\.0*)?$' then " + text(p.OffsetField) + "::numeric end"
		}
		factor := map[string]string{"days": "1", "hours": "(1/24.0)", "minutes": "(1/1440.0)"}[p.Unit]
		sign := ""
		if p.Before {
			sign = "-"
		}
		var shifts []string
		for _, kind := range (timePlan{Plan: p}).kinds() {
			shift := sign + "(" + offset + ")*" + factor
			if kind == "escalate" {
				shift = strconv.Itoa(p.EscalateMinutes) + "/1440.0"
			}
			if !slices.Contains(shifts, shift) {
				shifts = append(shifts, shift)
			}
		}
		args = append(args, window.From.UTC().Format(time.DateOnly), window.To.Sub(window.From).Hours()/24)
		var terms []string
		for _, shift := range shifts {
			terms = append(terms, fmt.Sprintf("((%s)-$%d::date)+(%s) between -2 and $%d::float8+2", anchor, len(args)-1, shift, len(args)))
		}
		sql += " and (" + strings.Join(terms, " or ") + ")"
	}
	args = append(args, upcomingPage)
	rows, err := s.tx.Query(r.Context(), sql+fmt.Sprintf(" order by d.id limit $%d", len(args)), args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

// nextOccurrence is the first occurrence at or after from (periodic rules), or the record's first
// occurrence when first is set or the rule runs once. ok is false when that occurrence has passed.
func nextOccurrence(p timerule.Plan, src timeSource, kind string, from time.Time, first bool) (time.Time, bool) {
	due := p.Occurrence(src.Anchor, src.Offset, 0, kind)
	if first || p.Period == "once" || !due.Before(from) {
		return due, !due.Before(from)
	}
	// Start just below the estimated ordinal; ordinals always refer to the original anchor.
	k := 0
	switch gap := from.Sub(due); p.Period {
	case "daily":
		k = int(gap/(24*time.Hour)) - 1
	case "weekly":
		k = int(gap/(7*24*time.Hour)) - 1
	case "monthly":
		k = (from.Year()-due.Year())*12 + int(from.Month()) - int(due.Month()) - 2
	}
	for k = max(k, 0); ; k++ {
		if due = p.Occurrence(src.Anchor, src.Offset, k, kind); !due.Before(from) {
			return due, true
		}
	}
}
