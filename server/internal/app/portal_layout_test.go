package app

import "testing"

func TestPortalLayoutComponents(t *testing.T) {
	for _, items := range [][]portalComponent{nil, {{Key: "a", Width: 0}}, {{Key: "a", Width: 13}}, {{Key: "a", Width: 3}, {Key: "a", Width: 4}}, {{Key: "", Width: 12}}} {
		if validatePortalLayout(items) == nil {
			t.Fatalf("accepted invalid layout: %v", items)
		}
	}
	for _, items := range [][]portalComponent{{}, {{Key: "funnel", Width: 1, Visible: true}, {Key: "due", Width: 12}}} {
		if err := validatePortalLayout(items); err != nil {
			t.Fatal(err)
		}
	}
}
