package catalog

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"

	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/published"
	"xh-sky/server/internal/security"
)

// EffectOpenRelated (H4) asks the hosting page to open a related record or a
// filtered list. Target is JSON {table, id?, parent?, filter?}.
const EffectOpenRelated = 11

// relatedHandler resolves the url action forms that open a page of another form
// from the source record:
//
//	new:<table>                       a new record whose parent is the source record
//	list:<table>?<field>=<value>&...  the list filtered by literal values or $OBJECTID$
func relatedHandler(a Action) (RegisteredAction, bool) {
	kind, table, values, ok := relatedTarget(a.Content, meta.Current())
	if !ok {
		return RegisteredAction{}, false
	}
	operation := security.Query
	if kind == "new" {
		operation = security.Create
	}
	return RegisteredAction{Operation: security.Query, Run: func(ctx context.Context, c ActionContext) (Effect, error) {
		if len(c.IDs) != 1 {
			return Effect{}, security.Invalid("请选择一条来源记录")
		}
		d, e := (security.Service{DB: c.DB}).Authorize(ctx, c.Subject, security.Resource{Table: table}, operation)
		if e != nil {
			return Effect{}, e
		}
		if !d.Allowed {
			return Effect{}, security.Deny(d.Reason)
		}
		target := map[string]any{"table": table}
		if kind == "new" {
			target["id"] = 0
			target["parent"] = map[string]any{"table": c.Table, "id": c.IDs[0]}
		} else {
			filter := map[string]string{}
			for key, v := range values {
				filter[key] = substitute(v[0], c)
			}
			target["filter"] = filter
		}
		raw, _ := json.Marshal(target)
		return Effect{Code: EffectOpenRelated, Target: string(raw)}, nil
	}}, true
}

// relatedTarget parses new:/list: content against the given forms: the process
// registry when running, the candidate snapshot when publishing.
func relatedTarget(content string, forms published.FormLookup) (kind, table string, values url.Values, ok bool) {
	kind, rest, _ := strings.Cut(content, ":")
	table, rawQuery, _ := strings.Cut(rest, "?")
	table = strings.ToLower(strings.TrimSpace(table))
	if !meta.ValidIdentifier(table) || !forms.HasTable(table) || kind == "new" && rawQuery != "" {
		return "", "", nil, false
	}
	values, err := url.ParseQuery(rawQuery)
	if err != nil || kind == "list" && len(values) == 0 {
		return "", "", nil, false
	}
	for key, v := range values {
		if !meta.ValidIdentifier(key) || !forms.HasColumn(table, key) || len(v) != 1 {
			return "", "", nil, false
		}
	}
	return kind, table, values, true
}
