package published

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

// ConflictError indicates optimistic concurrency mismatch on draft revision or fingerprint.
type ConflictError struct {
	Message             string `json:"message"`
	CurrentRevision     int64  `json:"current_revision"`
	CurrentFingerprint  string `json:"current_fingerprint"`
}

func (e *ConflictError) Error() string       { return e.Message }
func (e *ConflictError) StatusCode() int     { return 409 }
func (e *ConflictError) SafeMessage() string { return e.Message }

type AppFieldChange struct {
	Column string `json:"column,omitempty"`
	Attr   string `json:"attr"`
	Before any    `json:"before"`
	After  any    `json:"after"`
}

type AppObjectDiff struct {
	Relation   string           `json:"relation"`
	Table      string           `json:"table"`
	RecordID   int64            `json:"record_id"`
	ChangeType string           `json:"change_type"`
	Fields     []AppFieldChange `json:"fields"`
}

type AppDiffResult struct {
	AppKey               string          `json:"app_key"`
	SubsystemID          int64           `json:"subsystem_id"`
	BaseVersion          int64           `json:"base_version"`
	DraftRevision        int64           `json:"draft_revision"`
	CandidateFingerprint string          `json:"candidate_fingerprint"`
	Objects              []AppObjectDiff `json:"objects"`
}

type appOwnership struct {
	targetID      int64
	tableOwner    map[int64]int64
	catOwner      map[int64]int64
	dirOwner      map[int64]int64
	portalOwner   map[int64]int64
	groupOwner    map[int64]int64
	processOwner  map[int64]int64
	cxtabOwner    map[int64]int64
	cxtabCatOwner map[int64]int64
}

func buildAppOwnership(targetID int64, draft, before Snapshot) *appOwnership {
	o := &appOwnership{
		targetID:      targetID,
		tableOwner:    map[int64]int64{},
		catOwner:      map[int64]int64{},
		dirOwner:      map[int64]int64{},
		portalOwner:   map[int64]int64{},
		groupOwner:    map[int64]int64{},
		processOwner:  map[int64]int64{},
		cxtabOwner:    map[int64]int64{},
		cxtabCatOwner: map[int64]int64{},
	}
	for _, snap := range []Snapshot{before, draft} {
		for _, r := range snap["sys_tablecategory"] {
			if sid := integer(r["sys_subsystem_id"]); sid > 0 {
				o.catOwner[integer(r["id"])] = sid
			}
		}
		for _, r := range snap["sys_table"] {
			if sid := integer(r["subsystem_id"]); sid > 0 {
				o.tableOwner[integer(r["id"])] = sid
			}
		}
		for _, r := range snap["sys_directory"] {
			tid := integer(r["sys_table_id"])
			sid := o.tableOwner[tid]
			if sid == 0 {
				sid = o.catOwner[integer(r["sys_tablecategory_id"])]
			}
			if sid > 0 {
				o.dirOwner[integer(r["id"])] = sid
			}
		}
		for _, r := range snap["sys_portal"] {
			if sid := integer(r["subsystem_id"]); sid > 0 {
				o.portalOwner[integer(r["id"])] = sid
			}
		}
		for _, r := range snap["sys_limitvalue_group"] {
			if sid := integer(r["subsystem_id"]); sid > 0 {
				o.groupOwner[integer(r["id"])] = sid
			}
		}
		for _, r := range snap["au_process"] {
			if sid := o.tableOwner[integer(r["sys_table_id"])]; sid > 0 {
				o.processOwner[integer(r["id"])] = sid
			}
		}
		for _, r := range snap["re_v_cxtab_category"] {
			if sid := integer(r["subsystem_id"]); sid > 0 {
				o.cxtabCatOwner[integer(r["id"])] = sid
			}
		}
		for _, r := range snap["re_v_cxtab"] {
			sid := o.cxtabCatOwner[integer(r["re_v_cxtab_category_id"])]
			if sid > 0 {
				o.cxtabOwner[integer(r["id"])] = sid
			}
		}
	}
	return o
}

