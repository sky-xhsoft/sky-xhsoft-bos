package published

import (
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Display types are the active values of option group 144 (SYS_COLUMN.DISPLAYTYPE).
const displayTypeGroup = 144

var displayKeyRE = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

// fieldDisplayIssues checks SYS_COLUMN.DISPLAYTYPE, DISPLAY_PROPS, VISIBLE_WHEN and
// CLEAR_WHEN_HIDDEN of active fields. An unregistered display type may only stay on
// the field that already had it (published or installed definition).
func fieldDisplayIssues(s Snapshot, legacy legacyDefinitions) []Issue {
	var issues []Issue
	tables, columns := index(s["sys_table"]), index(s["sys_column"])
	registered := map[string]bool{}
	for _, v := range s["sys_limitvalue"] {
		if integer(v["sys_limitvalue_group_id"]) == displayTypeGroup && v["isactive"] == "Y" {
			registered[strings.ToLower(text(v["value"]))] = true
		}
	}
	// Field keys per table: the physical name, or the source key of a virtual column.
	keys := map[int64]map[string]map[string]any{}
	for _, c := range columns {
		if c["isactive"] != "Y" {
			continue
		}
		id := integer(c["sys_table_id"])
		if keys[id] == nil {
			keys[id] = map[string]map[string]any{}
		}
		keys[id][strings.ToLower(text(c["dbname"]))] = c
		if key := text(object(c["xhsky_source"])["key"]); key != "" {
			keys[id][strings.ToLower(key)] = c
		}
	}
	referenced := func(c map[string]any) map[string]any {
		if ref := columns[integer(c["ref_column_id"])]; ref != nil {
			return tables[integer(ref["sys_table_id"])]
		}
		if id := integer(object(c["xhsky_source"])["reference_table"]); id > 0 {
			return tables[id]
		}
		return tables[integer(c["reference_target_table_id"])]
	}
	for _, c := range s["sys_column"] {
		t := tables[integer(c["sys_table_id"])]
		if c["isactive"] != "Y" || t == nil || t["isactive"] != "Y" {
			continue
		}
		name, field := strings.ToLower(text(t["name"])), text(c["dbname"])
		add := func(reason string) { issues = append(issues, recordIssue("sys_column", c, name, field, reason)) }
		display := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(text(c["displaytype"]))), "obj_")
		if display != "" && !registered[display] {
			base, _ := legacy.field(t, c)
			if base == nil || !strings.EqualFold(strings.TrimSpace(text(base["displaytype"])), strings.TrimSpace(text(c["displaytype"]))) {
				add("显示类型未登记：" + display)
			}
		}
		own := keys[integer(t["id"])]
		var props map[string]any
		if raw := strings.TrimSpace(text(c["display_props"])); raw != "" {
			if json.Unmarshal([]byte(raw), &props) != nil || props == nil {
				add("显示属性必须是 JSON 对象")
			}
		}
		for _, reason := range displayPropIssues(display, props, keys, tables, referenced, t) {
			add(reason)
		}
		var conditions []struct {
			Field  string   `json:"field"`
			Op     string   `json:"op"`
			Value  *string  `json:"value"`
			Values []string `json:"values"`
		}
		when := strings.TrimSpace(text(c["visible_when"]))
		if when != "" {
			if json.Unmarshal([]byte(when), &conditions) != nil || len(conditions) == 0 || len(conditions) > 16 {
				add("显示条件必须是 1–16 项的条件数组")
				conditions = nil
			}
		}
		for _, cond := range conditions {
			target := own[strings.ToLower(cond.Field)]
			switch {
			case cond.Field == "" || cond.Field != strings.ToLower(cond.Field) || target == nil:
				add("显示条件字段必须是本表已启用字段的小写键：" + cond.Field)
			case target["id"] != nil && integer(target["id"]) == integer(c["id"]):
				add("显示条件不能引用字段自身")
			case cond.Op == "eq" || cond.Op == "ne":
				if cond.Value == nil || len(cond.Values) > 0 {
					add("显示条件 eq / ne 需要 value")
				}
			case cond.Op == "empty" || cond.Op == "present":
				if cond.Value != nil || len(cond.Values) > 0 {
					add("显示条件 empty / present 不接受比较值")
				}
			case cond.Op == "in":
				if cond.Value != nil || len(cond.Values) == 0 || len(cond.Values) > 64 {
					add("显示条件 in 需要 1–64 个 values")
				}
			default:
				add("显示条件运算符无效：" + cond.Op)
			}
		}
		switch text(c["clear_when_hidden"]) {
		case "", "N":
		case "Y":
			if when == "" {
				add("隐藏时清空需要显示条件")
			}
			if text(c["nullable"]) == "N" {
				add("隐藏时清空的字段必须允许为空")
			}
		default:
			add("隐藏时清空只能是 Y 或 N")
		}
	}
	return issues
}

