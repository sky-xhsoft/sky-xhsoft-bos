//go:build ignore

// Generate server/samples/crm/crm-workspace.json, the CRM workspace package
// (key crm-workspace): the custom page 商机看板 (crm:board) with its menu entry,
// the opportunity's G3 state configuration and the no-deal pool rule.
//
//	cd server/samples/crm && go run gen_workspace.go
//
// The package is installed after crm-v1.json and configuration.hurl, because
// it refers to the actions that file creates. The pages are bundled front-end
// components (web/src/modules/crm). Version 2 replaced version 1's generic
// dashboard and kanban configuration (H12) and mounted both pages as menu
// entries; version 3 drops the page registrations and writes the pages in the
// directories' url (I1). Version 4 (user 2026-12-01): CRM 首页 is the
// subsystem's own web link (crm package version 5 sets sys_subsystem.url =
// crm:home), so the menu entry 工作空间 / CRM 首页 is retired. Version 5
// (user 2026-12-01): 商机看板 is the list menu action CRM_OPPORTUNITY_BOARD on
// 商机 (configuration.hurl, opening crm:board?table=crm_opportunity), so the
// menu entry 工作空间 / 商机看板 is retired the same way. Each retired
// directory item stays in the manifest, inactive and no longer the subsystem
// home: a package upgrade keeps the items a newer version omits, so writing
// the disabled values retires the entry on installed sites the way 1063 did.
// The grants on them are dropped, because the installer refuses to grant an
// inactive directory and a grant already installed keeps its directory. The
// roles stay: they are the bindings of the groups installed before this package.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	b "xh-sky/server/internal/packagebundle"
)

type M = map[string]any

var items []b.Item

func add(key, kind string, refs map[string]string, values M) {
	it := b.Item{Key: key, Type: kind, Phase: b.Phase(kind), Source: 1, Policy: "preserve", Refs: refs}
	if v := text(values); len(v) > 0 {
		it.Values = v
	}
	items = append(items, it)
}

func text(values M) map[string]string {
	out := map[string]string{}
	for k, v := range values {
		switch v := v.(type) {
		case string:
			out[k] = v
		case int:
			out[k] = strconv.Itoa(v)
		case bool:
			out[k] = strconv.FormatBool(v)
		default:
			raw, err := json.Marshal(v)
			if err != nil {
				panic(err)
			}
			out[k] = string(raw)
		}
	}
	return out
}

func form(name string) string {
	key := "form." + name
	for _, it := range items {
		if it.Key == key {
			return key
		}
	}
	add(key, "base-form", nil, M{"name": name})
	return key
}

func action(table, name string) string {
	key := "action." + strings.ToLower(name)
	add(key, "base-action", nil, M{"form": table, "name": name})
	return key
}

