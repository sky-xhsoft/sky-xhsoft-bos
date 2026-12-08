package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/report"
	"xh-sky/server/internal/system"
)

type reportJob struct{ app *App }

type reportSnapshotSource struct {
	Table           string  `json:"table"`
	IDs             []int64 `json:"ids"`
	Fields          []int64 `json:"fields,omitempty"`
	ReferenceDigest string  `json:"reference_digest,omitempty"`
}

func (j reportJob) QueueID() int64 { return reportQueue }

func reportWorkerRequest(ctx context.Context, tx pgx.Tx, sub system.Subject) *http.Request {
	ctx = context.WithValue(context.WithValue(ctx, transactionKey{}, tx), userKey, identity{ID: sub.UserID})
	r, _ := http.NewRequestWithContext(system.WithTx(ctx, tx), "POST", reportQueryPath, nil)
	return reportPublishedRequest(r)
}

func (j reportJob) AuthorizeJob(ctx context.Context, tx pgx.Tx, sub system.Subject, raw json.RawMessage) error {
	var input reportJobInput
	if err := json.Unmarshal(raw, &input); err != nil {
		return err
	}
	_, err := j.app.reportSource(reportWorkerRequest(ctx, tx, sub), input.TemplateID)
	return err
}

func (j reportJob) Run(ctx context.Context, tx pgx.Tx, rc system.RunContext) (system.JobResult, error) {
	start := time.Now()
	var input reportJobInput
	if err := json.Unmarshal(rc.Params, &input); err != nil {
		return system.JobResult{}, err
	}
	r := reportWorkerRequest(ctx, tx, rc.Subject)
	_, prepared, err := j.app.reportPrepare(r, input.TemplateID, input.reportQueryInput, false)
	if err != nil {
		return system.JobResult{}, reportJobError(err)
	}
	now := time.Now()
	source := reportSnapshotSource{Table: prepared.source, IDs: []int64{}}
	data, pivot, sourceRows, err := j.app.reportCreateCube(r, tx, rc, prepared, input.Conditions, now, &source)
	if errors.Is(err, report.ErrCubeSize) {
		return system.JobResult{}, &system.Error{Message: err.Error()}
	}
	if err != nil {
		return system.JobResult{}, reportJobError(err)
	}
	name := prepared.cube.Name
	filename := fmt.Sprintf("%s-%s-%s.cus", name, now.Format("20060102-150405"), rc.RunID)
	err = reportStoreReportResult(ctx, tx, rc, input.TemplateID, filename, data, pivot, now, time.Since(start).Milliseconds(), sourceRows, reportQuota, &source)
	if err != nil {
		return system.JobResult{}, err
	}
	return system.JobResult{Message: "已生成“" + name + "”，可在当前模板的历史查询结果中查看。"}, nil
}

func (a *App) reportCreateCube(r *http.Request, tx pgx.Tx, rc system.RunContext, prepared reportPreparedReport,
	conditions map[string]any, now time.Time, source *reportSnapshotSource,
) ([]byte, []byte, int64, error) {
	ctx := r.Context()
	id, err := strconv.ParseInt(rc.RunID, 10, 64)
	if err != nil {
		return nil, nil, 0, err
	}
	var owner string
	if err = tx.QueryRow(ctx, "select display_name from xhsky_user where id=$1", rc.Subject.UserID).Scan(&owner); err != nil {
		return nil, nil, 0, err
	}
	filter := ""
	if len(conditions) > 0 {
		raw, err := json.Marshal(conditions)
		if err != nil {
			return nil, nil, 0, err
		}
		filter = string(raw)
	}
	rows, err := tx.Query(ctx, prepared.sql, prepared.args...)
	if err != nil {
		return nil, nil, 0, err
	}
	defer rows.Close()
	referencesHash := sha256.New()
	source.Fields = prepared.snapshot.fields
	columns := len(prepared.cube.Dimensions) + len(prepared.cube.ValueColumns)
	values := make([]*string, max(columns, 1))
	targets := make([]any, len(values)+2)
	for i := range values {
		targets[i] = &values[i]
	}
	var factID int64
	var references []*string
	targets[len(values)] = &factID
	targets[len(values)+1] = &references
	var count int64
	info := report.CubeInfo{RunID: id, Grade: prepared.grade, Owner: owner, Filter: filter, ServerURL: os.Getenv("XHSKY_ORIGIN"), Created: now}
	return report.SaveCube(ctx, prepared.cube, info, func() ([]*string, error) {
		if !rows.Next() {
			if err := rows.Err(); err != nil {
				return nil, err
			}
			source.ReferenceDigest = hex.EncodeToString(referencesHash.Sum(nil))
			return nil, io.EOF
		}
		count++
		if count > prepared.maxRows {
			return nil, fail(422, fmt.Sprintf("事实数据超过%d行，请缩小过滤范围", prepared.maxRows))
		}
		if err := rows.Scan(targets...); err != nil {
			return nil, err
		}
		for i, column := range prepared.snapshot.references {
			if references[i] == nil && values[column] != nil {
				return nil, reportSnapshotDenied()
			}
		}
		reportReferenceDigest(referencesHash, references)
		source.IDs = append(source.IDs, factID)
		return values[:columns], nil
	})
}

