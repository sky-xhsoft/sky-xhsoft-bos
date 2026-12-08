package published

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

type Change struct {
	Kind     string `json:"kind"`
	Relation string `json:"relation"`
	Table    string `json:"table"`
	Field    string `json:"field,omitempty"`
	ID       string `json:"id"`
}
type ChangeCount struct {
	Added   int `json:"added"`
	Changed int `json:"changed"`
	Deleted int `json:"deleted"`
}

type ChangeSummary map[string]ChangeCount

type UpgradeConflict struct {
	Migration string   `json:"migration"`
	Relation  string   `json:"relation"`
	RecordID  int64    `json:"record_id"`
	Skipped   []string `json:"skipped"`
	Reason    string   `json:"reason"`
}

type HistoryEntry struct {
	Version          int64             `json:"version"`
	PublishedAt      time.Time         `json:"published_at"`
	Publisher        string            `json:"publisher"`
	Summary          ChangeSummary     `json:"summary"`
	UpgradeConflicts []UpgradeConflict `json:"upgrade_conflicts,omitempty"`
}

type Status struct {
	Current Version        `json:"current"`
	Count   int            `json:"count"`
	Changes []Change       `json:"changes"`
	Summary ChangeSummary  `json:"summary"`
	Page    int            `json:"page"`
	Pages   int            `json:"pages"`
	History []HistoryEntry `json:"history,omitempty"`
}

func Summarize(changes []Change) ChangeSummary {
	out := ChangeSummary{}
	for _, change := range changes {
		group := "other"
		switch change.Relation {
		case "sys_table", "sys_column", "sys_refbytable", "sys_action":
			group = change.Relation
		}
		count := out[group]
		switch change.Kind {
		case "新增":
			count.Added++
		case "修改":
			count.Changed++
		case "删除":
			count.Deleted++
		}
		out[group] = count
	}
	return out
}

func (s *Status) Paginate(page int) {
	const size = 12
	s.Pages = max(1, (s.Count+size-1)/size)
	s.Page = max(1, min(s.Pages, page))
	start := (s.Page - 1) * size
	s.Changes = s.Changes[start:min(s.Count, start+size)]
}

func History(ctx context.Context, db security.DB) ([]HistoryEntry, error) {
	var ready bool
	if err := db.QueryRow(ctx, "select to_regclass('public.xhsky_form_upgrade') is not null").Scan(&ready); err != nil {
		return nil, err
	}
	conflicts := "'[]'::jsonb"
	if ready {
		conflicts = `(select coalesce(jsonb_agg(jsonb_build_object('migration',u.migration,'relation',u.relation_name,
			'record_id',u.record_id,'skipped',u.skipped,'reason',u.reason)
			order by u.migration,u.relation_name,u.record_id), '[]')
		 from public.xhsky_form_upgrade u where u.reason is not null and u.publication_version=p.version)`
	}
	rows, err := db.Query(ctx, `select version,published_at,publisher,change_summary,`+conflicts+`
		from xhsky_meta_published p order by version desc limit 10`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []HistoryEntry{}
	for rows.Next() {
		var entry HistoryEntry
		if err = rows.Scan(&entry.Version, &entry.PublishedAt, &entry.Publisher, &entry.Summary, &entry.UpgradeConflicts); err != nil {
			return nil, err
		}
		out = append(out, entry)
	}
	return out, rows.Err()
}

func rowKey(row map[string]any) string {
	if id, ok := row["id"]; ok {
		return text(id)
	}
	keys := []string{}
	for _, key := range []string{"user_id", "group_id", "sys_directory_id", "table_name", "process_id", "version", "table_id", "report_id", "cxtab_id"} {
		if v, ok := row[key]; ok {
			keys = append(keys, key+"="+text(v))
		}
	}
	return fmt.Sprint(keys)
}
func stable(relation string, row map[string]any) string {
	out := map[string]any{}
	for k, v := range row {
		switch k {
		case "creationdate", "modifieddate", "modifierid", "version":
			continue
		}
		out[k] = v
	}
	normalizePolicyProperties(relation, out)
	b, _ := json.Marshal(out)
	return string(b)
}
func Diff(before, after Snapshot) []Change {
	out := []Change{}
	tables := index(after["sys_table"])
	for id, t := range index(before["sys_table"]) {
		if tables[id] == nil {
			tables[id] = t
		}
	}
	relations := map[string]bool{}
	for t := range before {
		relations[t] = true
	}
	for t := range after {
		relations[t] = true
	}
	for relation := range relations {
		if !meta.IsConfiguration(relation) || relation == "ad_v_column" {
			continue
		} // derived aliases share their source changes
		old, next := map[string]map[string]any{}, map[string]map[string]any{}
		for _, row := range before[relation] {
			old[rowKey(row)] = row
		}
		for _, row := range after[relation] {
			next[rowKey(row)] = row
		}
		add := func(kind, id string, row map[string]any) {
			c := Change{Kind: kind, Relation: relation, Table: relation, ID: id}
			switch relation {
			case "sys_table":
				c.Table = text(row["name"])
			case "sys_column":
				c.Table = text(tables[integer(row["sys_table_id"])]["name"])
				c.Field = text(row["dbname"])
			case "sys_refbytable":
				c.Table = text(tables[integer(row["sys_table_id"])]["name"])
				c.Field = text(tables[integer(row["sys_refby_table_id"])]["name"])
			case "sys_action":
				c.Table = text(tables[integer(row["sys_table_id"])]["name"])
				c.Field = text(row["name"])
			}
			if c.Table == "" {
				c.Table = relation
			}
			out = append(out, c)
		}
		for id, row := range next {
			if old[id] == nil {
				add("新增", id, row)
			} else if stable(relation, row) != stable(relation, old[id]) {
				add("修改", id, row)
			}
		}
		for id, row := range old {
			if next[id] == nil {
				add("删除", id, row)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		return a.Relation+a.Table+a.Field+a.ID < b.Relation+b.Table+b.Field+b.ID
	})
	return out
}
func Inspect(ctx context.Context, db security.DB) (Status, error) {
	var result Status
	current, err := Current(ctx, db)
	if err != nil && err != pgx.ErrNoRows {
		return result, err
	}
	result.Current = current
	before := Snapshot{}
	var raw []byte
	if current.Version > 0 {
		if err = db.QueryRow(ctx, "select snapshot from xhsky_meta_published where version=$1", current.Version).Scan(&raw); err != nil {
			return result, err
		}
		if err = decodeSnapshot(raw, &before); err != nil {
			return result, err
		}
	}
	after, err := Capture(ctx, db)
	if err != nil {
		return result, err
	}
	result.Changes = Diff(before, after)
	result.Count = len(result.Changes)
	result.Summary = Summarize(result.Changes)
	return result, nil
}
