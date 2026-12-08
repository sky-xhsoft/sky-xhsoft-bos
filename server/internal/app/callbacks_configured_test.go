package app

import (
	"context"
	"testing"
)

// R4 T6: an SYS_TABLE AC program that is not a ported routine runs the database function of
// that name (record id), its error rolls the save back, and enabling an unknown name fails.
func TestConfiguredTableCallback(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := c.db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`create or replace function public.r4_t6_dw_ac(p_id bigint) returns void language plpgsql as $f$
 begin
   if (select name from sys_dw_tools where id = p_id) = 'R4拒绝' then
     raise exception 'R4 AC 程序拒绝：%', p_id;
   end if;
   update sys_dw_tools set sys_dw_img = 'R4 AC 已执行' where id = p_id;
 end $f$`)
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, "update sys_table set has_trig_ac='N', trig_ac=null where name='SYS_DW_TOOLS'")
		_, _ = c.db.Exec(ctx, "delete from sys_dw_tools where name like 'R4%'")
		_, _ = c.db.Exec(ctx, "drop function if exists public.r4_t6_dw_ac(bigint)")
	})
	// An unknown program cannot be enabled.
	if _, err := c.db.Exec(ctx, "update sys_table set has_trig_ac='Y', trig_ac='R4_NO_SUCH' where name='SYS_DW_TOOLS'"); err == nil {
		t.Fatal("unknown AC program enabled")
	}
	exec("update sys_table set has_trig_ac='Y', trig_ac='R4_T6_DW_AC' where name='SYS_DW_TOOLS'")

	var ok map[string]any
	c.json("POST", "/data/sys_dw_tools", map[string]any{"name": "R4通过", "sys_dw_link": "https://example.com/r4"}, 201, &ok)
	var description string
	if err := c.db.QueryRow(ctx, "select coalesce(sys_dw_img,'') from sys_dw_tools where id=$1", ok["id"]).Scan(&description); err != nil {
		t.Fatal(err)
	}
	if description != "R4 AC 已执行" {
		t.Fatalf("AC program not run: %q", description)
	}
	var refused map[string]any
	c.json("POST", "/data/sys_dw_tools", map[string]any{"name": "R4拒绝", "sys_dw_link": "https://example.com/r4"}, 422, &refused)
	var left int
	_ = c.db.QueryRow(ctx, "select count(*) from sys_dw_tools where name='R4拒绝'").Scan(&left)
	if left != 0 {
		t.Fatal("refused AC kept the row")
	}
}