func reportJobError(err error) error {
	var e *apiError
	if errors.As(err, &e) {
		return &system.Error{Message: e.message}
	}
	return err
}

func reportStoreReportResult(ctx context.Context, tx pgx.Tx, rc system.RunContext, id int64, filename string, data, pivot []byte,
	at time.Time, duration, sourceRows, quota int64, source *reportSnapshotSource) error {
	sub := rc.Subject
	if _, err := tx.Exec(ctx, "select pg_advisory_xact_lock(hashtextextended($1,0))",
		fmt.Sprint("ba-report-quota:", sub.TenantID, ":", sub.UserID)); err != nil {
		return err
	}
	used, err := reportBytes(ctx, tx, sub)
	if err != nil {
		return err
	}
	if int64(len(data))+int64(len(pivot)) > quota-used {
		return &system.Error{Message: "报表空间不足，请删除不再需要的历史结果后重试"}
	}
	tag, err := tx.Exec(ctx, `update xhsky_ba_report_result set filename=$5,content=$6,created_at=$7,pivot=$8,source_facts=$9
		where tenant_id=$1 and actor_id=$2 and template_id=$3 and run_id=$4 and created_at is null`,
		sub.TenantID, sub.UserID, id, rc.RunID, filename, data, at, pivot, source)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errors.New("report job has no pending result")
	}
	return reportRecordReportStatistics(ctx, tx, sub, id, duration, sourceRows)
}

func reportRecordReportStatistics(ctx context.Context, tx pgx.Tx, sub system.Subject, id, duration, rows int64) error {
	_, err := tx.Exec(ctx, `insert into xhsky_ba_report_statistics as s
		(tenant_id,actor_id,template_id,run_count,total_ms,total_rows,last_ms,last_rows)
		values($1,$2,$3,1,$4,$5,$4,$5)
		on conflict(tenant_id,actor_id,template_id) do update set
		run_count=s.run_count+1,total_ms=s.total_ms+excluded.total_ms,total_rows=s.total_rows+excluded.total_rows,
		last_ms=excluded.last_ms,last_rows=excluded.last_rows`, sub.TenantID, sub.UserID, id, duration, rows)
	return err
}

func reportBytes(ctx context.Context, tx pgx.Tx, sub system.Subject) (int64, error) {
	var used int64
	err := tx.QueryRow(ctx, `select coalesce(sum(size_bytes::bigint+coalesce(octet_length(pivot),0)),0) from xhsky_ba_report_result
		where tenant_id=$1 and actor_id=$2 and size_bytes>0`, sub.TenantID, sub.UserID).Scan(&used)
	return used, err
}

type reportHistoryItem struct {
	RunID   string     `json:"run_id"`
	Name    string     `json:"name"`
	Size    int64      `json:"size_bytes"`
	Created *time.Time `json:"created_at"`
	Status  string     `json:"status"`
	Message string     `json:"message,omitempty"`
	Pivot   bool       `json:"pivot"`
}

type reportStatistics struct {
	LastMS      int64 `json:"last_ms"`
	LastRows    int64 `json:"last_rows"`
	AverageMS   int64 `json:"average_ms"`
	AverageRows int64 `json:"average_rows"`
}

func (a *App) reportHistory(w http.ResponseWriter, r *http.Request) error {
	r = reportPublishedRequest(r)
	id, err := rowID(r.PathValue("id"))
	if err != nil {
		return err
	}
	source, err := a.reportSource(r, id)
	if err != nil {
		return err
	}
	ctx := r.Context()
	tx := a.db(ctx).(pgx.Tx)
	sub, err := taskSubject(ctx, tx, current(r).ID)
	if err != nil {
		return err
	}
	used, err := reportBytes(ctx, tx, sub)
	if err != nil {
		return err
	}
	var stats reportStatistics
	err = tx.QueryRow(ctx, `select last_ms,last_rows,total_ms/run_count,total_rows/run_count from xhsky_ba_report_statistics
		where tenant_id=$1 and actor_id=$2 and template_id=$3`, sub.TenantID, sub.UserID, id).
		Scan(&stats.LastMS, &stats.LastRows, &stats.AverageMS, &stats.AverageRows)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	rows, err := tx.Query(ctx, `select f.run_id::text,coalesce(f.filename,''),f.size_bytes,f.created_at,j.status,coalesce(j.message,''),f.pivot is not null
		from xhsky_ba_report_result f join xhsky_c_job_run j on j.id=f.run_id
		where f.tenant_id=$1 and f.actor_id=$2 and f.template_id=$3 and (f.size_bytes>0 or f.created_at is null)
		order by f.run_id desc`, sub.TenantID, sub.UserID, id)
	if err != nil {
		return err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[reportHistoryItem])
	if err != nil {
		return err
	}
	write(w, 200, map[string]any{"items": items, "statistics": stats, "can_download": a.reportDownloadAllowed(r, id, source.Name),
		"quota": map[string]any{"total_bytes": reportQuota, "used_bytes": used, "remaining_bytes": max(0, reportQuota-used), "source": "default"}})
	return nil
}

