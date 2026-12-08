package catalog

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"xh-sky/server/internal/security"
)

// X2a: a url action whose content is a page target opens that page; the
// effect carries the structured target {kind, page_key, props}.
func TestPageTargetURLAction(t *testing.T) {
	for content, ok := range map[string]bool{
		"crm:board?table=crm_opportunity": true,
		"crm:home":                        true,
		" crm:board ":                     true,
		"page:portal?portalId=12":         true,
		"crm:board?":                      false, // empty parameters
		"crm:board?table=a&table=b":       false, // a parameter twice
		"crm:board?onload=1":              false, // event handler as a page parameter
		"table:crm_opportunity":           false, // the table: handler
		"report:12":                       false, // not a page
		"portal:3":                        false,
		"https://example.invalid/":        false, // a web link
		"crm_opportunity":                 false, // a legacy table name
	} {
		if _, got := pageTarget(content); got != ok {
			t.Errorf("%q: page target %v, want %v", content, got, ok)
		}
		handler, enabled := handlerFor(Action{Table: "crm_opportunity", Name: "BOARD", Placement: "listmenuitem", Type: "url", Content: content})
		if !ok {
			continue
		}
		if !enabled || handler.Operation != security.Query {
			t.Errorf("%q: handler enabled=%v operation=%q", content, enabled, handler.Operation)
			continue
		}
		// A page parameter table is authorized against the database
		// (TestURLActionOpensPageTarget in the app package).
		if strings.Contains(content, "table=") {
			continue
		}
		// Without a selection: the page opens from the list menu.
		effect, err := handler.Run(context.Background(), ActionContext{Table: "crm_opportunity"})
		if err != nil {
			t.Errorf("%q: %v", content, err)
			continue
		}
		if err := validateConfiguredEffect(context.Background(), nil, security.Subject{}, effect); err != nil {
			t.Errorf("%q: effect rejected: %v", content, err)
		}
		key, query, _ := strings.Cut(strings.TrimSpace(content), "?")
		props := map[string]any{}
		if query != "" {
			props = map[string]any{"portalId": 12}
		}
		target, _ := json.Marshal(map[string]any{"kind": "page", "page_key": key, "props": props})
		want, _ := json.Marshal(Effect{Code: EffectNavigate, Target: string(target)})
		if got, _ := json.Marshal(effect); string(got) != string(want) {
			t.Errorf("%q: effect %s, want %s", content, got, want)
		}
		// Only a url action reads its content as a page target.
		if _, enabled := handlerFor(Action{Table: "crm_opportunity", Placement: "listmenuitem", Type: "js", Content: content}); enabled {
			t.Errorf("%q: a js action opened a page", content)
		}
	}
	// go: names a registered handler whatever the action type; it is never a page.
	// The factory go:f.certificate keeps its registered handler, and without one
	// the action stays disabled as before.
	handler, enabled := handlerFor(Action{Table: "sys_v_param", Placement: "objbutton", Type: "url", Content: "go:f.certificate"})
	if effect, err := handler.Run(context.Background(), ActionContext{Table: "sys_v_param"}); !enabled || err != nil || effect.Code == EffectNavigate {
		t.Errorf("go:f.certificate: enabled=%v effect=%+v err=%v", enabled, effect, err)
	}
	if _, enabled := handlerFor(Action{Table: "crm_opportunity", Placement: "listmenuitem", Type: "url", Content: "go:board"}); enabled {
		t.Error("an unregistered go: handler reference opened a page")
	}
	for _, raw := range []string{`{"kind":"page","page_key":"crm:board?"}`, `{"kind":"page","page_key":"report:12"}`, `{"kind":"table","page_key":"crm:board"}`, `not json`} {
		if err := validateConfiguredEffect(context.Background(), nil, security.Subject{}, Effect{Code: EffectNavigate, Target: raw}); err == nil {
			t.Errorf("effect target %s accepted", raw)
		}
	}
}
