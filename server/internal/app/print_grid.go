package app

import (
	"context"
	"net/http"
	"sort"

	"xh-sky/server/internal/listops"
)

// The grid renderer still reads its own template and row permissions through
// the kernel. Both its picker and execution apply the published form binding.
type boundGridTemplates struct {
	listops.KernelTemplates
	bindings printBindings
}

func (g boundGridTemplates) List(ctx context.Context, form string) ([]listops.Record, error) {
	rows, err := g.KernelTemplates.List(ctx, form)
	if err != nil {
		return nil, err
	}
	visible := make([]listops.Record, 0, len(rows))
	rank := map[string]printBinding{}
	for _, r := range rows {
		b, ok := g.bindings.choice("list", "grid", number(r.ID), 0)
		if ok {
			r.Values["is_default"] = b.Default
			visible = append(visible, r)
			rank[r.ID] = b
		}
	}
	sort.SliceStable(visible, func(i, j int) bool {
		a, b := rank[visible[i].ID], rank[visible[j].ID]
		if a.Default != b.Default {
			return a.Default
		}
		if (a.ID == 0) != (b.ID == 0) {
			return a.ID != 0
		}
		return a.Priority < b.Priority
	})
	return visible, nil
}
func (g boundGridTemplates) Get(ctx context.Context, id string) (listops.Record, error) {
	b, ok := g.bindings.choice("list", "grid", number(id), 0)
	if !ok {
		return listops.Record{}, fail(422, "列表模板未绑定或已停用")
	}
	row, err := g.KernelTemplates.Get(ctx, id)
	if err != nil || b.Style == 0 {
		return row, err
	}
	style, err := g.KernelTemplates.Get(ctx, str(b.Style))
	if err != nil {
		return row, err
	}
	for _, key := range []string{"orientation", "layout_title"} {
		row.Values[key] = style.Values[key]
	}
	return row, nil
}
func (a *App) gridTemplates(r *http.Request, m *Model) (boundGridTemplates, error) {
	b, err := a.publishedPrintBindings(r, m.ID)
	return boundGridTemplates{listops.KernelTemplates{Kernel: listopsKernel{a, r}}, b}, err
}
