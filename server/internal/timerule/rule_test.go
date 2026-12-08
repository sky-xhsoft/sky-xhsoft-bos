package timerule

import (
	"slices"
	"testing"
	"time"

	"xh-sky/server/internal/formrules"
)

func TestG6Calendar(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	p := Plan{Definition: Definition{Period: "daily", Unit: "days", Before: true, EscalateMinutes: 30}}
	anchor := time.Date(2026, 3, 7, 9, 5, 0, 0, loc)
	if next := p.Occurrence(anchor, 0, 1, "remind"); next.Hour() != 9 || next.Sub(anchor) != 23*time.Hour {
		t.Fatal(next)
	}
	if got := p.Occurrence(anchor, 1, 2, "remind"); got.Day() != 8 || got.Hour() != 9 {
		t.Fatal(got)
	}
	if got := p.Occurrence(anchor, 24, 1, "escalate"); got.Day() != 8 || got.Hour() != 9 || got.Minute() != 35 {
		t.Fatal(got)
	}
	p.Period = "monthly"
	anchor = time.Date(2028, 1, 31, 10, 0, 0, 0, loc)
	if feb, mar := p.Occurrence(anchor, 0, 1, "action"), p.Occurrence(anchor, 0, 2, "action"); feb.Day() != 29 || mar.Day() != 31 {
		t.Fatal(feb, mar)
	}
	for _, input := range []string{"2026-05-10", "2026-05-10T12:34:00", "2026-05-10T23:00:00.123456+08:00"} {
		if got, err := ParseAnchor(input, loc); err != nil || got.Location() != loc {
			t.Fatal(got, err)
		}
	}
}

func TestG6RuleValidation(t *testing.T) {
	forms := map[string]formrules.Form{
		"work_item": {Name: "work_item", Storage: "work_item", Fields: map[string]formrules.Field{"deadline": {Kind: "date"}, "advance": {Kind: "number"}, "project_id": {Target: "project", Kind: "number"}, "mapped_status": {Kind: "number"}}},
		"project":   {Name: "project", Storage: "project", Fields: map[string]formrules.Field{"lead_id": {Target: "sys_users", Kind: "number"}, "phase": {Kind: "text"}}},
	}
	d := Definition{AnchorField: "deadline", OffsetField: "advance", Unit: "hours", Period: "weekly", Zone: "Asia/Shanghai", Recipient: "project_id.lead_id", Message: "{record}", Condition: `workflow.status == 1 && project_id.phase == "active"`}
	bindings := map[string]string{"workflow.status": "mapped_status"}
	p, err := Compile(forms, "work_item", "deadline_alert", d, bindings)
	if err != nil || len(p.RecipientPath) != 2 || !slices.Contains(p.Fields, "mapped_status") || p.References["project_id.phase"] != "project" {
		t.Fatal(p, err)
	}
	changes := []func(*Definition){
		func(x *Definition) { x.Zone = "Local" }, func(x *Definition) { x.AnchorDate = "2026-03-01" }, func(x *Definition) { x.AnchorField = "advance" },
		func(x *Definition) { x.Offset = 2 }, func(x *Definition) { x.OffsetField = "deadline" }, func(x *Definition) { x.Unit = "years" },
		func(x *Definition) { x.Condition = "workflow.unknown == 1" }, func(x *Definition) { x.Condition = "project_id.secret != null" }, func(x *Definition) { x.Period = "often" },
		func(x *Definition) { x.Recipient = "project_id" }, func(x *Definition) { x.Message = "" }, func(x *Definition) { x.EscalateMinutes = 30 },
	}
	for i, change := range changes {
		x := d
		change(&x)
		if _, err := Compile(forms, "work_item", "deadline_alert", x, bindings); err == nil {
			t.Errorf("invalid change %d accepted", i)
		}
	}
}
