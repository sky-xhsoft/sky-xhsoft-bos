package catalog

import (
	"context"
	"encoding/json"
	"strings"

	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

// pageTarget reads the content of a url action written as a page target (X2a):
//
//	<namespace>:<name>[?key=value&...]  a custom page by its key, the parameters as page props
//
// It uses the navigation url syntax (meta.ParseNavURL). ok is false for other
// content (web links, table:, new:, list:, legacy table names) and for a
// malformed target, which stays a disabled action.
func pageTarget(content string) (meta.NavTarget, bool) {
	t, ok, err := meta.ParseNavURL(strings.TrimSpace(content))
	return t, ok && err == nil && t.Kind == meta.NavPage
}

// pageHandler opens the page named by the url action. Like every read-only
// action it needs the query right of the host form; a page parameter table
// needs the query right of that form, as a navigation url does.
func pageHandler(a Action) RegisteredAction {
	target, _ := pageTarget(a.Content)
	// Built from the parsed target, so the page receives typed scalar props only.
	raw, _ := json.Marshal(struct {
		Kind    string         `json:"kind"`
		PageKey string         `json:"page_key"`
		Props   map[string]any `json:"props"`
	}{meta.NavPage, target.Key, target.Props})
	return RegisteredAction{Operation: security.Query, Run: func(ctx context.Context, c ActionContext) (Effect, error) {
		if e := pageTableAllowed(ctx, c, target.Props); e != nil {
			return Effect{}, e
		}
		return Effect{Code: EffectNavigate, Target: string(raw)}, nil
	}}
}

func pageTableAllowed(ctx context.Context, c ActionContext, props map[string]any) error {
	name, _ := props["table"].(string)
	if name == "" {
		return nil
	}
	d, e := (security.Service{DB: c.DB}).Authorize(ctx, c.Subject, security.Resource{Table: strings.ToLower(name)}, security.Query)
	if e != nil {
		return e
	}
	if !d.Allowed {
		return security.Deny(d.Reason)
	}
	return nil
}

// checkPageTarget accepts only the page target a url action carries.
func checkPageTarget(raw string) error {
	var target struct {
		Kind    string `json:"kind"`
		PageKey string `json:"page_key"`
	}
	if json.Unmarshal([]byte(raw), &target) != nil || target.Kind != meta.NavPage {
		return security.Invalid("动作页面目标无效")
	}
	if _, ok := pageTarget(target.PageKey); !ok {
		return security.Invalid("动作页面目标无效")
	}
	return nil
}
