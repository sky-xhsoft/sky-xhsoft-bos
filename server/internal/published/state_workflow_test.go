package published

import (
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	"testing"
	"xh-sky/server/internal/formrules"
)

func TestG3ModelAndBindingValidation(t *testing.T) {
	f := formrules.Form{Fields: map[string]formrules.Field{"stage": {Kind: "text"}, "review": {Kind: "number"}, "outcome": {Kind: "varchar"}, "phase": {Kind: "number"}, "round_no": {Kind: "number"}, "execution_id": {Kind: "number"}, "version": {Kind: "number"}, "isactive": {Kind: "bpchar"}}}
	m := stateModel{Field: "stage", States: []stateValue{{"Closed", 1, true}, {"Second", 20, false}, {"First", 10, false}}}
	if v, e := m.validate(f); v != "First" || e != nil {
		t.Fatal(v, e)
	}
	m.States[0].Sort = 10
	if _, err := m.validate(f); err == nil {
		t.Fatal("重复排序应阻止发布")
	}
	roles := map[string]string{"status": "review", "au_state": "outcome", "au_pi_id": "phase", "round_no": "round_no", "execution_id": "execution_id", "version": "version", "isactive": "isactive"}
	if err := validateWorkflowRoles(f, roles, "stage"); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"version", "missing", "isactive", "stage", "sys_client_id"} {
		roles["status"] = key
		if err := validateWorkflowRoles(f, roles, "stage"); err == nil {
			t.Fatal(key)
		}
	}
}

func TestG3DictionaryAndGuards(t *testing.T) {
	ctx := t.Context()
	tx, err := calculationTestConn(t, ctx).Begin(ctx)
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
	blocked := func(sql string) {
		t.Helper()
		sp, e := tx.Begin(ctx)
		if e != nil {
			t.Fatal(e)
		}
		_, e = sp.Exec(ctx, sql)
		sp.Rollback(ctx)
		var p *pgconn.PgError
		if !errors.As(e, &p) || p.Code != "ZV422" {
			t.Fatalf("want state violation: %v", e)
		}
	}
	exec(`create table g3_stage(id bigint primary key,sys_client_id bigint,code text,seq int,terminal boolean,isactive text);
 create table g3_parent(id bigint primary key,sys_client_id bigint,stage bigint,total numeric);
 create table g3_line(id bigint primary key,parent_id bigint,amount numeric);
 insert into g3_stage values(10,1,'START',10,false,'Y'),(11,1,'OLD',15,false,'N'),(12,1,'NEXT',20,false,'Y'),(13,1,'WIN',30,true,'Y'),(20,2,'START',1,false,'Y');
 insert into xhsky_state.model values('g3_parent','stage','','{"table":"g3_stage","tenant":true,"code":"code","sort":"seq","terminal":"terminal"}');
 insert into xhsky_state.edge values('g3_parent','advance','$open','$next',0,'true','[]',0,'',0,''),('g3_parent','win','$last','WIN',0,'true','[]',0,'',0,'');
 insert into xhsky_state.lock_rule values('g3_parent','$terminal','total','','update'),('g3_parent','$terminal','parent_id','g3_line','insert'),('g3_parent','$terminal','parent_id','g3_line','delete'),('g3_parent','$terminal','parent_id','g3_line','update');
 create trigger xhsky_state_guard before insert or update or delete on g3_parent for each row execute function xhsky_state.guard_row();
 create trigger xhsky_state_guard before insert or update or delete on g3_line for each row execute function xhsky_state.guard_row();
 create trigger xhsky_state_final after insert or update on g3_parent for each row execute function xhsky_state.guard_final();
 create trigger xhsky_state_final after insert or update on g3_line for each row execute function xhsky_state.guard_final();
 insert into g3_parent(id,sys_client_id,total) values(1,1,5),(2,2,6);
 insert into g3_line values(1,1,5),(2,2,6)`)
	var first, second int
	var target string
	if err = tx.QueryRow(ctx, "select min(stage),max(stage) from g3_parent").Scan(&first, &second); err != nil || first != 10 || second != 20 {
		t.Fatal(first, second, err)
	}
	if err = tx.QueryRow(ctx, "select target_value from xhsky_state.targets('g3_parent','10','1')").Scan(&target); err != nil || target != "12" {
		t.Fatal(target, err)
	}
	blocked("update g3_parent set stage=13 where id=1")
	exec(`select set_config('xhsky_state.edge','["g3_parent","1","10","12"]',true);update g3_parent set stage=12 where id=1;
 select set_config('xhsky_state.edge','["g3_parent","1","12","13"]',true);update g3_parent set stage=13 where id=1;select set_config('xhsky_state.edge','',true)`)
	var matches bool
	if err = tx.QueryRow(ctx, `select (xhsky_state.record_locks('g3_parent',to_jsonb(p)) ?& array['field.total','child.g3_line.parent_id.A','child.g3_line.parent_id.M','child.g3_line.parent_id.D','D'])
	and (xhsky_state.record_locks('g3_line',to_jsonb(l))->>'M'='父记录当前状态已锁定明细操作')
	and (select xhsky_state.record_locks('g3_line',to_jsonb(o))='{}' from g3_line o where id=2)
	from g3_parent p join g3_line l on l.parent_id=p.id where p.id=1`).Scan(&matches); err != nil || !matches {
		t.Fatal("状态展示与数据库守卫不一致", err)
	}
	blocked("update g3_parent set total=7 where id=1")
	blocked(`select xhsky_calc.guard_change('g3_parent','total',to_jsonb(p),to_jsonb(p)||'{"total":8}'::jsonb) from g3_parent p where id=1`)
	blocked("insert into g3_line values(3,1,1)")
	blocked("delete from g3_line where id=1")
	blocked("update g3_line set amount=99 where id=1")
	blocked("update g3_line set parent_id=2 where id=1")
	blocked("update g3_line set parent_id=1 where id=2")
	blocked("delete from g3_parent where id=1")
	var field, message string
	if err = tx.QueryRow(ctx, `select field,message from xhsky_state.preview('g3_line',1,'{"amount":99}')`).Scan(&field, &message); err != nil || field != "parent_id" {
		t.Fatal(field, message, err)
	}
	exec("update g3_line set amount=7 where id=2")
}

