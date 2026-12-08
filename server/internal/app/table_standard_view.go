package app

import (
	"sort"
	"strings"
)

// layoutOrder is identical to Layout.Orders' element type.
type layoutOrder = struct {
	C string `json:"c"`
	T bool   `json:"t"`
}

// appendStandardView adds the original meta default (QueryListConfigManager.getMetaDefault,
// "标准视图", id 0) when the table stores none: conditions are the indexed columns
// (SYS_COLUMN.ISINDEXED, 第3项), the list candidates include QUERY_LIST / child-list columns (mask indices 4 / 5),
// and the order is ORDERNO ascending when the table has it.
func appendStandardView(m *Model) {
	for _, l := range m.Layouts {
		if l.ID == 0 {
			return
		}
	}
	fields := append([]Field{}, m.Fields...)
	sort.SliceStable(fields, func(i, j int) bool { return fields[i].OrderNo < fields[j].OrderNo })
	prefix := strings.ToUpper(m.Name) + "."
	view := Layout{ID: 0, Name: "DEFAULT", Conditions: []Selection{}, Selections: []Selection{}, Orders: []layoutOrder{}}
	for _, f := range fields {
		if !f.Physical || f.Key == "id" {
			continue
		}
		if f.Indexed {
			view.Conditions = append(view.Conditions, Selection{C: prefix + f.Original, D: f.Label, Key: f.Key})
		}
		if bit(f.Mask, 4) || bit(f.Mask, 5) {
			view.Selections = append(view.Selections, Selection{C: prefix + f.Original, D: f.Label, Key: f.Key})
		}
		if strings.EqualFold(f.Original, "ORDERNO") && len(m.propsOrder) == 0 {
			view.Orders = append(view.Orders, layoutOrder{C: prefix + f.Original, T: true})
		}
		// PROPS ak2: the second input key joins the list (AjaxUtils.addSelection).
		if m.ak2 != "" && strings.EqualFold(f.Original, m.ak2) && !bit(f.Mask, 4) && !bit(f.Mask, 5) {
			view.Selections = append(view.Selections, Selection{C: prefix + f.Original, D: f.Label, Key: f.Key})
		}
	}
	// PROPS orderby replaces the ORDERNO default (QueryListConfigManager).
	view.Orders = append(view.Orders, m.propsOrder...)
	if len(view.Selections) == 0 {
		return
	}
	view.Revision = viewRevision(view)
	m.Layouts = append(m.Layouts, view)
}
