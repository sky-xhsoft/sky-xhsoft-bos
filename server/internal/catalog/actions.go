package catalog

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"xh-sky/server/internal/formrules"
	"xh-sky/server/internal/imageurl"
	"xh-sky/server/internal/managedaction"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/published"
	"xh-sky/server/internal/security"
)

var placements = map[string]bool{"fieldbutton": true, "listbutton": true, "listmenuitem": true, "objbutton": true, "objmenuitem": true,
	"tabbutton": true, "treenode": true, "accord": true}
var scriptTypes = map[string]bool{"js": true, "bsh": true, "py": true, "shell": true}
var actionTypes = map[string]bool{"ui": true, "managed": true, "capability": true, "url": true, "js": true, "adproc": true, "sp": true, "bsh": true, "py": true, "shell": true}

type Action struct {
	Active string `json:"-"`
	Table  string `json:"-"`
	// UIEffect is derived: the effect key of a ui script, or the effect a
	// configured handler shows its result in. Script is a ui action's JS.
	UIEffects    []string              `json:"-"`
	UIEffect     string                `json:"ui_effect,omitempty"`
	Script       string                `json:"script,omitempty"`
	MultiSelect  bool                  `json:"multi_select,omitempty"`
	DraftPreview bool                  `json:"draft_preview,omitempty"`
	BoundFields  []string              `json:"-"`
	ReadOnly     bool                  `json:"read_only"`
	Managed      managedaction.Options `json:"-"`
	ID           int64                 `json:"id"`
	Capability   string                `json:"capability,omitempty"`
	Name         string                `json:"name"`
	Label        string                `json:"label"`
	Icon         string                `json:"icon"`
	Placement    string                `json:"placement"`
	Type         string                `json:"type"`
	Save         string                `json:"save"`
	Comments     string                `json:"comments"`
	Target       string                `json:"target"`
	Content      string                `json:"-"`
	Filter       string                `json:"-"`
	Enabled      bool                  `json:"enabled"`
	Reason       string                `json:"reason"`
	Parameters   []ActionParameter     `json:"parameters"`
}
type ActionParameter = managedaction.Parameter
type ManagedRunner func(context.Context, ActionContext, int64) (Effect, error)
type ActionInput struct {
	IDs        []int64           `json:"ids"`
	RequestKey string            `json:"request_key"`
	Confirmed  bool              `json:"confirmed"`
	Parameters map[string]string `json:"parameters"`
}
type Effect struct {
	Script    string   `json:"script,omitempty"`
	UIEffects []string `json:"ui_effects,omitempty"`
	Code      int      `json:"code"`
	Message   string   `json:"message"`
	Target    string   `json:"target,omitempty"`
	UI        string   `json:"ui,omitempty"`
}
type ActionContext struct {
	CheckSource func(context.Context, pgx.Tx, int64) error
	DB          security.DB
	Subject     security.Subject
	Table       string
	IDs         []int64
	Parameters  map[string]string
	// RequestKey is the caller's idempotency key, for handlers with their own replay table.
	RequestKey string
}
type RegisteredAction struct {
	Host        string
	RefreshLink bool
	Operation   security.Operation
	Capability  string
	Parameters  []ActionParameter
	Run         func(context.Context, ActionContext) (Effect, error)
}

var actionRegistry = struct {
	sync.RWMutex
	handlers map[string]RegisteredAction
}{handlers: map[string]RegisteredAction{}}

