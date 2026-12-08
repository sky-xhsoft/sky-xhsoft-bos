package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/report"
	"xh-sky/server/internal/system"
)

const reportQueryPath = "/api/e/report-query/"
const reportHandler = "ba.report"
const reportQueue int64 = 120283
const reportQuota int64 = 200 * 1024 * 1024

type reportChoice struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type reportQueryInput struct {
	Revision   int64          `json:"revision"`
	Conditions map[string]any `json:"conditions"`
	Dimensions []int64        `json:"dimension_ids,omitempty"`
}

type reportJobInput struct {
	TemplateID int64 `json:"template_id"`
	reportQueryInput
}

func (a *App) registerBAReportQuery() {
	a.route("GET "+reportQueryPath+"{id}", true, a.reportQuery)
	a.route("POST "+reportQueryPath+"{id}/jobs", true, a.reportSubmit)
	a.route("POST "+reportQueryPath+"{id}/quick-export", true, a.reportQuickExport)
	a.route("GET "+reportQueryPath+"{id}/history", true, a.reportHistory)
	a.route("GET "+reportQueryPath+"{id}/history/{run}", true, a.reportFile)
	a.route("DELETE "+reportQueryPath+"{id}/history/{run}", true, a.reportDelete)
	a.route("GET "+reportQueryPath+"{id}/history/{run}/pivot", true, a.reportPivotMetadata)
	a.route("POST "+reportQueryPath+"{id}/history/{run}/pivot", true, a.reportPivotResult)
	a.route("POST "+reportQueryPath+"{id}/history/{run}/pivot/export", true, a.reportPivotResult)
	a.route("GET "+reportQueryPath+"{id}/history/{run}/pivot/members/{dimension}", true, a.reportPivotMembers)
}

func reportPublishedRequest(r *http.Request) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), reportPublishedKey{}, true))
}

func (a *App) reportSource(r *http.Request, id int64) (*Model, error) {
	if err := a.reportAllowMenu(r, fmt.Sprint("ba_report_", id)); err != nil {
		return nil, err
	}
	m, err := a.reportModel(r, reportTemplate, "Q")
	if err != nil {
		return nil, err
	}
	if f := m.field("sys_table_id"); f == nil || f.Expr == "" {
		return nil, fail(403, "报表事实表不可访问")
	}
	var source string
	if err = a.db(r.Context()).QueryRow(r.Context(), `select lower(t.name)
		from xhsky_meta_runtime.re_v_cxtab x join xhsky_meta_runtime.sys_table t on t.id=x.sys_table_id
		where x.id=$1`, id).Scan(&source); err != nil {
		return nil, err
	}
	return a.reportModel(r, source, "Q")
}

func (a *App) reportQuery(w http.ResponseWriter, r *http.Request) error {
	r = reportPublishedRequest(r)
	id, err := rowID(r.PathValue("id"))
	if err != nil {
		return err
	}
	source, err := a.reportSource(r, id)
	if err != nil {
		return err
	}
	sub, err := taskSubject(r.Context(), a.db(r.Context()).(pgx.Tx), current(r).ID)
	if err != nil {
		return err
	}
	choices, group, err := a.reportChoices(r, id)
	if err != nil {
		return err
	}
	// A managed entrance may authorize just this template in a business subsystem.
	// Keep preferences and the template picker inside that same navigation scope.
	if len(choices) > 1 {
		if _, err := a.reportNavigationSource(r, 0); err != nil {
			if !managedDenied(err) {
				return err
			}
			choices = slices.DeleteFunc(choices, func(c reportChoice) bool { return c.ID != id })
		}
	}
	selected := id
	if r.URL.Query().Get("template") == "" && id == group {
		var latest string
		err = a.db(r.Context()).QueryRow(r.Context(), `select value from ad_user_pref
			where sys_user_id=$1 and module=$2 and name=$3`,
			sub.UserID, reportHandler, reportPreferenceKey(sub, group)).Scan(&latest)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		for _, choice := range choices {
			if fmt.Sprint(choice.ID) == latest {
				selected = choice.ID
			}
		}
	} else if raw := r.URL.Query().Get("template"); raw != "" {
		selected, err = rowID(raw)
		if err != nil {
			return err
		}
		allowed := false
		for _, choice := range choices {
			allowed = allowed || selected == choice.ID
		}
		if !allowed {
			return fail(403, "模板不属于当前报表或不可访问")
		}
	}
	v, err := a.reportReadDefinitionWithIDs(r, selected, true)
	if err != nil {
		return err
	}
	conditions, err := a.reportConditions(r, source, v)
	if err != nil {
		return err
	}
	limit, err := a.reportDimensionLimit(r, selected)
	if err != nil {
		return err
	}
	dimensions := reportActiveDimensions(v.Dimensions)
	selection := []int64{}
	if limit > 0 {
		selection, err = a.reportPreferredDimensions(r, sub, selected, dimensions, limit)
		if err != nil {
			return err
		}
	}
	var description string
	template, err := a.reportModel(r, reportTemplate, "Q")
	if err != nil {
		return err
	}
	if f := template.field("description"); f != nil && f.Expr != "" {
		err = a.db(r.Context()).QueryRow(r.Context(), "select coalesce(description,'') from xhsky_meta_runtime.re_v_cxtab where id=$1", selected).Scan(&description)
		if err != nil {
			return err
		}
	}
	write(w, 200, map[string]any{"id": selected, "name": v.Name, "description": description, "templates": choices,
		"revision": v.Revision, "conditions": conditions, "can_modify": a.reportDefinitionAccess(r, selected, "M") == nil,
		"dimensions": dimensions, "dimension_limit": limit, "preferred_dimensions": selection,
		"can_export": v.CanExport, "warnings": v.Warnings, "runtime_status": v.RuntimeStatus})
	return nil
}

