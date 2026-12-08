package published

import (
	"bytes"
	"encoding/json"
	"strings"

	"xh-sky/server/internal/managedaction"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/recordmerge"
	"xh-sky/server/migrations"
)

func recordMergeIssues(s Snapshot, physical fieldSet) []Issue {
	if len(s["sys_match_rule"])+len(s["sys_merge_rule"]) == 0 {
		return nil
	}
	tables, columns, actions := index(s["sys_table"]), index(s["sys_column"]), index(s["sys_action"])
	forms := recordmerge.Forms{}
	name := func(id any) string { return strings.ToLower(text(tables[integer(id)]["name"])) }
	for _, t := range tables {
		n := name(t["id"])
		if t["isactive"] == "Y" && meta.ValidIdentifier(n) && physical.has(n, "id") && !migrations.ForbiddenTable(n) {
			forms[n] = map[string]recordmerge.Field{}
		}
	}
	for _, c := range columns {
		n, k := name(c["sys_table_id"]), strings.ToLower(text(c["dbname"]))
		if forms[n] == nil || c["isactive"] != "Y" || !meta.ValidIdentifier(k) || !physical.has(n, k) || migrations.SensitiveColumn(k) || c["obtainmanner"] == "password" {
			continue
		}
		var props map[string]any
		_ = json.Unmarshal([]byte(text(c["props"])), &props)
		if v := strings.ToLower(text(props["ispassword"])); v == "true" || v == "y" {
			continue
		}
		f := recordmerge.Field{}
		ref := columns[integer(c["ref_column_id"])]
		if strings.EqualFold(text(ref["dbname"]), "id") && ref["isactive"] == "Y" {
			f.Reference = name(ref["sys_table_id"])
		}
		mask := text(c["mask"])
		f.Writable = !managedaction.Protected(k) && k != "isactive" && c["modifiable"] == "Y" && len(mask) == 10 && mask[2:4] == "11" && managedaction.ControlledObtain(text(c["obtainmanner"]))
		forms[n][k] = f
	}
	var issues []Issue
	for _, kind := range []string{"sys_match_rule", "sys_merge_rule"} {
		for _, row := range s[kind] {
			id := integer(row["sys_table_id"])
			n := name(id)
			raw, _ := json.Marshal(row["definition"])
			decoder := json.NewDecoder(bytes.NewReader(raw))
			decoder.DisallowUnknownFields()
			var err error
			if forms[n] == nil {
				issues = append(issues, recordIssue(kind, row, n, "sys_table_id", "规则须属于已启用表单"))
				continue
			}
			if kind == "sys_match_rule" {
				var m recordmerge.Match
				if err = decoder.Decode(&m); err == nil {
					err = m.Validate(forms[n])
				}
			} else {
				var m recordmerge.Merge
				if err = decoder.Decode(&m); err == nil {
					err = m.Validate(n, forms, func(id2 int64) bool {
						a := actions[id2]
						var options managedaction.Options
						raw, _ := json.Marshal(a["managed_options"])
						if json.Unmarshal(raw, &options) != nil {
							return false
						}
						for _, p := range options.Parameters {
							known := p.Key == "source" || p.Key == "target"
							if p.Required && !known || known && p.Table != "" && p.Table != n {
								return false
							}
						}
						return a["actiontype"] == "managed" && a["isactive"] == "Y" && integer(a["sys_table_id"]) == id
					})
				}
			}
			if err != nil {
				issues = append(issues, recordIssue(kind, row, n, "definition", err.Error()))
			}
		}
	}
	return issues
}