func TestF6RStateEdgeCannotAuthorizeRelatedSummary(t *testing.T) {
	ctx := t.Context()
	tx, err := calculationTestConn(t, ctx).Begin(ctx)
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
	exec(`create table f6r_summary(id bigint primary key, review int, version bigint, stage text, total bigint);
	create table f6r_detail(id bigint primary key, summary_id bigint references f6r_summary, stage text);
	insert into f6r_summary values(1,2,5,'OPEN',0),(2,1,5,'OPEN',0);
	insert into f6r_detail values(1,1,'OPEN'),(2,2,'OPEN');
	insert into xhsky_state.model values ('f6r_summary','stage','OPEN',null),('f6r_detail','stage','OPEN',null);
	insert into xhsky_state.binding values ('f6r_summary','{"status":"review","version":"version"}');
	insert into xhsky_calc.plan(position,form_name,target,mode,source_form,relation_key,watched,
		tenant_bound,timing,allow_override,query_sql,arguments)
	select coalesce(max(position),0)+1,'f6r_summary','total','aggregate','f6r_detail','summary_id',array['stage'],
		false,'save',false,'select to_jsonb(count(*)) from public.f6r_detail where summary_id=($1).id and stage=''DONE''','{}'
	from xhsky_calc.plan;
	create trigger xhsky_calc_values before update on f6r_summary for each row execute function xhsky_calc.before_write();
	create trigger xhsky_calc_parents after update on f6r_detail for each row execute function xhsky_calc.after_detail();
	create trigger xhsky_state_guard before update on f6r_summary for each row execute function xhsky_state.guard_row();
	create trigger xhsky_state_guard before update on f6r_detail for each row execute function xhsky_state.guard_row();
	create trigger xhsky_state_final after update on f6r_summary for each row execute function xhsky_state.guard_final();
	create trigger xhsky_state_final after update on f6r_detail for each row execute function xhsky_state.guard_final();`)
	sp, err := tx.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, err = sp.Exec(ctx, `select set_config('xhsky_state.edge','["f6r_detail","1","OPEN","DONE"]',true);
		update f6r_detail set stage='DONE' where id=1`)
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.Code != "ZV422" || pg.ColumnName != "review" {
		t.Fatalf("related summary borrowed an edge permit: %v", err)
	}
	if err = sp.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	exec(`select set_config('xhsky_state.edge','["f6r_detail","2","OPEN","DONE"]',true);
		update f6r_detail set stage='DONE' where id=2;
		select set_config('xhsky_state.edge','["f6r_summary","1","OPEN","DONE"]',true);
		update f6r_summary set stage='DONE' where id=1`)
	var ok bool
	if err = tx.QueryRow(ctx, `select
		(select stage='OPEN' from f6r_detail where id=1)
		and (select stage='DONE' and review=2 and version=6 and total=0 from f6r_summary where id=1)
		and (select stage='DONE' from f6r_detail where id=2)
		and (select version=6 and total=1 from f6r_summary where id=2)`).Scan(&ok); err != nil || !ok {
		t.Fatalf("rollback, unlocked summary or owning transition state is incorrect: %v %v", ok, err)
	}
}

