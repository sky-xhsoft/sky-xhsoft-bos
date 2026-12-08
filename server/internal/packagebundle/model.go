// Package packagebundle describes the portable, allow-listed sample package format.
package packagebundle

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"xh-sky/server/internal/jrxml"
	"xh-sky/server/internal/meta"
	"xh-sky/server/migrations"
)

type Manifest struct {
	Key     string `json:"key"`
	Version int    `json:"version"`
	Items   []Item `json:"items"`
}
type Item struct {
	Key     string            `json:"key"`
	EnumKey string            `json:"enum_key,omitempty"`
	Type    string            `json:"type"`
	Phase   string            `json:"phase"`
	Source  int               `json:"source_version"`
	Policy  string            `json:"conflict"`
	Depends []string          `json:"depends,omitempty"`
	Refs    map[string]string `json:"refs,omitempty"`
	Values  map[string]string `json:"values,omitempty"`
	File    *File             `json:"file,omitempty"`
}
type File struct {
	Name    string `json:"name"`
	Content []byte `json:"content"`
	SHA256  string `json:"sha256"`
}
type Kind struct {
	Table, Columns, Identity, Required string
	Links                              map[string]string
	Tenant                             bool
}

// All identifiers interpolated in SQL originate here. A package cannot name a
// storage relation, read business records, import SQL, or supply identity IDs.
var Kinds = map[string]Kind{
	"base-subsystem":       {Columns: "name", Required: "name"},
	"report-navigation":    {"sys_report_navigation", "source_key template_use category_mode sort_key label_key category_label isactive", "source_key", "source_key template_use category_mode sort_key label_key category_label isactive subsystem_id report_form_id category_form_id catalog_id directory_id", map[string]string{"subsystem_id": "subsystem", "report_form_id": "form", "category_form_id": "form", "catalog_id": "directory", "directory_id": "directory"}, false},
	"grid-template":        {"re_print_template", "name description reporttype auto_update allow_fg ismaster columns layout_title orientation isactive", "sys_table_id name", "name reporttype", map[string]string{"sys_table_id": "form", "master_template_id": "grid-template"}, false},
	"report-print-binding": printBindingKind("report"),
	"cross-print-binding":  printBindingKind("print"),
	"grid-print-binding":   printBindingKind("grid-template"),

	"notification-template": {"sys_notification_template", "template_key kind subject body recipient channel isactive events", "template_key", "template_key kind subject body channel isactive", nil, false},
	"notification-source":   {"sys_notification_source", "source_key provider_key category_key label empty_text order_no isactive", "source_key", "source_key provider_key category_key label order_no template_ref isactive", map[string]string{"template_ref": "notification-template"}, false},
	"time-rule":             {"sys_time_rule", "code definition", "sys_table_id code", "sys_table_id code definition", map[string]string{"sys_table_id": "form", "action_id": "base-action", "template_ref": "notification-template"}, false},
	"workflow-binding":      {"sys_workflow_binding", "definition", "sys_table_id", "sys_table_id definition", map[string]string{"sys_table_id": "form"}, false},
	"ui-binding":            {"sys_form_ui_binding", "slot component_key priority props isactive", "sys_table_id slot component_key", "sys_table_id slot component_key props isactive", map[string]string{"sys_table_id": "form", "source_id": "form", "target_id": "form", "relation_id": "relation", "title_id": "field", "link_id": "field", "icon_id": "field", "active_id": "field", "sort_id": "field"}, false},
	"command-binding":       {"sys_command_binding", "command_key label description order_no isactive", "command_key", "command_key directory_id label description order_no isactive", map[string]string{"directory_id": "directory"}, false},
	"button-binding":        {Table: "sys_column", Required: "id", Links: map[string]string{"id": "base-field", "action_id": "base-action"}},
	"base-action":           {Columns: "form name", Required: "form name"},
	"base-directory":        {Columns: "name", Required: "name"},
	"base-relation":         {Columns: "parent child field", Required: "parent child field"},
	"form-profile":          {"sys_form_profile", "profile_key display_defaults enabled", "profile_key", "profile_key display_defaults enabled", map[string]string{"directory_parent_id": "category"}, false},
	"base-portal":           {Columns: "name", Required: "name"},
	// H10: G3 state configuration. Action references use stable keys; the
	// installer writes their local IDs into the definition.
	"state-model":        {"sys_state_model", "definition", "sys_table_id", "sys_table_id definition", map[string]string{"sys_table_id": "form"}, false},
	"transition":         {"sys_transition", "code definition", "sys_table_id code", "sys_table_id code definition", map[string]string{"sys_table_id": "form", "action_id": "base-action", "after_action_id": "base-action", "on_reject_action_id": "base-action"}, false},
	"state-lock":         {"sys_state_lock", "code definition", "sys_table_id code", "sys_table_id code definition", map[string]string{"sys_table_id": "form"}, false},
	"base-stat-report":   {Columns: "name category form", Required: "name category form", Tenant: true},
	"subsystem":          {"sys_subsystem", "name orderno isactive sidebar_style url", "name", "name", nil, false},
	"category":           {"sys_tablecategory", "name orderno isactive url", "sys_subsystem_id name", "name sys_subsystem_id", map[string]string{"sys_subsystem_id": "subsystem"}, false},
	"options":            {"sys_limitvalue_group", "name isactive", "name", "name", nil, false},
	"option":             {"sys_limitvalue", "value description orderno cssclass color_token row_tint is_terminal_lock isactive", "sys_limitvalue_group_id value", "sys_limitvalue_group_id value", map[string]string{"sys_limitvalue_group_id": "options"}, false},
	"form":               {"sys_table", "name description mask orderno ismenuobj isactive issms istree isdropdown aliasname props reference_label_configured url", "name", "name sys_tablecategory_id", map[string]string{"report_menu_subsystem_id": "subsystem", "report_menu_category_id": "category", "form_profile_id": "form-profile", "sys_tablecategory_id": "category", "pk_column_id": "field", "ak_column_id": "field", "dk_column_id": "field", "parent_column_id": "field", "summary_column_id": "field", "disp_column_id": "field", "parent_table_id": "form", "sys_directory_id": "directory"}, false},
	"field":              {"sys_column", "dbname name description mask orderno coltype nullable modifiable obtainmanner isak isdk displaytype displayrows displaycols displaywidth isactive defaultvalue sequencename isuppercase isindexed regexpression errmsg summethod props filter reference_source_key display_props visible_when clear_when_hidden cascade_filter_expr auto_fill_mapping", "sys_table_id dbname", "sys_table_id dbname coltype", map[string]string{"sys_table_id": "form", "action_id": "base-action", "sys_limitvalue_group_id": "options", "ref_column_id": "field", "reference_target_table_id": "form", "reference_parent_column_id": "field"}, false},
	"table-hook":         {"sys_table_hook", "hook_stage exec_order dirty_guard_fields impl_type script_body handler_key isactive", "sys_table_id hook_stage exec_order", "sys_table_id hook_stage impl_type", map[string]string{"sys_table_id": "form"}, false},
	"kanban-layout":      {"sys_kanban_layout", "layout_key name orderno isactive default_period", "layout_key", "sys_table_id layout_key name group_field_id title_field_id", map[string]string{"sys_table_id": "form", "group_field_id": "field", "title_field_id": "field", "subtitle_field_id": "field", "amount_field_id": "field", "date_field_id": "field", "owner_field_id": "field", "weight_field_id": "field"}, false},
	"reference-label":    {"sys_reference_label_field", "position", "sys_table_id sys_column_id", "sys_table_id sys_column_id position", map[string]string{"sys_table_id": "form", "sys_column_id": "field"}, false},
	"directory":          {"sys_directory", "name description isactive url nav_home", "sys_tablecategory_id name", "sys_tablecategory_id name", map[string]string{"sys_table_id": "form", "sys_tablecategory_id": "category"}, false},
	"relation":           {"sys_refbytable", "description orderno assoctype inlinemode displaymode is_bundled_when_copy isactive", "sys_table_id sys_refby_table_id description", "sys_table_id sys_refby_table_id sys_refby_column_id description", map[string]string{"sys_table_id": "form", "sys_refby_table_id": "form", "sys_refby_column_id": "field"}, true},
	"report":             {"re_report", "name description reporttype isactive ismaster auto_update allow_fg", "name", "name", map[string]string{"sys_table_id": "form", "master_template_id": "report"}, true},
	"sequence":           {"sys_sequence", "name description vformat incrementno startno cycletype prefix suffix isactive", "name", "name", nil, true},
	"validation":         {"sys_validation_rule", "code event condition assertion fields reference_path partition_keys options error_field message", "sys_table_id code", "sys_table_id code assertion fields error_field message", map[string]string{"sys_table_id": "form"}, false},
	"unique":             {"sys_unique_rule", "code condition fields partition_keys error_field message", "sys_table_id code", "sys_table_id code fields error_field message", map[string]string{"sys_table_id": "form"}, false},
	"print-category":     {"re_v_cxtab_category", "name description orderno issummary isactive", "name", "name", map[string]string{"parent_id": "print-category"}, true},
	"print":              {"re_v_cxtab", "name description orderno reporttype ispublic maxrows isactive", "name", "name reporttype sys_table_id re_cxtab_category_id sys_processqueue_id", map[string]string{"sys_table_id": "form", "re_cxtab_category_id": "print-category", "sys_processqueue_id": "base-queue"}, true},
	"base-form-profile":  {Columns: "profile_key", Required: "profile_key"},
	"base-form":          {Columns: "name", Required: "name"},
	"base-field":         {Columns: "form dbname", Required: "form dbname"},
	"base-options":       {Columns: "name", Required: "name"},
	"base-category":      {Columns: "subsystem name", Required: "subsystem name"},
	"sms-report-binding": {"sys_sms_report_binding", "recipient_policy isactive", "sys_table_id", "sys_table_id report_or_view_ref sys_process_id queue_id recipient_policy isactive", map[string]string{"sys_table_id": "form", "report_or_view_ref": "form", "sys_process_id": "base-sms-process", "queue_id": "base-queue", "template_ref": "notification-template"}, false},
	"base-sms-process":   {Columns: "name handler_key handler_version", Required: "name handler_key handler_version", Tenant: true},
	"base-queue":         {Columns: "name", Required: "name", Tenant: true},
	"seed":               {Required: "form", Links: map[string]string{"form": "form"}, Tenant: true},
	"group":              {Tenant: true}, "user": {Tenant: true},
	"grant":      {Columns: "permission", Required: "group directory permission", Links: map[string]string{"group": "group", "directory": "directory"}, Tenant: true},
	"membership": {Required: "group user", Links: map[string]string{"group": "group", "user": "user"}, Tenant: true},
}

