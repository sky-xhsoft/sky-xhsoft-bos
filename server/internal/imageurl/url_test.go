package imageurl

import "testing"

func TestSafe(t *testing.T) {
	for _, value := range []string{"https://example.com/icon.png", "http://example.com/a", "/images/a.svg", "/a?x=1&y=2"} {
		if got := Safe(value); got != value {
			t.Errorf("Safe(%q) = %q", value, got)
		}
	}
	for _, value := range []string{"", "javascript:alert(1)", "data:image/png;base64,AAAA", "file:///tmp/a", "images/a.png",
		"//example.com/a", "/\\example.com/a", "https://", "https://example.com/\na"} {
		if got := Safe(value); got != "" {
			t.Errorf("unsafe value %q accepted as %q", value, got)
		}
	}
}
