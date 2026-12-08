package catalog

import (
	"testing"
	"time"
)

func TestSequenceCycle_NullLastDateLegacyStepAndUTC(t *testing.T) {
	now := time.Date(2026, 11, 7, 1, 0, 0, 0, time.UTC)
	previous := now.Add(-24 * time.Hour)
	for _, cycle := range []string{"D", "M", "Y", "N"} {
		next, _, e := sequenceValue(sequence{Next: 9, Cycle: cycle, Format: "{next:3}"}, now)
		if e != nil || next != 10 {
			t.Fatal("NULL last date must not reset", cycle, next, e)
		}
	}
	next, value, e := sequenceValue(sequence{Next: 9, Last: &previous, Cycle: "D", Format: "{yyyyMMdd}-{next:3}"}, now)
	if e != nil || next != 1 || value != "20261107-001" {
		t.Fatal(next, value, e)
	}
	if _, _, e = sequenceValue(sequence{Format: "select {unsafe}"}, now); e == nil {
		t.Fatal("legacy SQL formatter accepted")
	}
}
func TestParameterTypesAndActionVocabulary(t *testing.T) {
	for _, v := range []struct{ kind, value string }{{"S", ""}, {"N", "123.50"}, {"D", "2026-11-07"}, {"B", "Y"}} {
		if e := ValidateParameter(v.kind, v.value); e != nil {
			t.Fatal(e)
		}
	}
	for _, v := range []struct{ kind, value string }{{"N", "abc"}, {"D", "2026-02-30"}, {"B", "unknown"}, {"SQL", "select 1"}} {
		if e := ValidateParameter(v.kind, v.value); e == nil {
			t.Fatal("invalid parameter accepted", v)
		}
	}
	if e := ValidateAction(map[string]any{"displaytype": "eval", "actiontype": "sql"}); e == nil {
		t.Fatal("unregistered action vocabulary")
	}
	// CONTENT wins over SCRIPTS when loadActions reads storage; runtime only dispatches names.
	if _, ok := handlerFor(Action{Type: "js", Content: "alert(document.cookie)"}); ok {
		t.Fatal("arbitrary script became executable")
	}
	// R1: configured url actions open http/https links; other schemes stay unsupported.
	if _, ok := handlerFor(Action{Type: "url", Content: "https://example.invalid/"}); !ok {
		t.Fatal("configured https url not handled")
	}
	if _, ok := handlerFor(Action{Type: "url", Content: "javascript:alert(1)"}); ok {
		t.Fatal("javascript url became executable")
	}
}

func TestSequenceMonthUTC(t *testing.T) {
	west := time.FixedZone("UTC-8", -8*60*60)
	boundary := time.Date(2026, 11, 30, 16, 0, 0, 0, west)
	last := boundary.Add(-time.Second)
	s := sequence{Next: 91, Last: &last, Cycle: "M", Format: "{yyyyMM}-{next:5}", Prefix: "CUS-"}
	for _, tc := range []struct {
		now  time.Time
		next int64
		want string
	}{
		{last, 92, "CUS-202611-00092"},
		{boundary, 1, "CUS-202612-00001"},
		// Local midnight after the UTC boundary must not reset again.
		{boundary.Add(8 * time.Hour), 2, "CUS-202612-00002"},
	} {
		next, got, err := sequenceValue(s, tc.now)
		if err != nil || next != tc.next || got != tc.want {
			t.Fatalf("%s: got (%d, %q, %v), want (%d, %q)", tc.now, next, got, err, tc.next, tc.want)
		}
		s.Next, last = next, tc.now
	}
}
