package app

import (
	"context"
	"github.com/jackc/pgx/v5"
	"net/http"

	"xh-sky/server/internal/meta"
)

type printRelationKey struct{}

type parentReader interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func (a *App) parent(r *http.Request, m *Model) (*Field, int64, error) {
	return a.parentUsing(r, m, a.db(r.Context()))
}
func (a *App) parentUsing(r *http.Request, m *Model, reader parentReader) (*Field, int64, error) {
	pt := r.URL.Query().Get("parent_table")
	pid := r.URL.Query().Get("parent_id")
	if pt == "" && pid == "" {
		return nil, 0, nil
	}
	id, e := rowID(pid)
	if e != nil {
		return nil, 0, e
	}
	if e = a.allow(r, pt, "Q"); e != nil {
		return nil, 0, e
	}
	pm, e := a.model(r.Context(), pt)
	if e != nil {
		return nil, 0, e
	}
	if e = a.authorizeRecord(r, pt, "Q", id); e != nil {
		return nil, 0, e
	}
	relation, _ := r.Context().Value(printRelationKey{}).(int64)
	for _, tab := range pm.Tabs {
		if tab.Table == m.Name && (relation == 0 || relation == tab.RelationID) {
			f := m.field(tab.ForeignKey)
			if f == nil || !f.Physical {
				return nil, 0, fail(400, "子表外键未发布")
			}
			var exists bool
			e = reader.QueryRow(r.Context(), "select exists(select 1 from "+meta.Quote(pt)+" where id=$1)", id).Scan(&exists)
			if e != nil {
				return nil, 0, e
			}
			if !exists {
				return nil, 0, fail(404, "父记录不存在")
			}
			return f, id, nil
		}
	}
	return nil, 0, fail(400, "没有此主从关系")
}
