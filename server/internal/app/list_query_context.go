package app

import (
	"fmt"
	"net/http"
	"strings"

	"xh-sky/server/internal/meta"
)

type preparedListQuery struct {
	referencePicker bool
	where           string
	args            []any
	order           string
	page            int
	size            int
	// start is the original row offset (pc.scrollPage): -1 = last page, i.e. the last
	// size rows; -2 = not given (page-based callers).
	start int
}

// prepareListQuery is shared by ordinary list reads and A's scope inspection.
// Keep parent constraints and future row-policy compilation in this one place.
func (a *App) prepareListQuery(r *http.Request, m *Model) (*preparedListQuery, error) {
	q := r.URL.Query()
	page, e := bound(q.Get("page"), 1, 1000000)
	if e != nil {
		return nil, e
	}
	size, e := bound(q.Get("page_size"), 20, 100)
	if e != nil {
		return nil, e
	}
	start := -2
	if raw := q.Get("start"); raw != "" {
		if _, e := fmt.Sscan(raw, &start); e != nil || start < -1 || start > 100000000 {
			return nil, fail(400, "起始行无效")
		}
	}
	where, args, e := a.compileSelectionFilter(r, m, q)
	if e != nil {
		return nil, e
	}
	refField, record, e := a.referenceContext(r, m.Name)
	if e != nil {
		return nil, e
	}
	scope, scopeArgs, e := a.referenceReadScope(r, m.Name, refField, len(args))
	if e != nil {
		return nil, e
	}
	where += " AND " + scope
	args = append(args, scopeArgs...)
	refWhere, refArgs, e := a.referenceCondition(r, refField, m.Name, record, len(args))
	if e != nil {
		return nil, e
	}
	where += " AND " + refWhere
	if refField != nil && meta.HasColumn(m.Name, "isactive") {
		where += " AND isactive='Y'"
	}
	args = append(args, refArgs...)
	f, pid, e := a.parent(r, m)
	if e != nil {
		return nil, e
	}
	if f != nil {
		args = append(args, pid)
		where += " AND " + f.Expr + fmt.Sprintf("=$%d", len(args))
	}
	order, args, e := a.listOrder(r, m, q.Get("sort"), q.Get("direction"), args)
	if e != nil {
		return nil, e
	}
	return &preparedListQuery{referencePicker: refField != nil || q.Get("reference_labels") == "1", where: where, args: args, order: order, page: page, size: size, start: start}, nil
}

const templateOrder = "re_cxtab_category_id,orderno"

func effectiveListSort(m *Model, sort, direction string) (string, string) {
	if sort == "" {
		sort = "id"
		if f := m.field("orderno"); f != nil && f.Expr != "" {
			sort = "orderno"
			if category := m.field("re_cxtab_category_id"); m.Name == reportTemplate && category != nil && category.Expr != "" &&
				len(m.propsOrder) == 2 && m.propsOrder[0] == (layoutOrder{C: "RE_V_CXTAB.RE_CXTAB_CATEGORY_ID", T: true}) &&
				m.propsOrder[1] == (layoutOrder{C: "RE_V_CXTAB.ORDERNO", T: true}) {
				sort, direction = templateOrder, "asc,asc"
			}
		}
	}
	return sort, direction
}

// Compile each published sort expression independently. The comma-separated wire
// format preserves A's frozen query context and existing single-column callers.
func (a *App) listOrder(r *http.Request, m *Model, sort, direction string, args []any) (string, []any, error) {
	sort, direction = effectiveListSort(m, sort, direction)
	keys := strings.Split(sort, ",")
	directions := strings.Split(direction, ",")
	if direction != "" && len(directions) != len(keys) {
		return "", nil, fail(400, "排序字段与方向数量不一致")
	}
	if len(keys) > len(m.Fields) {
		return "", nil, fail(400, "排序字段数量无效")
	}
	seen := map[string]bool{}
	orders := []string{}
	for i, key := range keys {
		if seen[key] {
			return "", nil, fail(400, "排序字段重复")
		}
		seen[key] = true
		f := m.field(key)
		if f == nil || f.Expr == "" {
			return "", nil, fail(400, "排序字段未发布")
		}
		dir := "ASC"
		if direction != "" {
			switch directions[i] {
			case "asc":
			case "desc":
				dir = "DESC"
			default:
				return "", nil, fail(400, "排序方向无效")
			}
		}
		expr := f.Expr
		// AD_CXTAB.PROPS names the category FK itself. A direct header sort
		// still follows the reference's displayed name as on the old list.
		rawCategory := m.Name == reportTemplate && sort == templateOrder && key == "re_cxtab_category_id" && dir == "ASC"
		if !rawCategory && meta.TableName(referenceTargetID(f.Reference)) != "" {
			var err error
			expr, args, err = a.referenceSort(r, m, *f, args)
			if err != nil {
				return "", nil, err
			}
		}
		orders = append(orders, expr+" "+dir+" NULLS LAST")
	}
	if !seen["id"] {
		orders = append(orders, "id ASC")
	}
	return strings.Join(orders, ","), args, nil
}
