package timerule

import (
	"slices"
	"testing"
	"time"

	"xh-sky/server/internal/formrules"
)

func gapForms() map[string]formrules.Form {
	return map[string]formrules.Form{
		"customer": {Name: "customer", Storage: "customer", Fields: map[string]formrules.Field{
			"assigned_at": {Kind: "date"}, "followed_at": {Kind: "date"}, "name": {Kind: "text"},
			"team_id": {Target: "team", Kind: "number"}, "ownerid": {Target: "sys_users", Kind: "number"}}},
		"team":      {Name: "team", Storage: "team", Fields: map[string]formrules.Field{"rule_id": {Target: "pool_rule", Kind: "number"}, "label": {Kind: "text"}}},
		"pool_rule": {Name: "pool_rule", Storage: "pool_rule", Fields: map[string]formrules.Field{"idle_days": {Kind: "number"}, "title": {Kind: "text"}}},
	}
}

func TestG6OffsetPathAndMultiAnchor(t *testing.T) {
	forms := gapForms()
	d := Definition{AnchorFields: []string{"assigned_at", "followed_at"}, AnchorPick: "latest", OffsetField: "team_id.rule_id.idle_days", Unit: "days", Period: "daily", Zone: "Asia/Shanghai", Recipient: "ownerid", Message: "{record}"}
	p, err := Compile(forms, "customer", "pool_recycle", d, nil)
	if err != nil || len(p.OffsetPath) != 2 || p.OffsetTarget != (Hop{"pool_rule", "idle_days"}) || !slices.Contains(p.Fields, "team_id") || !slices.Contains(p.Fields, "followed_at") {
		t.Fatal(p, err)
	}
	single := Definition{AnchorField: "assigned_at", OffsetField: "team_id.rule_id.idle_days", Unit: "days", Period: "once", Zone: "UTC", Recipient: "ownerid", Message: "x"}
	if _, err = Compile(forms, "customer", "single", single, nil); err != nil {
		t.Fatal(err)
	}
	changes := []func(*Definition){
		func(x *Definition) { x.OffsetField = "team_id.rule_id.title" },   // not numeric
		func(x *Definition) { x.OffsetField = "team_id.label.idle_days" }, // middle hop is not a reference
		func(x *Definition) { x.OffsetField = "name.idle_days" },          // not a reference
		func(x *Definition) { x.OffsetField = "team_id.rule_id.missing" },
		func(x *Definition) { x.OffsetField = "team_id.rule_id.idle_days"; x.Offset = 3 },
		func(x *Definition) { x.AnchorPick = "" }, func(x *Definition) { x.AnchorPick = "middle" },
		func(x *Definition) { x.AnchorFields = []string{"assigned_at"} },
		func(x *Definition) { x.AnchorFields = []string{"assigned_at", "assigned_at"} },
		func(x *Definition) { x.AnchorFields = []string{"assigned_at", "name"} },
		func(x *Definition) { x.AnchorField = "assigned_at" }, func(x *Definition) { x.AnchorDate = "2026-01-01" },
	}
	for i, change := range changes {
		x := d
		change(&x)
		if _, err := Compile(forms, "customer", "bad", x, nil); err == nil {
			t.Errorf("invalid change %d accepted", i)
		}
	}
	event := Definition{EventKey: "submit", AnchorFields: d.AnchorFields, AnchorPick: "latest", Zone: "UTC", Recipient: "ownerid", Message: "x"}
	if _, err = Compile(forms, "customer", "event", event, nil); err == nil {
		t.Error("event rule with anchors accepted")
	}
}

func TestG6PickAnchor(t *testing.T) {
	a, b, empty := "2026-01-02", "2026-03-04T05:06:07", ""
	for pick, want := range map[string]string{"latest": "2026-03-04", "earliest": "2026-01-02"} {
		got, ok, err := PickAnchor([]*string{&a, nil, &empty, &b}, pick, time.UTC)
		if err != nil || !ok || got.Format(time.DateOnly) != want {
			t.Fatal(pick, got, ok, err)
		}
	}
	if _, ok, err := PickAnchor([]*string{nil, &empty}, "latest", time.UTC); ok || err != nil {
		t.Fatal(ok, err)
	}
	bad := "soon"
	if _, _, err := PickAnchor([]*string{&a, &bad}, "latest", time.UTC); err == nil {
		t.Fatal("unparsable anchor accepted")
	}
}
