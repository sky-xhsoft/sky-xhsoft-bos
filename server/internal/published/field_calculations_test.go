package published

import (
	"context"
	"encoding/json"
	"os"
	"regexp"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/fieldcalc"
	"xh-sky/server/internal/formrules"
)

// Exercise the compiler, both trigger phases and G2's actual flush in a rolled-back
// fixture on this card's package database. Never connect to a non-test database.
func calculationTestConn(t *testing.T, ctx context.Context) *pgx.Conn {
	t.Helper()
	cfg, err := pgx.ParseConfig(os.Getenv("DATABASE_URL"))
	if err != nil || !regexp.MustCompile(`^xhsky_test(_[a-z][a-z0-9]{0,15})?$`).MatchString(cfg.Database) {
		t.Fatal("requires isolated test database")
	}
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close(context.Background()) })
	return conn
}

func TestG4PublishedCalculations(t *testing.T) {
	ctx := context.Background()
	conn := calculationTestConn(t, ctx)
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	exec := func(sql string) {
		t.Helper()
		if _, e := tx.Exec(ctx, sql); e != nil {
			t.Fatal(e)
		}
	}
	exec(`create table g4_offer(id bigint primary key,sys_client_id bigint,batch_id bigint,rate numeric,total numeric,due numeric,latest date,n numeric,mn numeric);
    create table g4_batch(id bigint primary key,sys_client_id bigint,total numeric);
    create table g4_product(id bigint primary key,sys_client_id bigint,price numeric);
    create table g4_line(id bigint primary key,sys_client_id bigint,parent_id bigint,product_id bigint,qty numeric,price numeric,amount numeric,active text,dt date)`)
	snap := Snapshot{}
	fields := map[string]int{}
	for i, tbl := range []struct {
		name string
		cols []string
	}{
		{"g4_offer", []string{"id", "sys_client_id", "rate", "total", "due", "latest", "n", "mn", "batch_id"}},
		{"g4_product", []string{"id", "sys_client_id", "price"}},
		{"g4_line", []string{"id", "sys_client_id", "parent_id", "product_id", "qty", "price", "amount", "active", "dt"}},
		{"g4_batch", []string{"id", "sys_client_id", "total"}},
	} {
		fid := 110 + i
		snap["sys_table"] = append(snap["sys_table"], map[string]any{"id": fid, "name": tbl.name, "isactive": "Y", "sys_client_id": 1})
		for j, key := range tbl.cols {
			cid := fid*100 + j
			fields[tbl.name+"."+key] = cid
			row := map[string]any{"id": cid, "sys_table_id": fid, "dbname": key, "isactive": "Y"}
			switch key {
			case "amount":
				row["nullable"] = "N"
			case "batch_id":
				row["ref_column_id"] = 11300
			case "parent_id":
				row["ref_column_id"] = 11000
			case "product_id":
				row["ref_column_id"] = 11100
			}
			snap["sys_column"] = append(snap["sys_column"], row)
		}
	}
	add := func(key string, d fieldcalc.Definition) {
		snap["sys_field_calc"] = append(snap["sys_field_calc"], map[string]any{"id": len(snap["sys_field_calc"]) + 1, "sys_column_id": fields[key], "definition": d})
	}
	add("g4_offer.due", fieldcalc.Definition{Mode: "formula", Timing: "save", Expression: "total * param.factor"})
	snap["sys_form_parameter"] = []map[string]any{{"id": 910, "sys_table_id": 110, "code": "factor", "definition": map[string]any{"type": "N", "value": "2"}}}
	exec(`insert into xhsky_meta_runtime.sys_form_parameter(id,sys_table_id,code,definition) values(910,110,'factor','{"type":"N","value":"2"}')`)
	agg := fieldcalc.Definition{Mode: "aggregate", Timing: "save", SourceForm: "g4_line", SourceField: "amount", Relation: "parent_id", Aggregate: "SUM", Filter: `detail.active == "Y"`}
	add("g4_offer.total", agg)
	agg.Aggregate = "MAX"
	agg.SourceField = "dt"
	add("g4_offer.latest", agg)
	agg.Aggregate = "COUNT"
	agg.SourceField = ""
	add("g4_offer.n", agg)
	agg.Aggregate = "MIN"
	agg.Expression = "detail.qty * rate"
	add("g4_offer.mn", agg)
	add("g4_line.amount", fieldcalc.Definition{Mode: "formula", Timing: "save", Expression: "round(qty * price,2)"})
	add("g4_line.price", fieldcalc.Definition{Mode: "snapshot", Timing: "reference_change", SourceForm: "g4_product", SourceField: "price", Relation: "product_id", AllowOverride: true})
	add("g4_batch.total", fieldcalc.Definition{Mode: "aggregate", Timing: "save", SourceForm: "g4_offer", SourceField: "due", Relation: "batch_id", Aggregate: "SUM"})
	plans, issues, err := compileFieldCalculations(ctx, tx, snap)
	if err != nil || len(issues) > 0 {
		t.Fatal(issues, err)
	}
	if err = installFieldCalculations(ctx, tx, snap, plans); err != nil {
		t.Fatal(err)
	}
	snap["sys_validation_rule"] = []map[string]any{{"id": 910, "sys_table_id": 112, "code": "line_cap", "assertion": "range", "event": "save", "fields": []string{"amount"}, "error_field": "amount", "message": "金额超限", "options": map[string]any{"max": "100"}}}
	rules, issues, err := compileSaveRules(ctx, tx, snap)
	if err != nil || len(issues) > 0 {
		t.Fatal(issues, err)
	}
	if err = installFormRules(ctx, tx, snap, rules); err != nil {
		t.Fatal(err)
	}
	check := func(sql string) {
		t.Helper()
		var ok bool
		if e := tx.QueryRow(ctx, sql).Scan(&ok); e != nil || !ok {
			t.Fatal(sql, e)
		}
	}
	exec(`insert into g4_batch(id,sys_client_id) values(1,1);
	insert into g4_offer(id,sys_client_id,rate,batch_id) values(1,1,5,1),(2,1,3,1),(3,2,5,null);
        insert into g4_product values(1,1,1.225),(2,1,9),(3,2,100);
        insert into g4_line(id,sys_client_id,parent_id,product_id,qty,active,dt) values(1,1,1,1,2,'Y','2026-01-01')`)
	// Metadata-required computed output can be temporarily absent until G2 flush.
	exec("insert into g4_line(id,sys_client_id,parent_id,product_id,active) values(9,1,1,1,'Y')")
	exec("savepoint g4_incomplete")
	if v := formrules.AsViolation(formrules.FlushSaves(ctx, tx)); v == nil || v.Field != "amount" {
		t.Fatal("missing required derived field", v)
	}
	exec("rollback to g4_incomplete;update g4_line set qty=2 where id=9")
	if err = formrules.FlushSaves(ctx, tx); err != nil {
		t.Fatal(err)
	}
	exec("delete from g4_line where id=9")
	check("select total=4.90 from g4_batch where id=1")
	check("select total=2.45 and due=4.90 and latest='2026-01-01' and n=1 and mn=10 from g4_offer where id=1")
	exec("update g4_product set price=50 where id=1; update g4_line set qty=3 where id=1")
	check("select amount=3.68 and price=1.225 from g4_line where id=1")
	exec("update g4_line set parent_id=2,product_id=2 where id=1")
	check("select total=0 and latest is null and n=0 from g4_offer where id=1")
	check("select total=54 from g4_batch where id=1")
	check("select total=27 and mn=9 from g4_offer where id=2")
	exec("update g4_line set price=0 where id=1;update g4_line set qty=4 where id=1")
	check("select price=0 and amount=0 from g4_line where id=1")
	exec("update g4_line set active='N',price=5 where id=1")
	check("select due=0 and n=0 from g4_offer where id=2")
	exec("update g4_line set active='Y' where id=1")
	check("select due=40 and n=1 from g4_offer where id=2")
	// A correction may replay an unchanged line. Both parent totals are repaired.
	exec("alter table g4_offer disable trigger xhsky_calc_values;update g4_offer set total=99 where id in(1,2);alter table g4_offer enable trigger xhsky_calc_values")
	if err = fieldcalc.Compensate(ctx, tx, "g4_line", 1, map[string]any{"parent_id": 1, "sys_client_id": 1}); err != nil {
		t.Fatal(err)
	}
	check("select total=0 from g4_offer where id=1")
	check("select total=20 from g4_offer where id=2")
	preview := map[string]any{"qty": 3}
	if err = fieldcalc.Preview(ctx, tx, "g4_line", 1, preview); err != nil || preview["amount"].(json.Number).String() != "15.00" {
		t.Fatal(preview, err)
	}
	check("select amount=20 from g4_line where id=1")
	exec(`savepoint g4_guard;
	create or replace function xhsky_calc.guard_change(form_name text, field_name text, previous_row jsonb, proposed_row jsonb)
	returns void language plpgsql as $$ begin
	if form_name='g4_offer' and field_name='total' then raise exception using errcode='ZV422',column=field_name,message='已锁定'; end if;end $$`)
	_, err = tx.Exec(ctx, "update g4_line set qty=9 where id=1")
	if v := formrules.AsViolation(err); v == nil || v.Field != "total" {
		t.Fatal("G3 guard did not block indirect write", err)
	}
	exec("rollback to g4_guard")
	check("select qty=4 from g4_line where id=1")
	exec("savepoint g4_invalid;update g4_line set qty=30 where id=1")
	check("select due=300 from g4_offer where id=2")
	if v := formrules.AsViolation(formrules.FlushSaves(ctx, tx)); v == nil || v.Field != "amount" {
		t.Fatal("G2 did not check final computed value", v)
	}
	exec("rollback to g4_invalid")
	check("select due=40 from g4_offer where id=2")
	exec("update g4_line set qty=30 where id=1;update g4_line set qty=2 where id=1")
	if err = formrules.FlushSaves(ctx, tx); err != nil {
		t.Fatal(err)
	}
	exec("update g4_line set product_id=3,parent_id=3 where id=1")
	check("select price is null from g4_line where id=1")
	check("select total=0 and n=0 from g4_offer where id=3")
	exec("update g4_line set product_id=2,parent_id=1 where id=1")
	exec("delete from g4_line where id=1")
	check("select total=0 and due=0 and n=0 and latest is null from g4_offer where id=1")
	if err = fieldcalc.Recalculate(ctx, tx, "g4_offer", 1); err != nil {
		t.Fatal(err)
	}
	exec(`insert into public.sys_param(sys_client_id,name,valuetype,value,isactive,is_show) values(1,'g4.limit','N','10','Y','Y'),(2,'g4.limit','N','5','Y','Y');
	update xhsky_meta_runtime.sys_form_parameter set definition='{"type":"N","tenant_parameter":"g4.limit"}' where id=910`)
	snap["sys_form_parameter"][0]["definition"] = fieldcalc.Parameter{Type: "N", TenantParameter: "g4.limit"}
	if _, issues, err = compileFieldCalculations(ctx, tx, snap); err != nil || len(issues) != 0 {
		t.Fatal(issues, err)
	}
	check("select xhsky_calc.parameter_value(110,'factor',1,null)='10' and xhsky_calc.parameter_value(110,'factor',2,null)='5'")
	snap["sys_form_parameter"][0]["definition"] = fieldcalc.Parameter{Type: "N", TenantParameter: "g4.missing"}
	if _, issues, err = compileFieldCalculations(ctx, tx, snap); err != nil || len(issues) == 0 {
		t.Fatal("accepted missing tenant parameter", issues, err)
	}
	snap["sys_form_parameter"][0]["definition"] = fieldcalc.Parameter{Type: "N", TenantParameter: "g4.limit"}
	snap["sys_field_calc"][0]["definition"] = fieldcalc.Definition{Mode: "formula", Timing: "save", Expression: "due + 1"}
	_, issues, err = compileFieldCalculations(ctx, tx, snap)
	if err != nil || len(issues) != 1 || issues[0].RecordID != int64(fields["g4_offer.due"]) {
		t.Fatal(issues, err)
	}
}

