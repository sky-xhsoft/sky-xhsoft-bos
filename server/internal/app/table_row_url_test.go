package app

import "testing"

// SYS_TABLE.URL “url:<target>” (TableImpl.setRowURL), only http(s) / same-site pages.
func TestSplitRowURL(t *testing.T) {
	for raw, want := range map[string][2]string{
		"/object/audit.jsp":                {"/object/audit.jsp", ""},
		"/../../dist2/index.jsp:_blank":    {"/../../dist2/index.jsp", "_blank"},
		"https://example.com/p?x=1:_blank": {"https://example.com/p?x=1", "_blank"},
		"javascript:alert(1)":              {"", ""},
		"//evil.example/x":                 {"", ""},
		"":                                 {"", ""},
	} {
		url, target := splitRowURL(raw)
		if url != want[0] || target != want[1] {
			t.Errorf("%q → %q %q", raw, url, target)
		}
	}
}
