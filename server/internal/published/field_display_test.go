package published

import (
	"strings"
	"testing"
)

func TestFieldDisplayIssues(t *testing.T) {
	snapshot := func(column map[string]any) Snapshot {
		base := map[string]any{"id": 3, "sys_table_id": 1, "dbname": "VALUE", "isactive": "Y", "nullable": "Y"}
		for k, v := range column {
			base[k] = v
		}
		return Snapshot{
			"sys_table": {
				{"id": 1, "name": "DOC", "isactive": "Y"},
				{"id": 2, "name": "PROC", "isactive": "Y"},
				{"id": 10010, "name": "SYS_TABLE", "isactive": "Y"},
			},
			"sys_column": {
				{"id": 1, "sys_table_id": 1, "dbname": "PROC_ID", "isactive": "Y", "ref_column_id": 4},
				{"id": 2, "sys_table_id": 1, "dbname": "KIND", "isactive": "Y"},
				base,
				{"id": 4, "sys_table_id": 2, "dbname": "ID", "isactive": "Y"},
				{"id": 5, "sys_table_id": 2, "dbname": "SYS_TABLE_ID", "isactive": "Y", "xhsky_source": map[string]any{"reference_table": 10010}},
			},
			"sys_limitvalue": {
				{"sys_limitvalue_group_id": 144, "value": "text", "isactive": "Y"},
				{"sys_limitvalue_group_id": 144, "value": "condition", "isactive": "Y"},
				{"sys_limitvalue_group_id": 144, "value": "typed-value", "isactive": "Y"},
				{"sys_limitvalue_group_id": 144, "value": "json-form", "isactive": "Y"},
				{"sys_limitvalue_group_id": 144, "value": "scope-condition", "isactive": "Y"},
				{"sys_limitvalue_group_id": 144, "value": "sound", "isactive": "N"},
			},
		}
	}
	for _, tc := range []struct {
		name   string
		column map[string]any
		want   string
	}{
		{"valid condition", map[string]any{"displaytype": "condition", "display_props": `{"target_table_path":["proc_id","sys_table_id"]}`,
			"visible_when": `[{"field":"kind","op":"in","values":["A"]}]`, "clear_when_hidden": "Y"}, ""},
		{"valid format", map[string]any{"displaytype": "text", "display_props": `{"format":{"symbol":"¥ ","decimals":2,"thousands":true}}`}, ""},
		{"valid json form", map[string]any{"displaytype": "json-form", "display_props": `{"schema":{"parameters":{"label":"参数","type":"list","fields":{"key":{"label":"键","type":"text","required":true},"required":{"label":"必填","type":"boolean"}}},"permission":{"label":"权限","type":"select","options":[{"value":"modify","label":"修改"}]},"events":{"label":"事件","type":"list","item":{"label":"事件","type":"select","options":[{"value":"submit","label":"提交"}]}}}}`}, ""},
		{"valid scope condition", map[string]any{"displaytype": "scope-condition", "display_props": `{"target_table_path":["proc_id","sys_table_id"]}`}, ""},
		{"inactive display type", map[string]any{"displaytype": "sound"}, "显示类型未登记"},
		{"unknown display type", map[string]any{"displaytype": "workflow-rule"}, "显示类型未登记"},
		{"path without table", map[string]any{"displaytype": "condition", "display_props": `{"target_table_path":["proc_id"]}`}, "必须引用表定义"},
		{"path missing field", map[string]any{"displaytype": "condition", "display_props": `{"target_table_path":["nope"]}`}, "字段不存在"},
		{"condition requires path", map[string]any{"displaytype": "condition"}, "需要 target_table_path"},
		{"scope condition requires path", map[string]any{"displaytype": "scope-condition"}, "需要 target_table_path"},
		{"json form requires schema", map[string]any{"displaytype": "json-form"}, "需要 schema"},
		{"json form schema object", map[string]any{"displaytype": "json-form", "display_props": `{"schema":[]}`}, "1–32 个字段"},
		{"json form select options", map[string]any{"displaytype": "json-form", "display_props": `{"schema":{"kind":{"label":"类型","type":"select"}}}`}, "select 需要 options"},
		{"json form nested list", map[string]any{"displaytype": "json-form", "display_props": `{"schema":{"items":{"label":"项","type":"list","item":{"label":"子项","type":"list"}}}}`}, "type 无效"},
		{"json form list content", map[string]any{"displaytype": "json-form", "display_props": `{"schema":{"items":{"label":"项","type":"list"}}}`}, "必须且只能定义 item 或 fields"},
		{"typed value", map[string]any{"displaytype": "typed-value", "display_props": `{"type_field":"kind","types":{"B":"color"}}`}, "取值类型无效"},
		{"unknown prop", map[string]any{"display_props": `{"colour":"red"}`}, "未登记的显示属性"},
		{"not object", map[string]any{"display_props": `[1]`}, "JSON 对象"},
		{"bad format", map[string]any{"display_props": `{"format":{"decimals":2,"min_decimals":3}}`}, "min_decimals"},
		{"condition field", map[string]any{"visible_when": `[{"field":"other","op":"eq","value":"1"}]`}, "显示条件字段"},
		{"condition op", map[string]any{"visible_when": `[{"field":"kind","op":"gt","value":"1"}]`}, "运算符无效"},
		{"in needs values", map[string]any{"visible_when": `[{"field":"kind","op":"in"}]`}, "需要 1–64 个 values"},
		{"self", map[string]any{"visible_when": `[{"field":"value","op":"present"}]`}, "不能引用字段自身"},
		{"clear needs condition", map[string]any{"clear_when_hidden": "Y"}, "需要显示条件"},
		{"clear needs nullable", map[string]any{"clear_when_hidden": "Y", "nullable": "N", "visible_when": `[{"field":"kind","op":"present"}]`}, "必须允许为空"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			issues := fieldDisplayIssues(snapshot(tc.column), legacyDefinitions{})
			if tc.want == "" {
				if len(issues) != 0 {
					t.Fatal(issues)
				}
				return
			}
			if len(issues) == 0 || !strings.Contains(issues[0].Reason, tc.want) || issues[0].RecordID != 3 {
				t.Fatal(issues)
			}
		})
	}
	// A display type outside the registry may remain on the field that already had it.
	s := snapshot(map[string]any{"displaytype": "workflow-rule"})
	installed := definitionIndex{index(s["sys_table"]), index(s["sys_column"])}
	if issues := fieldDisplayIssues(s, legacyDefinitions{install: installed}); len(issues) != 0 {
		t.Fatal(issues)
	}
}
