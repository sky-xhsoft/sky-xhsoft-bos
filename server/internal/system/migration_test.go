package system

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"xh-sky/server/internal/store"
)

func migratedDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	db, err := store.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	var name string
	if err = db.QueryRow(ctx, "select current_database()").Scan(&name); err != nil || !store.IsTestDatabase(name) {
		t.Fatal("integration test requires isolated xhsky_test database", err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Chdir("../.."); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(cwd)
	if err = store.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestMigrationRoundTrip(t *testing.T) {
	db := migratedDB(t)
	ctx := context.Background()
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	exec := func(sql string) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	exec(`insert into sys_trigger(id,name,cron,timezone) values(120100,'C-test','59 59 09 * * ?','Asia/Shanghai')`)
	exec(`insert into sys_processqueue(id,name,proctype,sys_trigger_id,max_procs) values(120100,'C-test','C',120100,-1)`)
	exec(`insert into sys_process(id,name) values(120100,'C-test')`)
	exec(`insert into sys_pinstance(id,sys_client_id,orderno,sys_processqueue_id,sys_process_id,state,result,errormsg)
		values(120100,10,2,120100,120100,'M',1,'controlled failure')`)
	exec(`insert into sys_pinstance_para(sys_client_id,sys_pinstance_id,name,p_number,p_date,p_clob)
		values(10,120100,'original',1234567890123456.1234,'2024-02-29','长文本')`)
	var cron, numeric, date, clob, state string
	var enabled bool
	var result int
	if err = tx.QueryRow(ctx, `select t.cron,q.enabled,i.state,i.result,p.p_number::text,p.p_date::text,p.p_clob
		from sys_trigger t join sys_processqueue q on q.sys_trigger_id=t.id
		join sys_pinstance i on i.sys_processqueue_id=q.id join sys_pinstance_para p on p.sys_pinstance_id=i.id
		where i.id=120100`).Scan(&cron, &enabled, &state, &result, &numeric, &date, &clob); err != nil {
		t.Fatal(err)
	}
	if cron != "59 59 09 * * ?" || enabled || state != "M" || result != 1 ||
		numeric != "1234567890123456.1234" || date != "2024-02-29" || clob != "长文本" {
		t.Fatalf("round-trip lost precision/state: %s %v %s %d %s %s %s", cron, enabled, state, result, numeric, date, clob)
	}
	exec(`insert into sys_param(id,sys_client_id,name,is_show,isactive,valuetype,order_no,value)
		values(120100,10,'visible','Y','Y','B',1,'true'),(120101,10,'hidden','N','Y','S',2,'private'),
		(120102,10,'disabled','Y','N','S',3,'private')`)
	var count int
	if err = tx.QueryRow(ctx, "select count(*) from sys_v_param where id between 120100 and 120102").Scan(&count); err != nil || count != 1 {
		t.Fatal("parameter alias leaked hidden/disabled records", count, err)
	}
	exec(`savepoint before_constraint`)
	if _, err = tx.Exec(ctx, `insert into sys_pinstance_para(sys_client_id,sys_pinstance_id,name) values(11,120100,'foreign-tenant')`); err == nil {
		t.Fatal("cross-tenant child accepted")
	}
	exec(`rollback to before_constraint`)
	if _, err = tx.Exec(ctx, `delete from sys_trigger where id=120100`); err == nil {
		t.Fatal("referenced trigger deleted")
	}
	exec(`rollback to before_constraint`)
	if _, err = tx.Exec(ctx, `insert into sys_trigger(name,cron) values('c-TEST','0 0 0 * * ?')`); err == nil {
		t.Fatal("case-insensitive duplicate name accepted")
	}
	if err = tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(ctx, "select count(*) from sys_pinstance where id=120100").Scan(&count); err != nil || count != 0 {
		t.Fatal("migration rehearsal rollback left runtime rows", count, err)
	}
}