func (o *appOwnership) belongsToTarget(relation string, row map[string]any) bool {
	switch relation {
	case "sys_subsystem":
		return integer(row["id"]) == o.targetID
	case "sys_table":
		return integer(row["subsystem_id"]) == o.targetID
	case "sys_tablecategory", "sys_accordion":
		return integer(row["sys_subsystem_id"]) == o.targetID
	case "sys_directory":
		return o.dirOwner[integer(row["id"])] == o.targetID
	case "sys_portal", "sys_limitvalue_group", "sys_sequence", "re_print_template", "re_v_cxtab_category":
		return integer(row["subsystem_id"]) == o.targetID
	case "sys_portal_block":
		return o.portalOwner[integer(row["portal_id"])] == o.targetID
	case "sys_limitvalue":
		return o.groupOwner[integer(row["sys_limitvalue_group_id"])] == o.targetID
	case "sys_action":
		if tid := integer(row["sys_table_id"]); tid > 0 {
			return o.tableOwner[tid] == o.targetID
		}
		return integer(row["sys_subsystem_id"]) == o.targetID
	case "au_process":
		return o.tableOwner[integer(row["sys_table_id"])] == o.targetID
	case "au_phase", "au_phase_user", "au_definition_revision":
		return o.processOwner[integer(row["au_process_id"])] == o.targetID
	case "re_v_cxtab":
		return o.cxtabCatOwner[integer(row["re_v_cxtab_category_id"])] == o.targetID
	case "re_cxtab_dimension", "re_cxtab_fact", "re_cxtab_jpara", "re_cxtab_reftable", "re_cxtab_dexp", "re_cxtab_sql":
		return o.cxtabOwner[integer(row["re_v_cxtab_id"])] == o.targetID
	case "sys_column", "sys_tablesql", "sys_refbytable", "ad_aliastable", "ad_v_column",
		"sys_listdataconf", "sys_listuiconf", "sys_objuiconf", "b_display_binding",
		"sys_reference_label_field", "sys_form_profile", "sys_form_role",
		"sys_form_ui_binding", "sys_form_print_binding", "sys_sms_report_binding",
		"sys_table_hook", "sys_kanban_layout", "sys_validation_rule", "sys_unique_rule",
		"sys_field_calc", "sys_form_parameter", "sys_match_rule", "sys_merge_rule",
		"sys_time_rule", "sys_trigger", "sys_state_model", "sys_transition",
		"sys_state_lock", "sys_workflow_binding":
		return o.tableOwner[integer(row["sys_table_id"])] == o.targetID
	default:
		return false
	}
}

// BuildCandidateForApp merges the target app's draft slice with all other apps' published baseline.
func BuildCandidateForApp(ctx context.Context, db security.DB, appKey string) (Snapshot, Snapshot, int64, int64, error) {
	var subsystemID, draftRev int64
	err := db.QueryRow(ctx, `select id, coalesce(draft_revision, 1) from public.sys_subsystem where app_key=$1`, appKey).
		Scan(&subsystemID, &draftRev)
	if err != nil {
		return nil, nil, 0, 0, fmt.Errorf("应用 %q 不存在: %w", appKey, err)
	}
	draft, err := Capture(ctx, db)
	if err != nil {
		return nil, nil, 0, 0, err
	}
	var before Snapshot
	var rawBefore []byte
	if e := db.QueryRow(ctx, `select snapshot from public.xhsky_meta_published order by version desc limit 1`).Scan(&rawBefore); e == nil {
		if err = decodeSnapshot(rawBefore, &before); err != nil {
			return nil, nil, 0, 0, err
		}
	} else if e != pgx.ErrNoRows {
		return nil, nil, 0, 0, e
	}
	if before == nil {
		before = Snapshot{}
	}
	own := buildAppOwnership(subsystemID, draft, before)
	candidate := Snapshot{}
	for _, rel := range meta.PublicationTables {
		merged := []map[string]any{}
		for _, row := range before[rel] {
			if !own.belongsToTarget(rel, row) {
				merged = append(merged, row)
			}
		}
		for _, row := range draft[rel] {
			if own.belongsToTarget(rel, row) {
				merged = append(merged, row)
			}
		}
		if len(merged) > 0 || draft[rel] != nil || before[rel] != nil {
			candidate[rel] = merged
		}
	}
	if v, ok := draft["button_bindings_1040"]; ok {
		candidate["button_bindings_1040"] = v
	}
	if v, ok := draft["favorite_forms_1044"]; ok {
		candidate["favorite_forms_1044"] = v
	}
	return candidate, before, subsystemID, draftRev, nil
}

