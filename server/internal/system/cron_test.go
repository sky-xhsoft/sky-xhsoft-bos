package system

import (
	"testing"
	"time"
)

func TestQuartzCronCompatibility(t *testing.T) {
	cases := []struct{ cron, zone, from, want string }{
		{"59 59 09 * * ?", "UTC", "2024-01-01T09:59:58Z", "2024-01-01T09:59:59Z"},
		{"0 0 0 L FEB ? 2024", "UTC", "2024-02-01T00:00:00Z", "2024-02-29T00:00:00Z"},
		{"0 0 0 LW JUN ? 2024", "UTC", "2024-06-01T00:00:00Z", "2024-06-28T00:00:00Z"},
		{"0 0 0 L-2 FEB ? 2024", "UTC", "2024-02-01T00:00:00Z", "2024-02-27T00:00:00Z"},
		{"0 0 0 1W OCT ? 2022", "UTC", "2022-09-30T23:59:59Z", "2022-10-03T00:00:00Z"},
		{"0 0 0 ? JAN MON#2 2024", "UTC", "2024-01-01T00:00:00Z", "2024-01-08T00:00:00Z"},
		{"0 0 0 ? JAN 6L 2024", "UTC", "2024-01-01T00:00:00Z", "2024-01-26T00:00:00Z"},
		{"0 0 0 ? * 2", "UTC", "2024-01-07T00:00:00Z", "2024-01-08T00:00:00Z"},
		{"0/15 0,30 8-9 * * ?", "UTC", "2024-01-01T08:00:14Z", "2024-01-01T08:00:15Z"},
		{"0 30 1 * * ?", "America/New_York", "2024-11-03T05:30:00Z", "2024-11-03T06:30:00Z"},
		{"0 30 2 * * ?", "America/New_York", "2024-03-10T06:59:59Z", "2024-03-11T06:30:00Z"},
	}
	for _, c := range cases {
		t.Run(c.cron+"/"+c.from, func(t *testing.T) {
			p, e := ParseCron(c.cron, c.zone)
			if e != nil {
				t.Fatal(e)
			}
			from, _ := time.Parse(time.RFC3339, c.from)
			next, e := p.Next(from)
			if e != nil || next.Format(time.RFC3339) != c.want {
				t.Fatalf("next=%v err=%v want=%s", next, e, c.want)
			}
		})
	}
	for _, raw := range []string{"* * * * *", "0 0 25 * * ?", "0 0 0 ? * ?", "0 0 0 * * *", "0 0 0 ? * 0", "0 0 0 ? * MON#6", "0 0 0 33W * ?", "0/0 0 0 * * ?"} {
		if _, err := ParseCron(raw, "UTC"); err == nil {
			t.Errorf("accepted invalid %q", raw)
		}
	}
	if _, err := ParseCron("0 0 0 * * ?", ""); err == nil {
		t.Fatal("timezone cannot be guessed")
	}
}
