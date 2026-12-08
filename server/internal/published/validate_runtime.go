package published

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"strconv"
	"strings"
	"time"
	"xh-sky/server/internal/schedule"
)

func validateRuntime(_ context.Context, _ pgx.Tx, snapshot Snapshot) ([]Issue, error) {
	issues := []Issue{}
	add := func(table string, row map[string]any, field string, err error) {
		if err != nil {
			issues = append(issues, recordIssue(strings.ToLower(table), row, table, fmt.Sprint(row["id"])+" / "+field, err.Error()))
		}
	}
	for _, row := range snapshot["sys_trigger"] {
		if row["isactive"] == "Y" {
			_, err := schedule.ParseCron(text(row["cron"]), text(row["timezone"]))
			add("SYS_TRIGGER", row, "cron", err)
		}
	}
	for _, table := range []string{"sys_option", "sys_process_para"} {
		for _, row := range snapshot[table] {
			if row["isactive"] == "Y" {
				add(table, row, "valuedefault", validateParameter(text(row["valuetype"]), text(row["valuedefault"]), false, int(integer(row["valuelength"])), false))
			}
		}
	}
	issues = append(issues, optionIssues(snapshot)...)
	return issues, nil
}

// optionIssues checks how personal options are presented (H8): an existing
// group, a known control, and choices for the controls that need them.
func optionIssues(snapshot Snapshot) []Issue {
	issues := []Issue{}
	_, grouped := snapshot["sys_option_group"]
	groups := map[string]bool{}
	for _, g := range snapshot["sys_option_group"] {
		if g["isactive"] == "Y" {
			groups[text(g["group_key"])] = true
		}
	}
	for _, row := range snapshot["sys_option"] {
		if row["isactive"] != "Y" {
			continue
		}
		field, message := "", ""
		display := text(row["displaytype"])
		switch {
		case grouped && text(row["group_key"]) != "" && !groups[text(row["group_key"])]:
			field, message = "group_key", "选项分组不存在或已停用"
		case display != "" && display != "text" && display != "check" && display != "select" && display != "sound":
			field, message = "displaytype", "个人选项只支持 text、check、select、sound 显示控件"
		case display != "" && display != "text" && integer(row["sys_limitvalue_group_id"]) == 0:
			field, message = "sys_limitvalue_group_id", "该显示控件需要下拉框选项"
		default:
			field, message = optionRangeIssue(row)
		}
		if message != "" {
			issues = append(issues, recordIssue("sys_option", row, "SYS_OPTION", fmt.Sprint(row["id"])+" / "+field, message))
		}
	}
	return issues
}

// optionRangeIssue checks VALUE_MIN / VALUE_MAX (integers, min <= max) and
// LEGACY_VALUES (a JSON object of old value to current value).
func optionRangeIssue(row map[string]any) (string, string) {
	bounds := [2]int64{}
	for i, key := range []string{"value_min", "value_max"} {
		if row[key] == nil {
			continue
		}
		n, err := strconv.ParseInt(text(row[key]), 10, 64)
		if err != nil {
			return key, "取值范围必须是整数"
		}
		bounds[i] = n
	}
	if row["value_min"] != nil && row["value_max"] != nil && bounds[0] > bounds[1] {
		return "value_max", "最大值不能小于最小值"
	}
	if raw := strings.TrimSpace(text(row["legacy_values"])); raw != "" {
		var legacy map[string]string
		if json.Unmarshal([]byte(raw), &legacy) != nil {
			return "legacy_values", "旧值映射必须是“旧值 → 选项值”的 JSON 对象"
		}
	}
	return "", ""
}

func validateParameter(kind, value string, required bool, length int, parameter bool) error {
	if value == "" && !required {
		return nil
	}
	switch kind {
	case "N":
		if _, err := strconv.ParseFloat(value, 64); err != nil {
			return fmt.Errorf("参数必须为数字")
		}
	case "D":
		if _, err := time.Parse("2006-01-02", value); err != nil {
			return fmt.Errorf("参数日期无效")
		}
	case "B":
		if parameter && value != "true" && value != "false" && value != "Y" && value != "N" {
			return fmt.Errorf("布尔参数无效")
		}
	case "S":
	default:
		return fmt.Errorf("参数类型无效")
	}
	if length > 0 && len([]rune(value)) > length {
		return fmt.Errorf("参数超过最大长度")
	}
	return nil
}
