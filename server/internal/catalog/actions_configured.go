package catalog

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"xh-sky/server/internal/formrules"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

// SYS_ACTION rows run by their ACTIONTYPE with the action's script (SYS_ACTION.SCRIPTS; the
// original's CONTENT column is inactive and only read when filled, WebActionUtils), as the
// original nds.web.action classes do (ListButtonAction / ObjButtonAction / WebActionImpl):
//   - url:    a target starting with "_" (or an object button) opens the script as a URL
//     (popup_window); otherwise it is pc.navigate(script): a table id / name opens its list.
//   - js:     the script runs in the page; the new system parses it into page steps
//     (ParseLegacyScript) instead of evaluating it.
//   - adproc: the script names an SYS_PROCESS; its “创建任务实例” dialog opens (addpi.jsp).
//   - sp:     the script names a database function called with (user id, query) returning
//     (code, message); the code acts as in portalcontrol._onExecuteWebAction.
// $OBJECTID$ and $MAINTABLE$ are replaced (ObjButtonAction.toHTML). bsh / py / shell run
// only when ported as a server handler named legacy.<NAME> (app/r5_legacy_actions.go).

// Effect codes for configured actions (ActionBar).
const (
	EffectOpenURL     = 5
	EffectOpenProcess = 6
	// EffectOpenRecord opens "<table>/<id>" (ported 触发对象); EffectDownload a same-site
	// /api/ download (ported 下载附件).
	EffectOpenRecord = 7
	EffectDownload   = 8
	// EffectScript carries page steps (JSON []ScriptStep) of a js script or an sp code 4.
	EffectScript = 9
	// EffectNavigate (X2a) opens the page target of a url action (page_actions.go).
	// Target is JSON {kind:"page", page_key, props}; the page opens by its key
	// whether or not a menu entry carries it.
	EffectNavigate = 12
)

var spName = regexp.MustCompile(`^[a-z_][a-z0-9_]*(\.[a-z_][a-z0-9_]*)?$`)
var urlTargets = map[string]bool{"": true, "_blank": true, "_self": true, "_parent": true, "_top": true}

// unsupportedReason explains why an action stays disabled.
func unsupportedReason(a Action) string {
	switch a.Type {
	case "js":
		if _, err := ParseLegacyScript(a.Content); err != nil {
			return err.Error()
		}
	case "bsh", "py", "shell":
		return "BeanShell / Python / Shell 脚本在新系统中须移植为服务端程序（按动作名称），尚未移植"
	case "url":
		return "URL 仅支持 http / https、站内路径、表 ID / 表名、table: 或页面目标"
	case "sp":
		return "存储过程名称无效"
	case "adproc":
		return "未指定任务程序名称"
	}
	return "动作处理器尚未注册"
}

func object(a Action) bool {
	return a.Placement == "objbutton" || a.Placement == "objmenuitem" || a.Placement == "tabbutton"
}

// substitute replaces $OBJECTID$ / $MAINTABLE$ for the first selected record.
func substitute(script string, c ActionContext) string {
	id := ""
	if len(c.IDs) > 0 {
		id = jsonNumber(c.IDs[0])
	}
	return strings.NewReplacer("$OBJECTID$", id, "$MAINTABLE$", strings.ToUpper(c.Table)).Replace(script)
}

// stepsEffect resolves tables of navigate steps and returns them for the page.
func stepsEffect(steps []ScriptStep) (Effect, error) {
	for i := range steps {
		if steps[i].Kind == "navigate" {
			key := resolveTable(steps[i].Table)
			if key == "" {
				return Effect{}, security.Invalid("脚本要打开的表在新系统中不存在：" + steps[i].Table)
			}
			steps[i].Table = key
		}
	}
	raw, _ := json.Marshal(steps)
	return Effect{Code: EffectScript, Target: string(raw)}, nil
}