// PackageNavURL checks the url a directory or subsystem carries (I1). It is
// installed as written. References resolve in the destination catalog on publish.
func PackageNavURL(raw string) (bool, error) {
	_, ok, err := meta.ParseNavURL(raw)
	if !ok {
		return false, nil
	}
	if err != nil {
		return true, fmt.Errorf("网页链接格式无效：%w", err)
	}
	return true, nil
}

// StateKind reports the package kinds whose definition JSON holds G3 state
// configuration of the referenced form.
func StateKind(kind string) bool {
	return kind == "state-model" || kind == "transition" || kind == "state-lock"
}

func printBindingKind(target string) Kind {
	return Kind{"sys_form_print_binding", "use_kind template_kind column_source priority is_default isactive", "sys_table_id use_kind template_kind template_id relation_id", "sys_table_id use_kind template_kind column_source priority is_default isactive", map[string]string{"sys_table_id": "form", "template_id": target, "style_ref": target, "relation_id": "relation"}, false}
}

func ReportBindingKind(kind string) bool {
	return kind == "sms-report-binding" || kind == "report-navigation" || strings.HasSuffix(kind, "-print-binding")
}

var keyPattern = regexp.MustCompile(`^[a-z][a-z0-9_.-]{0,127}$`)
var identifier = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
var filename = regexp.MustCompile(`^[^/\\\x00-\x1f]{1,200}\.jrxml$`)

