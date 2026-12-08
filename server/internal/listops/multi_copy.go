package listops

import (
	"context"
	"encoding/json"
	"math/big"
	"strings"
)

func perRowCopy(p Plan) bool {
	return p.Kind == "copy" && p.Strategy == "per-row" && len(p.Query.IDs) > 1
}

func prepareMultiCopyDraft(draft map[string]any, p Plan) {
	// A writable order number is suggested next to its source. Do not allocate a
	// database sequence or reuse a source value that the list did not project.
	for _, field := range p.Fields {
		if field.Key == "orderno" && field.Type == "number" && field.Create {
			n, ok := new(big.Rat).SetString(CellText(draft[field.Key]))
			if !ok {
				n = new(big.Rat)
			}
			n.Add(n, big.NewRat(1, 1))
			places, _ := n.FloatPrec()
			draft[field.Key] = json.Number(n.FloatString(places))
			break
		}
	}
	for _, key := range p.CopyUnique {
		draft[key] = nil
	}
}

func (e *Engine) validateMultiCopyRow(ctx context.Context, p Plan, row PlanRow, mutation Mutation) error {
	for _, key := range p.CopyUnique {
		label := key
		for _, f := range p.Fields {
			if f.Key == key {
				label = f.Label
				break
			}
		}
		if strings.TrimSpace(CellText(mutation.Values[key])) == "" {
			return Reject(422, label+"须唯一，请填写")
		}
		match, err := e.Kernel.Match(ctx, p.Table, mutation.Values, [][]string{{key}})
		if err != nil {
			return err
		}
		if match != nil {
			return Reject(422, label+"已存在，请重新填写")
		}
	}
	if mutation.IncludeDetails {
		kernel, ok := e.Kernel.(DetailKernel)
		if !ok {
			return Reject(501, "当前服务不支持同时复制明细")
		}
		_, err := kernel.Details(ctx, p.Table, row.Record.ID, true)
		return err
	}
	return nil
}
