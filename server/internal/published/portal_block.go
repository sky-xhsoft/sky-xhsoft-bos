package published

import (
	"fmt"
	"slices"
	"strings"

	"xh-sky/server/internal/meta"
)

// portalBlockIssues validates the blocks of a portal page (X3): identity,
// sizes, the list configuration of a list block and the registered component
// of a component block. The component list is the server copy of the client
// registry (meta.PortalBlockComponents), exactly as UIContracts gates the
// components a form UI binding may name.
func portalBlockIssues(s Snapshot) []Issue {
	rows, ok := s["sys_portal_block"]
	if !ok {
		return nil
	}
	portals, forms := index(s["sys_portal"]), index(s["sys_table"])
	categories, subsystems := index(s["sys_tablecategory"]), index(s["sys_subsystem"])
	dataConfigs, listLayouts, objectLayouts := index(s["sys_listdataconf"]), index(s["sys_listuiconf"]), index(s["sys_objuiconf"])
	var issues []Issue
	seen := map[[2]string]bool{}
	for _, row := range rows {
		portal, key := text(row["portal_id"]), text(row["block_key"])
		duplicate := seen[[2]string{portal, key}]
		seen[[2]string{portal, key}] = true
		err := portalBlockIssue(row, portals[integer(row["portal_id"])], duplicate, forms, categories, subsystems, dataConfigs, listLayouts, objectLayouts)
		if err != nil {
			issues = append(issues, recordIssue("sys_portal_block", row, key, "block_key", err.Error()))
		}
	}
	return issues
}

func portalBlockIssue(row, portal map[string]any, duplicate bool, forms, categories, subsystems, dataConfigs, listLayouts, objectLayouts map[int64]map[string]any) error {
	key, kind, active := text(row["block_key"]), text(row["kind"]), text(row["isactive"])
	var err error
	switch {
	case !meta.PortalBlockKeyValid(key):
		err = fmt.Errorf("区块键须为小写字母开头的字母、数字、下划线或连字符")
	case duplicate:
		err = fmt.Errorf("同一门户内区块键重复")
	case active != "Y" && active != "N":
		err = fmt.Errorf("可用状态无效")
	case !meta.UIPlainText(text(row["title"]), 120):
		err = fmt.Errorf("区块标题无效")
	case portal == nil:
		err = fmt.Errorf("所属门户不存在")
	default:
		sizes := object(row["allowed_sizes"])
		err = meta.ValidatePortalSizes(meta.PortalSizes{Widths: integers(sizes["widths"]), Heights: stringsOf(sizes["heights"])},
			int(integer(row["default_width"])), text(row["default_height"]))
		if err == nil && (integer(row["row_limit"]) < 0 || integer(row["row_limit"]) > 100) {
			err = fmt.Errorf("行数上限须为 0（全部）至 100")
		}
	}
	if err != nil || active != "Y" || portal["isactive"] != "Y" {
		return err
	}
	listConfigured := integer(row["dataconf_id"]) != 0 || integer(row["listuiconf_id"]) != 0 || integer(row["objuiconf_id"]) != 0
	switch kind {
	case "component":
		switch {
		case !slices.Contains(meta.PortalBlockComponents, text(row["component_key"])):
			return fmt.Errorf("组件键未在组件注册表登记")
		case listConfigured:
			return fmt.Errorf("组件区块不引用数据配置、列表样式或对象布局")
		}
		return nil
	case "list":
		return portalListBlockIssue(row, forms, categories, subsystems, dataConfigs, listLayouts, objectLayouts)
	}
	return fmt.Errorf("区块类型须为列表或组件")
}

// portalListBlockIssue checks that the configurations a list block names are
// enabled and that its data configuration reads an enabled, queryable form.
func portalListBlockIssue(row map[string]any, forms, categories, subsystems, dataConfigs, listLayouts, objectLayouts map[int64]map[string]any) error {
	if text(row["component_key"]) != "" {
		return fmt.Errorf("列表区块不引用组件")
	}
	data, list := dataConfigs[integer(row["dataconf_id"])], listLayouts[integer(row["listuiconf_id"])]
	if data == nil || data["isactive"] != "Y" || list == nil || list["isactive"] != "Y" {
		return fmt.Errorf("列表区块的数据配置或列表样式不存在或已停用")
	}
	if id := integer(row["objuiconf_id"]); id != 0 && objectLayouts[id]["isactive"] != "Y" {
		return fmt.Errorf("对象布局不存在或已停用")
	}
	form := forms[integer(data["sys_table_id"])]
	category := categories[integer(form["sys_tablecategory_id"])]
	if form["isactive"] != "Y" || !strings.Contains(text(form["mask"]), "Q") || category["isactive"] != "Y" ||
		subsystems[integer(category["sys_subsystem_id"])]["isactive"] != "Y" {
		return fmt.Errorf("来源表单及所属类别、子系统必须启用并允许查询")
	}
	return nil
}

func integers(v any) []int {
	items, _ := v.([]any)
	out := make([]int, 0, len(items))
	for _, item := range items {
		out = append(out, int(integer(item)))
	}
	return out
}

func stringsOf(v any) []string {
	items, _ := v.([]any)
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, text(item))
	}
	return out
}
