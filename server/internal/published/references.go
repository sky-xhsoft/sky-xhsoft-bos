package published

import (
	"context"
	"strings"

	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
	"xh-sky/server/migrations"
)

func validateReferenceConfiguration(ctx context.Context, db security.DB, s Snapshot, physical fieldSet) ([]Issue, error) {
	if _, enabled := s["sys_reference_label_field"]; !enabled {
		return nil, nil
	}
	aliases := map[int64]string{}
	rows, err := db.Query(ctx, "select distinct reference_id,source_key from public.xhsky_reference_source_legacy")
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var source string
		if err = rows.Scan(&id, &source); err != nil {
			rows.Close()
			return nil, err
		}
		aliases[id] = source
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	tables, columns := index(s["sys_table"]), index(s["sys_column"])
	categories, subsystems := index(s["sys_tablecategory"]), index(s["sys_subsystem"])
	var issues []Issue
	formActive := func(t map[string]any) bool {
		category := categories[integer(t["sys_tablecategory_id"])]
		return t["isactive"] == "Y" && category["isactive"] == "Y" &&
			subsystems[integer(category["sys_subsystem_id"])]["isactive"] == "Y"
	}
	checkField := func(c map[string]any, id int64) bool {
		key := strings.ToLower(text(c["dbname"]))
		name := strings.ToLower(text(tables[id]["name"]))
		return integer(c["sys_table_id"]) == id && c["isactive"] == "Y" &&
			meta.ValidIdentifier(key) && !migrations.SensitiveColumn(key) && physical.has(name, key)
	}
	positions := map[[2]int64]bool{}
	for _, l := range s["sys_reference_label_field"] {
		id := integer(l["sys_table_id"])
		t := tables[id]
		position := integer(l["position"])
		order := [2]int64{id, position}
		if position <= 0 || positions[order] {
			issues = append(issues, recordIssue("sys_reference_label_field", l, text(t["name"]), "position", "标签顺序必须是表内唯一的正整数"))
		}
		positions[order] = true
		if t["reference_label_configured"] != true || !checkField(columns[integer(l["sys_column_id"])], id) {
			issues = append(issues, recordIssue("sys_reference_label_field", l, text(t["name"]), "sys_column_id", "标签字段必须是本表已启用的物理字段"))
		}
	}
	refTarget := func(c map[string]any) int64 {
		if ref := columns[integer(c["ref_column_id"])]; ref != nil {
			return integer(ref["sys_table_id"])
		}
		if id := integer(c["reference_target_table_id"]); id > 0 {
			return id
		}
		return integer(object(c["xhsky_source"])["reference_table"])
	}
	for _, c := range s["sys_column"] {
		id := integer(c["sys_table_id"])
		form := tables[id]
		key := text(c["reference_source_key"])
		targetID, parentID := integer(c["reference_target_table_id"]), integer(c["reference_parent_column_id"])
		if c["isactive"] != "Y" || !formActive(form) {
			continue
		}
		target := tables[targetID]
		parent := columns[parentID]
		add := func(reason string) {
			issues = append(issues, recordIssue("sys_column", c, text(form["name"]), "reference_source_key", reason))
		}
		reference := integer(object(c["xhsky_source"])["reference_table"])
		if integer(c["ref_column_id"]) == 0 {
			if legacy := aliases[reference]; legacy != "" && key != legacy {
				add("旧引用标识需要相容的已登记候选来源")
				continue
			}
			if reference != 0 && aliases[reference] == "" && key != "" && (reference != targetID || key == meta.PhaseInstanceSource) {
				add("候选来源与已有引用目标不相容")
				continue
			}
		}
		if key == "" && targetID == 0 && parentID == 0 {
			continue
		}
		expected := meta.ReferenceSourceTarget(key)
		if expected == "" || !formActive(target) || !strings.EqualFold(text(target["name"]), expected) {
			add("候选来源与目标表不相容或目标已停用")
			continue
		}
		display := strings.TrimPrefix(strings.ToLower(text(c["displaytype"])), "obj_")
		if !checkField(c, id) || meta.Type(text(c["coltype"])) != "number" ||
			object(c["xhsky_source"])["multiple"] == true || display == "multiselect" || display == "checkbox-group" || display == "popup-multi" {
			add("候选来源需要单值数字物理字段")
		}
		if ref := columns[integer(c["ref_column_id"])]; ref != nil && (key == meta.PhaseInstanceSource || integer(ref["sys_table_id"]) != targetID) {
			add("候选来源与字段引用定义不相容")
		}
		if key == meta.GradeColumnSource {
			if parentID == integer(c["id"]) || !checkField(parent, id) || meta.Type(text(parent["coltype"])) != "number" ||
				!strings.EqualFold(text(tables[refTarget(parent)]["name"]), "sys_table") {
				add("字段等级候选需要本表中已启用的表引用父字段")
			}
		} else if parentID != 0 {
			add("该候选来源不接受父字段")
		}
	}
	return issues, nil
}
