package app

import (
	"fmt"
	"net/http"
	"regexp"
	"strconv"

	"xh-sky/server/internal/meta"
)

var parameterIndex = regexp.MustCompile(`\$(\d+)`)

func shiftParameters(sql string, offset int) string {
	return parameterIndex.ReplaceAllStringFunc(sql, func(value string) string {
		n, _ := strconv.Atoi(value[1:])
		return fmt.Sprintf("$%d", n+offset)
	})
}

func (a *App) referenceSort(r *http.Request, m *Model, f Field, args []any) (string, []any, error) {
	target := meta.TableName(referenceTargetID(f.Reference))
	if f.referenceSource != "" || target == "" || a.allow(r, target, "Q") != nil {
		return f.Expr, args, nil
	}
	tm, err := a.model(r.Context(), target)
	if err != nil {
		return "", nil, err
	}
	if err = a.secureModel(r, tm); err != nil {
		return "", nil, err
	}
	projection := shiftParameters(project(tm), len(args))
	args = append(args, tm.Args...)
	scope, more, err := a.scope(r, target, "Q", len(args))
	if err != nil {
		return "", nil, err
	}
	args = append(args, more...)
	// Correlate outside the target subquery so self references cannot shadow it.
	outer := f.Expr
	if f.Physical {
		outer = meta.Quote(m.Name) + "." + meta.Quote(f.Key)
	}
	order := "(select " + safeReferenceLabel(tm) + " from (select " + projection + " from " + meta.DataRelation(r.Context(), target) +
		" where " + scope + ") b_sorted_reference where b_sorted_reference.id=" + outer + ")"
	return order, args, nil
}
