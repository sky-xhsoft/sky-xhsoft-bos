package published

import "testing"

func TestDiffIgnoresRetiredRuntimeSnapshotsAndFieldGrades(t *testing.T) {
	old := Snapshot{
		"xhsky_meta_subject": {{"id": 1}}, "b_groupperm": {{"id": 2}},
		"sys_column": {{"id": 3, "props": `{"sgrade":99,"ispassword":true}`}},
	}
	next := Snapshot{"sys_column": {{"id": 3, "props": `{"ispassword":true}`}}}
	if changes := Diff(old, next); len(changes) != 0 {
		t.Fatalf("live policy should not create structure drafts: %+v", changes)
	}
	next["sys_column"][0]["props"] = `{"ispassword":false}`
	if changes := Diff(old, next); len(changes) != 1 || changes[0].Relation != "sys_column" {
		t.Fatalf("other field properties still require publication: %+v", changes)
	}
}
