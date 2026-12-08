package listops

import "testing"

func TestMultiCopyDraftRules(t *testing.T) {
	p := Plan{Kind: "copy", Query: Query{IDs: []string{"8", "9"}}, Strategy: "per-row",
		Fields:     []FieldSpec{{Key: "orderno", Type: "number", Create: true}, {Key: "name", Create: true}},
		CopyUnique: []string{"name"}, Rows: []PlanRow{{Index: 1, Action: "create"}, {Index: 2, Action: "create"}}}
	draft := map[string]any{"orderno": "40", "name": "old"}
	prepareMultiCopyDraft(draft, p)
	if CellText(draft["orderno"]) != "41" || draft["name"] != nil {
		t.Fatal(draft)
	}
	draft = map[string]any{"orderno": "40.5"}
	prepareMultiCopyDraft(draft, p)
	if CellText(draft["orderno"]) != "41.5" {
		t.Fatal(draft)
	}
	draft = map[string]any{}
	prepareMultiCopyDraft(draft, p)
	if CellText(draft["orderno"]) != "1" {
		t.Fatal(draft)
	}
	m, err := mutations(p, ExecuteRequest{DetailRows: []int{2}})
	if err != nil || m[0].IncludeDetails || !m[1].IncludeDetails {
		t.Fatal(m, err)
	}
	if _, err = mutations(p, ExecuteRequest{DetailRows: []int{3}}); err == nil {
		t.Fatal("accepted an unknown draft index")
	}
}
