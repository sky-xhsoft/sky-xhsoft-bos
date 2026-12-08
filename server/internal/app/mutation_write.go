package app

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"net/http"
	"sort"
	"strings"
	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/formrules"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
	"xh-sky/server/internal/system"
	"xh-sky/server/internal/workflow"
)

type MutationEvent struct {
	Stage, Table string
	ID           int64
}
type MutationHook func(context.Context, pgx.Tx, MutationEvent) error
type mutationOptions struct {
	Version                    string
	PreserveEmpty, DeferParent bool
}

func (a *App) mutationEvent(r *http.Request, tx pgx.Tx, stage, table string, id int64) error {
	if a.MutationHook != nil {
		return a.MutationHook(r.Context(), tx, MutationEvent{stage, table, id})
	}
	return nil
}

func (a *App) saveWithinTx(r *http.Request, tx pgx.Tx, m *Model, id int64, body map[string]any,
	parent *Field, pid int64, options mutationOptions) (int64, error) {
	r = r.Clone(context.WithValue(r.Context(), transactionKey{}, tx))
	if meta.IsConfiguration(m.Name) {
		r = r.WithContext(meta.WithDraftData(r.Context()))
	}
	if _, err := a.lockTree(r, tx, m.Name); err != nil {
		return 0, err
	}
	oneToOneKeys, err := a.lockOneToOne(r, tx, m)
	if err != nil {
		return 0, err
	}
	update := id != 0
	action := "A"
	if update {
		action = "M"
	}
	body, referenceSets, e := a.prepareReferenceSets(r, tx, m, id, body)
	if e != nil {
		return 0, e
	}
	vals, e := a.checkMutation(r, tx, m, id, body, parent, pid, options)
	if e != nil {
		return 0, e
	}
	fieldGradeChanged, e := catalog.ChangesFieldGrade(r.Context(), tx, m.Name, id, vals)
	if e != nil {
		return 0, e
	}
	if e = checkOneToOne(r, tx, m, id, vals, oneToOneKeys); e != nil {
		return 0, e
	}
	if e = a.mutationEvent(r, tx, "CheckMutable", m.Name, id); e != nil {
		return 0, e
	}
	if m.formRole == "system.runtime" || m.formRole == "system.parameter" {
		ctx := system.WithTx(r.Context(), tx)
		subject, err := a.System.ResolveSubject(ctx, current(r).ID)
		if err != nil {
			return 0, err
		}
		input := map[string]any{}
		for key, value := range body {
			if key != "_version" {
				input[key] = value
			}
		}
		if parent != nil {
			input[parent.Key] = pid
		}
		if update {
			var version int64
			if err = tx.QueryRow(ctx, "select version from "+meta.Quote(system.Storage(m.Name))+" where id=$1 for update", id).Scan(&version); err != nil {
				return 0, err
			}
			input["version"] = version
		}
		result, err := a.System.Save(ctx, subject, m.Name, id, input)
		if err != nil {
			return 0, err
		}
		savedID := number(result["id"])
		event := "AC"
		if update {
			event = "AM"
		}
		// C-owned tables keep their callbacks disabled while the C service implements them;
		// dispatching here keeps any later-enabled routine on the same single path.
		if err = a.legacyCallback(r, tx, m.Name, event, savedID); err != nil {
			return 0, err
		}
		if err = a.afterDetailChange(r, tx, m.Name, savedID); err != nil {
			return 0, err
		}
		if err = a.queueDispatch(r, tx, m.Name, savedID, "S"); err != nil {
			return 0, err
		}
		if err = a.saveReferenceSets(r, tx, m, savedID, referenceSets); err != nil {
			return 0, err
		}
		if err = a.recordObjectLog(r, tx, m, savedID, action); err != nil {
			return 0, err
		}
		if err = checkOneToOne(r, tx, m, savedID, nil, oneToOneKeys); err != nil {
			return 0, err
		}
		return savedID, a.checkSavedMatch(r, tx, m, savedID)
	}
	storage, vals, e := catalog.IdentityColumns(m.Name, vals, !update)
	if e != nil {
		return 0, e
	}
	if target := genericLogicalTarget(m.RealTable); target != "" {
		storage = target
	}
	if e = a.clearHiddenFields(r, tx, m, storage, id, vals); e != nil {
		return 0, e
	}
	keys := []string{}
	for k := range vals {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	args := []any{}
	cols := []string{}
	marks := []string{}
	sets := []string{}
	for i, k := range keys {
		args = append(args, vals[k])
		cols = append(cols, meta.Quote(k))
		marks = append(marks, fmt.Sprintf("$%d", i+1))
		sets = append(sets, meta.Quote(k)+"="+marks[i])
	}
	if id != 0 {
		args = append(args, id)
		sql := "update " + meta.Quote(storage) + " set " + strings.Join(sets, ",") + fmt.Sprintf(" where id=$%d", len(args))
		if parent != nil {
			args = append(args, pid)
			sql += " AND " + meta.Quote(parent.Key) + fmt.Sprintf("=$%d", len(args))
		}
		tag, e := tx.Exec(r.Context(), sql, args...)
		if e != nil {
			return 0, e
		}
		if tag.RowsAffected() == 0 {
			return 0, fail(404, "记录不存在或不属于该父记录")
		}
	} else {
		sql := "insert into " + meta.Quote(storage) + " (" + strings.Join(cols, ",") + ") values (" + strings.Join(marks, ",") + ") returning id"
		if e = tx.QueryRow(r.Context(), sql, args...).Scan(&id); e != nil {
			return 0, e
		}
	}

	// A generated organization ID can already be used by pre-hierarchy data.
	if !update && storage == "sys_org" && vals["issummary"] == "Y" {
		if err := checkOrganizationPromotion(r.Context(), tx, id, true); err != nil {
			return 0, err
		}
	}
	if e = a.saveReferenceSets(r, tx, m, id, referenceSets); e != nil {
		return 0, e
	}
	if m.RealTable != "" {
		if e = a.authorizeRecord(r, m.Name, action, id); e != nil {
			return 0, e
		}
	}
	if e = a.checkTreeRow(r, tx, m, id); e != nil {
		return 0, e
	}
	stage := "AC"
	if body == nil {
		return 0, fail(400, "对象不能为空")
	}
	if update {
		stage = "AM"
	}
	if e = a.mutationEvent(r, tx, stage, m.Name, id); e != nil {
		return 0, e
	}
	if m.Name == "sys_table" {
		if e = a.validatePublishedMapping(r, id); e != nil {
			return 0, e
		}
	}
	if e = a.legacyCallback(r, tx, m.Name, stage, id); e != nil {
		return 0, e
	}
	if e = a.afterDetailChange(r, tx, m.Name, id); e != nil {
		return 0, e
	}
	if e = a.queueDispatch(r, tx, m.Name, id, "S"); e != nil {
		return 0, e
	}
	if m.Name == "sys_table" {
		if e = a.validatePublishedMapping(r, id); e != nil {
			return 0, e
		}
		if _, e = a.treeDefinition(r.Context(), id, true); e != nil {
			return 0, e
		}
	}
	if e = a.authorizeWritten(r, m.Name, action, id); e != nil {
		return 0, e
	}
	if e = a.checkTreeRow(r, tx, m, id); e != nil {
		return 0, e
	}
	if e = catalog.ValidateDirectoryBindings(r.Context(), tx, m.Name, id, current(r).ID); e != nil {
		return 0, e
	}
	if e = catalog.AfterSave(r.Context(), tx, current(r).ID, m.Name, id); e != nil {
		return 0, e
	}
	if fieldGradeChanged {
		if e = security.Bump(r.Context(), tx); e != nil {
			return 0, e
		}
	}
	if m.workflowDefinition() {
		if e = workflow.AfterSave(r.Context(), tx, m.Name, id, current(r).ID); e != nil {
			return 0, e
		}
	}
	if !options.DeferParent && parent != nil {
		if e = a.mutationEvent(r, tx, "ParentAM", r.URL.Query().Get("parent_table"), pid); e != nil {
			return 0, e
		}
	}
	if e = a.recordObjectLog(r, tx, m, id, action); e != nil {
		return 0, e
	}
	// Callbacks/defaults can supply or change the FK. Check the persisted row too,
	// while still holding the relation lock and before committing any side effects.
	if e = checkOneToOne(r, tx, m, id, nil, oneToOneKeys); e != nil {
		return 0, e
	}
	if e = formrules.Check(r.Context(), tx, current(r).ID, m.Name, id, "save"); e != nil {
		return 0, e
	}
	return id, a.checkSavedMatch(r, tx, m, id)
}

// checkMutation performs no entity writes or callbacks. Import preview and save
// use the same object policy, locked version, parent and workflow checks.
func (a *App) checkMutation(r *http.Request, tx pgx.Tx, m *Model, id int64, body map[string]any,
	parent *Field, pid int64, options mutationOptions) (map[string]any, error) {
	registry, e := meta.TransactionRegistry(r.Context(), tx)
	if e != nil {
		return nil, e
	}
	if m.RealTable != registry.RealTable(m.Name) {
		return nil, fail(409, "表映射已变化，请重新加载")
	}
	update := id != 0
	action := "A"
	if update {
		action = "M"
	}
	if e = a.allow(r, m.Name, action); e != nil {
		return nil, e
	}
	if update {
		if e = a.authorizeRecord(r, m.Name, action, id); e != nil {
			return nil, e
		}
	}
	expected := int64(0)
	if m.workflowDefinition() || m.WorkflowRoles != nil {
		expected = number(body["_version"])
		if value, exists := body["_version"]; exists && str(value) != fmt.Sprint(expected) {
			return nil, fail(422, "版本必须为整数")
		}
		if _, exists := body["_version"]; exists && m.WorkflowRoles != nil && expected < 1 {
			return nil, fail(422, "版本必须为正整数")
		}
		// A locks the preview xmin; D's revision is then read under that same lock.
		if update && options.Version != "" && expected == 0 {
			if e = tx.QueryRow(r.Context(), "select "+meta.Quote(m.workflowColumn("version"))+" from "+meta.Quote(m.Name)+" where id=$1 for update", id).Scan(&expected); e != nil {
				return nil, e
			}
		}
		copyBody := map[string]any{}
		for key, value := range body {
			if key != "_version" {
				copyBody[key] = value
			}
		}
		body = copyBody
	}
	if parent != nil {
		parentTable := r.URL.Query().Get("parent_table")
		if e = a.lockWritableParent(r, tx, parentTable, pid); e != nil {
			return nil, e
		}
	}
	if e = a.reportLockConfiguration(r, tx, m, id); e != nil {
		return nil, e
	}
	if id != 0 {
		var version string
		sql := "select " + recordVersion(m) + " from " + meta.Quote(m.Name) + " where id=$1"
		args := []any{id}
		if parent != nil {
			sql += " and " + meta.Quote(parent.Key) + "=$2"
			args = append(args, pid)
		}
		sql += " for update"
		if e = tx.QueryRow(r.Context(), sql, args...).Scan(&version); e == pgx.ErrNoRows {
			return nil, fail(404, "记录不存在或不属于该父记录")
		}
		if e != nil {
			return nil, e
		}
		if options.Version != "" && version != options.Version {
			return nil, fail(409, "记录已被修改，请刷新后重试")
		}
	}
	vals, e := a.prepareMutation(r, tx, m, id, body, parent, pid, options.PreserveEmpty)
	if e != nil {
		return nil, e
	}
	if update {
		if e = a.checkRetainedRequired(r, tx, m, id, vals); e != nil {
			return nil, e
		}
	}
	vals, e = a.realMutation(r, tx, m, id, vals, parent, pid, options.PreserveEmpty)
	if e != nil {
		return nil, e
	}
	link, e := a.detailParent(r, tx, m.Name)
	if e != nil {
		return nil, e
	}
	oldParent, e := link.rowID(r, tx, id)
	if e != nil {
		return nil, e
	}
	if e = a.lockWritableParent(r, tx, link.table, oldParent); e != nil {
		return nil, e
	}
	if newParent := number(vals[link.key]); newParent != oldParent {
		if e = a.lockWritableParent(r, tx, link.table, newParent); e != nil {
			return nil, e
		}
	}
	if e = workflow.AuthorizeParents(r.Context(), tx, current(r).ID, m.Name, id, vals); e != nil {
		return nil, e
	}
	if e = workflow.BeforeDocumentSave(r.Context(), tx, m.Name, id, expected, current(r).ID, vals); e != nil {
		return nil, e
	}
	if m.workflowDefinition() {
		if e = workflow.BeforeSave(r.Context(), tx, m.Name, id, expected, vals); e != nil {
			return nil, e
		}
	}
	for key := range vals {
		if e = registry.Check(registry.Storage(m.Name), key); e != nil {
			return nil, fail(422, "字段未发布")
		}
	}
	return vals, nil
}
