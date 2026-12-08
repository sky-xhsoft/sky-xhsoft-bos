package app

import "testing"

// 第1项（2026-11-13）：显示控件与尺寸按原系统补回（0841），模型按 DisplaySetting 返回。
func TestLegacyDisplaySettings(t *testing.T) {
	c := newAPITest(t)
	var model struct {
		Fields []struct {
			Original    string `json:"original"`
			DisplayType string `json:"display_type"`
			Rows        int    `json:"display_rows"`
			Cols        int    `json:"display_cols"`
			Width       int    `json:"display_width"`
		} `json:"fields"`
	}
	c.json("GET", "/meta/sys_table", nil, 200, &model)
	want := map[string][4]any{
		"FILTER":            {"scope-condition", 6, 2, 60},
		"SYS_TABLE.ID+2":    {"hr", 1, 1, 20},
		"ISMENUOBJ":         {"check", 1, 1, 20},
		"URL":               {"text", 1, 2, 80},
		"REALTABLE_ID":      {"text(auto)", 1, 1, 20},
		"(SYS_TABLE.ID+13)": {"button", 1, 1, 20},
	}
	found := 0
	for _, f := range model.Fields {
		w, ok := want[f.Original]
		if !ok {
			continue
		}
		found++
		if f.DisplayType != w[0] || f.Rows != w[1] || f.Cols != w[2] || f.Width != w[3] {
			t.Errorf("%s: %+v want %v", f.Original, f, w)
		}
	}
	if found == 0 {
		t.Fatal("no SYS_TABLE fields checked")
	}
}