func (a *App) reportChoices(r *http.Request, id int64) ([]reportChoice, int64, error) {
	var group, table int64
	err := a.db(r.Context()).QueryRow(r.Context(), `select coalesce(ba_parent_id,id),sys_table_id
		from xhsky_meta_runtime.re_v_cxtab where id=$1`, id).Scan(&group, &table)
	if err != nil {
		return nil, 0, err
	}
	where, args, err := a.scope(r, reportTemplate, "Q", 0)
	if err != nil {
		return nil, 0, err
	}
	rows, err := a.db(r.Context()).Query(r.Context(), `select id,name from xhsky_meta_runtime.re_v_cxtab where isactive='Y' and reporttype=(select template_use from xhsky_meta_runtime.sys_report_navigation where source_key='report.catalog')`+
		" and ("+where+") and coalesce(ba_parent_id,id)=$"+fmt.Sprint(len(args)+1)+
		" and sys_table_id=$"+fmt.Sprint(len(args)+2)+" order by (ba_parent_id is not null),orderno nulls last,id",
		append(args, group, table)...)
	if err != nil {
		return nil, 0, err
	}
	choices, err := pgx.CollectRows(rows, pgx.RowToStructByPos[reportChoice])
	return choices, group, err
}

func (a *App) reportPrepare(r *http.Request, id int64, input reportQueryInput, quick bool) (report.DefinitionView, reportPreparedReport, error) {
	v := report.DefinitionView{}
	if err := a.reportAllowMenu(r, fmt.Sprint("ba_report_", id)); err != nil {
		return v, reportPreparedReport{}, err
	}
	v, err := a.reportReadDefinitionWithIDs(r, id, !quick)
	if err != nil {
		return v, reportPreparedReport{}, err
	}
	if input.Conditions == nil {
		input.Conditions = map[string]any{}
	}
	if !quick {
		limit, err := a.reportDimensionLimit(r, id)
		if err != nil {
			return v, reportPreparedReport{}, err
		}
		v.Dimensions, err = reportSelectDimensions(reportActiveDimensions(v.Dimensions), limit, input.Dimensions)
		if err != nil {
			return v, reportPreparedReport{}, err
		}
	}
	mode := reportMode{export: quick, quick: quick, cube: !quick}
	query, err := a.reportPrepareReport(r, id, v, report.RunInput{Revision: input.Revision}, input.Conditions, mode)
	return v, query, err
}

func (a *App) reportSubmit(w http.ResponseWriter, r *http.Request) error {
	r = reportPublishedRequest(r)
	id, err := rowID(r.PathValue("id"))
	if err != nil {
		return err
	}
	var input reportQueryInput
	if err = decode(w, r, &input); err != nil {
		return err
	}
	// Materialize defaults in the queued input, including the first date range.
	if input.Conditions == nil {
		input.Conditions = map[string]any{}
	}
	if _, _, err = a.reportPrepare(r, id, input, false); err != nil {
		return err
	}
	ctx := r.Context()
	tx := a.db(ctx).(pgx.Tx)
	sub, err := taskSubject(ctx, tx, current(r).ID)
	if err != nil {
		return err
	}
	key := r.Header.Get("Idempotency-Key")
	if key == "" || len(key) > 150 {
		return fail(422, "请提供有效的 Idempotency-Key")
	}
	params, err := json.Marshal(reportJobInput{id, input})
	if err != nil {
		return err
	}
	run, err := a.System.EnqueueTx(ctx, tx, system.EnqueueRequest{Subject: sub, QueueID: reportQueue, HandlerKey: reportHandler,
		HandlerVersion: "1", Params: params, IdempotencyKey: "ba.report:" + key})
	if err != nil {
		return systemError(err)
	}
	_, err = tx.Exec(ctx, `insert into xhsky_ba_report_result(run_id,tenant_id,actor_id,template_id)
		values($1,$2,$3,$4) on conflict(run_id) do nothing`, run.RunID, sub.TenantID, sub.UserID, id)
	if err != nil {
		return err
	}
	if err = reportRememberTemplate(ctx, tx, sub, id); err != nil {
		return err
	}
	if len(input.Dimensions) > 0 {
		value, err := json.Marshal(input.Dimensions)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `insert into ad_user_pref(sys_user_id,module,name,value) values($1,'cxtabdim',$2,$3)
			on conflict(sys_user_id,module,name) do update set value=excluded.value`, sub.UserID, reportPreferenceKey(sub, id), string(value))
		if err != nil {
			return err
		}
	}
	write(w, http.StatusAccepted, run)
	return nil
}

