package meta

import (
	"strings"
	"xh-sky/server/migrations"
)

// RealTable is the published SYS_TABLE.REALTABLE_ID target, never a user-supplied
// SQL identifier. Both tables must be published; "" means an ordinary table.
func RealTable(table string) string { return Current().RealTable(table) }

func Storage(table string) string {
	return Current().Storage(table)
}

func (r *Registry) Storage(table string) string {
	if real := r.RealTable(table); real != "" {
		return real
	}
	return table
}

// OrdinaryLogicalTarget reports whether a table can be written through the generic adapter.
func OrdinaryLogicalTarget(real string) bool {
	if RetiredTable(0, real) || IsConfiguration(real) || migrations.ForbiddenTable(real) ||
		strings.HasPrefix(real, "ad_") || strings.HasPrefix(real, "sys_") ||
		strings.HasPrefix(real, "au_") || strings.HasPrefix(real, "re_") {
		return false
	}
	switch real {
	case "sys_users", "sys_groups", "groupuser", "groupperm", "sys_directory":
		return false
	}
	return true
}

// AllowedLogicalMapping admits ordinary base tables and the module-owned mappings
// that were registered at installation. Both names and IDs identify an adapter.
func AllowedLogicalMapping(id, realID int64, name, target string, baseTable bool) bool {
	if name == target || target == "" {
		return false
	}
	if baseTable && OrdinaryLogicalTarget(target) {
		return true
	}
	switch name {
	case "sys_syscommand":
		return id == 10009 && target == "sys_directory" && realID == 10054
	case "sys_v_param":
		return id == 21967 && target == "sys_param" && realID == 12729
	}
	return false
}