// displayPropIssues validates the closed DISPLAY_PROPS vocabulary.
func displayPropIssues(display string, props map[string]any, keys map[int64]map[string]map[string]any,
	tables map[int64]map[string]any, referenced func(map[string]any) map[string]any, table map[string]any) []string {
	var out []string
	own := keys[integer(table["id"])]
	str := func(key string, max int) (string, bool) {
		v, ok := props[key]
		if !ok {
			return "", false
		}
		s, isString := v.(string)
		if !isString || strings.TrimSpace(s) == "" || len([]rune(s)) > max {
			out = append(out, "显示属性 "+key+" 必须是不超过 "+strconv.Itoa(max)+" 字的文本")
			return "", false
		}
		return s, true
	}
	for key, v := range props {
		switch key {
		case "target_table_path":
			steps, _ := v.([]any)
			if len(steps) == 0 || len(steps) > 8 {
				out = append(out, "目标表路径必须是 1–8 个字段键")
				continue
			}
			current := table
			for i, step := range steps {
				key, _ := step.(string)
				c := keys[integer(current["id"])][key]
				if c == nil {
					out = append(out, "目标表路径字段不存在："+key)
					break
				}
				if i == len(steps)-1 && key == "id" && strings.EqualFold(text(current["name"]), "sys_table") {
					break
				}
				current = referenced(c)
				if current == nil {
					out = append(out, "目标表路径字段不是引用："+key)
					break
				}
				if i == len(steps)-1 && !strings.EqualFold(text(current["name"]), "sys_table") {
					out = append(out, "目标表路径的最后一个字段必须引用表定义")
				}
			}
		case "type_field":
			if s, ok := str(key, 63); ok && own[s] == nil {
				out = append(out, "类型字段不是本表已启用字段："+s)
			}
		case "types":
			types, ok := v.(map[string]any)
			if !ok || len(types) == 0 {
				out = append(out, "显示属性 types 必须是非空对象")
				continue
			}
			for code, kind := range types {
				if code == "" || !slices.Contains([]any{"boolean", "date", "datetime", "number", "text", "textarea"}, kind) {
					out = append(out, "取值类型无效："+code)
				}
			}
		case "reference_table":
			if s, ok := str(key, 63); ok {
				found := false
				for _, t := range tables {
					found = found || t["isactive"] == "Y" && strings.EqualFold(text(t["name"]), s)
				}
				if !found {
					out = append(out, "引用表不存在或未启用："+s)
				}
			}
		case "item_key", "group_key":
			if s, ok := v.(string); !ok || !displayKeyRE.MatchString(s) {
				out = append(out, "显示属性 "+key+" 必须是小写标识符")
			}
		case "field_filter":
			if v != "physical" {
				out = append(out, "字段过滤只能是 physical")
			}
		case "value":
			if v != "id" && v != "key" {
				out = append(out, "显示属性 value 只能是 id 或 key")
			}
		case "placeholder":
			str(key, 200)
		case "multiple":
			if _, ok := v.(bool); !ok {
				out = append(out, "显示属性 multiple 必须是布尔值")
			}
		case "format":
			out = append(out, numberFormatIssues(v)...)
		case "legacy_filter":
			if _, ok := v.(bool); !ok || display != "scope-condition" {
				out = append(out, "legacy_filter 仅用于 scope-condition，必须是布尔值")
			}
		case "schema":
			out = append(out, jsonFormSchemaIssues(v)...)
		default:
			out = append(out, "未登记的显示属性："+key)
		}
	}
	has := func(key string) bool { _, ok := props[key]; return ok }
	switch display {
	case "condition", "scope-condition", "target-field":
		if !has("target_table_path") {
			out = append(out, "显示类型 "+display+" 需要 target_table_path")
		}
	case "typed-value":
		if !has("type_field") || !has("types") {
			out = append(out, "显示类型 typed-value 需要 type_field 和 types")
		}
	case "multi-ref-json":
		if !has("reference_table") {
			out = append(out, "显示类型 multi-ref-json 需要 reference_table")
		}
	case "json-form":
		if !has("schema") {
			out = append(out, "显示类型 json-form 需要 schema")
		}
	}
	return out
}

// jsonFormSchemaIssues validates the server-defined form used by the generic
// json-form control. Lists contain either scalar items or object rows; nested
// lists are deliberately outside the display contract.
func jsonFormSchemaIssues(v any) []string {
	schema, ok := v.(map[string]any)
	if !ok || len(schema) == 0 || len(schema) > 32 {
		return []string{"json-form schema 必须是 1–32 个字段的对象"}
	}
	var out []string
	for key, raw := range schema {
		if !displayKeyRE.MatchString(key) {
			out = append(out, "json-form 字段键必须是小写标识符："+key)
		}
		out = append(out, jsonFormPropertyIssues("schema."+key, raw, true)...)
	}
	return out
}