func computeAppDiffObjects(subsystemID int64, before, candidate Snapshot) []AppObjectDiff {
	own := buildAppOwnership(subsystemID, candidate, before)
	diffs := []AppObjectDiff{}
	for _, rel := range meta.PublicationTables {
		bRows := map[int64]map[string]any{}
		cRows := map[int64]map[string]any{}
		for _, r := range before[rel] {
			if own.belongsToTarget(rel, r) {
				bRows[integer(r["id"])] = r
			}
		}
		for _, r := range candidate[rel] {
			if own.belongsToTarget(rel, r) {
				cRows[integer(r["id"])] = r
			}
		}
		ids := map[int64]bool{}
		for id := range bRows {
			ids[id] = true
		}
		for id := range cRows {
			ids[id] = true
		}
		for id := range ids {
			b, hasB := bRows[id]
			c, hasC := cRows[id]
			name := ""
			if hasC {
				name = fmt.Sprint(c["name"])
			} else if hasB {
				name = fmt.Sprint(b["name"])
			}
			if !hasB && hasC {
				diffs = append(diffs, AppObjectDiff{Relation: rel, Table: name, RecordID: id, ChangeType: "CREATE"})
				continue
			}
			if hasB && !hasC {
				diffs = append(diffs, AppObjectDiff{Relation: rel, Table: name, RecordID: id, ChangeType: "DELETE"})
				continue
			}
			fields := diffRowFields(b, c)
			if len(fields) > 0 {
				diffs = append(diffs, AppObjectDiff{
					Relation: rel, Table: name, RecordID: id, ChangeType: "UPDATE", Fields: fields,
				})
			}
		}
	}
	sort.Slice(diffs, func(i, j int) bool {
		if diffs[i].Relation != diffs[j].Relation {
			return diffs[i].Relation < diffs[j].Relation
		}
		return diffs[i].RecordID < diffs[j].RecordID
	})
	return diffs
}

func diffRowFields(before, after map[string]any) []AppFieldChange {
	skip := map[string]bool{"creationdate": true, "modifieddate": true, "modifierid": true, "draft_revision": true}
	keys := map[string]bool{}
	for k := range before {
		if !skip[k] {
			keys[k] = true
		}
	}
	for k := range after {
		if !skip[k] {
			keys[k] = true
		}
	}
	out := []AppFieldChange{}
	for k := range keys {
		bv, av := before[k], after[k]
		bj, _ := json.Marshal(bv)
		aj, _ := json.Marshal(av)
		if string(bj) != string(aj) {
			out = append(out, AppFieldChange{Attr: k, Before: bv, After: av})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Attr < out[j].Attr })
	return out
}

