// Package managedaction describes managed actions shared by publication and
// execution: the options of an action and its JS script (script.go).
package managedaction

import (
	"context"
	"fmt"
	"strings"

	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
	"xh-sky/server/migrations"
)

type Parameter struct {
	Key      string   `json:"key"`
	Label    string   `json:"label"`
	Type     string   `json:"type,omitempty"`
	Required bool     `json:"required"`
	Table    string   `json:"table,omitempty"`
	Options  []string `json:"options,omitempty"`
}

// Options are SYS_ACTION.MANAGED_OPTIONS: the declared parameters, the
// permission the source row needs and the events the action is bound to. What
// the action does is its script (SYS_ACTION.SCRIPTS).
type Options struct {
	Parameters []Parameter        `json:"parameters"`
	Permission security.Operation `json:"permission"`
	Events     []string           `json:"events"`
}

func (o Options) Operation() security.Operation {
	if o.Permission == "" {
		return security.Modify
	}
	return o.Permission
}

// MaxBatchRows is the largest row limit of one api.query call.
const MaxBatchRows = 500

func ControlledObtain(method string) bool {
	return method == "byPage" || method == "object" || method == "select"
}

func Protected(key string) bool {
	switch key {
	case "id", "ownerid", "modifierid", "creationdate", "modifieddate", "sys_client_id", "sys_org_id", "version", "execution_id", "round_no", "status":
		return true
	}
	return strings.HasPrefix(key, "au_") || migrations.SensitiveColumn(key)
}

// Validate checks the options of a managed action on source; forms holds the
// active forms of the publication.
func (o Options) Validate(source string, forms map[string]bool) error {
	if !forms[source] || len(o.Parameters) > 32 {
		return fmt.Errorf("动作需要启用的来源表，参数最多 32 个")
	}
	switch o.Operation() {
	case security.Modify, security.Assign, security.Claim, security.Delegate:
	default:
		return fmt.Errorf("来源行权限无效")
	}
	events := map[string]bool{}
	for _, e := range o.Events {
		if events[e] || (e != "submit" && e != "unsubmit" && e != "complete" && e != "notify") {
			return fmt.Errorf("动作事件无效或重复")
		}
		events[e] = true
	}
	params := map[string]bool{}
	for _, p := range o.Parameters {
		switch p.Type {
		case "", "string", "number", "date", "boolean", "select", "reference":
		default:
			return fmt.Errorf("参数 %q 类型无效", p.Key)
		}
		if !meta.ValidIdentifier(p.Key) || p.Label == "" || params[p.Key] || (p.Table != "" && !forms[p.Table]) || (len(events) > 0 && p.Required) {
			return fmt.Errorf("参数 %q 无效、重复或无法由事件提供", p.Key)
		}
		params[p.Key] = true
	}
	return nil
}

// RowContext uses the same configuration records as the generic form editor.
func RowContext(ctx context.Context, table string) context.Context {
	if meta.IsConfiguration(table) {
		return meta.WithDraftData(ctx)
	}
	return ctx
}

// Load reads the published options and script of a managed action.
func Load(ctx context.Context, db security.DB, id int64) (Options, string, error) {
	var o Options
	var script string
	err := db.QueryRow(ctx, `select a.managed_options, coalesce(a.scripts,'') from xhsky_meta_runtime.sys_action a where a.id=$1`, id).Scan(&o, &script)
	return o, script, err
}
