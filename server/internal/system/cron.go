package system

import (
	"time"
	"xh-sky/server/internal/schedule"
)

type Cron = schedule.Cron

func ParseCron(raw, zone string) (*Cron, error) { return schedule.ParseCron(raw, zone) }
func PreviewCron(raw, zone string, from time.Time, count int) (map[string]any, error) {
	return schedule.PreviewCron(raw, zone, from, count)
}
