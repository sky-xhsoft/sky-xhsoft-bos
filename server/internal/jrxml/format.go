package jrxml

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

var numberPattern = regexp.MustCompile(`^(#,##)?0(\.[0#]{1,8})?$`)
var datePatterns = map[string]string{"yyyy-MM-dd": "2006-01-02", "yyyy/MM/dd": "2006/01/02",
	"yyyyMMdd": "20060102", "yyyy-MM-dd HH:mm:ss": "2006-01-02 15:04:05"}

func validatePattern(pattern string) error {
	if pattern == "" || numberPattern.MatchString(pattern) || datePatterns[pattern] != "" {
		return nil
	}
	return fmt.Errorf("不支持格式pattern：%s", pattern)
}
func formatValue(value any, pattern string) (string, error) {
	if value == nil {
		return "", nil
	}
	if pattern == "" {
		return cell(value), nil
	}
	if layout := datePatterns[pattern]; layout != "" {
		for _, input := range []string{time.RFC3339Nano, "2006-01-02", "20060102", "2006-01-02 15:04:05"} {
			if t, err := time.Parse(input, cell(value)); err == nil {
				return t.Format(layout), nil
			}
		}
		return "", fmt.Errorf("日期值不符合受控格式")
	}
	v, ok := decimal(value)
	if !ok {
		return "", fmt.Errorf("数字pattern的值不是数字")
	}
	_, fraction, _ := strings.Cut(pattern, ".")
	s := v.FloatString(len(fraction))
	if strings.HasSuffix(fraction, "#") {
		for i := len(fraction) - 1; i >= 0 && fraction[i] == '#' && strings.HasSuffix(s, "0"); i-- {
			s = strings.TrimSuffix(s, "0")
		}
		s = strings.TrimSuffix(s, ".")
	}
	if strings.HasPrefix(pattern, "#,##") {
		whole, dec, has := strings.Cut(s, ".")
		sign := ""
		if strings.HasPrefix(whole, "-") {
			sign = "-"
			whole = whole[1:]
		}
		for i := len(whole) - 3; i > 0; i -= 3 {
			whole = whole[:i] + "," + whole[i:]
		}
		s = sign + whole
		if has {
			s += "." + dec
		}
	}
	return s, nil
}
