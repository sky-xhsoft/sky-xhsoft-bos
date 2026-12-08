package app

import (
	"context"
	"fmt"
	"testing"
)

// R4 C4: deleting a referenced record follows the referencing column's ONDELETE:
// SETNULL clears it, CASCADE (CASCASE in the original data) deletes the rows, otherwise 409.
func TestOnDeleteAction(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	const column = "sys_table_id=10011 and dbname='SYS_SUBSYSTEM_ID'"
	var original string
	if err := c.db.QueryRow(ctx, "select coalesce(ondelete,'') from sys_column where "+column).Scan(&original); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, "update sys_column set ondelete=nullif($1,'') where "+column, original)
		_, _ = c.db.Exec(ctx, "delete from sys_tablecategory where name like 'R4删除%'")
		_, _ = c.db.Exec(ctx, "delete from sys_subsystem where name like 'R4删除%'")
	})
	pair := func(suffix string) (int64, int64) {
		t.Helper()
		var subsystem, category map[string]any
		c.json("POST", "/data/sys_subsystem", map[string]any{"name": "R4删除" + suffix, "orderno": 990}, 201, &subsystem)
		c.json("POST", "/data/sys_tablecategory", map[string]any{"name": "R4删除" + suffix, "orderno": 990,
			"sys_subsystem_id": subsystem["id"]}, 201, &category)
		return int64(number(subsystem["id"])), int64(number(category["id"]))
	}
	setRule := func(rule string) {
		t.Helper()
		if _, err := c.db.Exec(ctx, "update sys_column set ondelete=$1 where "+column, rule); err != nil {
			t.Fatal(err)
		}
	}
	setRule("SETNULL")
	s, cat := pair("置空")
	c.json("DELETE", fmt.Sprintf("/data/sys_subsystem/%d", s), nil, 200, nil)
	var ref *int64
	if err := c.db.QueryRow(ctx, "select sys_subsystem_id from sys_tablecategory where id=$1", cat).Scan(&ref); err != nil || ref != nil {
		t.Fatalf("SETNULL kept the reference %v %v", ref, err)
	}
	setRule("CASCASE")
	s, cat = pair("级联")
	c.json("DELETE", fmt.Sprintf("/data/sys_subsystem/%d", s), nil, 200, nil)
	var left int
	_ = c.db.QueryRow(ctx, "select count(*) from sys_tablecategory where id=$1", cat).Scan(&left)
	if left != 0 {
		t.Fatal("CASCADE kept the referencing row")
	}
	setRule("NOACTION")
	s, _ = pair("阻止")
	c.json("DELETE", fmt.Sprintf("/data/sys_subsystem/%d", s), nil, 409, nil)
}
