package security

import "strings"

// ParseTableScope recognizes only the two source predicates already enforced by
// physical views (0100 sys_syscommand and 0200 sys_v_param). The metadata text is
// never executed. All other strings still require the bounded scope AST.
func ParseTableScope(table, raw string) (Scope, error) {
	if table == "sys_syscommand" && strings.EqualFold(raw, "SYS_SYSCOMMAND.SYS_TABLE_ID is null") ||
		table == "sys_v_param" && raw == "SYS_V_PARAM.IS_SHOW='Y' and SYS_V_PARAM.ISACTIVE='Y'" {
		return Scope{Kind: "true"}, nil
	}
	// The original's SQL condition (QueryRequestImpl.includeFilter), with limits.
	if IsLegacySQL(raw) {
		return LegacySQLScope(table, raw)
	}
	return ParseScope(raw)
}
