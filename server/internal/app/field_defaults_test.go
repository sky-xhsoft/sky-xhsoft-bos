package app

import "testing"

func TestDefaultValueResolution(t *testing.T) {
	for _, c := range []struct {
		text, kind string
		want       any
	}{
		{"20261114", "number", "20261114"},
		{"2026/11/14", "date", "2026-11-14"},
		{"20261114", "date", "2026-11-14"},
		{"$USER_STORE$", "text", nil},
		{"= 5", "number", "5"},
		{"='Y'", "text", "Y"},
		{"=new Date()", "date", nil},
	} {
		if got := defaultValue(c.text, c.kind); got != c.want {
			t.Errorf("%q %s → %v, want %v", c.text, c.kind, got, c.want)
		}
	}
}
