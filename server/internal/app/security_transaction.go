package app

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"xh-sky/server/internal/formrules"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
	"xh-sky/server/internal/system"
)

type transactionKey struct{}

func (a *App) db(ctx context.Context) security.DB {
	if db, ok := ctx.Value(transactionKey{}).(security.DB); ok {
		return db
	}
	return a.DB
}

type bufferedResponse struct {
	header http.Header
	body   bytes.Buffer
	status int
}

func (b *bufferedResponse) Header() http.Header { return b.header }
func (b *bufferedResponse) WriteHeader(status int) {
	if b.status == 0 {
		b.status = status
	}
}
func (b *bufferedResponse) Write(data []byte) (int, error) {
	if b.status == 0 {
		b.status = 200
	}
	return b.body.Write(data)
}

// Policy mutations hold the version lock exclusively. C runtime controls use a
// shared lock so cancellation can reach a running handler holding that same barrier.
// Authorization, metadata and data stay in one transaction through commit.
func (a *App) withSnapshot(w http.ResponseWriter, r *http.Request, fn func(http.ResponseWriter, *http.Request) error) error {
	// C registers concrete data routes, so net/http has no {table} path variable.
	if r.PathValue("table") == "" && strings.HasPrefix(r.URL.Path, "/api/data/") {
		r.SetPathValue("table", strings.Split(strings.TrimPrefix(r.URL.Path, "/api/data/"), "/")[0])
	}
	draftEditor := strings.HasPrefix(r.URL.Path, "/api/e/config/") && !strings.HasSuffix(r.URL.Path, "/run") &&
		!strings.HasSuffix(r.URL.Path, "/export") && !strings.HasSuffix(r.URL.Path, "/plan")
	draftEditor = draftEditor || strings.HasPrefix(r.URL.Path, "/api/e/queries/") && strings.HasSuffix(r.URL.Path, "/definition")
	draftEditor = draftEditor || strings.HasPrefix(r.URL.Path, "/api/bc/") && (strings.HasSuffix(r.URL.Path, "/file") || strings.HasSuffix(r.URL.Path, "/sync"))
	draftEditor = draftEditor || strings.HasPrefix(r.URL.Path, "/api/b/permissions/") && meta.IsConfiguration(r.PathValue("table"))
	draftEditor = draftEditor || strings.HasPrefix(r.URL.Path, "/api/d/templates/")
	if r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/e/") && r.URL.Query().Get("published") == "1" {
		draftEditor = false
	}
	sourceTable := r.URL.Query().Get("source_table")
	draftData := meta.IsConfiguration(r.PathValue("table")) && strings.HasPrefix(r.URL.Path, "/api/data/") &&
		(sourceTable == "" || meta.IsConfiguration(sourceTable))
	draftReference := strings.HasPrefix(r.URL.Path, "/api/references/") && meta.IsConfiguration(sourceTable)
	if draftEditor || draftData || draftReference {
		r = r.WithContext(meta.WithDraftData(r.Context()))
	}
	policyWrite := r.Method != http.MethodGet
	if strings.HasPrefix(r.URL.Path, "/api/c/") && r.URL.Path != "/api/c/me/password" {
		policyWrite = false
	}
	// Image uploads and report execution write only application state under a shared policy snapshot.
	if r.URL.Path == uploadPath || strings.HasPrefix(r.URL.Path, reportQueryPath) {
		policyWrite = false
	}
	tx, e := security.BeginPolicy(r.Context(), a.DB, policyWrite)
	if e != nil {
		return e
	}
	defer tx.Rollback(r.Context())
	// Share the version pinned at the outer business lock with older read helpers.
	if _, e = meta.CommittedRegistry(r.Context(), tx); e != nil {
		return e
	}
	r = r.WithContext(system.WithTx(context.WithValue(r.Context(), transactionKey{}, tx), tx))
	initial, e := security.Version(r.Context(), tx)
	if e != nil {
		return e
	}
	w.Header().Set("X-XHSKY-Policy-Version", str(initial.Policy))
	w.Header().Set("X-XHSKY-Schema-Version", str(initial.Schema))
	w.Header().Set("X-XHSKY-Context-Version", str(initial.Context))
	// Recheck after acquiring the snapshot lock: a concurrent disable may have revoked this session.
	cookie, e := r.Cookie("xhsky_session")
	if e != nil {
		return fail(401, "请先登录")
	}
	tokenHash := hash(cookie.Value)
	var active bool
	e = tx.QueryRow(r.Context(), `select exists(select 1 from xhsky_session s join xhsky_user u on u.id=s.user_id
 where token_hash=$1 and u.isactive and s.expires_at>now())`, tokenHash).Scan(&active)
	if e != nil {
		return e
	}
	if !active {
		return fail(401, "会话已失效，请重新登录")
	}
	// Native procedures can modify forms other than the selected object. Keep
	// their reference checks bound to this actor and the transaction that wrote them.
	track := false
	if r.Method != http.MethodGet {
		track, e = formrules.TrackReferences(r.Context(), tx)
		if e != nil {
			return e
		}
	}
	buffer := &bufferedResponse{header: http.Header{}}
	if e = fn(buffer, r); e != nil {
		return e
	}
	if track {
		if e = formrules.CheckChangedReferences(r.Context(), tx, current(r).ID); e != nil {
			return e
		}
	}
	version, e := security.Version(r.Context(), tx)
	if e != nil {
		return e
	}
	if r.Method != http.MethodGet && (draftEditor || meta.IsConfiguration(r.PathValue("table"))) {
		buffer.header.Set("X-XHSKY-Metadata-Draft", "true")
	}
	buffer.header.Set("X-XHSKY-Policy-Version", str(version.Policy))
	buffer.header.Set("X-XHSKY-Schema-Version", str(version.Schema))
	buffer.header.Set("X-XHSKY-Context-Version", str(version.Context))
	// Throttle activity writes per session. The original fixed expiry is preserved.
	if _, e = tx.Exec(r.Context(), `update xhsky_session set last_active_at=clock_timestamp()
 where token_hash=$1 and (last_active_at is null or last_active_at < clock_timestamp()-interval '1 minute')`, tokenHash); e != nil {
		return e
	}
	if e = tx.Commit(r.Context()); e != nil {
		return e
	}
	// Publish bumps the schema version inside its savepoint. This covers command,
	// catalog action and direct publication, after the enclosing transaction commits.
	if version.Schema != initial.Schema {
		meta.MarkStale()
	}
	for key, values := range buffer.header {
		w.Header()[key] = values
	}
	if buffer.status == 0 {
		buffer.status = 200
	}
	w.WriteHeader(buffer.status)
	_, e = w.Write(buffer.body.Bytes())
	return e
}
