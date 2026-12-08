package published

import (
	"os"
	"regexp"
	"slices"
	"testing"

	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

// X3: portal blocks are validated at publication like every other piece of
// structure. The component keys a block may name are exactly the ones the
// client registry declares.
func portalBlockSnapshot() Snapshot {
	return Snapshot{
		"sys_portal":        {{"id": int64(4), "isactive": "Y"}},
		"sys_table":         {{"id": int64(1), "name": "FORM", "mask": "Q", "isactive": "Y", "sys_tablecategory_id": int64(2)}},
		"sys_tablecategory": {{"id": int64(2), "isactive": "Y", "sys_subsystem_id": int64(3)}},
		"sys_subsystem":     {{"id": int64(3), "isactive": "Y"}},
		"sys_listdataconf":  {{"id": int64(6), "isactive": "Y", "sys_table_id": int64(1)}},
		"sys_listuiconf":    {{"id": int64(7), "isactive": "Y"}},
		"sys_objuiconf":     {{"id": int64(8), "isactive": "Y"}},
	}
}

func portalBlockRow(changes map[string]any) map[string]any {
	row := map[string]any{
		"id": int64(10), "portal_id": int64(4), "block_key": "inbox", "title": "待办", "kind": "component",
		"component_key": "inbox", "order_no": int64(10), "row_limit": int64(10), "default_width": int64(12),
		"default_height": "standard", "allowed_sizes": map[string]any{"widths": []any{int64(6), int64(12)},
			"heights": []any{"compact", "standard", "tall"}}, "isactive": "Y",
	}
	for key, value := range changes {
		if value == nil {
			delete(row, key)
			continue
		}
		row[key] = value
	}
	return row
}

func TestPortalBlockPublication(t *testing.T) {
	s := portalBlockSnapshot()
	if issues := portalBlockIssues(s); len(issues) != 0 {
		t.Fatal("a snapshot without blocks is valid", issues)
	}
	valid := func(t *testing.T, rows ...map[string]any) {
		t.Helper()
		s["sys_portal_block"] = rows
		if issues := portalBlockIssues(s); len(issues) != 0 {
			t.Fatalf("accepted blocks rejected: %v", issues)
		}
		if issues := validateStructure(s, security.Subject{}, nil, nil); len(issues) != 0 {
			t.Fatalf("structure rejected: %v", issues)
		}
	}
	list := func(changes map[string]any) map[string]any {
		row := portalBlockRow(map[string]any{"block_key": "notice", "kind": "list", "dataconf_id": int64(6),
			"listuiconf_id": int64(7), "objuiconf_id": int64(8)})
		delete(row, "component_key")
		for key, value := range changes {
			if value == nil {
				delete(row, key)
				continue
			}
			row[key] = value
		}
		return row
	}
	for _, key := range meta.PortalBlockComponents {
		valid(t, portalBlockRow(map[string]any{"component_key": key}))
	}
	valid(t, list(nil), list(map[string]any{"block_key": "other", "objuiconf_id": nil}),
		portalBlockRow(map[string]any{"block_key": "recent", "component_key": "recent", "isactive": "N"}))
	// A portal with blocks may omit its own list configuration.
	s["sys_portal_block"] = []map[string]any{portalBlockRow(nil)}
	if issues := validateStructure(s, security.Subject{}, nil, nil); len(issues) != 0 {
		t.Fatal("portal with blocks needs no list of its own", issues)
	}
	s["sys_portal_block"] = nil
	if issues := validateStructure(s, security.Subject{}, nil, nil); len(issues) == 0 {
		t.Fatal("portal without blocks needs its own list")
	}
	for _, tc := range []struct {
		name   string
		row    map[string]any
		reason string
	}{
		{"unknown_component", portalBlockRow(map[string]any{"component_key": "recent"}), "组件键未在组件注册表登记"},
		{"empty_component", portalBlockRow(map[string]any{"component_key": nil}), "组件键未在组件注册表登记"},
		{"component_with_list", portalBlockRow(map[string]any{"dataconf_id": int64(6)}), "组件区块不引用"},
		{"unknown_kind", portalBlockRow(map[string]any{"kind": "report"}), "区块类型须为列表或组件"},
		{"duplicate_key", portalBlockRow(map[string]any{"id": int64(11)}), "区块键重复"},
		{"bad_key", portalBlockRow(map[string]any{"block_key": "Notice"}), "区块键"},
		{"blank_title", portalBlockRow(map[string]any{"title": " "}), "区块标题"},
		{"html_title", portalBlockRow(map[string]any{"title": "<b>待办</b>"}), "区块标题"},
		{"bad_active", portalBlockRow(map[string]any{"isactive": "true"}), "可用状态"},
		{"limit_high", portalBlockRow(map[string]any{"row_limit": int64(101)}), "行数上限"},
		{"limit_negative", portalBlockRow(map[string]any{"row_limit": int64(-1)}), "行数上限"},
		{"width_not_offered", portalBlockRow(map[string]any{"default_width": int64(6), "allowed_sizes": map[string]any{"widths": []any{int64(12)}, "heights": []any{"compact"}}}), "默认宽度"},
		{"width_unknown", portalBlockRow(map[string]any{"allowed_sizes": map[string]any{"widths": []any{int64(5), int64(12)}, "heights": []any{"compact", "standard", "tall"}}}), "6 或 12"},
		{"height_not_offered", portalBlockRow(map[string]any{"allowed_sizes": map[string]any{"widths": []any{int64(6), int64(12)}, "heights": []any{"compact"}}}), "默认高度"},
		{"height_unknown", portalBlockRow(map[string]any{"default_height": "huge", "allowed_sizes": map[string]any{"widths": []any{int64(6), int64(12)}, "heights": []any{"huge"}}}), "高度须为预设值"},
		{"missing_sizes", portalBlockRow(map[string]any{"allowed_sizes": nil}), "默认宽度"},
		{"missing_portal", portalBlockRow(map[string]any{"portal_id": int64(99)}), "所属门户不存在"},
		{"list_without_data", list(map[string]any{"dataconf_id": nil}), "数据配置或列表样式不存在或已停用"},
		{"list_without_style", list(map[string]any{"listuiconf_id": nil}), "数据配置或列表样式不存在或已停用"},
		{"list_style_disabled", list(map[string]any{"listuiconf_id": int64(9)}), "数据配置或列表样式不存在或已停用"},
		{"list_object_disabled", list(map[string]any{"objuiconf_id": int64(9)}), "对象布局不存在或已停用"},
		{"list_source_missing", list(map[string]any{"dataconf_id": int64(10)}), "来源表单及所属类别、子系统必须启用并允许查询"},
		{"list_component_key", list(map[string]any{"component_key": "inbox"}), "列表区块不引用组件"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := portalBlockSnapshot()
			s["sys_listdataconf"] = append(s["sys_listdataconf"], map[string]any{"id": int64(10), "isactive": "Y", "sys_table_id": int64(11)})
			s["sys_portal_block"] = []map[string]any{tc.row}
			if tc.name == "duplicate_key" {
				// The same key as a valid block of the same portal.
				s["sys_portal_block"] = append([]map[string]any{portalBlockRow(nil)}, tc.row)
			}
			issues := portalBlockIssues(s)
			if len(issues) != 1 || !regexp.MustCompile(tc.reason).MatchString(issues[0].Reason) {
				t.Fatalf("want one issue matching %q, got %v", tc.reason, issues)
			}
			if issues[0].RecordTable != "sys_portal_block" || issues[0].Field != "block_key" {
				t.Fatalf("issue location: %+v", issues[0])
			}
		})
	}
	// Only an enabled block is held to its kind's rules; a disabled block may
	// keep a configuration that is not registered (yet).
	s = portalBlockSnapshot()
	s["sys_portal_block"] = []map[string]any{list(map[string]any{"isactive": "N", "dataconf_id": nil})}
	if issues := portalBlockIssues(s); len(issues) != 0 {
		t.Fatal("disabled block checked as enabled", issues)
	}
	s["sys_portal"][0]["isactive"] = "N"
	s["sys_portal_block"] = []map[string]any{list(map[string]any{"dataconf_id": nil})}
	if issues := portalBlockIssues(s); len(issues) != 0 {
		t.Fatal("block of a disabled portal checked as enabled", issues)
	}
}

// The server list and the client registry name the same component blocks.
func TestPortalBlockComponentsMatchClientRegistry(t *testing.T) {
	raw, err := os.ReadFile("../../../web/src/modules/listops/extensions.ts")
	if err != nil {
		t.Fatal(err)
	}
	source := string(raw)
	start := regexp.MustCompile(`(?m)^export const portalBlockComponents = \{`).FindStringIndex(source)
	if start == nil {
		t.Fatal("portalBlockComponents is not declared in the client registry")
	}
	body := source[start[1]:]
	if end := regexp.MustCompile(`(?m)^\}`).FindStringIndex(body); end != nil {
		body = body[:end[0]]
	}
	var client []string
	for _, match := range regexp.MustCompile(`(?:'([a-z0-9_-]+)'|\b([a-z0-9_-]+)):\s*defineAsyncComponent`).FindAllStringSubmatch(body, -1) {
		key := match[1]
		if key == "" {
			key = match[2]
		}
		client = append(client, key)
	}
	slices.Sort(client)
	server := slices.Clone(meta.PortalBlockComponents)
	slices.Sort(server)
	if len(client) == 0 || !slices.Equal(client, server) {
		t.Fatalf("client registry %v and meta.PortalBlockComponents %v differ", client, server)
	}
}
