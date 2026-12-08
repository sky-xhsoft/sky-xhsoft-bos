// Package recordmerge defines the published contract for duplicate detection and merging.
package recordmerge

import (
	"fmt"
	"slices"
	"strings"
)

type Group struct {
	Mode   string            `json:"mode"`
	Effect string            `json:"effect"`
	Fields map[string]string `json:"fields"`
}
type Match struct {
	Groups []Group `json:"groups"`
}
type Relation struct {
	Table  string `json:"table"`
	Field  string `json:"field"`
	Policy string `json:"policy"`
}
type Merge struct {
	Keep          string            `json:"keep"`
	Fields        map[string]string `json:"fields"`
	Relations     []Relation        `json:"relations"`
	MergeAction   int64             `json:"merge_action"`
	ArchiveAction int64             `json:"archive_action"`
}
type Field struct {
	Writable  bool
	Reference string
}
type Forms map[string]map[string]Field

func (m Match) Validate(fields map[string]Field) error {
	if len(m.Groups) == 0 || len(m.Groups) > 32 {
		return fmt.Errorf("需要 1 至 32 个匹配组")
	}
	for _, g := range m.Groups {
		if !slices.Contains([]string{"any", "all"}, g.Mode) || !slices.Contains([]string{"warn", "block"}, g.Effect) || len(g.Fields) == 0 || len(g.Fields) > 32 {
			return fmt.Errorf("匹配组模式、处理方式或字段数无效")
		}
		for k, n := range g.Fields {
			if _, ok := fields[k]; !ok || !slices.Contains([]string{"trim", "fold", "phone", "email"}, n) {
				return fmt.Errorf("无效匹配字段或归一化方式：%s", k)
			}
		}
	}
	return nil
}
func (m Merge) Validate(table string, forms Forms, action func(int64) bool) error {
	if !slices.Contains([]string{"selected", "lowest_id"}, m.Keep) || !action(m.MergeAction) || !action(m.ArchiveAction) || m.ArchiveAction == m.MergeAction {
		return fmt.Errorf("请选择保留策略及本表两个不同的启用受管动作")
	}
	for k, p := range m.Fields {
		if !forms[table][k].Writable || !slices.Contains([]string{"source", "target", "choose", "fill", "reject"}, p) {
			return fmt.Errorf("无效合并字段或取舍策略：%s", k)
		}
	}
	seen := map[string]bool{}
	for _, r := range m.Relations {
		k := r.Table + "." + r.Field
		f := forms[r.Table][r.Field]
		if seen[k] || f.Reference != table || !slices.Contains([]string{"move", "history", "reject"}, r.Policy) || r.Policy == "move" && !f.Writable {
			return fmt.Errorf("无效或重复的入向关系：%s", k)
		}
		seen[k] = true
	}
	return nil
}
func Pick(policy, choice string, source, target *string) (bool, error) {
	switch policy {
	case "choose":
		if choice != "source" && choice != "target" {
			return false, fmt.Errorf("请选择字段来源")
		}
		return choice == "source", nil
	case "source":
		return true, nil
	case "target":
		return false, nil
	case "fill":
		return (target == nil || strings.TrimSpace(*target) == "") && source != nil, nil
	case "reject":
		if source != nil && target != nil && *source != *target {
			return false, fmt.Errorf("字段取值冲突")
		}
		return target == nil && source != nil, nil
	}
	return false, fmt.Errorf("未知策略")
}
