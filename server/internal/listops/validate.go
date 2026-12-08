package listops

import (
	"fmt"
	"strconv"
	"strings"
)

// ValidatedTable limits the hook to A-owned maintenance entities, keeping other streams unchanged.
func ValidatedTable(table string) bool {
	switch table {
	case "sys_listdataconf", "sys_listuiconf", "sys_objuiconf", "re_print_template":
		return true
	}
	return false
}

// Validate receives merged stored values and the current patch under the kernel's transaction lock.
// It neither evaluates archived FILTER/URL/CSS strings nor starts synchronization or printing.
func Validate(table string, values map[string]any) error {
	text := func(key string) string {
		if values[key] == nil {
			return ""
		}
		return fmt.Sprint(values[key])
	}
	integer := func(key string) (int, error) {
		n, err := strconv.Atoi(text(key))
		if err != nil {
			return 0, fmt.Errorf("%s须为整数", key)
		}
		return n, nil
	}
	switch table {
	case "sys_listdataconf":
		if raw := text("columnmasks"); raw != "" {
			for _, mask := range strings.Split(raw, ",") {
				n, err := strconv.Atoi(strings.TrimSpace(mask))
				if err != nil || n < 0 || n > 9 {
					return fmt.Errorf("字段选择须为0至9的MASK位索引，以逗号分隔")
				}
			}
		}
	case "sys_listuiconf":
		cols, err := integer("columncount")
		if err != nil || cols < 1 || cols > 999 {
			return fmt.Errorf("显示的列数须为1至999的整数")
		}
		page, err := integer("pagesize")
		if err != nil || page < 1 || page > 999 {
			return fmt.Errorf("每页行数须为1至999的整数")
		}
		if raw := text("columnlengths"); raw != "" {
			parts := strings.Split(raw, ",")
			if len(parts) != 1 && len(parts) != cols {
				return fmt.Errorf("各列最大字符数须为单值或与列数一致")
			}
			for _, part := range parts {
				n, err := strconv.Atoi(strings.TrimSpace(part))
				if err != nil || n < 1 {
					return fmt.Errorf("各列最大字符数须为正整数")
				}
			}
		}
	case "sys_objuiconf":
		n, err := integer("cols")
		if err != nil || n < 1 || n > 4 {
			return fmt.Errorf("每行的字段个数须为1至4的整数")
		}

	}
	return nil
}
