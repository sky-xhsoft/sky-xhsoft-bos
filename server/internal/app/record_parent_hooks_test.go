package app

import (
	"context"
	"fmt"
	"testing"
)

// 父表 PARENT_TABLE_ID：明细增删改后调用父表 AM（ObjectCreate / ObjectModify / ObjectDelete）。
func TestParentTableAMAfterDetailChanges(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := c.db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`create or replace function public.r6_group_am(p_id bigint) returns void language sql as $f$
 update sys_limitvalue_group set comments='值数量:'||(select count(*) from sys_limitvalue where sys_limitvalue_group_id=p_id)
 where id=p_id $f$`)
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, "update sys_table set parent_table_id=null where name='SYS_LIMITVALUE'")
		_, _ = c.db.Exec(ctx, "update sys_table set has_trig_am='N',trig_am=null where name='SYS_LIMITVALUE_GROUP'")
		_, _ = c.db.Exec(ctx, "delete from sys_limitvalue where sys_limitvalue_group_id in (select id from sys_limitvalue_group where name like 'R6父表%')")
		_, _ = c.db.Exec(ctx, "delete from sys_limitvalue_group where name like 'R6父表%'")
		_, _ = c.db.Exec(ctx, "drop function if exists public.r6_group_am(bigint)")
	})
	exec("update sys_table set has_trig_am='Y',trig_am='R6_GROUP_AM' where name='SYS_LIMITVALUE_GROUP'")
	exec("update sys_table set parent_table_id=(select id from sys_table where name='SYS_LIMITVALUE_GROUP') where name='SYS_LIMITVALUE'")
	var group struct {
		ID int64 `json:"id"`
	}
	c.json("POST", "/data/sys_limitvalue_group", map[string]any{"name": fmt.Sprintf("R6父表%s", c.cookie.Value[:6])}, 201, &group)
	comments := func() string {
		var v *string
		_ = c.db.QueryRow(ctx, "select comments from sys_limitvalue_group where id=$1", group.ID).Scan(&v)
		if v == nil {
			return ""
		}
		return *v
	}
	var value struct {
		ID int64 `json:"id"`
	}
	c.json("POST", "/data/sys_limitvalue", map[string]any{"sys_limitvalue_group_id": group.ID, "value": "A",
		"description": "甲", "orderno": 10}, 201, &value)
	if got := comments(); got != "值数量:1" {
		t.Fatalf("create: %q", got)
	}
	c.json("POST", "/data/sys_limitvalue", map[string]any{"sys_limitvalue_group_id": group.ID, "value": "B",
		"description": "乙", "orderno": 20}, 201, nil)
	if got := comments(); got != "值数量:2" {
		t.Fatalf("second create: %q", got)
	}
	c.json("DELETE", fmt.Sprintf("/data/sys_limitvalue/%d", value.ID), nil, 200, nil)
	if got := comments(); got != "值数量:1" {
		t.Fatalf("delete: %q", got)
	}
}
