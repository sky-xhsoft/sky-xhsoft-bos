package app

import "testing"

func TestSafeWebLinkKeepsOnlyHTTPAddresses(t *testing.T) {
	cases := map[string]string{
		" https://teacher.example.edu/ ": "https://teacher.example.edu/",
		"http://intranet/report":         "http://intranet/report",
		"javascript:alert(1)":            "",
		"/relative/path":                 "",
		"":                               "",
	}
	for in, want := range cases {
		if got := safeWebLink(in); got != want {
			t.Fatalf("safeWebLink(%q)=%q want %q", in, got, want)
		}
	}
}
