package published

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"regexp"
	"xh-sky/server/internal/formrules"
)

func TestG2ConcurrentConstraints(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	conf, err := pgxpool.ParseConfig(os.Getenv("DATABASE_URL"))
	if err != nil || !regexp.MustCompile(`^xhsky_test(_[a-z][a-z0-9]{0,15})?$`).MatchString(conf.ConnConfig.Database) {
		t.Fatal("isolated test database required")
	}
	pool, err := pgxpool.NewWithConfig(ctx, conf)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var database string
	if err = pool.QueryRow(ctx, "select current_database()").Scan(&database); err != nil || database != conf.ConnConfig.Database {
		t.Fatal("isolated test database required")
	}
	setup, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer setup.Rollback(ctx)
	if _, err = setup.Exec(ctx, `create table public.g2_parent(id bigint primary key,sys_client_id bigint,owner_id bigint,cap numeric);
        create table public.g2_rows(id bigint primary key,sys_client_id bigint,owner_id bigint,parent_id bigint,
        code text,enabled text,amount numeric,start_at date,end_at date,attachment text,derived numeric);
        insert into public.g2_parent values(1,10,7,3),(2,20,8,4),(3,20,7,3)`); err != nil {
		t.Fatal(err)
	}
	snap := Snapshot{}
	for i, name := range []string{"g2_parent", "g2_rows"} {
		tid := int64(910 + i)
		snap["sys_table"] = append(snap["sys_table"], map[string]any{"name": name, "id": tid, "isactive": "Y"})
		cols := []string{"id", "sys_client_id", "owner_id", "cap"}
		if i == 1 {
			cols = []string{"id", "sys_client_id", "owner_id", "parent_id", "code", "enabled", "amount", "start_at", "end_at", "attachment", "derived"}
		}
		for j, k := range cols {
			col := map[string]any{"id": tid*100 + int64(j), "sys_table_id": tid, "dbname": k, "isactive": "Y"}
			if k == "parent_id" {
				col["ref_column_id"] = 91000
			}
			if k == "attachment" {
				col["displaytype"] = "file"
			}
			snap["sys_column"] = append(snap["sys_column"], col)
		}
	}
	conditions := []formrules.Condition{{Field: "enabled", Op: "eq", Value: "Y"}}
	add := func(source string, r formrules.Rule) {
		r.Code = "test_" + r.ErrorField
		r.Message = "拒绝：" + r.ErrorField
		raw, _ := json.Marshal(r)
		var row map[string]any
		_ = json.Unmarshal(raw, &row)
		row["id"] = 9000 + len(snap[source])
		row["sys_table_id"] = 911
		snap[source] = append(snap[source], row)
	}
	add(formrules.Unique, formrules.Rule{Fields: []string{"code"}, Partition: []string{"owner_id"}, Condition: conditions, ErrorField: "code"})
	add(formrules.Validation, formrules.Rule{Event: "save", Assertion: "sum_limit", Fields: []string{"amount"}, Partition: []string{"parent_id"},
		Path: []string{"parent_id", "cap"}, Condition: conditions, ErrorField: "amount"})
	add(formrules.Validation, formrules.Rule{Event: "save", Assertion: "reference_equal", Fields: []string{"owner_id"}, Path: []string{"parent_id", "owner_id"}, ErrorField: "parent_id"})
	add(formrules.Validation, formrules.Rule{Event: "submit", Assertion: "date_order", Fields: []string{"start_at", "end_at"}, ErrorField: "end_at"})
	add(formrules.Validation, formrules.Rule{Event: "action", Assertion: "required", Fields: []string{"attachment"}, ErrorField: "attachment"})
	add(formrules.Validation, formrules.Rule{Event: "save", Assertion: "attachment_type", Fields: []string{"attachment"}, Options: formrules.Options{MIME: []string{"application/pdf"}}, ErrorField: "attachment"})
	add(formrules.Validation, formrules.Rule{Event: "save", Assertion: "required", Fields: []string{"derived"}, ErrorField: "derived",
		Condition: []formrules.Condition{{Field: "enabled", Op: "eq", Value: "D"}}})
	plans, issues, err := compileFormRules(ctx, setup, snap)
	if err != nil || len(issues) > 0 {
		t.Fatal(issues, err)
	}
	if err = installFormRules(ctx, setup, snap, plans); err != nil {
		t.Fatal(err)
	}
	if err = setup.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, e := pool.Exec(context.Background(), `delete from xhsky_validation.plan where form_name='g2_rows';
            delete from xhsky_validation.guard where form_name='g2_rows';drop table public.g2_rows,public.g2_parent`)
		if e != nil {
			t.Error(e)
		}
	}()
	sql := `insert into g2_rows(id,sys_client_id,owner_id,parent_id,code,amount,enabled) values ($1,10,7,1,$2,$3,'Y')`
	check := func(err error, key string) {
		t.Helper()
		v := formrules.AsViolation(err)
		if v == nil || v.Field != key {
			t.Fatalf("want %s, got %v", key, err)
		}
	}
	raceWriters := func(stmt string, winner, loser []any, field string) {
		t.Helper()
		first, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer first.Rollback(ctx)
		if _, err = first.Exec(ctx, stmt, winner...); err != nil {
			t.Fatal(err)
		}
		other, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer other.Rollback(ctx)
		if _, err = other.Exec(ctx, stmt, loser...); err != nil {
			t.Fatal(err)
		}
		if err = formrules.FlushSaves(ctx, first); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- other.Commit(ctx) }()
		// Observe the actual lock wait before committing the winner.
		for {
			var blocked bool
			if err = pool.QueryRow(ctx, "select $1::int=any(pg_blocking_pids($2::int))", first.Conn().PgConn().PID(), other.Conn().PgConn().PID()).Scan(&blocked); err != nil {
				t.Fatal(err)
			}
			if blocked {
				break
			}
			select {
			case e := <-done:
				t.Fatalf("second writer did not wait: %v", e)
			case <-time.After(10 * time.Millisecond):
			}
		}
		if err = first.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		check(<-done, field)
	}
	raceWriters(sql, []any{1, "a", 1}, []any{2, "a", 1}, "code")
	run := func(stmt string, field string, args ...any) {
		t.Helper()
		_, e := pool.Exec(ctx, stmt, args...)
		if field != "" {
			check(e, field)
		} else if e != nil {
			t.Fatal(e)
		}
	}
	run("insert into g2_parent values(4,10,7,1)", "")
	raceWriters(strings.Replace(sql, ",7,1,", ",7,4,", 1), []any{10, "limit_first", 1}, []any{11, "limit_second", 1}, "amount")
	previewTx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	check(formrules.Preview(ctx, previewTx, "g2_rows", 0, map[string]any{"code": "a", "parent_id": 1, "enabled": "Y", "sys_client_id": 10, "owner_id": 7, "amount": 1}), "code")
	check(formrules.Preview(ctx, previewTx, "g2_rows", 1, map[string]any{"amount": 4}), "amount")
	if err = previewTx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	run(sql, "amount", 3, "b", 3)
	run(sql, "", 4, "b", 2)
	run("update g2_parent set cap=2 where id=1", "amount")
	run("update g2_parent set owner_id=8 where id=1", "parent_id")
	run("update g2_rows set parent_id=2,enabled='N' where id=1", "parent_id")
	run("update g2_rows set attachment='https://example.invalid/manual.pdf' where id=1", "attachment")
	run("insert into g2_rows(id,sys_client_id,code,owner_id,parent_id,amount,enabled) values(5,20,'a',7,3,1,'Y')", "")
	run("update g2_rows set start_at=date '2026-11-24',end_at=date '2026-11-23' where id=1", "")
	run("select xhsky_validation.check_row('g2_rows',1,'submit')", "end_at")
	run("select xhsky_validation.check_row('g2_rows',1,'action')", "attachment")
	run("update g2_rows set enabled='N' where id=1", "")
	run(sql, "", 6, "a", 1)
	// Deleting a negative adjustment must recheck the remaining group.
	run(sql, "", 7, "credit", -2)
	run(sql, "", 8, "c", 2)
	run("delete from g2_rows where id=7", "amount")
	run("insert into g2_rows(id,enabled) values(20,'D')", "derived")
	run("insert into g2_rows(id,enabled) values(20,'D'); update g2_rows set derived=42 where id=20", "")
	run("update g2_rows set amount=9 where id=8; update g2_parent set cap=10 where id=1", "")

	// Interleave two writes per transaction to the same table. Their rows
	// are disjoint, but only one transaction may commit the new unique key.
	run("insert into g2_rows(id,sys_client_id,owner_id,parent_id,code,amount,enabled) values "+
		"(21,10,7,1,'a21',0,'Y'),(22,10,7,1,'a22',0,'Y'),(23,10,7,1,'a23',0,'Y'),(24,10,7,1,'a24',0,'Y')", "")
	first, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Rollback(ctx)
	second, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Rollback(ctx)
	for i, tx := range []pgx.Tx{first, second, first, second} {
		code := []string{"contended", "contended", "winner-extra", "loser-extra"}[i]
		if _, err = tx.Exec(ctx, "update g2_rows set code=$1 where id=$2", code, 21+i); err != nil {
			t.Fatal(err)
		}
	}
	if err = first.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	check(second.Commit(ctx), "code")
	var unchanged string
	if err = pool.QueryRow(ctx, "select code from g2_rows where id=24").Scan(&unchanged); err != nil || unchanged != "a24" {
		t.Fatal("losing transaction did not roll back both writes", unchanged, err)
	}
	run("update g2_rows set code='winner-extra' where id=21; update g2_rows set code='contended' where id=23", "")
	// A field to which the administrator supplied SQL syntax cannot enter the compiler.
	snap[formrules.Validation][0]["fields"] = []string{"amount) or true --"}
	_, issues, err = compileFormRules(ctx, pool, snap)
	if err != nil || len(issues) != 1 || issues[0].RecordTable != "sys_table" || !strings.Contains(issues[0].Reason, "test_amount") {
		t.Fatal(issues, err)
	}
	// A deployment can find an unchanged published candidate with private
	// plans from a retired form, as after a cleanup rewrites the snapshot.
	prior, err := Current(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	deploy, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer deploy.Rollback(ctx)
	reconciled, err := PublishDeployment(ctx, deploy, InstallationDefinitions{})
	if err != nil || reconciled.Version != prior.Version {
		t.Fatal("unchanged deployment should repair plans without a new publication", reconciled, err)
	}
	if err = deploy.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	var stale bool
	if err = pool.QueryRow(ctx, `select exists(select from xhsky_validation.plan where form_name='g2_rows')
		or exists(select from pg_trigger where tgrelid in ('g2_rows'::regclass,'g2_parent'::regclass) and not tgisinternal)`).Scan(&stale); err != nil || stale {
		t.Fatal("deployment left a retired plan or trigger", stale, err)
	}
}
