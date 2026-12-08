// Package published owns the only draft-to-runtime transition. PostgreSQL MVCC
// and the shared policy barrier make the relational projection one publication
// across API and worker processes. Each process refreshes its immutable metadata
// registry by committed version.
package published

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

type Snapshot map[string][]map[string]any

type Issue struct {
	Table       string `json:"table"`
	Field       string `json:"field,omitempty"`
	Reason      string `json:"reason"`
	RecordTable string `json:"record_table,omitempty"`
	RecordID    int64  `json:"record_id,omitempty"`
}

func recordIssue(relation string, row map[string]any, table, field, reason string) Issue {
	return Issue{Table: table, Field: field, Reason: reason, RecordTable: relation, RecordID: integer(row["id"])}
}

type ValidationError struct {
	Issues []Issue `json:"errors"`
}

func (e *ValidationError) Error() string {
	lines := []string{"结构校验失败，已发布版本保持不变"}
	for _, i := range e.Issues {
		lines = append(lines, i.Table+" / "+i.Field+"："+i.Reason)
	}
	return strings.Join(lines, "\n")
}
func (e *ValidationError) StatusCode() int     { return 422 }
func (e *ValidationError) SafeMessage() string { return e.Error() }

type Version struct {
	Version     int64     `json:"version"`
	PublishedAt time.Time `json:"published_at"`
	PublishedBy *int64    `json:"published_by"`
	Publisher   string    `json:"publisher"`
}

func Current(ctx context.Context, db security.DB) (Version, error) {
	var v Version
	err := db.QueryRow(ctx, `select version,published_at,published_by,publisher from xhsky_meta_published order by version desc limit 1`).
		Scan(&v.Version, &v.PublishedAt, &v.PublishedBy, &v.Publisher)
	return v, err
}

func Capture(ctx context.Context, db security.DB) (Snapshot, error) {
	out := Snapshot{}
	for _, table := range meta.PublicationTables {
		var exists bool
		if err := db.QueryRow(ctx, "select to_regclass($1) is not null", "public."+table).Scan(&exists); err != nil {
			return nil, err
		}
		if !exists {
			continue
		}
		var raw []byte
		if err := db.QueryRow(ctx, "select coalesce(jsonb_agg("+snapshotRowSQL(table)+" order by to_jsonb(t)::text),'[]') from public."+meta.Quote(table)+" t").
			Scan(&raw); err != nil {
			return nil, err
		}
		var rows []map[string]any
		if err := decodeSnapshot(raw, &rows); err != nil {
			return nil, err
		}
		for _, row := range rows {
			for _, key := range meta.VolatileConfigurationColumns(table) {
				delete(row, key)
			}
		}
		out[table] = rows
	}
	// A draft not yet migrated to 1065 still holds the removed "执行步骤" panel.
	dropManagedStepBindings(out)
	// An empty set of buttons is an explicit configuration in modern snapshots.
	var buttons bool
	if err := db.QueryRow(ctx, "select to_regprocedure('public.xhsky_button_compat(jsonb)') is not null").Scan(&buttons); err != nil {
		return nil, err
	}
	if buttons {
		out["button_bindings_1040"] = []map[string]any{}
	}
	if err := db.QueryRow(ctx, "select to_regprocedure('public.xhsky_favorite_compat(jsonb)') is not null").Scan(&buttons); err != nil {
		return nil, err
	}
	if buttons {
		out["favorite_forms_1044"] = []map[string]any{}
	}
	return out, nil
}