func Digest(data []byte) string { h := sha256.Sum256(data); return hex.EncodeToString(h[:]) }
func JSONColumn(table, column string) bool {
	return table == "sys_notification_template" && column == "events" || (table == "sys_time_rule" || table == "sys_workflow_binding" || table == "sys_state_model" || table == "sys_transition" || table == "sys_state_lock") && column == "definition" || table == "sys_form_ui_binding" && column == "props" || table == "sys_form_profile" && column == "display_defaults" || (table == "sys_validation_rule" || table == "sys_unique_rule") && slices.Contains(strings.Fields("condition fields reference_path partition_keys options"), column)
}
func Phase(kind string) string {
	switch kind {
	case "seed":
		return "initialize"
	case "group", "user", "grant", "membership":
		return "authorize"
	}
	return "define"
}
func (m Manifest) Plan() ([]Item, error) {
	if !keyPattern.MatchString(m.Key) || m.Version < 1 || m.Version > 2147483647 || len(m.Items) == 0 || len(m.Items) > 4000 {
		return nil, fmt.Errorf("包键、版本或条目数无效")
	}
	byKey := map[string]Item{}
	for _, it := range m.Items {
		k, ok := Kinds[it.Type]
		if !ok || !keyPattern.MatchString(it.Key) || byKey[it.Key].Key != "" || it.Phase != Phase(it.Type) || it.Source < 1 || it.Source > m.Version {
			return nil, fmt.Errorf("%s：条目类型、稳定键、阶段或来源版本无效", it.Key)
		}
		if it.Policy != "preserve" && it.Policy != "fail" {
			return nil, fmt.Errorf("%s：冲突策略无效", it.Key)
		}
		for col := range it.Values {
			allowed := slices.Contains(strings.Fields(k.Columns), col)
			if it.Type == "seed" {
				allowed = identifier.MatchString(col) && !strings.HasSuffix(col, "_id") && !slices.Contains([]string{"id", "ownerid", "modifierid", "creationdate", "modifieddate"}, col)
			}
			if JSONColumn(k.Table, col) && !json.Valid([]byte(it.Values[col])) {
				return nil, fmt.Errorf("%s：%s 必须是 JSON", it.Key, col)
			}
			if !allowed {
				return nil, fmt.Errorf("%s：不可分发的属性 %s", it.Key, col)
			}
		}
		if it.Type == "time-rule" {
			var definition map[string]any
			if json.Unmarshal([]byte(it.Values["definition"]), &definition) != nil || definition == nil || definition["action_id"] != nil || definition["template_ref"] != nil {
				return nil, fmt.Errorf("%s：提醒规则的动作和模板必须使用稳定键引用", it.Key)
			}
		}
		if StateKind(it.Type) {
			var definition map[string]any
			if json.Unmarshal([]byte(it.Values["definition"]), &definition) != nil || definition == nil {
				return nil, fmt.Errorf("%s：状态配置定义须为对象", it.Key)
			}
			for _, col := range []string{"action_id", "after_action_id", "on_reject_action_id", "role_id"} {
				if v, ok := definition[col]; ok && v != nil && v != float64(0) {
					return nil, fmt.Errorf("%s：状态配置的动作和角色必须使用稳定键引用", it.Key)
				}
			}
		}
		navTarget := false
		if it.Type == "directory" || it.Type == "subsystem" || it.Type == "category" || it.Type == "form" {
			var err error
			if navTarget, err = PackageNavURL(it.Values["url"]); err != nil {
				return nil, fmt.Errorf("%s：%w", it.Key, err)
			}
		}
		if it.Type == "directory" && it.Values["nav_home"] != "" && it.Values["nav_home"] != "true" && it.Values["nav_home"] != "false" {
			return nil, fmt.Errorf("%s：子系统首页标志无效", it.Key)
		}
		if strings.HasSuffix(it.Type, "-print-binding") && it.Values["template_kind"] != strings.TrimSuffix(it.Type, "-print-binding") {
			return nil, fmt.Errorf("%s：打印模板家族与包类型不符", it.Key)
		}
		links := k.Links
		if it.Type == "workflow-binding" {
			var d meta.BindingDefinition
			decoder := json.NewDecoder(strings.NewReader(it.Values["definition"]))
			decoder.DisallowUnknownFields()
			if decoder.Decode(&d) != nil || len(d.Roles) != 7 {
				return nil, fmt.Errorf("%s：审批映射定义无效", it.Key)
			}
			for _, role := range []string{"status", "au_state", "au_pi_id", "round_no", "execution_id", "version", "isactive"} {
				if !meta.ValidIdentifier(d.Roles[role]) {
					return nil, fmt.Errorf("%s：缺少审批角色字段 %s", it.Key, role)
				}
			}
			links = map[string]string{"sys_table_id": "form"}
			for _, p := range d.Programs {
				key := "program." + p.Key
				if p.ActionID != 0 || it.Refs[key] == "" || links[key] != "" {
					return nil, fmt.Errorf("%s：阶段动作必须使用唯一稳定键引用", it.Key)
				}
				p.ActionID = 1
				if !p.Valid() {
					return nil, fmt.Errorf("%s：阶段程序无效", it.Key)
				}
				links[key] = "base-action"
			}
		}
		for col := range it.Refs {
			if links[col] == "" {
				return nil, fmt.Errorf("%s：未知引用 %s", it.Key, col)
			}
		}
		if it.Type == "directory" && it.Refs["sys_table_id"] == "" && !navTarget {
			return nil, fmt.Errorf("%s：目录需要表单或导航目标", it.Key)
		}
		for _, col := range strings.Fields(k.Required) {
			if it.Values[col] == "" && it.Refs[col] == "" {
				return nil, fmt.Errorf("%s：缺少 %s", it.Key, col)
			}
		}
		if it.Type == "form-profile" {
			var defaults map[string]any
			if err := json.Unmarshal([]byte(it.Values["display_defaults"]), &defaults); err != nil {
				return nil, fmt.Errorf("%s：列展示属性格式无效", it.Key)
			}
			if err := meta.ValidateDisplayDefaults(defaults); err != nil {
				return nil, fmt.Errorf("%s：%w", it.Key, err)
			}
		}
		if it.EnumKey != "" && (it.Type != "form" || !identifier.MatchString(it.EnumKey)) {
			return nil, fmt.Errorf("%s：枚举编码字段无效", it.Key)
		}
		if it.Type == "print" && it.Values["reporttype"] != "L" && it.Values["reporttype"] != "P" {
			return nil, fmt.Errorf("%s：只能分发列表或对象打印模板", it.Key)
		}
		if it.Type == "field" && it.Refs["ref_column_id"] != "" && it.Values["defaultvalue"] != "" {
			def := it.Values["defaultvalue"]
			if !slices.Contains([]string{"null", "$USER_ID$", "$SYS_CLIENT_ID$", "$SYS_ORG_ID$"}, def) {
				return nil, fmt.Errorf("%s：引用字段默认值不可携带来源库记录 ID", it.Key)
			}
		}
		if it.Type == "command-binding" && (meta.CommandDirectory[it.Values["command_key"]] == 0 || !meta.UIPlainText(it.Values["label"], 120) || !meta.UIPlainText(it.Values["description"], 1000)) {
			return nil, fmt.Errorf("%s：命令键或文案无效", it.Key)
		}
		if it.Type == "ui-binding" {
			props := map[string]any{}
			if json.Unmarshal([]byte(it.Values["props"]), &props) != nil || props == nil {
				return nil, fmt.Errorf("%s：组件参数须为对象", it.Key)
			}
			for key := range props {
				if key != "text" && key != "operation" {
					return nil, fmt.Errorf("%s：组件引用必须使用稳定键", it.Key)
				}
			}
			for key := range it.Refs {
				if key != "sys_table_id" {
					props[key] = 1
				}
			}
			if err := meta.ValidateUIProps(it.Values["component_key"], props); err != nil {
				return nil, fmt.Errorf("%s：%w", it.Key, err)
			}
		} else if raw := it.Values["props"]; raw != "" {
			var props map[string]any
			if json.Unmarshal([]byte(raw), &props) != nil || props == nil {
				return nil, fmt.Errorf("%s：扩展属性格式无效", it.Key)
			}
			allowed := "allow_embed_edit isFold fast_save embed_obj_hide cross_tenant_shared"
			if it.Type == "field" {
				allowed = "ispassword"
			}
			for key, val := range props {
				_, flag := val.(bool)
				if !slices.Contains(strings.Fields(allowed), key) || (!flag && val != "Y" && val != "N" && val != "true" && val != "false") {
					return nil, fmt.Errorf("%s：扩展属性 %s 未登记为可分发开关", it.Key, key)
				}
			}
		}
		if it.Type == "base-field" && migrations.SensitiveColumn(it.Values["dbname"]) {
			return nil, fmt.Errorf("%s：禁止引用敏感字段", it.Key)
		}
		if it.Type == "seed" && len(it.Values) == 0 {
			return nil, fmt.Errorf("%s：缺少枚举初值", it.Key)
		}
		if it.Type == "form" {
			n := strings.ToLower(it.Values["name"])
			if migrations.ForbiddenTable(n) || !identifier.MatchString(n) || strings.HasPrefix(n, "sys_") || strings.HasPrefix(n, "au_") || strings.HasPrefix(n, "re_") {
				return nil, fmt.Errorf("%s：表名无效", it.Key)
			}
		}
		if it.Type == "grant" && !slices.Contains(strings.Fields("1 3 5 7 9 11 13 15 17 19 21 23 25 27 29 31"), it.Values["permission"]) {
			return nil, fmt.Errorf("%s：权限值无效", it.Key)
		}
		if f := it.File; f != nil {
			if (it.Type != "report" && it.Type != "print") || !filename.MatchString(f.Name) || len(f.Content) == 0 || len(f.Content) > 1<<20 || Digest(f.Content) != f.SHA256 {
				return nil, fmt.Errorf("%s：模板文件或 SHA-256 校验失败", it.Key)
			}
			raw := f.Content
			var err error
			if it.Values["ismaster"] == "Y" {
				raw, err = jrxml.ExpandMaster(raw, jrxml.MasterContext{Name: "master", Description: "表", Company: "租户", Fields: []jrxml.MasterField{{Name: "code", Label: "编码"}}})
			}
			if err == nil {
				_, err = jrxml.Parse(raw)
			}
			if err != nil {
				return nil, fmt.Errorf("%s：模板无效：%w", it.Key, err)
			}
		}
		byKey[it.Key] = it
	}
	// The identities of definitions are reserved before linking. Form keys and
	// cross-field references naturally point back to their own form's fields.
	enumFields := map[[2]string]bool{}
	referenceFields := map[[2]string]bool{}
	for _, it := range m.Items {
		if it.Type == "field" && it.Refs["ref_column_id"] != "" {
			referenceFields[[2]string{it.Refs["sys_table_id"], strings.ToLower(it.Values["dbname"])}] = true
		}
		if it.Type == "field" && it.Refs["ref_column_id"] == "" && it.Values["isactive"] == "Y" {
			enumFields[[2]string{it.Refs["sys_table_id"], strings.ToLower(it.Values["dbname"])}] = true
		}
	}
	deps := map[string][]string{}
	seeds := map[[2]string]bool{}
	for _, it := range m.Items {
		deps[it.Key] = slices.Clone(it.Depends)
		if (it.Type == "validation" || it.Type == "unique") && it.Values["condition"] != "" {
			var conditions []struct {
				Field string
				Value string
			}
			if json.Unmarshal([]byte(it.Values["condition"]), &conditions) != nil {
				return nil, fmt.Errorf("%s：条件格式无效", it.Key)
			}
			for _, c := range conditions {
				field := strings.ToLower(c.Field)
				if c.Value != "" && (referenceFields[[2]string{it.Refs["sys_table_id"], field}] || strings.HasSuffix(field, "_id") || slices.Contains([]string{"id", "ownerid", "modifierid"}, field)) {
					return nil, fmt.Errorf("%s：条件 %s 不能分发来源记录 ID", it.Key, field)
				}
			}
		}
		for col, ref := range it.Refs {
			target := byKey[ref].Type
			expected := Kinds[it.Type].Links[col]
			if it.Type == "workflow-binding" && strings.HasPrefix(col, "program.") {
				expected = "base-action"
			}
			if !compatibleRef(it.Type, col, target, expected) {
				return nil, fmt.Errorf("%s：%s 引用缺失或类型错误", it.Key, col)
			}
			if !lateRef(it.Type, col) {
				deps[it.Key] = append(deps[it.Key], ref)
			}
		}
		if it.Type == "seed" {
			form := byKey[it.Refs["form"]]
			code := it.Values[form.EnumKey]
			for col := range it.Values {
				if !enumFields[[2]string{form.Key, col}] || migrations.SensitiveColumn(col) {
					return nil, fmt.Errorf("%s：初值只能写入已声明的启用标量字段 %s", it.Key, col)
				}
			}
			pair := [2]string{form.Key, code}
			if code == "" || seeds[pair] {
				return nil, fmt.Errorf("%s：枚举编码字段未声明、缺值或重复", it.Key)
			}
			seeds[pair] = true
		}
		if it.File != nil {
			_, err := MapSubreports(it.File.Content, func(ref string) (string, error) {
				key, ok := strings.CutPrefix(ref, "key:")
				target := byKey[key]
				if !ok || target.Type != "report" || target.Values["reporttype"] != "S" {
					return "", fmt.Errorf("%s：子模板必须引用包内 S 模板的稳定键", it.Key)
				}
				deps[it.Key] = append(deps[it.Key], key)
				return ref, nil
			})
			if err != nil {
				return nil, err
			}
		}
		for _, ref := range deps[it.Key] {
			if _, ok := byKey[ref]; !ok || phaseRank(byKey[ref].Phase) > phaseRank(it.Phase) {
				return nil, fmt.Errorf("%s：依赖 %s 缺失或阶段倒置", it.Key, ref)
			}
		}
	}
	var order []Item
	state := map[string]int{}
	var visit func(string) error
	visit = func(key string) error {
		if state[key] == 2 {
			return nil
		}
		if state[key] == 1 {
			return fmt.Errorf("%s：依赖成环", key)
		}
		state[key] = 1
		for _, dep := range deps[key] {
			if err := visit(dep); err != nil {
				return err
			}
		}
		state[key] = 2
		order = append(order, byKey[key])
		return nil
	}
	for _, phase := range []string{"define", "initialize", "authorize"} {
		for _, it := range m.Items {
			if it.Phase == phase {
				if err := visit(it.Key); err != nil {
					return nil, err
				}
			}
		}
	}
	return order, nil
}
func phaseRank(phase string) int {
	return slices.Index([]string{"define", "initialize", "authorize"}, phase)
}
func lateRef(kind, col string) bool {
	return kind == "form" && (strings.HasSuffix(col, "_column_id") || col == "sys_directory_id") || kind == "field" && col == "ref_column_id"
}
func (m Manifest) Digest() string { raw, _ := json.Marshal(m); return Digest(raw) }

// Only these consumers may link to a definition outside the package. DDL and
// enum initialization require a form owned by this package.
func compatibleRef(kind, column, target, expected string) bool {
	if target == expected {
		return true
	}
	if target == "base-"+expected && (ReportBindingKind(kind) || kind == "grid-template" || kind == "ui-binding" || kind == "command-binding" || kind == "workflow-binding" || StateKind(kind)) {
		return true
	}
	if target != "base-"+expected {
		return false
	}
	switch column {
	case "sys_subsystem_id", "report_menu_subsystem_id", "report_menu_category_id", "ref_column_id", "reference_target_table_id", "sys_limitvalue_group_id", "sys_tablecategory_id", "directory_parent_id", "form_profile_id":
		return true
	default:
		return expected == "form" && slices.Contains([]string{"report", "print", "validation", "unique", "relation", "time-rule"}, kind)
	}
}
