package app

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"xh-sky/server/internal/listops"
	"xh-sky/server/internal/system"
	"xh-sky/server/internal/workflow"
)

type App struct {
	System        *system.Service
	Workflow      *workflow.Runtime
	listopsConfig *listops.ConfigCache
	MutationHook  MutationHook
	DB            *pgxpool.Pool
	mux           *http.ServeMux
	mu            sync.Mutex
	attempts      map[string]attempt
}
type attempt struct {
	count int
	until time.Time
}
type identity struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	Name     string `json:"name"`
	CSRF     string `json:"csrf"`
}
type contextKey int

const userKey contextKey = 0

type apiError struct {
	status  int
	message string
}

func (e *apiError) Error() string       { return e.message }
func (e *apiError) StatusCode() int     { return e.status }
func (e *apiError) SafeMessage() string { return e.message }

func fail(status int, message string) error { return &apiError{status, message} }

func New(db *pgxpool.Pool) *App {
	a := &App{System: system.NewService(db), DB: db, mux: http.NewServeMux(), attempts: map[string]attempt{}, listopsConfig: listops.NewConfigCache()}
	a.System.ResolveReferences = a.systemResolveReferences
	a.System.ReferenceInputs = a.systemReferenceInputs
	a.mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), time.Second)
		defer cancel()
		if e := db.Ping(ctx); e != nil {
			write(w, 503, map[string]string{"status": "unavailable"})
			return
		}
		write(w, 200, map[string]string{"status": "ok"})
	})
	a.route("POST /api/login", false, a.login)
	a.route("GET /api/login/modules", false, a.loginModules)
	a.route("POST /api/logout", true, a.logout)
	a.route("GET /api/me", true, a.me)
	a.route("GET /api/menu", true, a.menu)
	a.route("POST /api/files", true, a.uploadFile)
	a.route("GET /api/files/{id}", true, a.readFile)
	for _, prefix := range []string{"forms", "fields"} {
		for _, method := range []string{"GET", "PUT", "DELETE"} {
			a.route(method+" /api/"+prefix+"/{id}/validation-rules", true, a.formRules)
		}
	}
	a.calcRoutes()
	a.stateRoutes()
	a.recordMergeRoutes()
	a.registerStudioRoutes()
	a.route("GET /api/forms/{id}/table-sql", true, a.formSQL)
	a.route("POST /api/forms/{id}/table-sql/{operation}", true, a.formSQL)
	a.route("GET /api/meta/{table}", true, a.metadata)
	a.route("GET /api/data/{table}", true, a.list)
	a.route("GET /api/data/{table}/{id}", true, a.get)
	a.route("GET /api/data/{table}/{id}/logs", true, a.objectHistory)
	a.route("GET /api/data/{table}/{id}/counts", true, a.recordCounts)
	a.route("GET /api/data/{table}/{id}/legend-choices", true, a.legendChoices)
	a.route("POST /api/references/{table}/selection-preview", true, a.referencePreview)
	a.route("POST /api/data/{table}", true, a.save)
	a.route("POST /api/data/{table}/initialize", true, a.initializeTableSQL)
	a.route("POST /api/data/{table}/{id}/submit", true, a.genericSubmit)
	a.route("POST /api/data/{table}/{id}/unsubmit", true, a.genericUnsubmit)
	a.route("POST /api/sms-report/{table}", true, func(w http.ResponseWriter, r *http.Request) error { return systemError(a.createSMSReport(w, r)) })
	a.route("GET /api/sms-report/{table}/groups", true, a.smsGroupOptions)
	a.route("PATCH /api/data/{table}/{id}", true, a.save)
	a.route("DELETE /api/data/{table}/{id}", true, a.remove)
	a.route("GET /api/references/{table}", true, a.references)
	a.route("GET /api/a/lists/{table}/scope", true, a.listScope)
	a.route("GET /api/favorites/manage", true, a.manageFavorites)
	a.route("POST /api/favorites/manage", true, a.manageFavorites)
	a.route("POST /api/w/favorites/reorder", true, a.reorderFavorites)
	a.route("GET /api/favorites", true, a.favorites)
	a.route("POST /api/favorites", true, a.favorites)
	a.route("DELETE /api/favorites/{table}", true, a.favorites)
	a.route("POST /api/views/{table}", true, a.views)
	a.route("GET /api/views/{table}/columns", true, a.viewColumns)
	a.route("GET /api/meta/{table}/tabs", true, a.recordTabs)
	a.registerCatalog()
	a.Workflow = workflow.NewRuntime(db)
	a.Workflow.BeforeSubmit = a.workflowChecks
	a.Workflow.DocumentLabels = a.workflowDocumentLabels
	a.Workflow.PhaseLabels = a.workflowPhaseLabels
	a.Workflow.StageAction = a.workflowStageAction
	a.Workflow.ManagedEvent = a.RunManagedEvent
	a.Workflow.StateOutcome = a.stateOutcome
	a.Workflow.Program = a.workflowProgram
	a.registerJobs()
	a.registerWorkflow()
	a.registerWorkflowRuntime()
	a.registerNotifications()
	a.registerListops()
	a.registerPrint()
	a.mountSystem()
	a.registerReportSubsystem()
	a.registerPortal()
	legacyActionApp.Store(a)
	return a
}

