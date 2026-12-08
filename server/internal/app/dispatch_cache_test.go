package app

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"xh-sky/server/internal/rediscache"
)

// 分发数据 → Redis 数据缓存：保存写入、分发依据字段分组、改值换组、删除移除。
func TestDispatchCache(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	client, err := rediscache.Dial(ctx, rediscache.Addr())
	if err != nil {
		t.Skip("Redis not available:", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := c.db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`update sys_table set isdispatchable='Y', disp_column_id=(select c.id from sys_column c join sys_table t on t.id=c.sys_table_id
 where t.name='SYS_LIMITVALUE' and c.dbname='SYS_LIMITVALUE_GROUP_ID') where name='SYS_LIMITVALUE'`)
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, "update sys_table set isdispatchable='N', disp_column_id=null where name='SYS_LIMITVALUE'")
		_, _ = c.db.Exec(ctx, "delete from xhsky_legacy.dispatch_outbox where table_name='sys_limitvalue'")
		_, _ = c.db.Exec(ctx, "delete from sys_limitvalue where value like 'R6D%'")
		_, _ = c.db.Exec(ctx, "delete from sys_limitvalue_group where name like 'R6分发%'")
	})
	var database string
	_ = c.db.QueryRow(ctx, "select current_database()").Scan(&database)
	prefix := "xhsky:dispatch:" + database + ":"
	t.Cleanup(func() {
		if r, err := client.Do("KEYS", prefix+"sys_limitvalue:*"); err == nil {
			for _, k := range r.([]any) {
				_, _ = client.Do("DEL", fmt.Sprint(k))
			}
		}
	})
	group := func(name string) int64 {
		var g struct {
			ID int64 `json:"id"`
		}
		c.json("POST", "/data/sys_limitvalue_group", map[string]any{"name": name}, 201, &g)
		return g.ID
	}
	g1, g2 := group("R6分发甲"+c.csrf[:4]), group("R6分发乙"+c.csrf[:4])
	var v struct {
		ID int64 `json:"id"`
	}
	c.json("POST", "/data/sys_limitvalue", map[string]any{"sys_limitvalue_group_id": g1, "value": "R6D1", "description": "分发", "orderno": 1}, 201, &v)
	drain := func() {
		t.Helper()
		if err := c.app.drainDispatch(ctx, client, prefix); err != nil {
			t.Fatal(err)
		}
	}
	drain()
	key := fmt.Sprintf("%ssys_limitvalue:%d", prefix, v.ID)
	member := func(g int64) bool {
		r, err := client.Do("SISMEMBER", fmt.Sprintf("%ssys_limitvalue:by:%d", prefix, g), fmt.Sprint(v.ID))
		return err == nil && r == int64(1)
	}
	if r, err := client.Do("GET", key); err != nil || !strings.Contains(fmt.Sprint(r), `"R6D1"`) || !member(g1) {
		t.Fatalf("saved record not cached: %v %v", r, err)
	}
	c.json("PATCH", fmt.Sprintf("/data/sys_limitvalue/%d", v.ID), map[string]any{"sys_limitvalue_group_id": g2}, 200, nil)
	drain()
	if member(g1) || !member(g2) {
		t.Fatal("dispatch value change did not move the record")
	}
	c.json("DELETE", fmt.Sprintf("/data/sys_limitvalue/%d", v.ID), nil, 200, nil)
	drain()
	if r, _ := client.Do("EXISTS", key); r != int64(0) || member(g2) {
		t.Fatal("deleted record still cached")
	}
}