func RegisterAction(name string, handler RegisteredAction) error {
	if !regexp.MustCompile(`^[a-z][a-z0-9_.-]+$`).MatchString(name) || handler.Run == nil {
		return security.Invalid("动作处理器定义无效")
	}
	if _, _, e := security.Required(handler.Operation); e != nil {
		return e
	}
	actionRegistry.Lock()
	defer actionRegistry.Unlock()
	if _, ok := actionRegistry.handlers[name]; ok {
		return security.Conflict("动作处理器已注册")
	}
	actionRegistry.handlers[name] = handler
	return nil
}
func handlerFor(a Action) (RegisteredAction, bool) {
	if a.Type == "capability" {
		return RegisteredAction{}, false
	}
	if a.Type == "ui" {
		key, effect, ok := managedaction.ScriptUIEffect(a.Script, a.Table)
		if !ok || effect.Pending {
			return RegisteredAction{}, false
		}
		return RegisteredAction{Operation: effect.Operation, Capability: effect.Capability, Run: func(_ context.Context, c ActionContext) (Effect, error) {
			return Effect{Code: effectRegisteredUI, UI: key, UIEffects: a.UIEffects, Script: a.Script, Target: uiTarget(c.IDs)}, nil
		}}, true
	}
	if a.Type == "managed" {
		return RegisteredAction{Operation: a.Managed.Operation(), Parameters: a.Managed.Parameters}, true
	}
	// A script action of the original (js / bsh / py / shell) runs only when it was ported
	// as a server handler registered under "legacy.<SYS_ACTION.NAME>"; its text never runs.
	if scriptTypes[a.Type] {
		actionRegistry.RLock()
		h, ok := actionRegistry.handlers["legacy."+strings.ToLower(a.Name)]
		actionRegistry.RUnlock()
		if ok {
			return h, h.Host == "" || h.Host == a.Table
		}
	}
	name := strings.TrimPrefix(a.Content, "go:")
	if a.Type == "url" && strings.HasPrefix(a.Content, "table:") {
		table := strings.TrimPrefix(a.Content, "table:")
		if !meta.HasTable(table) {
			return RegisteredAction{}, false
		}
		return RegisteredAction{Operation: security.Query, Run: func(ctx context.Context, c ActionContext) (Effect, error) {
			d, e := (security.Service{DB: c.DB}).Authorize(ctx, c.Subject, security.Resource{Table: table}, security.Query)
			if e != nil {
				return Effect{}, e
			}
			if !d.Allowed {
				return Effect{}, security.Deny(d.Reason)
			}
			return Effect{Code: 3, Target: table}, nil
		}}, true
	}
	if a.Type == "url" && (strings.HasPrefix(a.Content, "new:") || strings.HasPrefix(a.Content, "list:")) {
		return relatedHandler(a)
	}
	actionRegistry.RLock()
	h, ok := actionRegistry.handlers[name]
	actionRegistry.RUnlock()
	if ok || strings.HasPrefix(a.Content, "go:") {
		return h, ok && (h.Host == "" || h.Host == a.Table)
	}
	// A url action may name a page target (X2a) once no registered handler claims
	// its content; other navigation targets are not actions.
	if a.Type == "url" {
		if _, ok := pageTarget(a.Content); ok {
			return pageHandler(a), true
		}
	}
	return configuredHandler(a)
}
func ValidateAction(vals map[string]any) error {
	if v, ok := vals["displaytype"]; ok && !placements[value(v)] {
		return security.Invalid("动作显示位置无效")
	}
	if v, ok := vals["actiontype"]; ok && !actionTypes[value(v)] {
		return security.Invalid("动作执行类型无效")
	}
	if v, ok := vals["saveobj"]; ok && value(v) != "ask" && value(v) != "force" && value(v) != "none" {
		return security.Invalid("保存对象方式无效")
	}
	if v, ok := vals["filter"]; ok && value(v) != "" {
		if _, e := security.ParseScope(value(v)); e != nil {
			return e
		}
	}
	return nil
}
func loadActions(ctx context.Context, db security.DB, table string) ([]Action, error) {
	rows, e := db.Query(ctx, `select a.id,a.name,coalesce(a.description,a.name),a.displaytype,a.actiontype,coalesce(a.saveobj,'none'),
 coalesce(a.comments,''),coalesce(a.urltarget,''),coalesce(nullif(a.content,''),a.scripts,''),coalesce(a.filter,''),coalesce(a.iconurl,''),a.managed_options,
 coalesce(a.scripts,''), lower(coalesce(owner.name,'')), a.isactive,
 array(select c.dbname::text from xhsky_meta_runtime.sys_column c where a.displaytype='fieldbutton' and c.action_id=a.id and c.sys_table_id=t.id
       and c.isactive='Y' and lower(c.displaytype) in ('button','obj_button'))
 from xhsky_meta_runtime.sys_table t join xhsky_meta_runtime.sys_tablecategory category on category.id=t.sys_tablecategory_id
 join xhsky_meta_runtime.sys_action a on a.sys_table_id=t.id or (a.sys_table_id is null and
 (a.sys_tablecategory_id=category.id or a.sys_subsystem_id=category.sys_subsystem_id))
 left join xhsky_meta_runtime.sys_table owner on owner.id=a.sys_table_id
 left join xhsky_meta_runtime.sys_accordion ac on ac.id=a.sys_accordion_id
 where lower(t.name)=$1 and (a.isactive='Y' or (a.actiontype='ui' and a.displaytype='fieldbutton')) and (a.sys_accordion_id is null or ac.isactive='Y')
 order by a.priority nulls last,a.id`, table)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	result := []Action{}
	for rows.Next() {
		var a Action
		if e = rows.Scan(&a.ID, &a.Name, &a.Label, &a.Placement, &a.Type, &a.Save,
			&a.Comments, &a.Target, &a.Content, &a.Filter, &a.Icon, &a.Managed, &a.Script, &a.Table, &a.Active, &a.BoundFields); e != nil {
			return nil, e
		}
		resolveUIEffect(&a, table)
		a.Icon = imageurl.Safe(a.Icon)
		result = append(result, a)
	}
	return result, rows.Err()
}
func AvailableActions(ctx context.Context, db security.DB, actor int64, table string) ([]Action, error) {
	s, e := security.LoadSubject(ctx, db, actor)
	if e != nil {
		return nil, e
	}
	d, e := (security.Service{DB: db}).Authorize(ctx, s, security.Resource{Table: table}, security.Query)
	if e != nil {
		return nil, e
	}
	if !d.Allowed {
		return nil, security.Deny(d.Reason)
	}
	rows, e := loadActions(ctx, db, table)
	if e != nil {
		return nil, e
	}
	out := []Action{}
	for _, a := range rows {
		if a.Active != "Y" {
			spec, found := uiEffect(a, table)
			if !found || !spec.Pending {
				continue
			}
		}
		handler, ok := handlerFor(a)
		ui, _ := uiEffect(a, table)
		// A registered draft UI opens on an unsaved object; a lifecycle command
		// stays available while the object is read-only.
		a.DraftPreview = a.Type == "ui" && ui.Draft && a.Placement == "objbutton"
		a.MultiSelect = a.Type == "ui" && len(a.UIEffects) == 0 && (a.Placement == "listbutton" || a.Placement == "listmenuitem")
		a.Enabled = ok
		a.ReadOnly = handler.Operation == security.Query || a.Type == "ui" && ui.Lifecycle
		if a.Type == "ui" && len(a.UIEffects) > 1 {
			a.ReadOnly = ui.Lifecycle
		}
		a.Parameters = []ActionParameter{}
		if !ok {
			a.Reason = unsupportedReason(a)
			if a.Type == "ui" {
				a.Reason = "原入口待核对，已禁用"
			}
		} else {
			d, e := (security.Service{DB: db}).Authorize(ctx, s, security.Resource{Table: table}, handler.Operation)
			if e != nil {
				return nil, e
			}
			if !d.Allowed {
				continue
			}
			if handler.Capability != "" && security.Capability(ctx, db, s, handler.Capability) != nil {
				continue
			}
			allowed := true
			if len(a.UIEffects) > 1 {
				for _, key := range a.UIEffects {
					e, _ := managedaction.LookupUIEffect(key, table)
					perm, err := (security.Service{DB: db}).Authorize(ctx, s, security.Resource{Table: table}, e.Operation)
					if err != nil {
						return nil, err
					}
					if !perm.Allowed || e.Capability != "" && security.Capability(ctx, db, s, e.Capability) != nil {
						allowed = false
						break
					}
				}
			}
			if !allowed {
				continue
			}
			if strings.TrimPrefix(a.Content, "go:") == "metadata.reload" {
				command, _ := SystemCommandByName("RELOAD_SCHEMA")
				if err := AuthorizeSystemCommand(ctx, db, s, command); err != nil {
					continue
				}
				if a.Comments == "" {
					a.Comments = "确认校验并发布当前系统结构草稿？"
				}
			}
			a.Parameters = handler.Parameters
			if a.Parameters == nil {
				a.Parameters = []ActionParameter{}
			}
		}
		if !placements[a.Placement] || !actionTypes[a.Type] {
			continue
		}
		// WebAction.canDisplay: a FILTER that is always false hides the action.
		if scope, e := security.ParseScope(a.Filter); e == nil && scope.Kind == "false" {
			continue
		}
		out = append(out, a)
	}
	return out, nil
}

