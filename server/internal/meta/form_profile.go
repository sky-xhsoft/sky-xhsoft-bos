package meta

import (
	"fmt"
	"strconv"
	"unicode/utf8"
)

// ValidateDisplayDefaults limits templates to presentation of kernel-created
// fields. Security masks, database types, defaults and references have no slot.
func ValidateDisplayDefaults(value any) error {
	defaults, ok := value.(map[string]any)
	if !ok || defaults == nil {
		return fmt.Errorf("列展示默认值须为对象")
	}
	for field, raw := range defaults {
		switch field {
		case "id", "log", "ownerid", "modifierid", "creationdate", "modifieddate", "sys_client_id", "sys_org_id", "isactive":
		default:
			return fmt.Errorf("未知标准字段：%s", field)
		}
		attrs, ok := raw.(map[string]any)
		if !ok {
			return fmt.Errorf("%s 的展示属性须为对象", field)
		}
		for key, v := range attrs {
			switch key {
			case "description":
				label, ok := v.(string)
				if !ok || label == "" || utf8.RuneCountInString(label) > 120 {
					return fmt.Errorf("%s 的标题须为 1 至 120 字", field)
				}
			case "displaywidth", "displayrows", "displaycols":
				n, err := strconv.Atoi(fmt.Sprint(v))
				_, isText := v.(string)
				if err != nil || isText || n < 1 || n > 999 {
					return fmt.Errorf("%s.%s 须为 1 至 999 的整数", field, key)
				}
			default:
				return fmt.Errorf("模板不允许设置 %s.%s", field, key)
			}
		}
	}
	return nil
}