// F6-Q2C: a submitted document (status 2) accepts a controlled write-back of exactly the listed
// columns on the exact row; a document in approval (status 3) never does.
func TestQ2CControlledWriteOnSubmittedDocument(t *testing.T) {
	ctx := t.Context()
	tx, err := calculationTestConn(t, ctx).Begin(ctx)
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
	blocked := func(sql string) {
		t.Helper()
		sp, e := tx.Begin(ctx)
		if e != nil {
			t.Fatal(e)
		}
		_, e = sp.Exec(ctx, sql)
		sp.Rollback(ctx)
		var p *pgconn.PgError
		if !errors.As(e, &p) || p.Code != "ZV422" {
			t.Fatalf("want state violation for %q: %v", sql, e)
		}
	}
	exec(`create table q2c_doc(id bigint primary key, review int, version bigint, link bigint, note text);
	insert into q2c_doc values(1,2,5,null,'a'),(2,2,5,null,'b'),(3,3,5,null,'c'),(4,1,5,null,'d');
	insert into xhsky_state.binding values ('q2c_doc','{"status":"review","version":"version"}');
	create trigger xhsky_state_guard before update on q2c_doc for each row execute function xhsky_state.guard_row()`)
	ctl := func(id, cols string) string {
		return `select set_config('xhsky_state.controlled','["q2c_doc","` + id + `",[` + cols + `]]',true);`
	}
	blocked("update q2c_doc set link=9 where id=1")
	blocked("update q2c_doc set link=9 where id=3")
	blocked(ctl("1", `"link"`) + "update q2c_doc set note='x' where id=1")
	blocked(ctl("1", `"link"`) + "update q2c_doc set link=9,note='x' where id=1")
	blocked(ctl("1", `"link"`) + "update q2c_doc set link=9 where id=2")
	blocked(ctl("3", `"link"`) + "update q2c_doc set link=9 where id=3")
	blocked(ctl("1", `"review"`) + "update q2c_doc set review=1 where id=1")
	exec(ctl("1", `"link"`) + "update q2c_doc set link=9 where id=1")
	var ok bool
	if err = tx.QueryRow(ctx, `select link=9 and version=6 and review=2 from q2c_doc where id=1`).Scan(&ok); err != nil || !ok {
		t.Fatalf("controlled write-back result: %v %v", ok, err)
	}
	exec("select set_config('xhsky_state.controlled','',true)")
	blocked("update q2c_doc set link=10 where id=1")
	exec("update q2c_doc set link=10 where id=4")
}
