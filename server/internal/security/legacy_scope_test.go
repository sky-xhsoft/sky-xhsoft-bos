package security

import "testing"

func TestLegacyScopeRequiresExactPublishedView(t *testing.T) {
	for _, tc := range []struct{ table, raw string }{
		{"sys_syscommand", "sys_syscommand.SYS_TABLE_ID is null"},
		{"sys_v_param", "SYS_V_PARAM.IS_SHOW='Y' and SYS_V_PARAM.ISACTIVE='Y'"},
	} {
		if scope, err := ParseTableScope(tc.table, tc.raw); err != nil || scope.Kind != "true" {
			t.Fatal("published view predicate rejected", scope, err)
		}
		if _, err := ParseScope(tc.raw); err == nil {
			t.Fatal("legacy text must not become a general SQL expression")
		}
		// Other SQL conditions are the original's FILTER (user decision 2026-11-14): accepted
		// as a validated SQL scope; statements, comments and writes stay refused.
		if scope, err := ParseTableScope("sys_table", tc.raw+" OR 1=1"); err != nil || scope.Kind != "sql" {
			t.Fatal("legacy SQL condition not accepted", scope, err)
		}
		for _, wrong := range []string{tc.raw + "; select 1", tc.raw + " -- x", "id in (select id from t for update)"} {
			if _, err := ParseTableScope(tc.table, wrong); err == nil {
				t.Fatal("unsafe SQL accepted", wrong)
			}
		}
	}
}
