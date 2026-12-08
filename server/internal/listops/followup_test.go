package listops

import (
	"context"
	"encoding/json"
	"testing"
)

func TestResultPreviewExactValues(t *testing.T) {
	number := FieldSpec{Key: "qty", Type: "number", Read: true}
	for _, tc := range []struct {
		old, next any
		unchanged bool
	}{
		{json.Number("12.00"), "12", true},
		{json.Number("9007199254740992"), "9007199254740993", false},
		{nil, "", false},
	} {
		if Unchanged(map[string]any{"qty": tc.old}, map[string]any{"qty": tc.next}, []FieldSpec{number}) != tc.unchanged {
			t.Errorf("unexpected comparison %v → %v", tc.old, tc.next)
		}
	}
	n := json.Number("9007199254740993")
	cell := previewValue(number, n, nil, false)
	if cell.Kind != KindText || cell.Text != n.String() {
		t.Fatal("preview lost decimal precision", cell)
	}
	value := "一,二\n三"
	data, err := previewCSV([]string{"原值", "新值"}, [][]ExportCell{{{Text: value}, cell}})
	if err != nil {
		t.Fatal(err)
	}
	sheet, err := ParseFile("preview.csv", data, ',')
	if err != nil || len(sheet.Rows) != 2 || sheet.Rows[1][0] != value || sheet.Rows[1][1] != n.String() {
		t.Fatal(sheet, err)
	}
}

func TestPreviewChecksUseOnlyFrozenReferencesInFile(t *testing.T) {
	fields := []FieldSpec{{Key: "shown", Reference: 7}, {Key: "other", Reference: 7}, {Key: "hidden", Reference: 9}}
	set := map[string]any{"ids": []any{"12", "13"}, "labels": []any{"unverified label"}, "excluded_ids": []any{"14"}}
	p := Plan{Rows: []PlanRow{{Record: Record{ID: "1"}, Draft: map[string]any{"shown": set, "other": "13", "hidden": "99"}}},
		Assignments: map[string]Assignment{"shown": {}, "other": {}, "hidden": {}}}
	checks, err := frozenPreviewChecks(p, Schema{Fields: fields}, []string{"shown", "other"})
	if err != nil || len(checks.References) != 1 || len(checks.References[7]) != 3 {
		t.Fatal(checks, err)
	}
	_, text, err := previewReferenceSet(set)
	if err != nil || text != "包含 [12、13]，排除 [14]" {
		t.Fatal(text, err)
	}
	if _, _, err = previewReferenceSet(map[string]any{"rules": []any{map[string]any{"filter": "unfrozen"}}}); err == nil {
		t.Fatal("accepted an unfrozen reference filter")
	}
}

type previewLabelKernel struct {
	Kernel
	labels map[int64]string
}

func (k previewLabelKernel) PreviewReferenceLabels(context.Context, string, bool, int64, []int64) (map[int64]string, error) {
	return k.labels, nil
}

func TestPreviewRechecksFrozenTargetAfterSourceRelinks(t *testing.T) {
	field := FieldSpec{Key: "ref", Reference: 7}
	p := Plan{Rows: []PlanRow{{Record: Record{ID: "1", Values: map[string]any{"ref": "11", "ref__label": "Old label"}}, Draft: map[string]any{"ref": "12"}}}}
	checks, err := frozenPreviewChecks(p, Schema{Fields: []FieldSpec{field}}, []string{"ref"})
	if err != nil {
		t.Fatal(err)
	}
	labels := map[int64]string{11: "Old label", 12: "Proposed", 13: "Current"}
	e := &Engine{Kernel: previewLabelKernel{labels: labels}}
	live := []Record{{ID: "1", Values: map[string]any{"ref": "13", "ref__label": "Current"}}}
	check := func() error { return checks.check(context.Background(), e, "test", false, live) }
	if err = check(); err != nil {
		t.Fatal("still readable frozen targets", err)
	}
	delete(labels, 11)
	if check() == nil {
		t.Fatal("relinked source concealed revocation of its frozen target")
	}
	labels[11] = "public fallback"
	if check() == nil {
		t.Fatal("frozen display label no longer visible")
	}
	labels[11] = "Old label"
	delete(labels, 12)
	if check() == nil {
		t.Fatal("revoked proposed target")
	}
}

func TestReadPlanProjectionUsesCurrentLabelsAndLinkedSource(t *testing.T) {
	fields := []FieldSpec{{Key: "ref", Reference: 7, Read: true}, {Key: "city", Linked: true, Read: true}}
	for _, path := range []string{"", "previous-path", "current-path"} {
		row := PlanRow{Record: Record{Values: map[string]any{"ref": "1", "ref_ak": "old key", "ref_label": "old", "ref__label": "old", "city": "same"},
			LinkSources: map[string]string{"city": path}}, Draft: map[string]any{"ref": "1", "city": "same"}}
		live := Record{Values: map[string]any{"ref": "1", "ref_label": "new", "ref__label": "new", "city": "same"},
			LinkSources: map[string]string{"city": "current-path"}}
		projectPlanRow(&row, live, fields, nil)
		if row.Record.Values["ref_ak"] != nil || row.Record.Values["ref_label"] != "new" || row.Record.Values["ref__label"] != "new" || row.Draft["ref"] != "1" {
			t.Fatal("stale reference projection", row)
		}
		wantCity := path == "current-path"
		if (row.Record.Values["city"] == "same") != wantCity || (row.Draft["city"] == "same") != wantCity {
			t.Fatal("linked value from an unverifiable path", path, row)
		}
	}
}

func TestReadPlanProposedSetReturnsOnlyCheckedSelection(t *testing.T) {
	set := map[string]any{"ids": []any{"12"}, "labels": []any{"stale"}, "excluded_ids": []any{"13"}, "excluded_labels": []any{"stale"}}
	projected := withoutReferenceLabels(set).(map[string]any)
	if len(projected) != 2 || Digest(projected["ids"]) != Digest(set["ids"]) || Digest(projected["excluded_ids"]) != Digest(set["excluded_ids"]) {
		t.Fatal(projected)
	}
	set["rules"] = []any{map[string]any{"ids": []any{"14"}, "exclude": true, "label": "old"}}
	projected = withoutReferenceLabels(set).(map[string]any)
	want := map[string]any{"rules": []any{map[string]any{"ids": []any{"14"}, "exclude": true}}}
	if Digest(projected) != Digest(want) {
		t.Fatal(projected)
	}
}

func TestVisibleOutcomeOmitsHiddenComparison(t *testing.T) {
	p := Plan{Rows: []PlanRow{{Index: 1, ComparisonHidden: true}, {Index: 2, Unchanged: true}, {Index: 3, ComparisonHidden: true}}}
	out := summarize(p, []RowResult{
		{Index: 1, Action: "skipped", Error: UnchangedMessage},
		{Index: 2, Action: "skipped", Error: UnchangedMessage},
		{Index: 3, Action: "update", Success: true},
	}, "done", false)
	out.Message = "跳过 2 条"
	visible := p.VisibleOutcome(out)
	if len(visible.Rows) != 1 || visible.Rows[0].Index != 2 || visible.Unchanged != 1 || visible.Skipped != 1 ||
		visible.Succeeded != 0 || visible.Message == out.Message || len(out.Rows) != 3 {
		t.Fatal("hidden comparisons in execution summary", visible)
	}
}
