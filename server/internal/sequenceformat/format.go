// Package sequenceformat renders the controlled sys_sequence.vformat vocabulary.
package sequenceformat

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var token = regexp.MustCompile(`\{(?:yyyyMMdd|yyyyMM|next(?::[1-9][0-9]?)?)\}`)

func Render(format string, next int64, now time.Time) (string, error) {
	if format == "" {
		format = "{next}"
	}
	date := now.UTC()
	value := token.ReplaceAllStringFunc(format, func(t string) string {
		switch t {
		case "{yyyyMM}":
			return date.Format("200601")
		case "{yyyyMMdd}":
			return date.Format("20060102")
		case "{next}":
			return strconv.FormatInt(next, 10)
		default:
			width, _ := strconv.Atoi(t[len("{next:") : len(t)-1])
			return fmt.Sprintf("%0*d", width, next)
		}
	})
	if strings.ContainsAny(value, "{}$") || strings.Contains(strings.ToLower(value), "select ") {
		return "", fmt.Errorf("序号格式含未知占位符或不支持的表达式")
	}
	return value, nil
}
