package app

import (
	"net/http"
	"strings"

	"xh-sky/server/internal/meta"
)

// fullRangeSubtotal sums the readable SUMMETHOD=sum fields over the list's whole query
// (original QueryRequest.toFullRangeSubTotalSQL); the original only supports "sum".
func (a *App) fullRangeSubtotal(r *http.Request, m *Model, where string, args []any) (map[string]any, error) {
	keys, sums := []string{}, []string{}
	for _, f := range m.Fields {
		if f.SumMethod != "sum" || f.Expr == "" || f.Type != "number" || !bit(f.Mask, 4) {
			continue
		}
		keys = append(keys, f.Key)
		sums = append(sums, "sum("+f.Expr+")")
	}
	totals := map[string]any{}
	if len(keys) == 0 {
		return totals, nil
	}
	values := make([]any, len(keys))
	pointers := make([]any, len(keys))
	for i := range values {
		pointers[i] = &values[i]
	}
	sql := "select " + strings.Join(sums, ",") + " from " + meta.Quote(m.Name) + " where " + where
	if err := a.db(r.Context()).QueryRow(r.Context(), sql, args...).Scan(pointers...); err != nil {
		return nil, err
	}
	for i, key := range keys {
		totals[key] = values[i]
	}
	return totals, nil
}
