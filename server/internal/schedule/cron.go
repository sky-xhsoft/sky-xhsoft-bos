package schedule

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"xh-sky/server/internal/security"
)

type Cron struct {
	seconds, minutes, hours, months, years []int
	day, week                              string
	location                               *time.Location
	raw                                    string
}

var monthNames = map[string]int{"JAN": 1, "FEB": 2, "MAR": 3, "APR": 4, "MAY": 5, "JUN": 6, "JUL": 7, "AUG": 8, "SEP": 9, "OCT": 10, "NOV": 11, "DEC": 12}
var weekNames = map[string]int{"SUN": 1, "MON": 2, "TUE": 3, "WED": 4, "THU": 5, "FRI": 6, "SAT": 7}

func cronNumber(s string, names map[string]int) (int, error) {
	if v, ok := names[s]; ok {
		return v, nil
	}
	return strconv.Atoi(s)
}
func cronSet(raw string, min, max int, names map[string]int) ([]int, error) {
	values := map[int]bool{}
	for _, part := range strings.Split(raw, ",") {
		pair := strings.Split(part, "/")
		if len(pair) > 2 || pair[0] == "" {
			return nil, fmt.Errorf("invalid field")
		}
		step := 1
		var err error
		if len(pair) == 2 {
			step, err = strconv.Atoi(pair[1])
			if err != nil || step < 1 {
				return nil, fmt.Errorf("invalid step")
			}
		}
		lo, hi := min, max
		if pair[0] != "*" {
			r := strings.Split(pair[0], "-")
			if len(r) > 2 {
				return nil, fmt.Errorf("invalid range")
			}
			lo, err = cronNumber(r[0], names)
			if err != nil {
				return nil, err
			}
			hi = lo
			if len(r) == 2 {
				hi, err = cronNumber(r[1], names)
				if err != nil {
					return nil, err
				}
			} else if len(pair) == 2 {
				hi = max
			}
		}
		if lo < min || hi > max || hi < lo {
			return nil, fmt.Errorf("out of range")
		}
		for n := lo; n <= hi; n += step {
			values[n] = true
		}
	}
	out := []int{}
	for n := range values {
		out = append(out, n)
	}
	sort.Ints(out)
	return out, nil
}
func ParseCron(raw, zone string) (*Cron, error) {
	fail := func() (*Cron, error) {
		return nil, security.Invalid("定时表达式不合法（Quartz六/七字段）")
	}
	parts := strings.Fields(strings.ToUpper(raw))
	if len(parts) != 6 && len(parts) != 7 {
		return fail()
	}
	loc, err := time.LoadLocation(zone)
	if err != nil || zone == "" {
		return nil, security.Invalid("请设置有效IANA时区")
	}
	c := &Cron{day: parts[3], week: parts[5], location: loc, raw: raw}
	if (c.day == "?") == (c.week == "?") {
		return fail()
	}
	if c.seconds, err = cronSet(parts[0], 0, 59, nil); err != nil {
		return fail()
	}
	if c.minutes, err = cronSet(parts[1], 0, 59, nil); err != nil {
		return fail()
	}
	if c.hours, err = cronSet(parts[2], 0, 23, nil); err != nil {
		return fail()
	}
	if c.months, err = cronSet(parts[4], 1, 12, monthNames); err != nil {
		return fail()
	}
	year := "*"
	if len(parts) == 7 {
		year = parts[6]
	}
	if c.years, err = cronSet(year, 1970, 2199, nil); err != nil {
		return fail()
	}
	if err = validateDay(c.day, false); err != nil {
		return fail()
	}
	if err = validateDay(c.week, true); err != nil {
		return fail()
	}
	return c, nil
}
func validateDay(s string, week bool) error {
	if s == "?" {
		return nil
	}
	max := 31
	names := map[string]int(nil)
	if week {
		max = 7
		names = weekNames
	}
	if week && strings.Contains(s, "#") {
		p := strings.Split(s, "#")
		if len(p) != 2 {
			return fmt.Errorf("nth")
		}
		n, e := cronNumber(p[0], names)
		k, f := strconv.Atoi(p[1])
		if e != nil || f != nil || n < 1 || n > 7 || k < 1 || k > 5 {
			return fmt.Errorf("nth")
		}
		return nil
	}
	if week && strings.HasSuffix(s, "L") {
		v := strings.TrimSuffix(s, "L")
		if v == "" {
			return nil
		}
		n, e := cronNumber(v, names)
		if e != nil || n < 1 || n > 7 {
			return fmt.Errorf("last weekday")
		}
		return nil
	}
	if !week {
		if s == "L" || s == "LW" {
			return nil
		}
		if strings.HasPrefix(s, "L-") {
			n, e := strconv.Atoi(s[2:])
			if e != nil || n < 1 || n > 30 {
				return fmt.Errorf("last offset")
			}
			return nil
		}
		if strings.HasSuffix(s, "W") {
			n, e := strconv.Atoi(strings.TrimSuffix(s, "W"))
			if e != nil || n < 1 || n > 31 {
				return fmt.Errorf("weekday")
			}
			return nil
		}
	}
	_, e := cronSet(s, 1, max, names)
	return e
}
func contains(a []int, n int) bool { i := sort.SearchInts(a, n); return i < len(a) && a[i] == n }
func nearWeekday(year int, month time.Month, day, last int) int {
	if day > last {
		return 0
	}
	w := time.Date(year, month, day, 12, 0, 0, 0, time.UTC).Weekday()
	if w == time.Saturday {
		if day == 1 {
			return 3
		}
		return day - 1
	}
	if w == time.Sunday {
		if day == last {
			return day - 2
		}
		return day + 1
	}
	return day
}
func (c *Cron) dayMatches(t time.Time) bool {
	d := t.Day()
	last := time.Date(t.Year(), t.Month()+1, 0, 12, 0, 0, 0, time.UTC).Day()
	if c.day != "?" {
		switch {
		case c.day == "L":
			return d == last
		case c.day == "LW":
			return d == nearWeekday(t.Year(), t.Month(), last, last)
		case strings.HasPrefix(c.day, "L-"):
			n, _ := strconv.Atoi(c.day[2:])
			return d == last-n
		case strings.HasSuffix(c.day, "W"):
			n, _ := strconv.Atoi(strings.TrimSuffix(c.day, "W"))
			return d == nearWeekday(t.Year(), t.Month(), n, last)
		default:
			a, _ := cronSet(c.day, 1, 31, nil)
			return contains(a, d)
		}
	}
	w := int(t.Weekday()) + 1
	if strings.Contains(c.week, "#") {
		p := strings.Split(c.week, "#")
		n, _ := cronNumber(p[0], weekNames)
		k, _ := strconv.Atoi(p[1])
		return w == n && (d-1)/7+1 == k
	}
	if strings.HasSuffix(c.week, "L") {
		v := strings.TrimSuffix(c.week, "L")
		n := 7
		if v != "" {
			n, _ = cronNumber(v, weekNames)
		}
		return w == n && d+7 > last
	}
	a, _ := cronSet(c.week, 1, 7, weekNames)
	return contains(a, w)
}
func (c *Cron) Next(after time.Time) (time.Time, error) {
	local := after.In(c.location)
	date := time.Date(local.Year(), local.Month(), local.Day(), 12, 0, 0, 0, c.location)
	// Calendar iteration avoids scanning every second for sparse yearly schedules.
	for days := 0; days < 366*230; days++ {
		d := date.AddDate(0, 0, days)
		if d.Year() > 2199 {
			break
		}
		if !contains(c.years, d.Year()) || !contains(c.months, int(d.Month())) || !c.dayMatches(d) {
			continue
		}
		var best time.Time
		for _, h := range c.hours {
			for _, m := range c.minutes {
				for _, sec := range c.seconds {
					candidate := time.Date(d.Year(), d.Month(), d.Day(), h, m, sec, 0, c.location)
					// Check both offsets around transitions, including non-one-hour DST changes.
					for _, offset := range []time.Duration{-2 * time.Hour, -time.Hour, -30 * time.Minute, 0, 30 * time.Minute, time.Hour, 2 * time.Hour} {
						x := candidate.Add(offset)
						l := x.In(c.location)
						if l.Year() != d.Year() || l.Month() != d.Month() || l.Day() != d.Day() || l.Hour() != h || l.Minute() != m || l.Second() != sec {
							continue
						}
						if x.After(after) && (best.IsZero() || x.Before(best)) {
							best = x
						}
					}
				}
			}
		}
		if !best.IsZero() {
			return best.UTC(), nil
		}
	}
	return time.Time{}, security.Invalid("表达式没有未来触发时间")
}
func PreviewCron(raw, zone string, from time.Time, count int) (map[string]any, error) {
	if count < 1 || count > 10 {
		return nil, security.Invalid("预览次数须为1至10")
	}
	c, err := ParseCron(raw, zone)
	if err != nil {
		return nil, err
	}
	next := []time.Time{}
	for range count {
		from, err = c.Next(from)
		if err != nil {
			return nil, err
		}
		next = append(next, from)
	}
	return map[string]any{"valid": true, "summary": raw, "timezone": zone, "next_fire_at": next[0], "next_fires": next}, nil
}
