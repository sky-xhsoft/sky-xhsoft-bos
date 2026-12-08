package app

import (
	"context"
	"errors"
	"fmt"
	"net/http/httptest"
	"testing"
)

// R4 T7: generic submit (ListSubmit / submitObject). The HTTP entry refuses tables without
// S; the core checks status 1 / active, runs PROC_SUBMIT or <TABLE>SUBMIT as a database
// function, and refuses on code ≠ 0. SYS_PARAM (which has STATUS) stands in for a table.
func TestGenericSubmit(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := c.db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`create or replace function public.sys_paramsubmit(p_id bigint) returns table(code int, message text)
 language plpgsql as $f$
 begin
   if (select name from sys_param where id = p_id) like 'R4拒绝%' then
     return query select 1, 'R4 提交程序拒绝';
     return;
   end if;
   update sys_param set status = 2 where id = p_id;
   return query select 0, 'R4 已提交 ' || p_id;
 end $f$`)
	exec(`create or replace function public.r4_param_submit(p_id bigint) returns void language sql as $f$
 update sys_param set status = 2 where id = p_id $f$`)
	insert := func(name string) int64 {
		var id int64
		if err := c.db.QueryRow(ctx, `insert into sys_param(name,description,valuetype,parmtype,value,status,isactive)
 values($1,'R4','S','R4','x',1,'Y') returning id`, name).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	ok, refused, void := insert("R4提交"), insert("R4拒绝"), insert("R4过程")
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, "update sys_table set proc_submit=null where name='SYS_PARAM'")
		_, _ = c.db.Exec(ctx, "delete from sys_param where name like 'R4%'")
		_, _ = c.db.Exec(ctx, "drop function if exists public.sys_paramsubmit(bigint)")
		_, _ = c.db.Exec(ctx, "drop function if exists public.r4_param_submit(bigint)")
	})
	// The HTTP entry: SYS_PARAM has no S, special tables keep their own entry.
	c.json("POST", fmt.Sprintf("/data/sys_param/%d/submit", ok), nil, 403, nil)
	c.json("POST", "/data/sys_notice2/1/submit", nil, 422, nil)

	r := httptest.NewRequest("POST", "/", nil)
	r = r.WithContext(context.WithValue(ctx, userKey, identity{ID: 1, Name: "admin"}))
	m, err := c.app.model(ctx, "sys_param")
	if err != nil {
		t.Fatal(err)
	}
	submit := func(id int64) (string, int) {
		t.Helper()
		tx, err := c.db.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		message, err := c.app.submitRecord(r, tx, m, id)
		if err != nil {
			_ = tx.Rollback(ctx)
			var ae *apiError
			if errors.As(err, &ae) {
				return ae.message, ae.status
			}
			t.Fatal(err)
		}
		if err = tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		return message, 200
	}
	if msg, code := submit(ok); code != 200 || msg != fmt.Sprintf("R4 已提交 %d", ok) {
		t.Fatalf("submit %d %q", code, msg)
	}
	if _, code := submit(ok); code != 409 {
		t.Fatal("submitted twice", code)
	}
	if msg, code := submit(refused); code != 422 || msg != "R4 提交程序拒绝" {
		t.Fatalf("refusal %d %q", code, msg)
	}
	var status int
	_ = c.db.QueryRow(ctx, "select status from sys_param where id=$1", refused).Scan(&status)
	if status != 1 {
		t.Fatal("refused submit changed status")
	}
	// PROC_SUBMIT names another program; a missing one is reported; a void one succeeds.
	exec("update sys_table set proc_submit='R4_NO_SUCH' where name='SYS_PARAM'")
	publishFixtureChanges(t, c)
	if _, code := submit(void); code != 422 {
		t.Fatal("missing program accepted", code)
	}
	exec("update sys_table set proc_submit='R4_PARAM_SUBMIT' where name='SYS_PARAM'")
	publishFixtureChanges(t, c)
	if msg, code := submit(void); code != 200 || msg != "提交成功" {
		t.Fatalf("void program %d %q", code, msg)
	}
	exec("update sys_param set isactive='N', status=1 where id=$1", void)
	if _, code := submit(void); code != 409 {
		t.Fatal("inactive record submitted", code)
	}
}
