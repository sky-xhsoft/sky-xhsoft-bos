package published

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/jackc/pgx/v5"

	"xh-sky/server/internal/meta"
)

func virtualSourceIssues(s Snapshot, physical fieldSet) []Issue {
	var issues []Issue
	for _, form := range s["sys_table"] {
		name := strings.ToLower(text(form["name"]))
		key := text(form["source_key"])
		expected := meta.FavoriteSource(name)
		add := func(field, reason string) {
			issues = append(issues, recordIssue("sys_table", form, name, field, reason))
		}
		if expected == "" && key == "" && form["source_props"] == nil {
			continue
		}
		if key == "" || key != expected {
			add("source_key", "来源未登记或与固定表单契约不相容")
			continue
		}
		props, _ := json.Marshal(form["source_props"])
		if !meta.ValidSourceProps(key, props) {
			add("source_props", "来源契约须声明数值版本 1")
		}
		if physical[name] != nil || integer(form["realtable_id"]) != 0 || integer(form["parent_table_id"]) != 0 ||
			text(form["filter"]) != "" || text(form["url"]) != "" || form["istree"] == "Y" || form["ismenuobj"] == "Y" {
			add("source_key", "收藏来源仅支持独立虚拟表单与受管目录")
		}
		if strings.Trim(text(form["mask"]), "AMDQ") != "" {
			add("mask", "收藏来源仅支持 AMDQ")
		}
		types, create, update := meta.FavoriteFields(key)
		seen := map[string]bool{}
		for _, c := range s["sys_column"] {
			if integer(c["sys_table_id"]) != integer(form["id"]) || c["isactive"] != "Y" {
				continue
			}
			field := strings.ToLower(text(c["dbname"]))
			mask := text(c["mask"])
			bad := seen[field] || types[field] != meta.FavoriteFieldType(text(c["coltype"])) ||
				!fieldMaskRE.MatchString(mask) || integer(c["ref_column_id"]) != 0 || integer(c["action_id"]) != 0 ||
				text(c["filter"]) != "" || text(c["sequencename"]) != "" || text(c["summethod"]) != "" ||
				!strings.EqualFold(text(c["obtainmanner"]), "bypage")
			if len(mask) == 10 {
				bad = bad || mask[1] == '1' && !strings.Contains(" "+create+" ", " "+field+" ") ||
					mask[3] == '1' && !strings.Contains(" "+update+" ", " "+field+" ")
			}
			if bad {
				issues = append(issues, recordIssue("sys_column", c, name, "dbname", "字段或写入掩码与收藏来源契约不相容"))
			}
			seen[field] = true
		}
		for field := range types {
			if !seen[field] {
				add("source_key", "收藏来源缺少启用字段："+field)
			}
		}
		for _, r := range s["sys_refbytable"] {
			id := integer(form["id"])
			if r["isactive"] == "Y" && (integer(r["sys_table_id"]) == id || integer(r["sys_refby_table_id"]) == id) {
				add("source_key", "收藏来源不支持主从关系")
				break
			}
		}
	}
	return issues
}

func restoreFavoriteForms(ctx context.Context, tx pgx.Tx, s Snapshot) (Snapshot, error) {
	if _, current := s["favorite_forms_1044"]; current {
		return s, nil
	}
	var ready bool
	if err := tx.QueryRow(ctx, "select to_regprocedure('public.xhsky_favorite_compat(jsonb)') is not null").Scan(&ready); err != nil || !ready {
		return s, err
	}
	var raw []byte
	if err := tx.QueryRow(ctx, "select public.xhsky_favorite_compat($1::jsonb)", s).Scan(&raw); err != nil {
		return nil, err
	}
	var upgraded Snapshot
	err := decodeSnapshot(raw, &upgraded)
	return upgraded, err
}
