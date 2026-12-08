package app

import (
	"context"
	"fmt"
	"net/http/httptest"
	"testing"
	"time"
)

func TestDateTimeValidation(t *testing.T) {
	f := Field{Type: "date", DateTime: true, Label: "提醒时间"}
	for _, input := range []string{
		"2026-11-15T12:34:56Z", "2026-11-15T14:34:56+02:00", "2026-11-15T20:34:56+08:00",
		"2026-11-15 12:34:56", "2026-11-15T12:34:56",
	} {
		got, err := validateType(f, input)
		want := time.Date(2026, 11, 15, 12, 34, 56, 0, time.UTC)
		timestamp, ok := got.(time.Time)
		if err != nil || !ok || !timestamp.Equal(want) {
			t.Fatalf("%q: %v, %v", input, got, err)
		}
	}
	for _, input := range []string{"2026-11-15T12:34", "2026-11-15", "2026-11-15T12:34:56.123Z"} {
		if _, err := validateType(f, input); err != nil {
			t.Fatalf("compatible timestamp %s: %v", input, err)
		}
	}
	for _, input := range []string{"2026-02-30T12:00:00", "2026-11-15 25:00:00", "bad", "2026-11-15T12:34:56+25:00"} {
		if _, err := validateType(f, input); err == nil {
			t.Fatalf("invalid timestamp accepted: %s", input)
		}
	}
	got, err := validateType(Field{Type: "date"}, "2026-11-15")
	if err != nil || got != "2026-11-15" {
		t.Fatalf("DATE changed: %v %v", got, err)
	}
	if _, err := validateType(Field{Type: "date"}, "2026-11-15 12:34:56"); err == nil {
		t.Fatal("DATE validation changed")
	}
}

func TestDateTimeMetadataAndSave(t *testing.T) {
	c := newAPITest(t)
	var m Model
	c.json("GET", "/meta/q4_test_fields", nil, 200, &m)
	remind := m.field("remind_at")
	date := m.field("start_date")
	if remind == nil || remind.Type != "date" || !remind.DateTime {
		t.Fatalf("DATETIME metadata: %+v", remind)
	}
	if date == nil || date.Type != "date" || date.DateTime {
		t.Fatalf("DATE metadata: %+v", date)
	}
	var created struct {
		ID int64 `json:"id"`
	}
	c.json("POST", "/data/q4_test_fields", map[string]any{"name": "CX2时间" + c.csrf[:6], "start_date": "2026-11-15"}, 201, &created)
	path := fmt.Sprintf("/data/q4_test_fields/%d", created.ID)
	t.Cleanup(func() { c.json("DELETE", path, nil, 200, nil) })

	for _, input := range []string{
		"2026-11-15 12:34:56", "2026-11-15T12:34:56", "2026-11-15T14:34:56+02:00", "2026-11-15T20:34:56+08:00",
	} {
		c.json("PATCH", path, map[string]any{"remind_at": input}, 200, nil)
		var record map[string]any
		c.json("GET", path, nil, 200, &record)
		if record["start_date"] != "2026-11-15" {
			t.Fatalf("DATE changed: %v", record["start_date"])
		}
		got, err := time.Parse(time.RFC3339, str(record["remind_at"]))
		if err != nil || !got.Equal(time.Date(2026, 11, 15, 12, 34, 56, 0, time.UTC)) {
			t.Fatalf("round trip %q: %v, %v", input, record["remind_at"], err)
		}
	}
	c.json("PATCH", path, map[string]any{"remind_at": "2026-02-30 12:34:56"}, 422, nil)
	c.json("PATCH", path, map[string]any{"remind_at": nil}, 200, nil)
	var empty map[string]any
	c.json("GET", path, nil, 200, &empty)
	if empty["remind_at"] != nil {
		t.Fatalf("not cleared: %v", empty["remind_at"])
	}
}

func TestDateTimeReferenceChain(t *testing.T) {
	c := newAPITest(t)
	var user identity
	c.json("GET", "/me", nil, 200, &user)
	ctx := context.WithValue(context.Background(), userKey, user)
	request := httptest.NewRequest("GET", "/api/meta/crm_contact_pref", nil).WithContext(ctx)
	model, err := c.app.model(ctx, "crm_contact_pref")
	if err != nil {
		t.Fatal(err)
	}
	var field Field
	args := []any{}
	expr, err := c.app.referenceChain(request, model, []string{"CONTACT_ID", "LAST_FOLLOW_AT"}, &args, &field)
	if err != nil || expr == "" || field.Type != "date" || !field.DateTime {
		t.Fatalf("datetime link: %s %+v %v", expr, field, err)
	}
}