func (a *App) allow(r *http.Request, table, action string) error {
	d, e := a.decision(r, table, action, nil)
	if e != nil {
		return e
	}
	if !d.Allowed {
		return fail(403, d.Reason)
	}
	return nil
}

func (a *App) load(r *http.Request, action string) (*Model, error) {
	name := r.PathValue("table")
	if e := a.allow(r, name, action); e != nil {
		return nil, e
	}
	m, e := a.model(r.Context(), name)
	if e != nil {
		return nil, e
	}
	if e = catalogOperation(m.Name, action); e != nil {
		return nil, e
	}
	if !strings.Contains(m.Mask, action) {
		return nil, fail(403, "表读写规则不允许此操作")
	}
	if e = a.secureModel(r, m); e != nil {
		return nil, e
	}
	if e = a.resolveDefaults(r, m); e != nil {
		return nil, e
	}
	if e = a.systemMetadata(r, m); e != nil {
		return nil, e
	}
	return m, nil
}

func (a *App) metadata(w http.ResponseWriter, r *http.Request) error {
	m, e := a.loadViewForm(r)
	if e != nil {
		return e
	}
	if e = a.presentModel(r, m); e != nil {
		return e
	}
	write(w, 200, m)
	return nil
}

func (a *App) presentModel(r *http.Request, m *Model) error {
	var e error
	if e = a.personalViews(r, m); e != nil {
		return e
	}
	for _, c := range []string{"A", "M", "D", "S", "V", "U"} {
		if m.SourceKey == "" && a.allow(r, m.Name, c) != nil {
			m.Mask = strings.ReplaceAll(m.Mask, c, "")
		}
	}
	pruneLayouts(m)
	if e = a.presentation(r, m); e != nil {
		return e
	}
	// MQ tables do not gain generic create permission. This capability only
	// initializes the missing SQL companion through its checked parent context.
	m.InitializeEmpty = m.formRole == "catalog.table_sql" && m.UI["one-to-one"] == "table-sql" && strings.Contains(m.Mask, "M")
	if m.SourceKey != "" {
		return a.favoriteOptions(r, m)
	}
	if e = a.listOptionStyles(r.Context(), m); e != nil {
		return e
	}
	if m.SMSReport, e = a.smsReportAllowed(r.Context(), a.db(r.Context()), m.ID, current(r).ID); e != nil {
		return e
	}
	// Send availability with the existing list model and load the actual choices on demand.
	if m.listPrintConfigured && a.allow(r, m.Name, "X") == nil {
		choices, err := a.printCandidates(r, m, true)
		m.ListPrint = err == nil && len(choices) > 0
	}
	return nil
}