// Install creates/extends typed projection tables inside the publication transaction.
// No FK/identity/default is copied: the projection never allocates business IDs or
// runs draft triggers. Column additions from future migrations preserve old rows.
func Install(ctx context.Context, tx pgx.Tx, snapshot Snapshot, previous ...Snapshot) error {
	// Install is also the entry point for replaying a retained projection.
	var ready bool
	if err := tx.QueryRow(ctx, "select to_regprocedure('public.xhsky_form_compat(jsonb)') is not null").Scan(&ready); err != nil {
		return err
	}
	if ready {
		if _, ok := snapshot["sys_form_role"]; !ok {
			var raw []byte
			if err := tx.QueryRow(ctx, "select public.xhsky_form_compat($1::jsonb)", snapshot).Scan(&raw); err != nil {
				return err
			}
			var upgraded Snapshot
			if err := decodeSnapshot(raw, &upgraded); err != nil {
				return err
			}
			snapshot = upgraded
		}
		issues, err := validateFormRoles(ctx, tx, snapshot, nil)
		if err != nil {
			return err
		}
		if len(issues) > 0 {
			return &ValidationError{issues}
		}
	}
	if _, ok := snapshot["sys_reference_label_field"]; !ok {
		if err := tx.QueryRow(ctx, "select to_regprocedure('public.xhsky_reference_compat(jsonb)') is not null").Scan(&ready); err != nil {
			return err
		}
		if ready {
			var raw []byte
			if err := tx.QueryRow(ctx, "select public.xhsky_reference_compat($1::jsonb)", snapshot).Scan(&raw); err != nil {
				return err
			}
			var upgraded Snapshot
			if err := decodeSnapshot(raw, &upgraded); err != nil {
				return err
			}
			snapshot = upgraded
		}
	}
	if err := tx.QueryRow(ctx, "select to_regprocedure('public.xhsky_ui_compat(jsonb)') is not null").Scan(&ready); err != nil {
		return err
	}
	if ready {
		if _, ok := snapshot["sys_form_ui_binding"]; !ok {
			var raw []byte
			if err := tx.QueryRow(ctx, "select public.xhsky_ui_compat($1::jsonb)", snapshot).Scan(&raw); err != nil {
				return err
			}
			var upgraded Snapshot
			if err := decodeSnapshot(raw, &upgraded); err != nil {
				return err
			}
			snapshot = upgraded
		}
		upgraded, err := restoreFavoriteForms(ctx, tx, snapshot)
		if err != nil {
			return err
		}
		snapshot = upgraded
		dropManagedStepBindings(snapshot)
		if issues := uiBindingIssues(snapshot); len(issues) > 0 {
			return &ValidationError{issues}
		}
	}
	snapshot, err := restorePrintBindings(ctx, tx, snapshot)
	if err != nil {
		return err
	}
	snapshot, err = restoreButtonActions(ctx, tx, snapshot)
	if err != nil {
		return err
	}
	if err := tx.QueryRow(ctx, "select to_regprocedure('public.xhsky_lifecycle_compat(jsonb)') is not null").Scan(&ready); err != nil {
		return err
	}
	if ready {
		var raw []byte
		if err := tx.QueryRow(ctx, "select public.xhsky_lifecycle_compat($1::jsonb)", snapshot).Scan(&raw); err != nil {
			return err
		}
		var upgraded Snapshot
		if err := decodeSnapshot(raw, &upgraded); err != nil {
			return err
		}
		snapshot = upgraded
		plans, issues, err := compileStateWorkflow(ctx, tx, snapshot)
		if err != nil {
			return err
		}
		if len(issues) > 0 {
			return &ValidationError{issues}
		}
		var current Snapshot
		var prior []byte
		if err := tx.QueryRow(ctx, "select snapshot from xhsky_meta_published order by version desc limit 1").Scan(&prior); err == nil {
			if err = decodeSnapshot(prior, &current); err != nil {
				return err
			}
		} else if err != pgx.ErrNoRows {
			return err
		}
		issues, err = validateBindingChanges(ctx, tx, current, snapshot)
		if err != nil {
			return err
		}
		if len(issues) > 0 {
			return &ValidationError{issues}
		}
		if err = installStateWorkflow(ctx, tx, snapshot, plans); err != nil {
			return err
		}
	}
	snapshot, err = restoreNotifications(ctx, tx, snapshot)
	if err != nil {
		return err
	}
	snapshot, err = restoreSMSReports(ctx, tx, snapshot)
	if err != nil {
		return err
	}
	snapshot = restoreNavigationURLs(restoreSidebarStyle(snapshot))
	return installProjection(ctx, tx, snapshot, previous...)
}

