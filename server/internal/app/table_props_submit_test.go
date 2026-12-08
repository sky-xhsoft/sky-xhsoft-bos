package app

import (
	"context"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

// PROPS before_submit / check_submit（提交前）与 SQL 过滤条件里的用户环境变量。
func TestSubmitPropsAndFilterVariables(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	var originalProps, originalFilter *string
	if err := c.db.QueryRow(ctx, "select props,filter from sys_table where name='SYS_PARAM'").Scan(&originalProps, &originalFilter); err != nil {
		t.Fatal(err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := c.db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`create or replace function public.r6_before(p_id bigint) returns void language sql as $f$
 update sys_param set description='提交前已执行' where id=p_id $f$`)
	exec(`create or replace function public.r6_check(p_id bigint, p_msg text) returns table(code int, message text)
 language sql as $f$ select case when (select name from sys_param where id=p_id) like 'R6拒绝%' then 1 else 0 end,
 'R6 检查不通过' $f$`)
	exec(`create or replace function public.sys_paramsubmit(p_id bigint) returns table(code int, message text)
 language plpgsql as $f$ begin update sys_param set status=2 where id=p_id; return query select 0, '已提交'; end $f$`)
	t.Cleanup(func() {
		exec("update sys_table set props=$1,filter=$2 where name='SYS_PARAM'", originalProps, originalFilter)
		_, _ = c.db.Exec(ctx, "delete from sys_param where name like 'R6%'")
		_, _ = c.db.Exec(ctx, "delete from sys_user_attr where name='$R6_LOGIN$'")
		for _, f := range []string{"r6_before(bigint)", "r6_check(bigint,text)", "sys_paramsubmit(bigint)"} {
			_, _ = c.db.Exec(ctx, "drop function if exists public."+f)
		}
	})
	exec(`update sys_table set props='{"before_submit":"r6_before","check_submit":"r6_check"}' where name='SYS_PARAM'`)
	insert := func(name string) int64 {
		var id int64
		if err := c.db.QueryRow(ctx, `insert into sys_param(name,description,valuetype,parmtype,value,status,isactive)
 values($1,'R6','S','R6','x',1,'Y') returning id`, name).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	ok, refused := insert("R6通过"), insert("R6拒绝")
	publishFixtureChanges(t, c)
	m, err := c.app.model(ctx, "sys_param")
	if err != nil {
		t.Fatal(err)
	}
	tx, _ := c.db.Begin(ctx)
	defer tx.Rollback(ctx)
	req := httptest.NewRequest("POST", "/", nil).WithContext(context.WithValue(ctx, userKey, identity{ID: 1, Name: "admin"}))
	if _, err = c.app.submitRecord(req, tx, m, refused); err == nil || !strings.Contains(err.Error(), "R6 检查不通过") {
		t.Fatal("check_submit did not stop the submit", err)
	}
	if _, err = c.app.submitRecord(req, tx, m, ok); err != nil {
		t.Fatal(err)
	}
	var desc string
	var status int
	_ = tx.QueryRow(ctx, "select description,status from sys_param where id=$1", ok).Scan(&desc, &status)
	if desc != "提交前已执行" || status != 2 {
		t.Fatal("before_submit / submit not run", desc, status)
	}
	_ = tx.Rollback(ctx)

	// A table FILTER using a 用户环境变量 ($R6_LOGIN$ → SYS_USERS.NAME, "admin").
	exec("insert into sys_user_attr(name,value,description,isactive) values('$R6_LOGIN$','SYS_USERS.NAME','R6','Y')")
	exec(`update sys_table set props=null, filter='SYS_PARAM.NAME like ''R6%'' or SYS_PARAM.NAME=''$R6_LOGIN$''' where name='SYS_PARAM'`)
	admin := insert("admin")
	t.Cleanup(func() { _, _ = c.db.Exec(ctx, "delete from sys_param where id=$1", admin) })
	var list struct {
		Rows []map[string]any `json:"rows"`
	}
	c.json("GET", "/data/sys_param?page_size=50", nil, 200, &list)
	if len(list.Rows) != 3 {
		t.Fatal(fmt.Sprintf("filter with variable: %d rows", len(list.Rows)), list.Rows)
	}
}
