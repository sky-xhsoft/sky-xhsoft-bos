package published

import (
	"encoding/hex"
	"strings"
	"xh-sky/server/internal/jrxml"
)

func validateReports(s Snapshot) []Issue {
	issues := []Issue{}
	reports := index(s["re_report"])
	for _, table := range []string{"re_report", "re_print_template"} {
		templates := index(s[table])
		for _, row := range templates {
			if row["isactive"] != "Y" || integer(row["master_template_id"]) == 0 {
				continue
			}
			master := templates[integer(row["master_template_id"])]
			if master["isactive"] != "Y" || master["ismaster"] != "Y" || master["reporttype"] != row["reporttype"] || table == "re_report" && (integer(master["master_template_id"]) != 0 || integer(master["sys_table_id"]) != 0) {
				issues = append(issues, recordIssue(table, row, table, "master_template_id", "请选择已启用且符合类型和归属要求的主模板"))
			}
		}
	}
	for _, table := range []string{"bc_report_file", "bc_ba_template_file"} {
		for _, row := range s[table] {
			raw, err := hex.DecodeString(strings.TrimPrefix(text(row["content"]), `\x`))
			if err == nil && table == "bc_report_file" && reports[integer(row["report_id"])]["ismaster"] == "Y" {
				raw, err = jrxml.ExpandMaster(raw, jrxml.MasterContext{
					Name: "master", Description: "表", Company: "租户", Fields: []jrxml.MasterField{{Name: "name", Label: "名称"}},
				})
			}
			if err == nil {
				_, err = jrxml.Parse(raw)
			}
			if err != nil {
				issue := Issue{Table: table, Field: rowKey(row), Reason: "模板不能编译：" + err.Error()}
				if table == "bc_report_file" {
					issue.RecordTable, issue.RecordID = "re_report", integer(row["report_id"])
				} else {
					issue.RecordTable, issue.RecordID = "re_v_cxtab", integer(row["cxtab_id"])
				}
				issues = append(issues, issue)
			}
		}
	}
	return issues
}
