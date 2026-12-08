package app

import "context"

// OptionStyle is data only: clients must map CSSClass through a fixed whitelist.
type OptionStyle struct {
	Value    string `json:"value"`
	Label    string `json:"label"`
	CSSClass string `json:"cssclass"`
}

// Called after secureModel and reference-chain compilation. Business readers need
// no dictionary administration permission, just as they already receive option labels.
func (a *App) listOptionStyles(ctx context.Context, m *Model) error {
	m.OptionStyles = nil
	groups := []int64{}
	seen := map[int64]bool{}
	for _, f := range m.Fields {
		if f.OptionGroup == 0 || f.Reference != 0 || f.Password || f.Obtain == "password" || f.Expr == "" ||
			len(f.Mask) != 10 || (f.Mask[4] != '1' && f.Mask[5] != '1') || seen[f.OptionGroup] {
			continue
		}
		seen[f.OptionGroup] = true
		groups = append(groups, f.OptionGroup)
	}
	if len(groups) == 0 {
		return nil
	}
	rows, err := a.db(ctx).Query(ctx, `select sys_limitvalue_group_id,value,coalesce(description,value),cssclass
 from xhsky_meta_runtime.sys_limitvalue where sys_limitvalue_group_id=any($1) and nullif(btrim(cssclass),'') is not null
 order by sys_limitvalue_group_id,orderno nulls last,id`, groups)
	if err != nil {
		return err
	}
	defer rows.Close()
	m.OptionStyles = map[int64][]OptionStyle{}
	for rows.Next() {
		var group int64
		var style OptionStyle
		if err := rows.Scan(&group, &style.Value, &style.Label, &style.CSSClass); err != nil {
			return err
		}
		m.OptionStyles[group] = append(m.OptionStyles[group], style)
	}
	return rows.Err()
}
