package meta

import "testing"

func TestPublishedSQLSubqueries(t *testing.T) {
	for _, c := range []struct{ sql, want string }{
		{`id in(select id from sys_table)`, `id in(select id from xhsky_meta_runtime."sys_table")`},
		{`exists(select 1 from public.sys_column c join "public"."sys_table" t on t.id=c.sys_table_id)`,
			`exists(select 1 from xhsky_meta_runtime."sys_column" c join xhsky_meta_runtime."sys_table" t on t.id=c.sys_table_id)`},
		{`exists(select 1 from crm_contact t, sys_column c where t.name='from sys_table, sys_column')`,
			`exists(select 1 from crm_contact t, xhsky_meta_runtime."sys_column" c where t.name='from sys_table, sys_column')`},
		{`name='it''s from sys_table' and exists(select 1 from (select * from sys_param) p)`,
			`name='it''s from sys_table' and exists(select 1 from (select * from sys_param) p)`},
	} {
		if got := PublishedSQL(c.sql); got != c.want {
			t.Errorf("%s: got %s; want %s", c.sql, got, c.want)
		}
	}
}
