package catalog_test

import (
	"context"
	"testing"
	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
	"xh-sky/server/internal/testutil"
)

func TestReferenceFilter_LegacyDynamicAndFailClosed(t *testing.T) {
	if err := meta.Load(context.Background(), testutil.InstalledDB(t)); err != nil {
		t.Fatal(err)
	}
	raw := "(AD_V_COLUMN.sys_table_id=@SYS_COLUMNSGRADE.SYS_TABLE_ID@)"
	for _, tc := range []struct {
		record map[string]any
		want   string
	}{
		{map[string]any{"sys_table_id": 10010}, "(\"sys_column\".\"sys_table_id\" = $1)"},
		{map[string]any{}, "(FALSE)"},
	} {
		scope, err := catalog.ReferenceFilter(raw, "sys_columnsgrade", "sys_column", tc.record)
		if err != nil {
			t.Fatal(err)
		}
		sql, args, err := security.CompileScope(scope, "sys_column", "sys_column", security.Subject{}, 0)
		if err != nil || sql != tc.want {
			t.Fatal(sql, args, err)
		}
	}
	for _, raw := range []string{"1=1;DROP TABLE sys_users", "SYS_COLUMN.ID=@SYS_USERS.ID@", "1=1 -- x"} {
		if _, err := catalog.ReferenceFilter(raw, "sys_columnsgrade", "sys_column", nil); err == nil {
			t.Fatal("accepted unregistered filter", raw)
		}
	}
	ast := `{"kind":"predicate","field":"sys_table_id","op":"eq","context":"record.sys_table_id"}`
	scope, err := catalog.ReferenceFilter(ast, "sys_columnsgrade", "sys_column", map[string]any{"sys_table_id": "1 OR 1=1"})
	if err != nil {
		t.Fatal(err)
	}
	sql, args, err := security.CompileScope(scope, "sys_column", "sys_column", security.Subject{}, 0)
	if err != nil || sql != "\"sys_column\".\"sys_table_id\" = $1" || len(args) != 1 || args[0] != "1 OR 1=1" {
		t.Fatal(sql, args, err)
	}
}
