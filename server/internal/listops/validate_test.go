package listops

import "testing"

func TestPortlet_ColumnMasksAreBitsAndConfigValidation(t *testing.T) {
	if err := Validate("sys_listdataconf", map[string]any{"columnmasks": "0,4,8"}); err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"-1", "16", "1024", "8,", "select *", "8.5"} {
		if Validate("sys_listdataconf", map[string]any{"columnmasks": value}) == nil {
			t.Fatal("invalid MASK accepted", value)
		}
	}
	for _, lengths := range []string{"100", "30,15"} {
		if err := Validate("sys_listuiconf", map[string]any{"columncount": "2", "pagesize": "10", "columnlengths": lengths}); err != nil {
			t.Fatal("broadcast and per-column lengths must work", err)
		}
	}
	for _, values := range []map[string]any{
		{"columncount": "0", "pagesize": "10"},
		{"columncount": "2", "pagesize": "0"},
		{"columncount": "2", "pagesize": "10", "columnlengths": "1,2,3"},
		{"columncount": "2", "pagesize": "10", "columnlengths": "-1"},
	} {
		if Validate("sys_listuiconf", values) == nil {
			t.Fatal("invalid list configuration accepted", values)
		}
	}
	for _, value := range []string{"0", "5", "1.5"} {
		if Validate("sys_objuiconf", map[string]any{"cols": value}) == nil {
			t.Fatal("invalid object column count", value)
		}
	}
}
