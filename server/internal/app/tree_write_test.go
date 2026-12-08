package app

import (
	"context"
	"fmt"
	"sync"
	"testing"
)

func TestTreeWritesAndConcurrentMoves(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	// All IDs use the normal backing sequence; cleanup is child-before-parent.
	parent := c.create("q4_test_tree_east", map[string]any{"name": "BB3-parent"})
	child := c.create("q4_test_tree_east", map[string]any{"name": "BB3-child", "parent_id": parent})
	flag := func(id string) string {
		t.Helper()
		var v string
		if e := c.db.QueryRow(ctx, "select issummary from q4_test_tree_node where id=$1", id).Scan(&v); e != nil {
			t.Fatal(e)
		}
		return v
	}
	if flag(parent) != "Y" {
		t.Fatal("parent was not promoted")
	}
	c.json("PATCH", "/data/q4_test_tree_east/"+parent, map[string]any{"name": "BB3-summary-editable"}, 200, nil)
	c.json("PATCH", "/data/q4_test_tree_east/"+parent, map[string]any{"issummary": "N"}, 422, nil)
	c.json("DELETE", "/data/q4_test_tree_east/"+parent, nil, 409, nil)
	c.json("PATCH", "/data/q4_test_tree_east/"+parent, map[string]any{"parent_id": child}, 422, nil)
	c.json("PATCH", "/data/q4_test_tree_east/"+child, map[string]any{"parent_id": child}, 422, nil)
	c.json("PATCH", "/data/q4_test_tree_east/"+child, map[string]any{"parent_id": 971105}, 422, nil)
	other := c.create("q4_test_tree_east", map[string]any{"name": "BB3-other"})
	// Callback failure must also roll back the promoted parent.
	c.json("POST", "/data/q4_test_tree_east", map[string]any{"name": "拒绝保存", "parent_id": other}, 422, nil)
	if flag(other) != "N" {
		t.Fatal("failed callback promoted parent")
	}
	c.json("PATCH", "/data/q4_test_tree_east/"+child, map[string]any{"parent_id": other}, 200, nil)
	if flag(other) != "Y" || flag(parent) != "Y" {
		t.Fatal("move must promote new parent and retain old summary")
	}
	c.json("DELETE", "/data/q4_test_tree_east/"+child, nil, 200, nil)
	c.json("PATCH", "/data/q4_test_tree_east/"+other, map[string]any{"issummary": "N"}, 200, nil)
	if flag(other) != "N" {
		t.Fatal("empty summary can become detail")
	}
	// Shared physical lock: simultaneous opposing moves via physical/logical names cannot form a cycle.
	left := c.create("q4_test_tree_node", map[string]any{"name": "BB3-left"})
	right := c.create("q4_test_tree_node", map[string]any{"name": "BB3-right"})
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, "update q4_test_tree_node set parent_id=null where id in($1,$2)", left, right)
	})
	var wg sync.WaitGroup
	ready := make(chan struct{})
	codes := make(chan int, 2)
	for i, table := range []string{"q4_test_tree_node", "q4_test_tree_east"} {
		id, pid := left, right
		if i == 1 {
			id, pid = right, left
		}
		wg.Add(1)
		go func(table, id, pid string) {
			defer wg.Done()
			<-ready
			codes <- c.send("PATCH", "/data/"+table+"/"+id, map[string]any{"parent_id": pid}).Code
		}(table, id, pid)
	}
	close(ready)
	wg.Wait()
	close(codes)
	successes, rejected := 0, 0
	for code := range codes {
		switch code {
		case 200:
			successes++
		case 422:
			rejected++
		default:
			t.Fatalf("unexpected concurrent move status %d", code)
		}
	}
	if successes != 1 || rejected != 1 {
		t.Fatalf("moves: %d successful, %d rejected", successes, rejected)
	}
	var cyclic bool
	if e := c.db.QueryRow(ctx, `select exists(select 1 from q4_test_tree_node a join q4_test_tree_node b on b.id=a.parent_id
 where a.id=$1 and b.parent_id=a.id)`, left).Scan(&cyclic); e != nil || cyclic {
		t.Fatalf("cycle %t %v", cyclic, e)
	}
}

func TestTreeParentPromotionRequiresPermission(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	parent := c.create("q4_test_tree_node", map[string]any{"name": "BB3-protected-parent"})
	child := c.create("q4_test_tree_node", map[string]any{"name": "BB3-authorized-child"})
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := c.db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, `delete from b_groupperm where sys_directory_id=971020;
 delete from xhsky_group_user where group_id=971050;delete from xhsky_group where id=971050;`)
	})
	exec("insert into xhsky_group(id,name) values(971050,'BB3 read all')")
	exec("insert into xhsky_group_user(user_id,group_id) values(1,971050)")
	scope := fmt.Sprintf(`{"kind":"predicate","field":"id","op":"eq","values":[%s]}`, child)
	exec(`insert into b_groupperm(group_id,sys_directory_id,permission,sqlfilter,fkfilters)
 values(1,971020,3,$1,'[]'),(971050,971020,1,'{"kind":"true"}','[]')`, scope)
	c.json("PATCH", "/data/q4_test_tree_node/"+child, map[string]any{"parent_id": parent}, 403, nil)
	var flag string
	var pid *int64
	c.db.QueryRow(ctx, "select issummary from q4_test_tree_node where id=$1", parent).Scan(&flag)
	c.db.QueryRow(ctx, "select parent_id from q4_test_tree_node where id=$1", child).Scan(&pid)
	if flag != "N" || pid != nil {
		t.Fatal("unauthorized parent promotion committed")
	}
}
