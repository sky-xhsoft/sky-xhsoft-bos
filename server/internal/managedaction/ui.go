package managedaction

import (
	"slices"
	"strings"

	"xh-sky/server/internal/security"
)

// UIEffect identifies a fixed UI and its minimum source permission. The UI's
// eventual submission is independently authorized by the owning service.
//
// Table lists the host forms, separated by spaces. Draft marks an effect that
// also opens on an unsaved object (draft_preview); Lifecycle marks one that
// stays available while the object is read-only (read_only). Handler names the
// configured handler whose result dialog the effect selects; such an effect is
// never opened by a ui script.
type UIEffect struct {
	Table      string
	Operation  security.Operation
	Capability string
	Pending    bool
	Draft      bool
	Lifecycle  bool
	Handler    string
}

var uiEffects = map[string]UIEffect{
	"identity.password":     {Table: "sys_users", Operation: security.Query},
	"identity.permissions":  {Table: "sys_groups", Operation: security.Modify, Capability: "permission.manage"},
	"jobs.trigger.check":    {Table: "sys_trigger", Operation: security.Query},
	"jobs.trigger.preview":  {Table: "sys_trigger", Operation: security.Query, Draft: true},
	"jobs.queue.control":    {Table: "sys_processqueue", Operation: security.Modify},
	"jobs.queue.status":     {Table: "sys_processqueue", Operation: security.Query},
	"jobs.instance.create":  {Table: "sys_process", Operation: security.Modify},
	"jobs.instance.run":     {Table: "sys_pinstance", Operation: security.Modify},
	"jobs.instance.history": {Table: "sys_pinstance", Operation: security.Query},
	"notice.submit":         {Table: "sys_notice2", Operation: security.Post, Lifecycle: true},
	"notice.unsubmit":       {Table: "sys_notice2", Operation: security.Unpost, Lifecycle: true},
	"message.void":          {Table: "sys_message", Operation: security.Void, Lifecycle: true},
	"param.effective":       {Table: "sys_param sys_v_param", Operation: security.Query},
	"certificate.view":      {Table: "sys_v_param", Operation: security.Modify, Handler: "go:f.certificate"},
	"catalog.analysis":      {Table: "sys_table", Pending: true},
	"catalog.copy":          {Table: "sys_table", Pending: true},
	"report.assign":         {Table: "re_v_cxtab", Operation: security.Modify},
	"report.define":         {Table: "re_v_cxtab", Operation: security.Modify},
	"report.recognize":      {Table: "re_v_cxtab", Operation: security.Modify},
	"report.plan":           {Table: "re_v_cxtab", Operation: security.Modify},
	"report.copy":           {Table: "re_v_cxtab", Operation: security.Modify},
}

// LookupUIEffect returns the effect registered under key for the host table.
func LookupUIEffect(key, table string) (UIEffect, bool) {
	e, ok := uiEffects[key]
	return e, ok && slices.Contains(strings.Fields(e.Table), table)
}
