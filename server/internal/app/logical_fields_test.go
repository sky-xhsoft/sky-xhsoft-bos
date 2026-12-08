package app

import (
	"context"
	"testing"
	"xh-sky/server/internal/security"
)

func TestLogicalFieldScenesIntersect(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	t.Cleanup(func() { _, _ = c.db.Exec(ctx, "update sys_column set mask='1111111111' where id in(971002,971202)") })
	// Each model independently has a read scene, but there is no shared read scene.
	if _, err := c.db.Exec(ctx, `update sys_column set mask=case id when 971002 then '0000100000' else '0000001000' end
 where id in(971002,971202)`); err != nil {
		t.Fatal(err)
	}
	publishMetadata(t, c)
	fields, err := (security.Service{DB: c.db}).Fields(ctx, security.Subject{UserID: 1, Grade: 999}, "q4_test_tree_east")
	if err != nil {
		t.Fatal(err)
	}
	if fields["name"].Visible || fields["name"].Mask != "0000000000" {
		t.Fatal("disjoint scene grants exposed a reference-chain field", fields["name"])
	}
	var row map[string]any
	c.json("GET", "/data/q4_test_tree_east/971102", nil, 200, &row)
	if _, exists := row["name"]; exists {
		t.Fatal("real-only list scene leaked into logical object", row)
	}
	var refs []map[string]any
	c.json("GET", "/references/971200?id=971102", nil, 200, &refs)
	if len(refs) != 1 || refs[0]["label"] == "上海" || refs[0]["ak"] == "上海" {
		t.Fatal("reference label leaked", refs)
	}
}