func configuredHandler(a Action) (RegisteredAction, bool) {
	script := strings.TrimSpace(a.Content)
	switch a.Type {
	case "url":
		if script == "" {
			return RegisteredAction{}, false
		}
		step := LegacyTarget(script, a.Target)
		if strings.HasPrefix(a.Target, "_") || object(a) {
			step = ScriptStep{Kind: "open", URL: script, Target: a.Target}
		}
		// pc.navigate's table form must name a published table (SYS_TABLE id or name).
		if (step.Kind == "open" && !sameSiteOrHTTP(step.URL)) || (step.Kind == "navigate" && resolveTable(step.Table) == "") {
			return RegisteredAction{}, false
		}
		return RegisteredAction{Operation: security.Query, Run: func(_ context.Context, c ActionContext) (Effect, error) {
			if step.Kind == "navigate" {
				return stepsEffect([]ScriptStep{{Kind: "navigate", Table: substitute(step.Table, c)}})
			}
			target := step.Target
			if target == "" || target == "_self" || !strings.HasPrefix(target, "_") {
				target = "_blank" // the new system is one page: _self would leave it
			}
			return Effect{Code: EffectOpenURL, Target: substitute(step.URL, c), UI: target}, nil
		}}, true
	case "js":
		if _, err := ParseLegacyScript(script); err != nil {
			return RegisteredAction{}, false
		}
		return RegisteredAction{Operation: security.Query, Run: func(_ context.Context, c ActionContext) (Effect, error) {
			steps, err := ParseLegacyScript(substitute(script, c))
			if err != nil {
				return Effect{}, err
			}
			return stepsEffect(steps)
		}}, true
	case "adproc":
		if script == "" {
			return RegisteredAction{}, false
		}
		return RegisteredAction{Operation: security.Query, Run: func(ctx context.Context, c ActionContext) (Effect, error) {
			var id int64
			if e := c.DB.QueryRow(ctx, "select id from xhsky_meta_runtime.sys_process where name=$1 and isactive='Y'", script).Scan(&id); e != nil {
				return Effect{}, security.Invalid("任务程序“" + script + "”不存在或未启用")
			}
			return Effect{Code: EffectOpenProcess, Target: jsonNumber(id)}, nil
		}}, true
	case "sp":
		name := strings.ToLower(script)
		if !spName.MatchString(name) {
			return RegisteredAction{}, false
		}
		return RegisteredAction{Operation: security.Modify, Run: func(ctx context.Context, c ActionContext) (Effect, error) {
			return runProcedure(ctx, c, name, script)
		}}, true
	}
	return RegisteredAction{}, false
}

// runProcedure calls fn(user id, query) → (code, message). The original shows the message
// (except codes 3 / 4) and then: 1 refreshes the list, 2 the page, 3 opens the message as
// a URL, 4 runs the message as a script, 99 closes; other codes only show the message.
// Errors are exceptions raised by the procedure, which roll the action back.
func runProcedure(ctx context.Context, c ActionContext, name, display string) (Effect, error) {
	schema, fn := "public", name
	if i := strings.IndexByte(name, '.'); i > 0 {
		schema, fn = name[:i], name[i+1:]
	}
	var exists bool
	if e := c.DB.QueryRow(ctx, `select exists(select 1 from pg_proc p join pg_namespace n on n.oid=p.pronamespace
 where n.nspname=$1 and p.proname=$2 and p.pronargs=2)`, schema, fn).Scan(&exists); e != nil {
		return Effect{}, e
	}
	if !exists {
		return Effect{}, security.Invalid("存储过程“" + display + "”不存在（需要两个参数：用户ID、查询）")
	}
	query := map[string]any{"table": strings.ToUpper(c.Table), "ids": c.IDs}
	if len(c.IDs) == 1 {
		query["id"] = c.IDs[0]
	}
	raw, _ := json.Marshal(query)
	var code int
	var message *string
	e := c.DB.QueryRow(ctx, "select code, message from "+meta.Quote(schema)+"."+meta.Quote(fn)+"($1::bigint, $2::jsonb)",
		c.Subject.UserID, string(raw)).Scan(&code, &message)
	if e != nil {
		if formrules.AsViolation(e) != nil {
			return Effect{}, e
		}
		return Effect{}, security.Invalid("存储过程执行失败：" + e.Error())
	}
	text := ""
	if message != nil {
		text = *message
	}
	switch code {
	case 1, 2, 99:
		return Effect{Code: code, Message: text}, nil
	case 3:
		if !sameSiteOrHTTP(text) {
			return Effect{}, security.Invalid("存储过程返回的地址无效")
		}
		return Effect{Code: EffectOpenURL, Target: text, UI: "_blank"}, nil
	case 4:
		steps, err := ParseLegacyScript(text)
		if err != nil {
			return Effect{}, err
		}
		return stepsEffect(steps)
	}
	if text == "" {
		text = "操作完成"
	}
	return Effect{Code: 0, Message: text}, nil
}