func main() {
	add("subsystem.crm", "base-subsystem", nil, M{"name": "客户关系"})
	closeOpportunity := action("crm_opportunity", "CRM_CLOSE_OPPORTUNITY")
	newQuote := action("crm_opportunity", "CRM_NEW_QUOTE")
	acceptedQuotes := action("crm_opportunity", "CRM_ACCEPTED_QUOTES")
	poolRecycle := action("crm_account", "CRM_POOL_RECYCLE")

	// The custom pages are written in url (I1). Both menu entries of the
	// 工作空间 category are retired and stay in the manifest inactive: CRM 首页
	// (version 4) is opened by the subsystem's url, 商机看板 (version 5) by the
	// list menu action on 商机. The category keeps no active directory.
	add("category.workspace", "category", map[string]string{"sys_subsystem_id": "subsystem.crm"}, M{"name": "工作空间", "orderno": 5, "isactive": "Y"})
	add("dir.home", "directory", map[string]string{"sys_tablecategory_id": "category.workspace"},
		M{"name": "CRM 首页", "description": "CRM 首页", "isactive": "N", "url": "crm:home", "nav_home": false})
	add("dir.board", "directory", map[string]string{"sys_tablecategory_id": "category.workspace"},
		M{"name": "商机看板", "description": "商机看板", "isactive": "N", "url": "crm:board?table=crm_opportunity"})

	// The opportunity's G3 state configuration (H4 transition extensions).
	opportunity := form("crm_opportunity")
	add("state.opportunity", "state-model", map[string]string{"sys_table_id": opportunity},
		M{"definition": M{"field": "stage_id", "dictionary": M{"code": "code", "sort": "sort_no", "terminal": "terminal_flag"}}})
	add("transition.opportunity.advance", "transition", map[string]string{"sys_table_id": opportunity, "on_reject_action_id": newQuote},
		M{"code": "advance", "definition": M{"source": "$open", "target": "$next"}})
	add("transition.opportunity.won", "transition", map[string]string{"sys_table_id": opportunity, "action_id": closeOpportunity, "after_action_id": acceptedQuotes},
		M{"code": "won", "definition": M{"source": "$last", "target": "WON", "confirmation": "确认赢单？"}})
	add("transition.opportunity.lost", "transition", map[string]string{"sys_table_id": opportunity, "action_id": closeOpportunity},
		M{"code": "lost", "definition": M{"source": "$open", "target": "LOST", "condition": `loss_reason != null && loss_reason != ""`, "confirmation": "确认输单？",
			"input_fields": []any{M{"field": "loss_reason", "required": true, "label": "输单原因"}, M{"field": "competitor"}, M{"field": "loss_note"}}}})
	for _, f := range []string{"stage_id", "probability", "manual_amount", "quote_amount", "expected_amount"} {
		code := "lock_terminal_" + f + "_update"
		add("lock.opportunity."+f, "state-lock", map[string]string{"sys_table_id": opportunity},
			M{"code": code, "definition": M{"state": "$terminal", "field": f, "operation": "update", "child": ""}})
	}

	// Pool recycling after no_deal_days without a first deal (with idle_days in configuration.hurl).
	add("rule.pool_no_deal", "time-rule", map[string]string{"sys_table_id": form("crm_account"), "action_id": poolRecycle},
		M{"code": "pool_no_deal", "definition": M{"anchor_field": "assigned_at", "offset_field": "team_id.pool_rule_id.no_deal_days", "unit": "days",
			"timezone": "Asia/Shanghai", "period": "daily", "condition": `assignee_id != null && first_deal_on == null && isactive == "Y"`}})

	// The sample's administrator, sales and manager groups. Neither retired
	// directory gets a grant: the installer only grants active directories, so
	// the query grant on 商机看板 is dropped with its menu entry (version 5). The
	// board itself is reached through the action, which follows the query
	// permission of its table parameter (crm_opportunity).
	for _, role := range []string{"admin", "sales", "manager"} {
		add("role."+role, "group", nil, nil)
	}

	m := b.Manifest{Key: "crm-workspace", Version: 5, Items: items}
	if _, err := m.Plan(); err != nil {
		panic(err)
	}
	raw, err := json.Marshal(m)
	if err != nil {
		panic(err)
	}
	// Write the content as the published download does (PostgreSQL jsonb text),
	// so the distributed file equals a download of the installed version.
	var doc any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err = dec.Decode(&doc); err != nil {
		panic(err)
	}
	var content bytes.Buffer
	jsonbText(&content, doc)
	out, err := json.Marshal(b.Pack(content.Bytes()))
	if err != nil {
		panic(err)
	}
	if err = os.WriteFile("crm-workspace.json", out, 0o644); err != nil {
		panic(err)
	}
	fmt.Println(len(items), "items")
}

// jsonbText writes compact JSON with PostgreSQL jsonb key order (shorter keys
// first, then bytewise) and without HTML escaping.
func jsonbText(w *bytes.Buffer, v any) {
	switch v := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		slices.SortFunc(keys, func(a, b string) int {
			if len(a) != len(b) {
				return len(a) - len(b)
			}
			return strings.Compare(a, b)
		})
		w.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				w.WriteByte(',')
			}
			jsonbText(w, k)
			w.WriteByte(':')
			jsonbText(w, v[k])
		}
		w.WriteByte('}')
	case []any:
		w.WriteByte('[')
		for i, x := range v {
			if i > 0 {
				w.WriteByte(',')
			}
			jsonbText(w, x)
		}
		w.WriteByte(']')
	default:
		var one bytes.Buffer
		enc := json.NewEncoder(&one)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(v); err != nil {
			panic(err)
		}
		w.Write(bytes.TrimSuffix(one.Bytes(), []byte("\n")))
	}
}
