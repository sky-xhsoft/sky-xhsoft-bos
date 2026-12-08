package listops

import "context"

type SampleInfo struct {
	Total     int    `json:"total"`
	Sort      string `json:"sort"`
	Direction string `json:"direction"`
}

type ExportSample struct {
	SampleInfo
	Rows []map[string]string `json:"rows"`
}

func (e *Engine) ExportSample(ctx context.Context, table string, query Query) (ExportSample, error) {
	out := ExportSample{Rows: []map[string]string{}}
	schema, err := e.require(ctx, table, "X")
	if err != nil {
		return out, err
	}
	query.Operation, query.Scope, query.IDs = "X", "result", nil
	query.Limit, query.Sample = 3, &out.SampleInfo
	records, err := e.Kernel.Query(ctx, table, query)
	if err != nil {
		return out, err
	}
	for _, record := range records {
		row := map[string]string{}
		for _, field := range schema.Fields {
			if field.ExportBlockReason(query.Parent != nil) != "" {
				continue
			}
			label, hasLabel := record.Values[field.Key+"__label"]
			cell := ExportValue(field, record.Values[field.Key], label, hasLabel)
			switch cell.Kind {
			case KindDate:
				row[field.Key] = cell.Time.Format("2006-01-02")
			case KindDateTime:
				row[field.Key] = cell.Time.Format("2006-01-02 15:04:05")
			default:
				row[field.Key] = cell.Text
			}
		}
		out.Rows = append(out.Rows, row)
	}
	return out, nil
}
