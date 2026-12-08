package app

import "testing"

func TestInlineContactPreference(t *testing.T) {
	c := newAPITest(t)
	var model Model
	c.json("GET", "/meta/crm_contact", nil, 200, &model)
	var inline bool
	for _, tab := range model.Tabs {
		if tab.Table == "crm_contact_pref" {
			inline = tab.Assoc == "1" && tab.DisplayMode == "I" && tab.Inline == "Y" && tab.ForeignKey == "contact_id"
		}
	}
	if !inline {
		t.Fatal("missing inline preference", model.Tabs)
	}
	for name, want := range map[string]int{"夹具联系人甲": 1, "夹具联系人乙": 0} {
		var rows struct{ Total int }
		c.json("GET", "/data/crm_contact_pref?parent_table=crm_contact&parent_id="+str(c.fixtureContact(name)), nil, 200, &rows)
		if rows.Total != want {
			t.Fatal(name, rows)
		}
	}
}
