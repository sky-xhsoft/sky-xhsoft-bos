package app

import (
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/managedaction"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/recordmerge"
)

type matchInput struct {
	ID     int64          `json:"id"`
	Values map[string]any `json:"values"`
}
type matchResult struct {
	IDs   []int64 `json:"ids"`
	Block bool    `json:"block"`
}

func (a *App) matchRecords(w http.ResponseWriter, r *http.Request) error {
	r = r.WithContext(managedaction.RowContext(r.Context(), r.PathValue("table")))
	m, err := a.load(r, "Q")
	if err != nil {
		return err
	}
	var input matchInput
	if err = decode(w, r, &input); err != nil {
		return err
	}
	if input.ID != 0 {
		if err = a.authorizeRecord(r, m.Name, "Q", input.ID); err != nil {
			return err
		}
	}
	res, err := a.findMatches(r, a.db(r.Context()).(pgx.Tx), m, input, false)
	if err != nil {
		return err
	}
	write(w, 200, res)
	return nil
}
func (a *App) findMatches(r *http.Request, tx pgx.Tx, m *Model, in matchInput, blockingOnly bool) (matchResult, error) {
	res := matchResult{IDs: []int64{}}
	if !m.MatchEnabled {
		return res, nil
	}
	ctx := r.Context()
	var rule recordmerge.Match
	if err := tx.QueryRow(ctx, "select definition from xhsky_meta_runtime.sys_match_rule where sys_table_id=$1", m.ID).Scan(&rule); err != nil {
		return res, err
	}
	ids := map[int64]bool{}
	for _, g := range rule.Groups {
		if blockingOnly && g.Effect != "block" {
			continue
		}
		where, args, err := a.scope(r, m.Name, "Q", 0)
		if err != nil {
			return res, err
		}
		args = append(args, in.ID, m.Name)
		idArg := fmt.Sprintf("$%d", len(args)-1)
		formArg := fmt.Sprintf("$%d", len(args))
		table := meta.Quote(m.Name)
		var predicates []string
		for _, key := range slices.Sorted(maps.Keys(g.Fields)) {
			if !managedReadable(m.field(key)) {
				return res, fail(403, "缺少查重字段读取权限")
			}
			col := meta.Quote(key)
			input := "null::text"
			if in.ID != 0 {
				input = "(select " + col + "::text from " + table + " where id=" + idArg + ")"
			}
			if v, ok := in.Values[key]; ok {
				var value any
				if v != nil {
					value = str(v)
				}
				args = append(args, value)
				input = fmt.Sprintf("$%d::text", len(args))
			}
			args = append(args, g.Fields[key])
			mode := fmt.Sprintf("$%d", len(args))
			predicates = append(predicates, "xhsky_merge.normal("+col+"::text,"+mode+")=xhsky_merge.normal("+input+","+mode+")")
		}
		join := " OR "
		if g.Mode == "all" {
			join = " AND "
		}
		sql := "select id::bigint from " + table + " where (" + where + ") and id<>" + idArg + " and not exists(select from xhsky_merge.history h where h.form_name=" + formArg + " and h.source_id=" + table + ".id) and (" + strings.Join(predicates, join) + ") order by id limit 100"
		rows, err := tx.Query(ctx, sql, args...)
		if err != nil {
			return res, err
		}
		found, err := pgx.CollectRows(rows, pgx.RowTo[int64])
		if err != nil {
			return res, err
		}
		for _, id := range found {
			ids[id] = true
		}
		if len(found) > 0 && g.Effect == "block" {
			res.Block = true
		}
	}
	if len(ids) > 0 {
		res.IDs = slices.Sorted(maps.Keys(ids))
	}
	return res, nil
}
func (a *App) checkSavedMatch(r *http.Request, tx pgx.Tx, m *Model, id int64) error {
	if !m.MatchEnabled {
		return nil
	}
	var archived bool
	if err := tx.QueryRow(r.Context(), "select exists(select from xhsky_merge.history where form_name=$1 and source_id=$2)", m.Name, id).Scan(&archived); err != nil {
		return err
	}
	if archived {
		return nil
	}
	res, err := a.findMatches(r, tx, m, matchInput{ID: id}, true)
	if err != nil {
		return err
	}
	if res.Block {
		return fail(409, "匹配规则阻止保存：存在可见的重复记录")
	}
	return nil
}