// RecordActions keeps the object actions (objbutton / objmenuitem / tabbutton) whose FILTER
// matches the record, as ObjButtonAction.canDisplay evaluates FILTER for the current object.
// Other placements and actions without a filter pass through; execution checks again.
func RecordActions(ctx context.Context, db security.DB, actor int64, table string, id int64) ([]Action, error) {
	actions, e := AvailableActions(ctx, db, actor, table)
	if e != nil {
		return nil, e
	}
	s, e := security.LoadSubject(ctx, db, actor)
	if e != nil {
		return nil, e
	}
	out := []Action{}
	for _, a := range actions {
		object := a.Placement == "objbutton" || a.Placement == "objmenuitem" || a.Placement == "tabbutton"
		scope, e := security.ParseScope(a.Filter)
		if a.Type == "ui" || a.Placement == "fieldbutton" {
			if slices.Contains(a.UIEffects, "identity.password") && id != actor {
				a.ReadOnly = false
			}
			if err := buttonPermission(uiActionRowContext(ctx, a), db, s, table, id, a); err != nil {
				if denied, ok := err.(*security.Error); ok && denied.Status == 403 {
					continue
				}
				return nil, err
			}
			object = true
			if e != nil || validateScopeGrade(ctx, db, s, table, scope) != nil {
				continue
			}
		}
		if a.Type == "managed" {
			rowCtx := managedaction.RowContext(ctx, table)
			allowed := true
			for _, op := range []security.Operation{security.Query, a.Managed.Operation()} {
				d, err := (security.Service{DB: db}).Authorize(rowCtx, s, security.Resource{Table: table, ObjectID: &id}, op)
				if err != nil {
					return nil, err
				}
				if !d.Allowed {
					allowed = false
					break
				}
			}
			if !allowed || e != nil || validateScopeGrade(rowCtx, db, s, table, scope) != nil {
				continue
			}
			object = true
		}
		if !object || e != nil || scope.Kind == "true" {
			out = append(out, a)
			continue
		}
		filter, args, e := security.CompileScope(scope, table, "", s, 1)
		if e != nil {
			if a.Type != "ui" && a.Placement != "fieldbutton" {
				out = append(out, a)
			}
			continue
		}
		var matches bool
		args = append([]any{id}, args...)
		if e = db.QueryRow(ctx, "select exists(select 1 from "+meta.Quote(table)+" where id=$1 AND "+filter+")", args...).Scan(&matches); e != nil {
			return nil, e
		}
		if matches {
			out = append(out, a)
		}
	}
	return out, nil
}
func actionMatches(ctx context.Context, db security.DB, subject security.Subject, table string, id int64, scope security.Scope) error {
	filter, args, err := security.CompileScope(scope, table, "", subject, 1)
	if err != nil {
		return err
	}
	var matches bool
	err = db.QueryRow(ctx, "select exists(select 1 from "+meta.Quote(table)+" where id=$1 AND "+filter+")", append([]any{id}, args...)...).Scan(&matches)
	if err != nil {
		return err
	}
	if !matches {
		return security.Deny("所选记录不符合动作条件")
	}
	return nil
}
func ExecuteAction(ctx context.Context, db security.DB, actor int64, table string, id int64, input ActionInput) (Effect, error) {
	return ExecuteActionWithRunner(ctx, db, actor, table, id, input, nil)
}

