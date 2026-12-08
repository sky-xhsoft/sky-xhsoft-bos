package published_test

import (
	"context"
	"testing"

	"xh-sky/server/internal/store"
)

// The first deployment already contains the user form. The optional legacy
// seed and every later deployment must keep both announcement references.
func TestAnnouncementFirstPublication(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var database string
	if err := db.QueryRow(ctx, "select current_database()").Scan(&database); err != nil || !store.IsTestDatabase(database) {
		t.Fatal("isolated test database required", err)
	}
	const query = `with versions as (
		select version, snapshot->'sys_column' fields from public.xhsky_meta_published
		where publisher='deployment' order by version
	), links as (
		select version, count(*) as audit_fields, count(c->>'ref_column_id') as refs,
			count(*) filter (where c->>'ref_column_id'='1303' and
				fields @> '[{"id":1303,"sys_table_id":10085,"dbname":"ID"}]') as resolved
		from versions cross join lateral jsonb_array_elements(fields) c
		where c->>'sys_table_id'='187801' and c->>'dbname' in ('OWNERID','MODIFIERID')
		group by version
	)
	select coalesce((select bool_and(coalesce(audit_fields=2 and refs=2 and resolved=2,false))
			from versions left join links using (version)), false),
		(select count(*)=2 from xhsky_meta_runtime.sys_column c join xhsky_meta_runtime.sys_column u on u.id=c.ref_column_id
			where c.sys_table_id=187801 and c.dbname in ('OWNERID','MODIFIERID')
			and u.id=1303 and u.sys_table_id=10085 and u.dbname='ID')`
	var deployments, runtime bool
	if err := db.QueryRow(ctx, query).Scan(&deployments, &runtime); err != nil {
		t.Fatal(err)
	}
	if !deployments || !runtime {
		t.Fatalf("deployment references resolved=%v, runtime references resolved=%v", deployments, runtime)
	}
}
