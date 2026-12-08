package security_test

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
	"xh-sky/server/internal/store"
)

func organizationTestTx(t *testing.T) pgx.Tx {
	t.Helper()
	ctx := context.Background()
	db, err := store.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	var database string
	if err := db.QueryRow(ctx, "select current_database()").Scan(&database); err != nil || !store.IsTestDatabase(database) {
		t.Fatal("isolated test database required")
	}
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	return tx
}

func TestOrganizationScopeAndHierarchyVersion(t *testing.T) {
	ctx := context.Background()
	tx := organizationTestTx(t)
	exec := func(query string) {
		t.Helper()
		if _, err := tx.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	exec(`insert into sys_org(id,sys_client_id,parent_org_id,name) values
	 (721,1,1,'分公司'),(722,1,721,'门店'),(723,1,1,'平级'),(724,2,null,'其他租户');
	 insert into sys_org(id,sys_client_id,parent_org_id,name) select id,1,722,id::text from generate_series(800,902) id;
	 update xhsky_user set sys_org_id=721,sys_client_id=1 where id=1`)
	check := func(db security.DB, op string, want []int64) {
		t.Helper()
		sub, err := security.LoadSubject(ctx, db, 1)
		if err != nil {
			t.Fatal(err)
		}
		scope := security.OrganizationScope("id")
		scope.Op = op
		sql, args, err := security.CompileScope(scope, "sys_org", "sys_org", sub, 0)
		if err != nil {
			t.Fatal(err)
		}
		var ids []int64
		if err = db.QueryRow(ctx, `select array(select id from public.sys_org where id in(721,722,723,724,902) and `+sql+" order by id)",
			args...).Scan(&ids); err != nil || !slices.Equal(ids, want) {
			t.Fatalf("%s got %v, want %v: %v", op, ids, want, err)
		}
	}
	read := func(want []int64) {
		t.Helper()
		r, err := security.BeginPolicy(ctx, tx, false)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Rollback(ctx)
		check(r, "in", want)
		check(r, "in", want)
	}
	read([]int64{721, 722, 902})
	exec("update sys_org set parent_org_id=723 where id=722")
	read([]int64{721})
	w, err := security.BeginPolicy(ctx, tx, true)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Rollback(ctx)
	check(w, "notIn", []int64{722, 723, 724, 902})
	if _, err = w.Exec(ctx, "update sys_org set parent_org_id=721 where id=722"); err != nil {
		t.Fatal(err)
	}
	check(w, "notIn", []int64{723, 724})
	if _, err = w.Exec(ctx, `set local statement_timeout='4s'; alter table public.sys_org disable trigger check_org_parent;
		update public.sys_org set parent_org_id=722 where id=721`); err != nil {
		t.Fatal(err)
	}
	check(w, "in", []int64{721, 722, 902})
	if _, err = w.Exec(ctx, "update xhsky_user set sys_org_id=724 where id=1"); err != nil {
		t.Fatal(err)
	}
	check(w, "in", nil)
	for _, op := range []string{"eq", "contains", "isNull"} {
		scope := security.OrganizationScope("id")
		scope.Op = op
		if _, _, err := security.CompileScope(scope, "sys_org", "", security.Subject{}, 0); err == nil {
			t.Errorf("accepted subtree operator %s", op)
		}
	}
}

func TestLegacySubqueryTextBoundaryColumns(t *testing.T) {
	ctx := context.Background()
	tx := organizationTestTx(t)
	policy, err := security.BeginPolicy(ctx, tx, true)
	if err != nil {
		t.Fatal(err)
	}
	defer policy.Rollback(ctx)
	if _, err := policy.Exec(ctx, `insert into sys_org(id,sys_client_id,parent_org_id,name) values(725,1,1,'下级');`); err != nil {
		t.Fatal(err)
	}
	sub, err := security.LoadSubject(ctx, policy, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"sys_accordion", "sys_columnsgrade"} {
		t.Run(table, func(t *testing.T) {
			relation := meta.RuntimeRelation(table)
			_, err := policy.Exec(ctx, "insert into "+relation+`(id,sys_client_id,sys_org_id) values
				(988901,null,null),(988902,'0','0'),(988903,'1','1'),(988904,'1','725'),
				(988905,'2','1'),(988906,'1','726'),(988907,null,'726'),(988908,'2',null)`)
			if err != nil {
				t.Fatal(err)
			}
			yes := security.Scope{Kind: "true"}
			direct, args, err := (security.Service{DB: policy}).Where(ctx, sub, table, security.Decision{Allowed: true, RowScope: &yes, LogicalScope: yes}, 0)
			if err != nil {
				t.Fatal(err)
			}
			want := []int64{988901, 988902, 988903, 988904}
			check := func(condition string, values []any) {
				t.Helper()
				var ids []int64
				if err := policy.QueryRow(ctx, "select array(select id from "+relation+" where id between 988901 and 988908 and "+condition+
					" order by id)", values...).Scan(&ids); err != nil || !slices.Equal(ids, want) {
					t.Fatalf("row IDs %v, want %v: %v", ids, want, err)
				}
			}
			check(direct, args)
			scope, err := security.LegacySQLScope(table, "id in (select id from "+table+")")
			if err != nil {
				t.Fatal(err)
			}
			nested, args, err := security.CompileScope(scope, table, table, sub, 0)
			if err != nil {
				t.Fatal(err)
			}
			check(nested, args)
		})
	}
}

func TestConfigurationOrganizationBoundaries(t *testing.T) {
	ctx := context.Background()
	tx := organizationTestTx(t)
	policy, err := security.BeginPolicy(ctx, tx, true)
	if err != nil {
		t.Fatal(err)
	}
	defer policy.Rollback(ctx)
	// Parent, self, descendant, sibling and other tenant. The creator's own
	// organization remains a detail even though it has children.
	_, err = policy.Exec(ctx, `insert into sys_org(id,sys_client_id,parent_org_id,name,issummary) values
	(751,1,null,'O3边界总部','Y'),(752,1,751,'分公司','N'),(753,1,752,'下级','Y'),
	(754,1,751,'平级','N'),(755,2,null,'另一租户','N');
	update xhsky_user set sys_org_id=752 where id=1;
	delete from b_security_admin where user_id=1`)
	if err != nil {
		t.Fatal(err)
	}
	registry, err := meta.TransactionRegistry(ctx, policy)
	if err != nil {
		t.Fatal(err)
	}
	expected := []string{"sys_accordion", "sys_columnsgrade", "re_cxtab_dexp", "re_cxtab_dimension", "re_cxtab_fact", "re_cxtab_jpara",
		"re_cxtab_reftable", "re_cxtab_sql", "sys_option", "sys_param", "sys_process", "sys_process_para", "sys_processqueue", "re_query",
		"re_report", "sys_sequence", "sys_trigger", "sys_user_attr", "re_v_cxtab", "re_v_cxtab_category", "au_phase", "au_phase_user", "au_process",
		"au_process_tpl", "sys_dw_tools"}
	slices.Sort(expected)
	var configs []string
	for _, table := range registry.Tables() {
		if registry.RealTable(table) == "" && registry.HasColumn(table, "sys_org_id") && meta.IsOrganizationConfiguration(table) {
			configs = append(configs, table)
		}
	}
	if !slices.Equal(configs, expected) {
		t.Fatalf("configuration tables %v", configs)
	}
	// Organizational membership is structural. A summary root still contains
	// every descendant, including when applied to a business write boundary.
	root := security.Subject{ClientID: 1, OrgID: 751}
	yes := security.Scope{Kind: "true"}
	where, args, err := (security.Service{DB: policy}).Where(ctx, root, "sys_users", security.Decision{Allowed: true,
		RequiredPermission: security.Write, RowScope: &yes, LogicalScope: yes}, 0)
	if err != nil {
		t.Fatal(err)
	}
	var members []int64
	if err = policy.QueryRow(ctx, "select array(select sys_org_id from (values (1,751),(1,752),(1,753),(1,754),(2,755)) sys_users(sys_client_id"+
		",sys_org_id) where "+
		where+" order by sys_org_id)", args...).Scan(&members); err != nil || !slices.Equal(members, []int64{751, 752, 753, 754}) {
		t.Fatal(members, err)
	}
	for _, admin := range []bool{false, true} {
		if admin {
			if _, err = policy.Exec(ctx, "insert into b_security_admin(user_id) values(1)"); err != nil {
				t.Fatal(err)
			}
		}
		sub, err := security.LoadSubject(ctx, policy, 1)
		if err != nil {
			t.Fatal(err)
		}
		for _, table := range append(slices.Clone(expected), "sys_v_param", "sys_users") {
			for _, perm := range []security.Permission{security.Read, security.Export, security.Write} {
				yes := security.Scope{Kind: "true"}
				d := security.Decision{Allowed: true, RequiredPermission: perm, LogicalScope: yes, RowScope: &yes}
				where, args, err := (security.Service{DB: policy}).Where(ctx, sub, table, d, 0)
				if err != nil {
					t.Fatal(err)
				}
				query := "select array(select id from (values (1,1,null),(2,1,0),(3,1,751),(4,1,752),(5,1,753),(6,1,754),(7,2,752),(8,1,755)) " +
					meta.Quote(table) + "(id,sys_client_id,sys_org_id) where " + where + " order by id)"
				want := []int64{1, 2, 4, 5}
				if table != "sys_users" && (admin || perm != security.Write) {
					want = []int64{1, 2, 3, 4, 5}
				}
				if table != "sys_users" && !admin && perm == security.Write {
					want = []int64{4, 5}
				}
				if !registry.HasColumn(table, "sys_client_id") {
					want = append(want, 7)
				}
				var got []int64
				if err = policy.QueryRow(ctx, query, args...).Scan(&got); err != nil || !slices.Equal(got, want) {
					t.Fatalf("%s perm=%d admin=%t got %v want %v: %v", table, perm, admin, got, want, err)
				}
			}
		}
	}
}
