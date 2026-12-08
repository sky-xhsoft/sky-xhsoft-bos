package meta

import "testing"

func TestPresentationIsolation(t *testing.T) {
	for _, table := range []string{"au_comments", "au_pi_user", "au_process", "au_process_tpl", "au_phase_user", "au_phase"} {
		if Presentation(table)["object-fields"] != "workflow-fields" {
			t.Fatalf("missing workflow fields: %s", table)
		}
	}
	if Presentation("au_process_tpl")["object-actions"] != "workflow-actions" {
		t.Fatal("missing template actions")
	}
	if len(Presentation("unknown")) != 0 {
		t.Fatal("unknown table must have no plugins")
	}
	copy := Presentation("au_process_tpl")
	copy["object-actions"] = "changed"
	if Presentation("au_process_tpl")["object-actions"] != "workflow-actions" {
		t.Fatal("caller mutated published config")
	}
}
