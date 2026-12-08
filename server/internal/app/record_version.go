package app

import "xh-sky/server/internal/meta"

// These installed views expose the primary key of a registered backing relation.
var viewIDStorage = map[string]string{"sys_v_param": "sys_param", "sys_users": "xhsky_user", "sys_groups": "xhsky_group", "sys_syscommand": "sys_directory"}

// Identity and command views do not expose xmin. Read it from the registered
// backing relation, while keeping all policy predicates on the logical table.
func recordVersion(m *Model) string {
	table := m.Name
	storage := viewIDStorage[table]
	if m.RealTable != "" {
		storage = m.RealTable
	}
	if storage == "" {
		return "xmin::text"
	}
	return "(select version_row.xmin::text from " + meta.Quote(storage) + " version_row where version_row.id=" + meta.Quote(table) + ".id)"
}
