package app

import (
	"context"
	"net/url"
	"testing"
)

func TestTreeListAndBoundaries(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := c.db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, `delete from b_groupperm where sys_directory_id=971020;
   update sys_table set filter=null,istree='Y',parent_column_id=971003,summary_column_id=971004 where id=971000;
   update sys_column set mask='1111111111',props=null where id=971003;
   delete from q4_test_tree_node where name='BB-LIMIT'`)
	})
	var m Model
	c.json("GET", "/meta/q4_test_tree_node", nil, 200, &m)
	if m.Tree == nil || m.Tree.Parent != "parent_id" || m.Tree.Summary != "issummary" {
		t.Fatalf("tree config: %+v", m.Tree)
	}
	var data struct {
		Rows  []map[string]any `json:"rows"`
		Total int              `json:"total"`
		Start int              `json:"start"`
		Tree  bool             `json:"tree"`
	}
	c.json("GET", "/data/q4_test_tree_node?page_size=2", nil, 200, &data)
	if len(data.Rows) != 2 || data.Total != 8 {
		t.Fatalf("ordinary paging: %+v", data)
	}
	c.json("GET", "/data/q4_test_tree_node?tree=1&page_size=2&start=4", nil, 200, &data)
	if len(data.Rows) != 8 || data.Total != 8 || data.Start != 0 || !data.Tree {
		t.Fatalf("complete tree: %+v", data)
	}
	for _, row := range data.Rows {
		if _, ok := row["issummary"]; !ok {
			t.Fatal("summary field missing")
		}
	}
	c.json("GET", "/data/sys_table?tree=1", nil, 422, nil)
	c.json("GET", "/data/q4_test_tree_node?tree=sql", nil, 400, nil)
	c.json("GET", "/data/q4_test_tree_node?tree=0&page_size=2", nil, 200, &data)
	// Metadata changes use normal authorized CRUD and roll back on invalid topology.
	for _, patch := range []map[string]any{
		{"parent_column_id": nil}, {"summary_column_id": nil},
		{"parent_column_id": 971004}, {"summary_column_id": 971002},
	} {
		c.json("PATCH", "/data/sys_table/971000", patch, 422, nil)
	}
	c.json("PATCH", "/data/sys_table/971000", map[string]any{"istree": "N"}, 200, nil)
	m = Model{}
	c.json("GET", "/meta/q4_test_tree_node", nil, 200, &m)
	if m.Tree != nil {
		t.Fatal("disabled tree still exposed")
	}
	c.json("PATCH", "/data/sys_table/971000", map[string]any{"istree": "Y"}, 200, nil)
	// The same result restriction applies to list filters, logical FILTER and directory scopes.
	onlyShanghai := `{"kind":"predicate","field":"id","op":"eq","values":[971102]}`
	exec("update sys_table set filter=$1 where id=971000", onlyShanghai)
	c.json("GET", "/data/q4_test_tree_node?tree=1", nil, 200, &data)
	if len(data.Rows) != 1 || number(data.Rows[0]["id"]) != 971102 {
		t.Fatalf("logical filter: %+v", data)
	}
	exec("update sys_table set filter=null where id=971000")
	exec(`insert into b_groupperm(group_id,sys_directory_id,permission,sqlfilter,fkfilters)
 values(1,971020,1,$1,'[]')`, onlyShanghai)
	c.json("GET", "/data/q4_test_tree_node?tree=1", nil, 200, &data)
	if len(data.Rows) != 1 || number(data.Rows[0]["id"]) != 971102 {
		t.Fatalf("directory scope: %+v", data)
	}
	c.json("GET", "/data/q4_test_tree_node?tree=1&filter="+url.QueryEscape(`{"id":971100}`), nil, 200, &data)
	if len(data.Rows) != 0 {
		t.Fatalf("filter escaped scope: %+v", data)
	}
	c.json("GET", "/data/q4_test_tree_node/971100", nil, 404, nil)
	exec("update b_groupperm set permission=0 where sys_directory_id=971020")
	c.json("GET", "/data/q4_test_tree_node?tree=1", nil, 403, nil)
	exec("delete from b_groupperm where sys_directory_id=971020")
	// No structure field side channel: omit tree metadata and reject a forced tree request.
	for _, change := range []string{"mask='0000001000'", `mask='1111111111',props='{"sgrade":999}'`} {
		exec("update sys_column set " + change + " where id=971003")
		m = Model{}
		c.json("GET", "/meta/q4_test_tree_node", nil, 200, &m)
		if m.Tree != nil {
			t.Fatal("unreadable structure exposed")
		}
		c.json("GET", "/data/q4_test_tree_node?tree=1", nil, 422, nil)
		c.json("GET", "/data/q4_test_tree_node", nil, 200, &data)
		for _, row := range data.Rows {
			if _, ok := row["parent_id"]; ok {
				t.Fatal("parent field leaked")
			}
		}
	}
	exec("update sys_column set mask='1111111111',props=null where id=971003")
	exec(`insert into q4_test_tree_node(name) select 'BB-LIMIT' from generate_series(1,4993)`)
	c.json("GET", "/data/q4_test_tree_node?tree=1", nil, 422, nil)
	c.json("GET", "/data/q4_test_tree_node?tree=1&filter="+url.QueryEscape(`{"id":971102}`), nil, 200, &data)
	if len(data.Rows) != 1 {
		t.Fatal("narrowing should recover a complete tree result")
	}
}
