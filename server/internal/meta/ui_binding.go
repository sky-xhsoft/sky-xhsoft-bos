package meta

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Roles name executable service contracts. The four identity/workflow read
// adapters predate form roles and retain their fixed form identities.
type UIContract struct {
	Slots string
	Roles string
}

var UIContracts = map[string]UIContract{
	"text":                {"notice object-title", ""},
	"workflow-fields":     {"object-fields", "workflow.definition workflow.template au_comments au_pi_user"},
	"workflow-actions":    {"object-actions", "workflow.template"},
	"foundation-fields":   {"object-fields", "system.parameter system.runtime"},
	"foundation-actions":  {"object-actions", "system.parameter system.runtime"},
	"identity-management": {"object-details", "sys_users sys_groups"},
	"validation-rules":    {"object-details", "catalog.field"},
	// Kept for publication checks between 1067 and 1068: an installed
	// database can still contain this binding until 1068 removes it.
	"home-widget-settings": {"toolbar", "catalog.form"},
	"layout-settings":      {"object-details", "catalog.form"},
	"sequence-preview":     {"object-details", "catalog.sequence"},
	"config-cache":         {"object-toolbar", "layout.data layout.list layout.object"},
	"ba-definition":        {"object-toolbar", "report.definition report.query"},
	"ba-template-fields":   {"object-fields", "report.definition"},
	"bc-report-file":       {"object-toolbar", "print.report"},
	"table-sql":            {"one-to-one", "catalog.table_sql"},
	"t-favorite-fields":    {"object-fields", MenuFavoriteSource + " " + LinkFavoriteSource},
	"t-favorite-list":      {"list-body", MenuFavoriteSource + " " + LinkFavoriteSource},
	"download-tools":       {"list-after", ""},
	"managed-page":         {"page", ""},
	SystemCommandsPage:     {"page", "catalog.command"},
	PortalPage:             {"page", "layout.portal"},
}

// These four built-in adapters are protected by the identity and workflow
// kernels outside the editable form-role table.
func UIHostRole(id int64, name string, realID int64, role string) string {
	if role != "" || realID != 0 {
		return role
	}
	expected := map[int64]string{130010: "au_comments", 130011: "au_pi_user", 10085: "sys_users", 10057: "sys_groups"}[id]
	if strings.EqualFold(name, expected) {
		return expected
	}
	return ""
}
func (c UIContract) AllowsRole(role string) bool {
	return c.Roles == "" || slices.Contains(strings.Fields(c.Roles), role)
}
func (c UIContract) Allows(slot, role string) bool {
	return slices.Contains(strings.Fields(c.Slots), slot) && c.AllowsRole(role)
}
func UIPlainText(v string, max int) bool {
	return strings.TrimSpace(v) != "" && utf8.RuneCountInString(v) <= max && !strings.ContainsAny(v, "<>") && strings.IndexFunc(v, unicode.IsControl) < 0
}
func ValidateUIProps(key string, props map[string]any) error {
	if props == nil {
		return fmt.Errorf("组件参数须为对象")
	}
	switch key {
	case "text":
		v, _ := props["text"].(string)
		if len(props) == 1 && UIPlainText(v, 1000) {
			return nil
		}
	case "bc-report-file", "ba-template-fields":
		if len(props) == 0 {
			return nil
		} // Historical bindings without a file slot.
		field, ok := props["file_field"].(string)
		if len(props) == 1 && ok && ValidIdentifier(field) {
			return nil
		}
	case "config-cache":
		if len(props) == 1 && props["operation"] == "clear-config" {
			return nil
		}
	case "table-sql", "download-tools", "managed-page":
		keys := []string{"relation_id"}
		if key == "managed-page" {
			keys = []string{"target_id"}
		}
		if key == "download-tools" {
			keys = strings.Fields("source_id title_id link_id icon_id active_id sort_id")
		}
		if len(keys) == len(props) {
			for _, k := range keys {
				n, err := strconv.ParseInt(fmt.Sprint(props[k]), 10, 64)
				_, isText := props[k].(string)
				if err != nil || isText || n < 1 {
					return fmt.Errorf("缺少组件引用：%s", k)
				}
			}
			return nil
		}
	default:
		if _, ok := UIContracts[key]; ok && len(props) == 0 {
			return nil
		}
	}
	return fmt.Errorf("未知或不符合契约的组件参数：%s", key)
}

var CommandDirectory = map[string]int64{"RELOAD_SCHEMA": 85, "LOGINUSER_LIST": 87, "WIKI": 1600, "EXPORT_SCHEMA": 2118}