// Two independent writers change different lines under the same parent. The
// second aggregate must include the first committed line after the lock wait.
func TestG4ConcurrentTotals(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	first, second := calculationTestConn(t, ctx), calculationTestConn(t, ctx)
	_, err := first.Exec(ctx, `create table g4_parallel_parent(id bigint primary key,total numeric);
	create table g4_parallel_line(id bigint primary key,parent_id bigint,amount numeric);
	insert into xhsky_calc.plan(position,form_name,target,mode,source_form,relation_key,watched,tenant_bound,timing,allow_override,query_sql,arguments)
	values(-4401,'g4_parallel_parent','total','aggregate','g4_parallel_line','parent_id','{parent_id,amount}',false,'save',false,
	'select to_jsonb(coalesce(sum(amount),0)) from public.g4_parallel_line where parent_id=($1).id','[]');
	create trigger xhsky_calc_values before insert or update on g4_parallel_parent for each row execute function xhsky_calc.before_write();
	create trigger xhsky_calc_parents after insert or delete or update on g4_parallel_line for each row execute function xhsky_calc.after_detail();
	insert into g4_parallel_parent(id) values(1)`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, e := first.Exec(context.Background(), `drop table g4_parallel_line,g4_parallel_parent;delete from xhsky_calc.plan where position=-4401`); e != nil {
			t.Error(e)
		}
	}()
	tx, err := first.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "insert into g4_parallel_line values(1,1,11)"); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	pid := second.PgConn().PID()
	go func() { _, e := second.Exec(ctx, "insert into g4_parallel_line values(2,1,7)"); done <- e }()
	for {
		var waiting bool
		if err = tx.QueryRow(ctx, "select pg_backend_pid()=any(pg_blocking_pids($1))", pid).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("writer did not wait: %v", err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(10 * time.Millisecond):
		}
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err = <-done; err != nil {
		t.Fatal(err)
	}
	var total int
	if err = first.QueryRow(ctx, "select total from g4_parallel_parent where id=1").Scan(&total); err != nil || total != 18 {
		t.Fatal(total, err)
	}
}
