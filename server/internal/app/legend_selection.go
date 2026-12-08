package app

import (
	"context"
	"net/http"
	"strings"

	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

type legendChoice struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// Maintenance reads draft choices. Runtime styling always uses the published model.
func tableLegendChoices(ctx context.Context, db security.DB, id int64) ([]legendChoice, error) {
	rows, err := db.Query(ctx, `select lower(c.dbname),c.description || '（' || lower(c.dbname) || '）'
 from sys_column c where c.sys_table_id=$1 and c.isactive='Y'
 and c.sys_limitvalue_group_id is not null and c.ref_column_id is null
 and coalesce(c.obtainmanner,'')<>'password'
 and lower(c.dbname) ~ '^[a-z_][a-z0-9_]*$'
 and exists(select 1 from sys_limitvalue v where v.sys_limitvalue_group_id=c.sys_limitvalue_group_id
   and nullif(btrim(v.cssclass),'') is not null)
 order by c.orderno nulls last,c.id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	choices := []legendChoice{}
	for rows.Next() {
		var c legendChoice
		if err = rows.Scan(&c.Value, &c.Label); err != nil {
			return nil, err
		}
		choices = append(choices, c)
	}
	return choices, rows.Err()
}

func (a *App) legendChoices(w http.ResponseWriter, r *http.Request) error {
	if r.PathValue("table") != "sys_table" {
		return fail(404, "此表不支持图例配置")
	}
	m, err := a.load(r, "Q")
	if err != nil {
		return err
	}
	f := m.field("show_legends")
	if f == nil || !(bit(f.Mask, 2) || bit(f.Mask, 3)) {
		return fail(403, "字段不可访问")
	}
	id, err := rowID(r.PathValue("id"))
	if err != nil {
		return err
	}
	r = r.WithContext(meta.WithDraftData(r.Context()))
	if err = a.authorizeRecord(r, "sys_table", "Q", id); err != nil {
		return err
	}
	choices, err := tableLegendChoices(r.Context(), a.db(r.Context()), id)
	if err != nil {
		return err
	}
	write(w, 200, choices)
	return nil
}

func normalizeLegendSelection(ctx context.Context, db security.DB, id int64, raw string) (string, error) {
	choices, err := tableLegendChoices(ctx, db, id)
	if err != nil {
		return "", err
	}
	var old string
	if id != 0 {
		if err = db.QueryRow(ctx, "select coalesce(show_legends,'') from sys_table where id=$1", id).Scan(&old); err != nil {
			return "", err
		}
	}
	selected := map[string]bool{}
	for _, key := range strings.Split(raw, ",") {
		key = strings.TrimSpace(key)
		if key != "" {
			selected[key] = true
		}
	}
	values := []string{}
	for _, c := range choices {
		if selected[c.Value] {
			values = append(values, c.Value)
			delete(selected, c.Value)
		}
	}
	// Retain existing stale keys when editing; never turn a nonempty invalid selection into all.
	for _, key := range strings.Split(old, ",") {
		if selected[key] {
			values = append(values, key)
			delete(selected, key)
		}
	}
	if len(selected) > 0 {
		return "", fail(422, "显示图例只能选择本表中选项组带 CSS 的字段")
	}
	return strings.Join(values, ","), nil
}