func jsonFormPropertyIssues(path string, raw any, allowList bool) []string {
	p, ok := raw.(map[string]any)
	if !ok {
		return []string{path + " 必须是字段定义对象"}
	}
	var out []string
	for key, value := range p {
		switch key {
		case "label":
			label, ok := value.(string)
			if !ok || strings.TrimSpace(label) == "" || len([]rune(label)) > 100 {
				out = append(out, path+".label 必须是 1–100 字的文本")
			}
		case "type":
			kind, ok := value.(string)
			if !ok || !slices.Contains([]string{"text", "select", "boolean", "list"}, kind) || kind == "list" && !allowList {
				out = append(out, path+".type 无效")
			}
		case "required":
			if _, ok := value.(bool); !ok {
				out = append(out, path+".required 必须是布尔值")
			}
		case "placeholder":
			text, ok := value.(string)
			if !ok || len([]rune(text)) > 200 {
				out = append(out, path+".placeholder 必须是不超过 200 字的文本")
			}
		case "options":
			out = append(out, jsonFormOptionIssues(path+".options", value)...)
		case "item":
			if !allowList || p["type"] != "list" {
				out = append(out, path+" 只有列表才能定义 item")
			} else {
				out = append(out, jsonFormPropertyIssues(path+".item", value, false)...)
			}
		case "fields":
			fields, ok := value.(map[string]any)
			if !allowList || p["type"] != "list" || !ok || len(fields) == 0 || len(fields) > 16 {
				out = append(out, path+".fields 必须是列表行的 1–16 个字段")
				continue
			}
			for key, field := range fields {
				if !displayKeyRE.MatchString(key) {
					out = append(out, path+".fields 字段键必须是小写标识符："+key)
				}
				out = append(out, jsonFormPropertyIssues(path+".fields."+key, field, false)...)
			}
		default:
			out = append(out, "未登记的 json-form 字段属性："+path+"."+key)
		}
	}
	label, hasLabel := p["label"].(string)
	kind, hasType := p["type"].(string)
	if !hasLabel || strings.TrimSpace(label) == "" {
		out = append(out, path+" 需要 label")
	}
	if !hasType {
		out = append(out, path+" 需要 type")
	}
	if kind == "select" {
		if _, ok := p["options"]; !ok {
			out = append(out, path+" 的 select 需要 options")
		}
	} else if _, ok := p["options"]; ok {
		out = append(out, path+" 只有 select 才能定义 options")
	}
	if kind == "list" {
		_, item := p["item"]
		_, fields := p["fields"]
		if item == fields {
			out = append(out, path+" 的 list 必须且只能定义 item 或 fields")
		}
	} else {
		if _, ok := p["item"]; ok {
			out = append(out, path+" 只有 list 才能定义 item")
		}
		if _, ok := p["fields"]; ok {
			out = append(out, path+" 只有 list 才能定义 fields")
		}
	}
	return out
}

func jsonFormOptionIssues(path string, raw any) []string {
	options, ok := raw.([]any)
	if !ok || len(options) == 0 || len(options) > 100 {
		return []string{path + " 必须是 1–100 项的数组"}
	}
	var out []string
	seen := map[string]bool{}
	for _, raw := range options {
		option, ok := raw.(map[string]any)
		if !ok || len(option) != 2 {
			out = append(out, path+" 的每项只能包含 value 和 label")
			continue
		}
		value, valueOK := option["value"].(string)
		label, labelOK := option["label"].(string)
		if !valueOK || value == "" || seen[value] || !labelOK || strings.TrimSpace(label) == "" || len([]rune(label)) > 100 {
			out = append(out, path+" 的选项值或标签无效、重复")
		}
		seen[value] = true
	}
	return out
}

func numberFormatIssues(v any) []string {
	f, ok := v.(map[string]any)
	if !ok {
		return []string{"数值格式必须是对象"}
	}
	var out []string
	decimals := -1.0
	for key, value := range f {
		switch key {
		case "symbol":
			if s, ok := value.(string); !ok || len([]rune(s)) > 8 {
				out = append(out, "数值格式 symbol 必须是不超过 8 字的文本")
			}
		case "decimals", "min_decimals":
			n, ok := value.(float64)
			if !ok || n != float64(int(n)) || n < 0 || n > 10 {
				out = append(out, "数值格式 "+key+" 必须是 0–10 的整数")
			} else if key == "decimals" {
				decimals = n
			}
		case "thousands":
			if _, ok := value.(bool); !ok {
				out = append(out, "数值格式 thousands 必须是布尔值")
			}
		default:
			out = append(out, "未登记的数值格式属性："+key)
		}
	}
	if m, ok := f["min_decimals"].(float64); ok && decimals >= 0 && m > decimals {
		out = append(out, "数值格式 min_decimals 不能大于 decimals")
	}
	return out
}