func (a *App) reportFile(w http.ResponseWriter, r *http.Request) error {
	return a.reportAccessReportFile(w, r, false)
}

func (a *App) reportDelete(w http.ResponseWriter, r *http.Request) error {
	return a.reportAccessReportFile(w, r, true)
}

const reportOwnReportFile = " where tenant_id=$1 and actor_id=$2 and template_id=$3 and run_id=$4 and size_bytes>0"

func (a *App) reportSnapshotRowsAllowed(r *http.Request, table, action string, source *reportSnapshotSource) (bool, error) {
	if source == nil || source.Table != table || source.IDs == nil {
		return false, nil
	}
	where, args, err := a.scope(r, table, action, 1)
	if err != nil {
		return false, err
	}
	id := meta.Quote(table) + ".id"
	sql := "select not exists(select unnest($1::bigint[]) except select " + id +
		" from " + meta.DataRelation(r.Context(), table) + " where " + id + "=any($1) and (" + where + "))"
	var allowed bool
	err = a.db(r.Context()).QueryRow(r.Context(), sql, append([]any{source.IDs}, args...)...).Scan(&allowed)
	return allowed, err
}

func (a *App) reportResultAccess(r *http.Request) (*Model, int64, []any, error) {
	r = reportPublishedRequest(r)
	id, err := rowID(r.PathValue("id"))
	if err != nil {
		return nil, 0, nil, err
	}
	if err = a.authorizeRecord(r, reportTemplate, "Q", id); err != nil {
		return nil, 0, nil, err
	}
	run, err := rowID(r.PathValue("run"))
	if err != nil {
		return nil, 0, nil, err
	}
	source, err := a.reportSource(r, id)
	if err != nil {
		return nil, 0, nil, err
	}
	ctx := r.Context()
	tx := a.db(ctx).(pgx.Tx)
	sub, err := taskSubject(ctx, tx, current(r).ID)
	if err != nil {
		return nil, 0, nil, err
	}
	return source, id, []any{sub.TenantID, sub.UserID, id, run}, nil
}

func (a *App) reportAccessReportFile(w http.ResponseWriter, r *http.Request, remove bool) error {
	r = reportPublishedRequest(r)
	source, id, args, err := a.reportResultAccess(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	tx := a.db(ctx).(pgx.Tx)
	if remove {
		tag, err := tx.Exec(ctx, "update xhsky_ba_report_result set filename=null,content=null,pivot=null,source_facts=null"+reportOwnReportFile, args...)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return fail(404, "报表结果不存在")
		}
		write(w, http.StatusOK, map[string]bool{"deleted": true})
		return nil
	}
	var filename string
	var data, snapshot []byte
	var facts *reportSnapshotSource
	err = tx.QueryRow(ctx, "select filename,content,pivot,source_facts from xhsky_ba_report_result"+reportOwnReportFile, args...).Scan(&filename, &data, &snapshot, &facts)
	if errors.Is(err, pgx.ErrNoRows) {
		return fail(404, "报表结果不存在")
	}
	if err != nil {
		return err
	}
	allowed, err := a.reportSnapshotRowsAllowed(r, source.Name, "Q", facts)
	if err != nil {
		return err
	}
	if !allowed {
		return fail(403, "历史结果的来源记录当前不可读取，请重新查询")
	}
	disposition := "inline"
	contentType := "text/html; charset=utf-8"
	cube := strings.HasSuffix(filename, ".cus")
	if cube || r.URL.Query().Get("download") == "1" {
		if !a.reportDownloadAllowed(r, id, source.Name) {
			return fail(403, "没有导出此报表结果的权限")
		}
		allowed, err = a.reportSnapshotRowsAllowed(r, source.Name, "X", facts)
		if err != nil {
			return err
		}
		if !allowed {
			return fail(403, "历史结果的来源记录当前不可导出，请重新查询")
		}
		disposition = "attachment"
	}
	if cube {
		pivot, err := report.ReadCube(snapshot)
		if err != nil {
			return reportSnapshotDenied()
		}
		if err = a.reportSnapshotFieldsAllowed(r, id, source, facts, pivot); err != nil {
			return err
		}
		contentType = "application/x-7z-compressed"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": filename}))
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'self'; sandbox")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	_, err = w.Write(data)
	return err
}