func installProjection(ctx context.Context, tx pgx.Tx, snapshot Snapshot, previous ...Snapshot) error {
	if err := installState(ctx, tx); err != nil {
		return err
	}
	for _, table := range meta.PublicationTables {
		rows, exists := snapshot[table]
		if !exists {
			continue
		}
		name := "xhsky_meta_runtime." + meta.Quote(table)
		if _, err := tx.Exec(ctx, "create table if not exists "+name+" as select * from public."+meta.Quote(table)+" with no data"); err != nil {
			return err
		}
		cols, err := tx.Query(ctx, `select a.attname,format_type(a.atttypid,a.atttypmod),coalesce(format_type(r.atttypid,r.atttypmod),'') from pg_attribute a
 left join pg_attribute r on r.attrelid=to_regclass($2) and r.attname=a.attname and r.attnum>0 and not r.attisdropped
 where a.attrelid=$1::regclass and a.attnum>0 and not a.attisdropped order by a.attnum`, "public."+table, name)
		if err != nil {
			return err
		}
		type col struct{ name, typ, runtimeType string }
		fields := []col{}
		for cols.Next() {
			var c col
			if err = cols.Scan(&c.name, &c.typ, &c.runtimeType); err != nil {
				cols.Close()
				return err
			}
			fields = append(fields, c)
		}
		err = cols.Err()
		cols.Close()
		if err != nil {
			return err
		}
		schemaChanged := false
		for _, f := range fields {
			if f.runtimeType == f.typ {
				continue
			}
			schemaChanged = true
			change := "add column " + meta.Quote(f.name) + " " + f.typ
			if f.runtimeType != "" {
				change = "alter column " + meta.Quote(f.name) + " type " + f.typ + " using " + meta.Quote(f.name) + "::" + f.typ
			}
			if _, err = tx.Exec(ctx, "alter table "+name+" "+change); err != nil {
				return err
			}
		}
		if len(previous) > 0 && !schemaChanged {
			before, _ := json.Marshal(previous[0][table])
			after, _ := json.Marshal(rows)
			if bytes.Equal(before, after) {
				continue
			}
		}
		if _, err = tx.Exec(ctx, "delete from "+name); err != nil {
			return err
		}
		raw, err := json.Marshal(rows)
		if err != nil {
			return err
		}
		keys := []string{}
		for _, f := range fields {
			keys = append(keys, meta.Quote(f.name))
		}
		columns := strings.Join(keys, ",")
		if _, err = tx.Exec(ctx, "insert into "+name+" ("+columns+") select "+columns+
			" from jsonb_populate_recordset(null::public."+meta.Quote(table)+",$1)", raw); err != nil {
			return err
		}
		for _, f := range fields {
			if f.name == "id" || f.name == "sys_table_id" {
				if _, err = tx.Exec(ctx, "create index if not exists "+meta.Quote(table+"_"+f.name+"_published_idx")+" on "+name+" ("+meta.Quote(f.name)+")"); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// DeploymentCatalog records the draft field IDs before applying deployment SQL.
func DeploymentCatalog(ctx context.Context, tx pgx.Tx) (map[int64]bool, error) {
	existing := map[int64]bool{}
	var relation string
	if err := tx.QueryRow(ctx, `select case when to_regclass('public.sys_column') is not null then 'sys_column'
		when to_regclass('public.ad_column') is not null then 'ad_column' else '' end`).Scan(&relation); err != nil || relation == "" {
		return existing, err
	}
	rows, err := tx.Query(ctx, "select id from public."+meta.Quote(relation))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		existing[id] = true
	}
	return existing, rows.Err()
}

// InstallationDefinitions contains only field definitions inserted by a trusted
// install source. The zero value grants no initial-install exceptions.
type InstallationDefinitions definitionIndex

// CaptureInstalledDefinitions freezes the rows inserted by the trusted source
// before subsequent migrations or publication preparers can change the draft.
func CaptureInstalledDefinitions(ctx context.Context, tx pgx.Tx, existing map[int64]bool) (InstallationDefinitions, error) {
	if existing == nil {
		return InstallationDefinitions{}, fmt.Errorf("missing catalog before installation source")
	}
	// The immutable 1013 source predates the product rename. Normalize its
	// trusted field provenance before later validators compare the captured rows.
	var raw []byte
	err := tx.QueryRow(ctx, `select jsonb_build_object(
		'sys_table', (select jsonb_agg(to_jsonb(t)) from public.sys_table t),
		'sys_column', (select jsonb_agg(to_jsonb(c)) from public.sys_column c))`).Scan(&raw)
	if err != nil {
		return InstallationDefinitions{}, err
	}
	var definitions Snapshot
	if err := decodeSnapshot(raw, &definitions); err != nil {
		return InstallationDefinitions{}, err
	}
	installed := InstallationDefinitions{tables: index(definitions["sys_table"]), columns: map[int64]map[string]any{}}
	for _, c := range definitions["sys_column"] {
		id := integer(c["id"])
		if !existing[id] {
			if src, legacy := c["bos_source"]; legacy {
				c["xhsky_source"] = src
				delete(c, "bos_source")
			}
			installed.columns[id] = c
		}
	}
	return installed, nil
}

func PublishDeployment(ctx context.Context, tx pgx.Tx, installed InstallationDefinitions) (Version, error) {
	return publish(ctx, tx, nil, "deployment", definitionIndex(installed))
}

// Publish uses a savepoint so callers may safely report validation errors without
// ever committing a partial candidate. Caller owns the surrounding transaction.
func Publish(ctx context.Context, db security.DB, actor *int64, publisher string) (Version, error) {
	return publish(ctx, db, actor, publisher, definitionIndex{})
}

func publish(ctx context.Context, db security.DB, actor *int64, publisher string, installed definitionIndex) (Version, error) {
	tx, err := security.BeginPublication(ctx, db)
	if err != nil {
		return Version{}, err
	}
	defer tx.Rollback(ctx)
	for _, prepare := range preparers {
		if err = prepare(ctx, tx); err != nil {
			return Version{}, err
		}
	}
	candidate, err := Capture(ctx, tx)
	if err != nil {
		return Version{}, err
	}
	var stateReady, upgradeLedgerReady bool
	if err = tx.QueryRow(ctx, "select to_regclass('xhsky_meta_state.sys_processqueue') is not null, to_regclass('public.xhsky_form_upgrade') is"+
		" not null").Scan(&stateReady, &upgradeLedgerReady); err != nil {
		return Version{}, err
	}
	unchanged := false
	var changes []Change
	var before Snapshot
	if stateReady {
		var previous []byte
		if e := tx.QueryRow(ctx, "select snapshot from xhsky_meta_published order by version desc limit 1").Scan(&previous); e == nil {
			if err = decodeSnapshot(previous, &before); err != nil {
				return Version{}, err
			}
			changes = Diff(before, candidate)
			if len(before) == len(candidate) && len(changes) == 0 {
				unchanged = publisher == "deployment"
				for table := range candidate {
					if _, ok := before[table]; !ok {
						unchanged = false
					}
				}
			}
		} else if e != pgx.ErrNoRows {
			return Version{}, e
		}
	}
	// Some checks consult the process registry (e.g. url actions new:/list: that
	// name forms). A process that has not loaded it yet (migrate, install, tools)
	// reads the previous publication first; a failure only leaves it empty.
	if len(before) > 0 && meta.Current().Version() == 0 {
		if sp, e := tx.Begin(ctx); e == nil {
			if meta.Load(ctx, sp) == nil {
				_ = sp.Commit(ctx)
			} else {
				_ = sp.Rollback(ctx)
			}
		}
	}
	issues, firstPublicationIDs, err := validate(ctx, tx, candidate, before, installed, publisher == "deployment")
	if err != nil {
		return Version{}, err
	}
	runtimeIssues, e := validateRuntime(ctx, tx, candidate)
	if e != nil {
		return Version{}, e
	}
	issues = append(issues, runtimeIssues...)
	for _, validate := range validators {
		more, e := validate(ctx, tx, candidate)
		if e != nil {
			return Version{}, e
		}
		issues = append(issues, more...)
	}
	plans, ruleIssues, err := compileSaveRules(ctx, tx, candidate)
	if err != nil {
		return Version{}, err
	}
	issues = append(issues, ruleIssues...)
	calcPlans, calcIssues, err := compileFieldCalculations(ctx, tx, candidate)
	if err != nil {
		return Version{}, err
	}
	issues = append(issues, calcIssues...)
	statePlans, stateIssues, err := compileStateWorkflow(ctx, tx, candidate)
	if err != nil {
		return Version{}, err
	}
	issues = append(issues, stateIssues...)
	timePlans, timeIssues, err := compileTimeRules(ctx, tx, candidate)
	if err != nil {
		return Version{}, err
	}
	issues = append(issues, timeIssues...)
	bindingIssues, err := validateBindingChanges(ctx, tx, before, candidate)
	if err != nil {
		return Version{}, err
	}
	issues = append(issues, bindingIssues...)
	if len(issues) > 0 {
		return Version{}, &ValidationError{issues}
	}
	// A release with only skipped properties still needs its own history entry.
	var hasConflicts bool
	if publisher == "deployment" && actor == nil && upgradeLedgerReady {
		err = tx.QueryRow(ctx, `select exists(select from public.xhsky_form_upgrade
			where reason is not null and publication_version is null)`).Scan(&hasConflicts)
		if err != nil {
			return Version{}, err
		}
	}
	if unchanged && !hasConflicts && len(firstPublicationIDs) == 0 {
		v, err := Current(ctx, tx)
		if err != nil {
			return Version{}, err
		}
		rebuild, err := formRulesNeedRebuild(ctx, tx, candidate, plans)
		if err != nil || !rebuild {
			return v, err
		}
		if err = installFormRules(ctx, tx, candidate, plans); err != nil {
			return Version{}, err
		}
		if err = security.Bump(ctx, tx); err != nil {
			return Version{}, err
		}
		if err = meta.Notify(ctx, tx, v.Version); err != nil {
			return Version{}, err
		}
		if err = tx.Commit(ctx); err != nil {
			return Version{}, err
		}
		if _, nested := db.(pgx.Tx); !nested {
			meta.MarkStale()
		}
		return v, nil
	}
	if before == nil {
		changes = Diff(nil, candidate)
	}
	if err = installFieldCalculations(ctx, tx, candidate, calcPlans); err != nil {
		return Version{}, err
	}
	if err = installTimeRules(ctx, tx, candidate, timePlans); err != nil {
		return Version{}, err
	}
	if err = installStateWorkflow(ctx, tx, candidate, statePlans); err != nil {
		return Version{}, err
	}
	if err = installProjection(ctx, tx, candidate, before); err != nil {
		return Version{}, err
	}
	if err = installFormRules(ctx, tx, candidate, plans); err != nil {
		return Version{}, err
	}
	raw, err := json.Marshal(candidate)
	if err != nil {
		return Version{}, err
	}
	var v Version
	err = tx.QueryRow(ctx, `insert into xhsky_meta_published(snapshot,published_by,publisher,change_summary) values($1,$2,$3,$4)
 returning version,published_at,published_by,publisher`, raw, actor, publisher, Summarize(changes)).
		Scan(&v.Version, &v.PublishedAt, &v.PublishedBy, &v.Publisher)
	if err != nil {
		return Version{}, err
	}
	// Record the first policy independently of draft deletion and snapshot retention.
	if len(firstPublicationIDs) > 0 {
		if _, err = tx.Exec(ctx, `insert into public.xhsky_form_sharing_history(sys_table_id,cross_tenant_shared)
		select id,case when pg_input_is_valid(props,'jsonb') then coalesce(props::jsonb->'cross_tenant_shared' = 'true'::jsonb, false) else false end
		from xhsky_meta_runtime.sys_table where id=any($1) on conflict(sys_table_id) do nothing`, firstPublicationIDs); err != nil {
			return Version{}, err
		}
	}
	if hasConflicts {
		if _, err = tx.Exec(ctx, `update public.xhsky_form_upgrade set publication_version=$1
			where reason is not null and publication_version is null`, v.Version); err != nil {
			return Version{}, err
		}
	}
	if err = security.Bump(ctx, tx); err != nil {
		return Version{}, err
	}
	// Delivered to API and worker listeners only once the publication commits.
	if err = meta.Notify(ctx, tx, v.Version); err != nil {
		return Version{}, err
	}
	if _, err = tx.Exec(ctx,
		`delete from xhsky_meta_published where version not in(select version from xhsky_meta_published order by version desc limit 10)`); err != nil {
		return Version{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return Version{}, fmt.Errorf("publish metadata: %w", err)
	}
	// A pool started the outer transaction here. Savepoint callers invalidate after their own commit.
	if _, nested := db.(pgx.Tx); !nested {
		meta.MarkStale()
	}
	return v, nil
}

func decodeSnapshot(raw []byte, value any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	return d.Decode(value)
}
