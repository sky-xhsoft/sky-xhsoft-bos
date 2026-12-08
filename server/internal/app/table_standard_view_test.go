package app

import "testing"

// 第3项: a table without a stored standard view gets the original meta default — the
// indexed columns (SYS_COLUMN.ISINDEXED, restored from the original in 0807) as conditions.
func TestGeneratedStandardView(t *testing.T) {
	c := newAPITest(t)
	var m Model
	c.json("GET", "/meta/sys_table", nil, 200, &m)
	var standard *Layout
	for i := range m.Layouts {
		if m.Layouts[i].ID == 0 {
			standard = &m.Layouts[i]
		}
	}
	if standard == nil {
		t.Fatal("no generated standard view")
	}
	keys := map[string]bool{}
	for _, s := range standard.Conditions {
		keys[s.Key] = true
	}
	for _, key := range []string{"name", "description", "realtable_id", "sys_tablecategory_id"} {
		if !keys[key] {
			t.Fatalf("indexed column %s not a condition: %+v", key, standard.Conditions)
		}
	}
	if keys["comments"] {
		t.Fatal("non-indexed column became a condition")
	}
	if len(standard.Orders) != 1 || standard.Orders[0].C != "SYS_TABLE.ORDERNO" || !standard.Orders[0].T {
		t.Fatalf("standard order %+v", standard.Orders)
	}
	// The stored views stay first, so the default view does not change.
	if m.Layouts[0].ID == 0 {
		t.Fatal("generated view placed before the stored ones")
	}
}

func TestStandardViewIncludesChildOnlyColumns(t *testing.T) {
	m := &Model{Name: "example", Fields: []Field{
		{Key: "plain", Original: "PLAIN", Physical: true, Mask: "1111101111"},
		{Key: "child", Original: "CHILD", Physical: true, Mask: "1111011111"},
		{Key: "hidden", Original: "HIDDEN", Physical: true, Mask: "1111001111"},
	}}
	appendStandardView(m)
	if len(m.Layouts) != 1 || len(m.Layouts[0].Selections) != 2 || m.Layouts[0].Selections[1].Key != "child" {
		t.Fatalf("standard view candidates: %+v", m.Layouts)
	}
}
