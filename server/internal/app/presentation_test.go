package app

import "testing"

func TestPresentationMetadata(t *testing.T) {
	c := newAPITest(t)
	for table, key := range map[string]string{
		"au_process_tpl": "workflow-actions", "sys_message": "foundation-actions", "sys_param": "foundation-actions",
	} {
		var model Model
		c.json("GET", "/meta/"+table, nil, 200, &model)
		if model.UI["object-actions"] != key {
			t.Fatalf("%s did not publish its UI metadata: %v", table, model.UI)
		}
	}
	var model Model
	c.json("GET", "/meta/au_pi_user", nil, 200, &model)
	if model.Mask != "Q" || model.UI["object-fields"] != "workflow-fields" {
		t.Fatal("UI metadata changed read-only mask", model)
	}
	c.json("POST", "/data/au_pi_user", map[string]any{}, 403, nil)
}