func ExecuteActionWithRunner(ctx context.Context, db security.DB, actor int64, table string, id int64, input ActionInput, runner ManagedRunner) (Effect, error) {
	if len(input.RequestKey) < 8 || len(input.RequestKey) > 128 {
		return Effect{}, security.Invalid("动作请求键无效")
	}
	actions, e := AvailableActions(ctx, db, actor, table)
	if e != nil {
		return Effect{}, e
	}
	var selected *Action
	for i := range actions {
		if actions[i].ID == id {
			selected = &actions[i]
			break
		}
	}
	if selected == nil {
		return Effect{}, security.Deny("动作不可用或没有操作权限")
	}
	a := *selected
	handler, ok := handlerFor(a)
	if !ok {
		return Effect{}, security.Invalid("动作处理器尚未注册")
	}
	if a.Comments != "" && !input.Confirmed {
		return Effect{}, security.Invalid("请先确认动作提示")
	}
	if len(input.IDs) > 100 {
		return Effect{}, security.Invalid("一次最多操作100条记录")
	}
	var actionTx pgx.Tx
	var checkReferences bool
	if a.Type == "sp" || a.Type == "managed" {
		actionTx, e = security.BeginPolicy(ctx, db, true)
		if e != nil {
			return Effect{}, e
		}
		defer actionTx.Rollback(ctx)
		db = actionTx
	}
	if a.Type == "managed" {
		if len(input.IDs) == 0 {
			return Effect{}, security.Invalid("请选择来源记录")
		}
		// HTTP callers drain their reference set after all enclosing writes. A
		// standalone invocation owns the checks for its own savepoint.
		var tracking bool
		if e = db.QueryRow(ctx, "select coalesce(current_setting('xhsky_validation.track',true),'')='on'").Scan(&tracking); e != nil {
			return Effect{}, e
		}
		if !tracking {
			checkReferences, e = formrules.TrackReferences(ctx, actionTx)
			if e != nil {
				return Effect{}, e
			}
		}
		// Serialize equal requests across sessions before checking their receipts.
		if _, e = db.Exec(ctx, "select pg_advisory_xact_lock(hashtextextended($1,1029))", strconv.FormatInt(actor, 10)+":"+input.RequestKey); e != nil {
			return Effect{}, e
		}
		// A publication could have won the policy lock before a standalone caller.
		available, err := AvailableActions(ctx, db, actor, table)
		if err != nil {
			return Effect{}, err
		}
		found := false
		for _, latest := range available {
			if latest.ID == id && latest.Type == "managed" && latest.Enabled {
				a = latest
				handler, _ = handlerFor(a)
				found = true
				break
			}
		}
		if !found {
			return Effect{}, security.Deny("受管动作已失效")
		}
		if a.Comments != "" && !input.Confirmed {
			return Effect{}, security.Invalid("请先确认动作提示")
		}
	}
	s, e := security.LoadSubject(ctx, db, actor)
	if e != nil {
		return Effect{}, e
	}
	rowCtx := uiActionRowContext(ctx, a)
	if (a.Type == "ui" || a.Placement == "fieldbutton") && !(a.DraftPreview && len(input.IDs) == 0) {
		if !a.MultiSelect && len(input.IDs) != 1 {
			return Effect{}, security.Invalid("界面动作须选择一条已保存记录")
		}
		if len(input.IDs) == 0 {
			return Effect{}, security.Invalid("请选择来源记录")
		}
		for _, id := range input.IDs {
			if err := buttonPermission(rowCtx, db, s, table, id, a); err != nil {
				return Effect{}, err
			}
		}
	}
	scope, e := security.ParseScope(a.Filter)
	if e != nil {
		return Effect{}, e
	}
	if e = validateScopeGrade(ctx, db, s, table, scope); e != nil {
		return Effect{}, e
	}
	if scope.Kind != "true" && len(input.IDs) == 0 {
		return Effect{}, security.Invalid("请选择符合动作条件的记录")
	}
	if a.Type == "managed" {
		rowCtx = managedaction.RowContext(ctx, table)
	}
	seen := map[int64]bool{}
	for _, rid := range input.IDs {
		if rid < 1 || seen[rid] {
			return Effect{}, security.Invalid("所选记录无效或重复")
		}
		seen[rid] = true
		p := security.Service{DB: db}
		d, e := p.Authorize(rowCtx, s, security.Resource{Table: table, ObjectID: &rid}, handler.Operation)
		if e != nil {
			return Effect{}, e
		}
		if !d.Allowed {
			return Effect{}, security.Deny(d.Reason)
		}
		if a.Type != "managed" {
			if err := actionMatches(ctx, db, s, table, rid, scope); err != nil {
				return Effect{}, err
			}
		}
	}
	for _, param := range handler.Parameters {
		if param.Required && strings.TrimSpace(input.Parameters[param.Key]) == "" {
			return Effect{}, security.Invalid(param.Label + "为必填项")
		}
	}
	for key := range input.Parameters {
		known := false
		for _, param := range handler.Parameters {
			known = known || param.Key == key
		}
		if !known {
			return Effect{}, security.Invalid("动作参数未注册")
		}
	}
	payload, _ := json.Marshal(struct {
		Table  string
		Action int64
		Input  ActionInput
	}{table, id, input})
	sum := sha256.Sum256(payload)
	digest := hex.EncodeToString(sum[:])
	var previous string
	var raw []byte
	e = db.QueryRow(ctx, "select payload_hash,result from b_action_request where user_id=$1 and request_key=$2", actor, input.RequestKey).Scan(&previous, &raw)
	if e == nil {
		if previous != digest {
			return Effect{}, security.Conflict("请求键已用于不同动作参数")
		}
		if a.Type == "managed" {
			for _, rid := range input.IDs {
				d, err := (security.Service{DB: db}).Authorize(rowCtx, s, security.Resource{Table: table, ObjectID: &rid}, security.Query)
				if err != nil {
					return Effect{}, err
				}
				if !d.Allowed {
					return Effect{}, security.Deny(d.Reason)
				}
			}
		}
		if handler.RefreshLink {
			// Targets and download authorization may have changed since the receipt.
			fresh, err := handler.Run(ctx, ActionContext{DB: db, Subject: s, Table: table, IDs: input.IDs, RequestKey: input.RequestKey})
			if err == nil && (fresh.Code == EffectOpenRecord || fresh.Code == EffectDownload) {
				err = validateConfiguredEffect(ctx, db, s, fresh)
			}
			return fresh, err
		}
		var effect Effect
		e = json.Unmarshal(raw, &effect)
		if e == nil && (effect.Code == EffectDownload || effect.Code == EffectOpenRecord && a.Type != "managed") {
			return Effect{}, security.Deny("消息链接绑定已变更")
		}
		if e == nil && a.Type == "managed" && effect.Code == EffectOpenRecord {
			target, _, _ := strings.Cut(effect.Target, "/")
			e = validateConfiguredEffect(managedaction.RowContext(ctx, target), db, s, effect)
		}
		if e == nil && effect.Code == effectRegisteredUI && (a.Type != "ui" || effect.UI != a.UIEffect || effect.Target != uiTarget(input.IDs)) {
			return Effect{}, security.Deny("界面动作已变更")
		}
		if e == nil && effect.Code == effectRegisteredUI {
			// Issue the currently authorized script, including for receipts predating 1066.
			return handler.Run(ctx, ActionContext{IDs: input.IDs})
		}
		return effect, e
	}
	if e != pgx.ErrNoRows {
		return Effect{}, e
	}
	c := ActionContext{DB: db, Subject: s, Table: table, IDs: input.IDs, Parameters: input.Parameters, RequestKey: input.RequestKey}
	var effect Effect
	if a.Type == "managed" {
		if runner == nil {
			return Effect{}, security.Invalid("受管动作缺少事务执行器")
		}
		c.CheckSource = func(ctx context.Context, tx pgx.Tx, rid int64) error {
			ctx = managedaction.RowContext(ctx, table)
			var locked int64
			if err := tx.QueryRow(ctx, "select id from "+meta.Quote(table)+" where id=$1 for update", rid).Scan(&locked); err != nil {
				return err
			}
			d, err := (security.Service{DB: tx}).Authorize(ctx, s, security.Resource{Table: table, ObjectID: &rid}, handler.Operation)
			if err != nil {
				return err
			}
			if !d.Allowed {
				return security.Deny(d.Reason)
			}
			if err = actionMatches(ctx, tx, s, table, rid, scope); err != nil {
				return err
			}
			return formrules.Check(ctx, tx, actor, table, rid, "action")
		}
		effect, e = runner(ctx, c, id)
	} else {
		for _, rid := range input.IDs {
			if err := formrules.Check(ctx, db, actor, table, rid, "action"); err != nil {
				return Effect{}, err
			}
		}
		effect, e = handler.Run(ctx, c)
	}
	if e != nil {
		return Effect{}, e
	}
	if actionTx != nil {
		for _, rid := range input.IDs {
			d, err := (security.Service{DB: db}).Authorize(rowCtx, security.Subject{UserID: actor},
				security.Resource{Table: table, ObjectID: &rid}, handler.Operation)
			if err != nil {
				return Effect{}, err
			}
			if !d.Allowed {
				return Effect{}, security.Deny(d.Reason)
			}
		}
	}
	switch effect.Code {
	case effectRegisteredUI:
		if a.Type != "ui" || effect.UI != a.UIEffect {
			return Effect{}, security.Invalid("非法界面效果")
		}
	case 0, 1, 2, 99:
	case 3:
		if !meta.HasTable(effect.Target) {
			return Effect{}, security.Invalid("动作导航目标未注册")
		}
		target, e := (security.Service{DB: db}).Authorize(ctx, s, security.Resource{Table: effect.Target}, security.Query)
		if e != nil {
			return Effect{}, e
		}
		if !target.Allowed {
			return Effect{}, security.Deny(target.Reason)
		}
	case 4:
		if effect.UI != "notice" {
			return Effect{}, security.Invalid("动作界面效果未注册")
		}
	default:
		effectCtx := ctx
		if a.Type == "managed" && effect.Code == EffectOpenRecord {
			target, _, _ := strings.Cut(effect.Target, "/")
			effectCtx = managedaction.RowContext(ctx, target)
		}
		if e = validateConfiguredEffect(effectCtx, db, s, effect); e != nil {
			return Effect{}, e
		}
	}
	if _, e = db.Exec(ctx, "insert into b_action_request(user_id,request_key,payload_hash,result) values($1,$2,$3,$4)",
		actor, input.RequestKey, digest, effect); e != nil {
		return Effect{}, e
	}
	if e = security.AuditEvent(ctx, db, actor, "action", id, map[string]any{"count": len(input.IDs)}); e != nil {
		return Effect{}, e
	}
	if actionTx != nil {
		if checkReferences {
			if err := formrules.CheckChangedReferences(ctx, actionTx, actor); err != nil {
				return Effect{}, err
			}
			if _, err := actionTx.Exec(ctx, "select set_config('xhsky_validation.track','off',true)"); err != nil {
				return Effect{}, err
			}
		}
		if e = actionTx.Commit(ctx); e != nil {
			return Effect{}, e
		}
	}
	return effect, nil
}
func (h HTTP) registerActions(route func(string, Handler)) {
	route("GET /api/b/ui-worker.js", serveUIWorker)
	route("GET /api/b/actions/{table}", func(w http.ResponseWriter, r *http.Request) error {
		var actions []Action
		var e error
		if raw := r.URL.Query().Get("id"); raw != "" {
			id, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || id < 1 {
				return security.Invalid("记录ID无效")
			}
			actions, e = RecordActions(r.Context(), h.DB(r), h.Actor(r), r.PathValue("table"), id)
		} else {
			actions, e = AvailableActions(r.Context(), h.DB(r), h.Actor(r), r.PathValue("table"))
		}
		if e == nil {
			respond(w, actions)
		}
		return e
	})
	route("POST /api/b/actions/{table}/{id}/execute", func(w http.ResponseWriter, r *http.Request) error {
		id, e := pathID(r, "id")
		if e != nil {
			return e
		}
		var input ActionInput
		if e = body(w, r, &input); e != nil {
			return e
		}
		effect, e := ExecuteActionWithRunner(r.Context(), h.DB(r), h.Actor(r), r.PathValue("table"), id, input, h.ManagedRunner)
		if e == nil {
			respond(w, effect)
		}
		return e
	})
}
func init() {
	_ = RegisterAction("metadata.reload", RegisteredAction{Operation: security.Query, Capability: "metadata.publish",
		Run: func(ctx context.Context, c ActionContext) (Effect, error) {
			command, _ := SystemCommandByName("RELOAD_SCHEMA")
			if err := AuthorizeSystemCommand(ctx, c.DB, c.Subject, command); err != nil {
				return Effect{}, err
			}
			var actor string
			if err := c.DB.QueryRow(ctx, "select display_name from xhsky_user where id=$1", c.Subject.UserID).Scan(&actor); err != nil {
				return Effect{}, err
			}
			version, err := published.Publish(ctx, c.DB, &c.Subject.UserID, actor)
			if err != nil {
				return Effect{}, err
			}
			err = AuditSystemCommand(ctx, c.DB, c.Subject, actor, command.ID, 200, map[string]any{"version": version.Version})
			return Effect{Code: 2, Message: "已重新装载系统结构"}, err
		}})
}
