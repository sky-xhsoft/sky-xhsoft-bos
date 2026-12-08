package catalog_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/published"
	"xh-sky/server/internal/security"
	"xh-sky/server/internal/store"
)

func TestG5DirectoryRelations(t *testing.T) {
	ctx := context.Background()
	pool, err := store.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var name string
	if err := pool.QueryRow(ctx, "select current_database()").Scan(&name); err != nil || !store.IsTestDatabase(name) {
		t.Fatal("isolated test database required")
	}
	tx, err := security.BeginPolicy(ctx, pool, true)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	svc := security.Service{DB: tx}
	actor := security.Subject{UserID: 1}
	var dir, quote, firstLine, secondLine int64
	if err := tx.QueryRow(ctx, `select t.sys_directory_id,q.id,l.id from sys_table t, crm_quote q join crm_quote_line l on l.quote_id=q.id join crm_contact c on c.id=q.contact_id where lower(t.name)='crm_quote' and c.name='夹具联系人甲' and l.line_no=10`).Scan(&dir, &quote, &firstLine); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `insert into crm_quote_line (quote_id,product_id,line_no,quantity,unit_price,discount_pct,line_amount,sys_client_id,sys_org_id,isactive)
	select quote_id,product_id,20,quantity,unit_price,discount_pct,line_amount,sys_client_id,sys_org_id,isactive from crm_quote_line where id=$1 returning id`, firstLine).Scan(&secondLine); err != nil {
		t.Fatal(err)
	}
	exec("update crm_quote_line set ownerid=null where id=$1", firstLine)
	always := security.Scope{Kind: "true"}
	rel := security.RelationPolicy{Enabled: true, Rules: []security.AccessRule{{
		Operations: []security.Operation{security.Query, security.Claim},
		Condition:  always, Path: []security.AccessStep{{
			Direction: "reverse", Table: "crm_quote_line", Field: "quote_id", Condition: security.Scope{Kind: "and", Terms: []security.Scope{
				{Kind: "predicate", Field: "ownerid", Op: "eq", Context: "userId"},
				{Kind: "predicate", Field: "line_no", Op: "eq", Values: []any{10}},
			}},
		}},
	}}}
	save := func(p *security.RelationPolicy) error {
		v, err := security.Version(ctx, tx)
		if err != nil {
			return err
		}
		return catalog.SavePermissions(ctx, tx, 1, 1, v.Policy, []catalog.Grant{{DirectoryID: dir, Permission: 31, RelationPolicy: p}}, nil)
	}
	if err := save(&rel); err != nil {
		t.Fatal(err)
	}
	// An old client updating permission bits must retain the relation policy.
	if err := save(nil); err != nil {
		t.Fatal(err)
	}
	matrix, err := catalog.PermissionMatrix(ctx, tx, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	var loaded bool
	for _, row := range matrix.Rows {
		if row.DirectoryID == dir && row.RelationPolicy != nil {
			loaded = row.RelationPolicy.Enabled && len(row.RelationPolicy.Rules) == 1
		}
	}
	if !loaded {
		t.Fatal("matrix lost saved policy")
	}
	snap, err := security.WithReadSnapshot(ctx, tx, 1)
	if err != nil {
		t.Fatal(err)
	}
	check := func(c context.Context, op security.Operation, want bool) {
		t.Helper()
		id := quote
		d, err := svc.Authorize(c, actor, security.Resource{Table: "crm_quote", ObjectID: &id}, op)
		if err != nil || d.Allowed != want {
			t.Fatalf("%s want %v, got %v %v", op, want, d.Reason, err)
		}
	}
	exec("update crm_quote_line set ownerid=1 where id=$1", secondLine)
	check(snap, security.Query, false) // identity and level on different witnesses
	exec("update crm_quote_line set ownerid=1 where id=$1", firstLine)
	for _, c := range []context.Context{ctx, snap} {
		check(c, security.Query, true)
		check(c, security.BulkExport, true)
		check(c, security.Claim, true)
		check(c, security.Modify, false)
		check(c, security.Assign, false)
		check(c, security.Delegate, false)
	}
	// Customers of Where (list, references, aggregates) consume the same predicate.
	d, err := svc.Authorize(ctx, actor, security.Resource{Table: "crm_quote"}, security.Query)
	if err != nil {
		t.Fatal(err)
	}
	subject, err := security.LoadSubject(ctx, tx, 1)
	if err != nil {
		t.Fatal(err)
	}
	where, args, err := svc.Where(ctx, subject, "crm_quote", d, 0)
	if err != nil {
		t.Fatal(err)
	}
	count := func(want int) {
		t.Helper()
		var got int
		if err := tx.QueryRow(ctx, "select count(*) from crm_quote where "+where, args...).Scan(&got); err != nil || got != want {
			t.Fatal(got, want, err)
		}
	}
	count(1)
	// The post-write recheck fails and the callback's update rolls back.
	err = svc.ApplyRelationAction(ctx, actor, "crm_quote", quote, security.Claim, func(ctx context.Context, work pgx.Tx) error {
		_, err := work.Exec(ctx, "update crm_quote_line set ownerid=null where id=$1", firstLine)
		return err
	})
	var denied *security.Error
	if !errors.As(err, &denied) || denied.Status != 403 {
		t.Fatalf("post-check: %v", err)
	}
	count(1)
	exec("update crm_quote_line set ownerid=null where id=$1", firstLine)
	count(0)
	check(snap, security.Query, false)
	// A detail inheriting its parent's directory uses the same parent rule.
	exec("update sys_refbytable set sys_client_id=null where id=(select local_id from xhsky_package_item where package_key='crm' and stable_key='relation.quote.quote_line')")
	exec("update public.sys_table set sys_directory_id=null,parent_table_id=(select id from sys_table where lower(name)='crm_quote') where lower(name)='crm_quote_line'")
	if _, err := published.Publish(ctx, tx, nil, "G5 inherited directory"); err != nil {
		t.Fatal(err)
	}
	child := secondLine
	checkChild := func(want bool) {
		t.Helper()
		d, err := svc.Authorize(ctx, actor, security.Resource{Table: "crm_quote_line", ObjectID: &child}, security.Query)
		if err != nil || d.Allowed != want {
			t.Fatal(want, d.Reason, err)
		}
	}
	checkChild(false)
	exec("update crm_quote_line set ownerid=1 where id=$1", firstLine)
	checkChild(true)
	// Each witness has its own tenant and organization boundary even when
	// the root table is shared and directly readable.
	boundaryPolicy := security.RelationPolicy{Enabled: true, Rules: []security.AccessRule{{
		Operations: []security.Operation{security.Query}, Condition: always, Path: []security.AccessStep{{
			Direction: "forward", Table: "sys_users", Field: "ownerid", Condition: always,
		}},
	}}}
	if err := save(&boundaryPolicy); err != nil {
		t.Fatal(err)
	}
	exec(`insert into sys_org(id,sys_client_id,parent_org_id,name) values
    (987601,1,1,'G5 本级'),(987602,1,1,'G5 平级'),(987603,1,987601,'G5 下级');
    update xhsky_user set sys_org_id=987601 where id=1;
    insert into xhsky_user(id,username,password_hash,display_name,sys_client_id,sys_org_id)
    values(987601,'g5witness','unused','G5 成员',1,987603);
    `)
	exec("update crm_quote set ownerid=987601, sys_org_id=987601 where id=$1", quote)
	check(ctx, security.Query, true)
	exec("update xhsky_user set sys_org_id=987602 where id=987601")
	check(ctx, security.Query, false)
	exec("update xhsky_user set sys_client_id=2,sys_org_id=null where id=987601")
	check(ctx, security.Query, false)
	// Follow a real two-hop query. The user witness stays inside the tree
	// while the second hop moves from a descendant to a sibling org.
	exec(`update xhsky_user set sys_client_id=1,sys_org_id=987603 where id=987601;
		update sys_org set ownerid=987601 where id=987603`)
	boundaryPolicy.Rules[0].Path = append(boundaryPolicy.Rules[0].Path, security.AccessStep{
		Direction: "reverse", Table: "sys_org", Field: "ownerid", Condition: always,
	})
	if err := save(&boundaryPolicy); err != nil {
		t.Fatal(err)
	}
	d, err = svc.Authorize(ctx, actor, security.Resource{Table: "crm_quote"}, security.Query)
	if err != nil {
		t.Fatal(err)
	}
	subject, err = security.LoadSubject(ctx, tx, 1)
	if err != nil {
		t.Fatal(err)
	}
	where, args, err = svc.Where(ctx, subject, "crm_quote", d, 0)
	if err != nil {
		t.Fatal(err)
	}
	count(1)
	exec(`update sys_org set ownerid=null where id=987603;
		update sys_org set ownerid=987601 where id=987602`)
	count(0)
	check(ctx, security.Query, false)
	exec("update xhsky_user set sys_org_id=1 where id=1")
	if err := save(&rel); err != nil {
		t.Fatal(err)
	}
	// The target stays numeric; changing its FK target alone invalidates the publication.
	exec("update public.sys_column set ref_column_id=1303 where id=(select local_id from xhsky_package_item where package_key='crm' and stable_key='crm_quote_line.quote_id')")
	prior, err := published.Current(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	_, err = published.Publish(ctx, tx, nil, "G5 invalid relation path")
	var invalid *published.ValidationError
	if !errors.As(err, &invalid) {
		t.Fatal("invalid FK publication accepted", err)
	}
	var found bool
	for _, issue := range invalid.Issues {
		if issue.RecordID == dir && strings.Contains(issue.Reason, "crm_quote_line.quote_id") {
			found = true
		}
	}
	if !found {
		t.Fatal(invalid.Issues)
	}
	current, err := published.Current(ctx, tx)
	if err != nil || current.Version != prior.Version {
		t.Fatal(current, err)
	}
	rel.Rules[0].Path[0].Field = "id"
	if err := save(&rel); err == nil {
		t.Fatal("non-FK save accepted")
	}
}
