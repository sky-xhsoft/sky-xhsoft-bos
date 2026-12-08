package recordmerge

import "testing"

func TestG7FieldSelection(t *testing.T) {
	a, b := "a", "b"
	for _, tc := range []struct {
		p, c     string
		s, t     *string
		use, bad bool
	}{
		{"source", "", nil, &b, true, false}, {"fill", "", &a, nil, true, false}, {"fill", "", &a, &b, false, false}, {"reject", "", &a, &b, false, true}, {"reject", "", &a, &a, false, false}, {"choose", "source", &a, &b, true, false}, {"choose", "bad", &a, &b, false, true}, {"target", "", &a, &b, false, false},
	} {
		got, err := Pick(tc.p, tc.c, tc.s, tc.t)
		if got != tc.use || (err != nil) != tc.bad {
			t.Errorf("%s/%s: %v %v", tc.p, tc.c, got, err)
		}
	}
}
