package store

import (
	"fmt"
	"regexp"
	"strings"
)

const historicalBaselineSHA256 = "a1d2dda13047ee92d38c4a5f9b1218e3326f12842e69132acbd9a5efceb36f96"

var baselineSection = regexp.MustCompile(`(?m)^--\n-- (Data for )?Name: ([^\n]+); Type: ([^\n]+); Schema: ([^\n]+); Owner: -\n--\n`)
var baselineTeacherMenuRows = regexp.MustCompile(`(?m)^\t\((181800|18190[1-5]),[^\n]+,\n`)

// systemBaseline replays the system part of the immutable pg_dump baseline.
// It runs only before the baseline is recorded and never removes installed data.
func systemBaseline(raw, checksum string) (string, error) {
	if checksum != historicalBaselineSHA256 {
		return "", fmt.Errorf("cannot split teacher sample from an unrecognized baseline")
	}
	sections := baselineSection.FindAllStringSubmatchIndex(raw, -1)
	var system strings.Builder
	system.Grow(len(raw))
	system.WriteString(raw[:sections[0][0]])
	for i, section := range sections {
		end := len(raw)
		if i+1 < len(sections) {
			end = sections[i+1][0]
		}
		isData := section[2] >= 0
		name := raw[section[4]:section[5]]
		kind := raw[section[6]:section[7]]
		schema := raw[section[8]:section[9]]
		if teacherBaselineSection(schema, name, kind, isData) {
			continue
		}
		sql := raw[section[0]:end]
		if isData && schema == "public" && (name == "ad_subsystem" || name == "ad_tablecategory") {
			sql = baselineTeacherMenuRows.ReplaceAllString(sql, "")
		}
		system.WriteString(sql)
	}
	return system.String(), nil
}

func teacherBaselineSection(schema, name, kind string, isData bool) bool {
	switch schema {
	case "public":
		if strings.HasPrefix(strings.TrimPrefix(name, "TABLE "), "t_") {
			return true
		}
		return isData && (name == "ad_accordion" || name == "ad_user_attr")
	case "bos_legacy":
		switch name {
		case "cx14_teacher_reports(bytea, bytea, bytea)", "cx3_control_demo_all()", "cx3_control_inline_one_to_one()",
			"cx3_teacher_one_to_one()", "t_teacher_controls()", "t_teacher_demo()":
			return true
		case "dispatch_outbox":
			return isData
		case "dispatch_outbox_id_seq":
			return kind == "SEQUENCE SET"
		}
	}
	return false
}