func computeAppFingerprint(ctx context.Context, db security.DB, subsystemID int64, candidate Snapshot) (string, error) {
	own := buildAppOwnership(subsystemID, candidate, candidate)
	slice := Snapshot{}
	for _, rel := range meta.PublicationTables {
		rows := []map[string]any{}
		for _, r := range candidate[rel] {
			if own.belongsToTarget(rel, r) {
				rows = append(rows, r)
			}
		}
		if len(rows) > 0 {
			slice[rel] = rows
		}
	}
	rawSlice, err := json.Marshal(slice)
	if err != nil {
		return "", err
	}
	var permRaw []byte
	err = db.QueryRow(ctx, `select coalesce(jsonb_agg(jsonb_build_object(
		'group_id', group_id, 'sys_directory_id', sys_directory_id,
		'permission', permission, 'sqlfilter', sqlfilter,
		'fkfilters', fkfilters, 'filterdesc', filterdesc,
		'relation_policy', relation_policy) order by group_id, sys_directory_id), '[]'::jsonb)
		from public.sys_groupperm_draft where subsystem_id=$1`, subsystemID).Scan(&permRaw)
	if err != nil {
		// Before 1072 is applied in legacy test contexts, fallback cleanly.
		if !strings.Contains(err.Error(), "sys_groupperm_draft") {
			return "", err
		}
		permRaw = []byte("[]")
	}
	sum := sha256.Sum256(append(rawSlice, permRaw...))
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

// ComputeAppDiff returns field-level changes and candidate fingerprint for one application.
func ComputeAppDiff(ctx context.Context, db security.DB, appKey string) (AppDiffResult, error) {
	candidate, before, subsystemID, draftRev, err := BuildCandidateForApp(ctx, db, appKey)
	if err != nil {
		return AppDiffResult{}, err
	}
	fp, err := computeAppFingerprint(ctx, db, subsystemID, candidate)
	if err != nil {
		return AppDiffResult{}, err
	}
	var baseVer int64
	_ = db.QueryRow(ctx, `select coalesce(max(version), 0) from public.xhsky_meta_published`).Scan(&baseVer)
	return AppDiffResult{
		AppKey:               appKey,
		SubsystemID:          subsystemID,
		BaseVersion:          baseVer,
		DraftRevision:        draftRev,
		CandidateFingerprint: fp,
		Objects:              computeAppDiffObjects(subsystemID, before, candidate),
	}, nil
}

// PublishApp performs an isolated, optimistic-locked single-application publication.
func PublishApp(
	ctx context.Context, db security.DB, actor *int64, publisher, appKey string,
	expectedRevision int64, expectedFingerprint, comment string,
) (Version, error) {
	tx, err := security.BeginPublication(ctx, db)
	if err != nil {
		return Version{}, err
	}
	defer tx.Rollback(ctx)

	candidate, before, subsystemID, draftRev, err := BuildCandidateForApp(ctx, tx, appKey)
	if err != nil {
		return Version{}, err
	}
	fp, err := computeAppFingerprint(ctx, tx, subsystemID, candidate)
	if err != nil {
		return Version{}, err
	}
	if (expectedRevision > 0 && expectedRevision != draftRev) ||
		(expectedFingerprint != "" && expectedFingerprint != fp) {
		return Version{}, &ConflictError{
			Message:            "应用草稿已被其他修改更新，请刷新最新变更后再发布",
			CurrentRevision:    draftRev,
			CurrentFingerprint: fp,
		}
	}

	issues, firstPublicationIDs, err := validate(ctx, tx, candidate, before, definitionIndex{}, false)
	if err != nil {
		return Version{}, err
	}
	runtimeIssues, err := validateRuntime(ctx, tx, candidate)
	if err != nil {
		return Version{}, err
	}
	issues = append(issues, runtimeIssues...)
	for _, fn := range validators {
		more, e := fn(ctx, tx, candidate)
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
	if err = syncAppDraftPermissions(ctx, tx, subsystemID); err != nil {
		return Version{}, err
	}
	if _, err = tx.Exec(ctx, `update public.sys_subsystem set is_published='Y' where id=$1`, subsystemID); err != nil {
		return Version{}, err
	}

	raw, err := json.Marshal(candidate)
	if err != nil {
		return Version{}, err
	}
	diffObjs := computeAppDiffObjects(subsystemID, before, candidate)
	diffRaw, _ := json.Marshal(map[string]any{"objects": diffObjs, "comment": comment})
	changes := Diff(before, candidate)

	var v Version
	err = tx.QueryRow(ctx, `insert into public.xhsky_meta_published(
		snapshot, published_by, publisher, change_summary,
		app_key, app_revision, candidate_fingerprint, diff_summary_json, status)
		values($1, $2, $3, $4, $5, $6, $7, $8, 'succeeded')
		returning version, published_at, published_by, publisher`,
		raw, actor, publisher, Summarize(changes), appKey, draftRev, fp, diffRaw).
		Scan(&v.Version, &v.PublishedAt, &v.PublishedBy, &v.Publisher)
	if err != nil {
		return Version{}, err
	}
	if len(firstPublicationIDs) > 0 {
		if _, err = tx.Exec(ctx, `insert into public.xhsky_form_sharing_history(sys_table_id, cross_tenant_shared)
			select id, case when pg_input_is_valid(props,'jsonb')
				then coalesce(props::jsonb->'cross_tenant_shared'='true'::jsonb, false) else false end
			from xhsky_meta_runtime.sys_table where id=any($1) on conflict(sys_table_id) do nothing`,
			firstPublicationIDs); err != nil {
			return Version{}, err
		}
	}
	if err = security.Bump(ctx, tx); err != nil {
		return Version{}, err
	}
	if err = meta.Notify(ctx, tx, v.Version); err != nil {
		return Version{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return Version{}, fmt.Errorf("publish app metadata: %w", err)
	}
	if _, nested := db.(pgx.Tx); !nested {
		meta.MarkStale()
	}
	return v, nil
}

func syncAppDraftPermissions(ctx context.Context, tx pgx.Tx, subsystemID int64) error {
	var hasDraft bool
	if err := tx.QueryRow(ctx, `select to_regclass('public.sys_groupperm_draft') is not null`).Scan(&hasDraft); err != nil || !hasDraft {
		return err
	}
	if _, err := tx.Exec(ctx, `delete from public.b_groupperm gp
		using public.sys_directory d
		left join public.sys_table t on t.id=d.sys_table_id
		left join public.sys_tablecategory c on c.id=d.sys_tablecategory_id
		where gp.sys_directory_id=d.id
		  and coalesce(t.subsystem_id, c.sys_subsystem_id)=$1
		  and not exists(
			select 1 from public.sys_groupperm_draft gd
			where gd.subsystem_id=$1 and gd.group_id=gp.group_id
			  and gd.sys_directory_id=gp.sys_directory_id and gd.permission > 0
		  )`, subsystemID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `insert into public.b_groupperm(
		group_id, sys_directory_id, permission, sqlfilter, fkfilters, filterdesc, relation_policy)
		select group_id, sys_directory_id, permission, sqlfilter, fkfilters, filterdesc, relation_policy
		from public.sys_groupperm_draft
		where subsystem_id=$1 and permission > 0
		on conflict(group_id, sys_directory_id) do update set
			permission=excluded.permission,
			sqlfilter=excluded.sqlfilter,
			fkfilters=excluded.fkfilters,
			filterdesc=excluded.filterdesc,
			relation_policy=excluded.relation_policy`, subsystemID)
	return err
}