// validateConfiguredEffect checks the effects only configured actions produce.
func validateConfiguredEffect(ctx context.Context, db security.DB, s security.Subject, effect Effect) error {
	query := func(table string) error {
		d, e := (security.Service{DB: db}).Authorize(ctx, s, security.Resource{Table: table}, security.Query)
		if e != nil {
			return e
		}
		if !d.Allowed {
			return security.Deny(d.Reason)
		}
		return nil
	}
	switch effect.Code {
	case EffectOpenURL:
		if !sameSiteOrHTTP(effect.Target) {
			return security.Invalid("动作链接只能是 http / https 或站内路径")
		}
		if !urlTargets[effect.UI] {
			return security.Invalid("动作链接目标窗口无效")
		}
	case EffectOpenProcess:
		return query("sys_process")
	case EffectOpenRecord:
		table, raw, ok := strings.Cut(effect.Target, "/")
		id, err := strconv.ParseInt(raw, 10, 64)
		if !ok || err != nil || id < 1 || !meta.HasTable(table) {
			return security.Invalid("动作打开的记录无效")
		}
		d, e := (security.Service{DB: db}).Authorize(ctx, s, security.Resource{Table: table, ObjectID: &id}, security.Query)
		if e != nil {
			return e
		}
		if !d.Allowed {
			return security.Deny(d.Reason)
		}
	case EffectOpenRelated:
		var target struct {
			Table string `json:"table"`
		}
		if json.Unmarshal([]byte(effect.Target), &target) != nil || !meta.HasTable(target.Table) {
			return security.Invalid("动作打开的关联页面无效")
		}
	case EffectNavigate:
		if e := checkPageTarget(effect.Target); e != nil {
			return e
		}
	case EffectDownload:
		if !strings.HasPrefix(effect.Target, "/api/") || strings.Contains(effect.Target, "//") {
			return security.Invalid("动作下载地址无效")
		}
	case EffectScript:
		var steps []ScriptStep
		if json.Unmarshal([]byte(effect.Target), &steps) != nil || len(steps) == 0 || len(steps) > 20 {
			return security.Invalid("动作脚本步骤无效")
		}
		for _, step := range steps {
			switch step.Kind {
			case "navigate":
				if !meta.HasTable(step.Table) {
					return security.Invalid("动作导航目标未注册")
				}
				if e := query(step.Table); e != nil {
					return e
				}
			case "open":
				if !sameSiteOrHTTP(step.URL) {
					return security.Invalid("脚本打开的地址只能是 http / https 或站内路径")
				}
			case "refresh", "reload", "close":
			case "message":
				if len([]rune(step.Text)) > 2000 {
					return security.Invalid("脚本提示过长")
				}
			default:
				return security.Invalid("动作脚本步骤无效")
			}
		}
	default:
		return security.Invalid("动作效果码无效")
	}
	return nil
}

func jsonNumber(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}