func (a *App) reportDimensionLimit(r *http.Request, id int64) (int, error) {
	var limit int
	err := a.db(r.Context()).QueryRow(r.Context(), "select user_dims from xhsky_meta_runtime.re_v_cxtab where id=$1", id).Scan(&limit)
	return limit, err
}

func reportActiveDimensions(dimensions []report.Dimension) []report.Dimension {
	active := []report.Dimension{}
	for _, axis := range []string{"V", "H", "P"} {
		for _, d := range dimensions {
			if d.Active == "Y" && d.Position == axis {
				active = append(active, d)
			}
		}
	}
	return active
}

func reportSelectDimensions(active []report.Dimension, limit int, ids []int64) ([]report.Dimension, error) {
	if ids == nil && (limit == 0 || len(active) <= limit) {
		return active, nil
	}
	if (len(ids) == 0 && len(active) != 0) || (limit != 0 && len(ids) > limit) {
		return nil, fail(422, fmt.Sprintf("请选择参与透视的维度（最多 %d 项）", limit))
	}
	selected := []report.Dimension{}
	for _, d := range active {
		if slices.Contains(ids, d.ID) {
			selected = append(selected, d)
		}
	}
	if len(selected) != len(ids) {
		return nil, fail(422, "选择包含重复或不可用的维度")
	}
	return selected, nil
}

func (a *App) reportPreferredDimensions(r *http.Request, sub system.Subject, id int64, active []report.Dimension, limit int) ([]int64, error) {
	var value string
	err := a.db(r.Context()).QueryRow(r.Context(), `select value from ad_user_pref
		where sys_user_id=$1 and module='cxtabdim' and name=$2`, sub.UserID, reportPreferenceKey(sub, id)).Scan(&value)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	ids := []int64{}
	if json.Unmarshal([]byte(value), &ids) == nil && len(ids) > 0 {
		if _, err = reportSelectDimensions(active, limit, ids); err == nil {
			return ids, nil
		}
	}
	ids = []int64{}
	for _, d := range active[:min(limit, len(active))] {
		ids = append(ids, d.ID)
	}
	return ids, nil
}

func (a *App) reportQuickExport(w http.ResponseWriter, r *http.Request) error {
	started := time.Now()
	r = reportPublishedRequest(r)
	id, err := rowID(r.PathValue("id"))
	if err != nil {
		return err
	}
	var input reportQueryInput
	if err = decode(w, r, &input); err != nil {
		return err
	}
	v, prepared, err := a.reportPrepare(r, id, input, true)
	if err != nil {
		return err
	}
	out, err := a.reportReadReport(r, v, prepared)
	if err != nil {
		return err
	}
	ctx := r.Context()
	tx := a.db(ctx).(pgx.Tx)
	sub, err := taskSubject(ctx, tx, current(r).ID)
	if err != nil {
		return err
	}
	if err = reportRecordReportStatistics(ctx, tx, sub, id, time.Since(started).Milliseconds(), out.SourceRows); err != nil {
		return err
	}
	if err = reportRememberTemplate(ctx, tx, sub, id); err != nil {
		return err
	}
	return reportWriteExport(w, "csv", out, true)
}

func reportPreferenceKey(sub system.Subject, group int64) string {
	return fmt.Sprint(sub.TenantID, ":", group)
}

func reportRememberTemplate(ctx context.Context, tx pgx.Tx, sub system.Subject, id int64) error {
	var group int64
	if err := tx.QueryRow(ctx, "select coalesce(ba_parent_id,id) from xhsky_meta_runtime.re_v_cxtab where id=$1", id).Scan(&group); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `insert into ad_user_pref(sys_user_id,module,name,value) values($1,$2,$3,$4)
		on conflict(sys_user_id,module,name) do update set value=excluded.value`,
		sub.UserID, reportHandler, reportPreferenceKey(sub, group), fmt.Sprint(id))
	return err
}

func (a *App) reportDownloadAllowed(r *http.Request, id int64, table string) bool {
	return a.authorizeRecord(r, reportTemplate, "X", id) == nil && a.allow(r, table, "X") == nil
}
