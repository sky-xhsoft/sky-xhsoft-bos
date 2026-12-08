// Package timerule compiles published reminder definitions and calculates civil-time occurrences.
package timerule

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"xh-sky/server/internal/fieldcalc"
	"xh-sky/server/internal/formrules"
	"xh-sky/server/internal/meta"
)

type Definition struct {
	EventKey        string   `json:"event_key,omitempty"`
	TemplateRef     int64    `json:"template_ref,omitempty"`
	Subject         string   `json:"subject,omitempty"`
	Disabled        bool     `json:"disabled,omitempty"`
	AnchorDate      string   `json:"anchor_date,omitempty"`
	AnchorField     string   `json:"anchor_field,omitempty"`
	AnchorFields    []string `json:"anchor_fields,omitempty"`
	AnchorPick      string   `json:"anchor_pick,omitempty"`
	Zone            string   `json:"timezone"`
	Offset          int      `json:"offset,omitempty"`
	OffsetField     string   `json:"offset_field,omitempty"`
	Before          bool     `json:"before,omitempty"`
	Unit            string   `json:"unit"`
	Period          string   `json:"period"`
	Condition       string   `json:"condition,omitempty"`
	Recipient       string   `json:"recipient,omitempty"`
	Message         string   `json:"message,omitempty"`
	EscalateMinutes int      `json:"escalate_minutes,omitempty"`
	EscalateTo      string   `json:"escalate_to,omitempty"`
	ActionID        int64    `json:"action_id,omitempty"`
}

type Hop struct{ Table, Field string }
type Plan struct {
	Definition
	Form, Storage, Code, Predicate string
	Arguments, Fields              []string
	RecipientPath, EscalationPath  []Hop
	// OffsetPath leads from the form through reference fields to OffsetTarget, the numeric field.
	OffsetPath   []Hop
	OffsetTarget Hop
	References   map[string]string
	Tenant       bool
	Active       string
}

func RecipientPath(forms map[string]formrules.Form, table, value string) ([]Hop, error) {
	if value == "" {
		return nil, nil
	}
	keys := strings.Split(value, ".")
	if len(keys) > 5 {
		return nil, fmt.Errorf("接收人路径最多五个引用字段")
	}
	var p []Hop
	for i, key := range keys {
		if i > 0 && (forms[table].Storage != table || !meta.OrdinaryLogicalTarget(table)) {
			return nil, fmt.Errorf("接收人路径的中间表须为业务实体表")
		}
		target := forms[table].Fields[key].Target
		if !meta.ValidIdentifier(key) || target == "" {
			return nil, fmt.Errorf("无效的接收人引用：%s.%s", table, key)
		}
		p = append(p, Hop{table, key})
		table = target
	}
	if table != "sys_users" {
		return nil, fmt.Errorf("接收人路径须指向系统用户")
	}
	return p, nil
}

// OffsetPath resolves "ref.ref.number": reference fields on business entity tables, then a numeric field.
func OffsetPath(forms map[string]formrules.Form, table, value string) ([]Hop, Hop, error) {
	keys := strings.Split(value, ".")
	if len(keys) < 2 || len(keys) > 6 {
		return nil, Hop{}, fmt.Errorf("偏移路径为 1–5 个引用字段加一个数值字段")
	}
	var p []Hop
	for i, key := range keys[:len(keys)-1] {
		if i > 0 && (forms[table].Storage != table || !meta.OrdinaryLogicalTarget(table)) {
			return nil, Hop{}, fmt.Errorf("偏移路径的中间表须为业务实体表")
		}
		target := forms[table].Fields[key].Target
		if !meta.ValidIdentifier(key) || target == "" {
			return nil, Hop{}, fmt.Errorf("无效的偏移引用：%s.%s", table, key)
		}
		p = append(p, Hop{table, key})
		table = target
	}
	last := keys[len(keys)-1]
	if forms[table].Storage != table || !meta.OrdinaryLogicalTarget(table) || !meta.ValidIdentifier(last) || forms[table].Fields[last].Kind != "number" {
		return nil, Hop{}, fmt.Errorf("偏移路径须以关联业务实体表的数值字段结尾：%s.%s", table, last)
	}
	return p, Hop{table, last}, nil
}

func Compile(forms map[string]formrules.Form, table, code string, d Definition, bindings map[string]string) (Plan, error) {
	f := forms[table]
	p := Plan{Definition: d, Form: table, Storage: f.Storage, Code: code, Tenant: f.Tenant, Predicate: "true", Arguments: []string{}}
	p.Active = bindings["workflow.isactive"]
	if p.Active == "" && f.Fields["isactive"].Kind != "" {
		p.Active = "isactive"
	}
	if !meta.ValidIdentifier(code) || f.Name == "" || f.Storage == "" || !meta.OrdinaryLogicalTarget(f.Storage) || !meta.OrdinaryLogicalTarget(table) {
		return p, fmt.Errorf("规则需要有效编码和已发布的业务实体表单")
	}
	if d.Zone == "" || d.Zone == "Local" {
		return p, fmt.Errorf("请指定 IANA 时区")
	}
	loc, err := time.LoadLocation(d.Zone)
	if err != nil {
		return p, fmt.Errorf("无效时区")
	}
	if d.EventKey != "" {
		if !slices.Contains([]string{"submit", "complete", "unsubmit", "notify"}, d.EventKey) {
			return p, fmt.Errorf("未登记的规则事件")
		}
		if d.AnchorDate != "" || d.AnchorField != "" || len(d.AnchorFields) > 0 || d.AnchorPick != "" || d.Offset != 0 || d.OffsetField != "" || d.Before || d.EscalateMinutes != 0 || d.EscalateTo != "" || d.Unit != "" || d.Period != "" {
			return p, fmt.Errorf("即时事件不能设置周期、锚点、偏移或升级")
		}
	} else {
		choices := 0
		for _, set := range []bool{d.AnchorDate != "", d.AnchorField != "", len(d.AnchorFields) > 0} {
			if set {
				choices++
			}
		}
		if choices != 1 || len(d.AnchorFields) == 0 && d.AnchorPick != "" {
			return p, fmt.Errorf("请选择一个锚点日期、字段或多个日期字段")
		}
		if len(d.AnchorFields) > 0 {
			if len(d.AnchorFields) < 2 || len(d.AnchorFields) > 5 || d.AnchorPick != "latest" && d.AnchorPick != "earliest" {
				return p, fmt.Errorf("多锚点须为 2–5 个日期字段，并指定取较晚者或较早者")
			}
			for i, key := range d.AnchorFields {
				if f.Fields[key].Kind != "date" || slices.Contains(d.AnchorFields[:i], key) {
					return p, fmt.Errorf("多锚点字段须为互不相同的日期或时间字段：%s", key)
				}
			}
		} else if d.AnchorDate != "" {
			if _, err = time.ParseInLocation(time.DateOnly, d.AnchorDate, loc); err != nil {
				return p, fmt.Errorf("锚点日期须为 YYYY-MM-DD")
			}
		} else if f.Fields[d.AnchorField].Kind != "date" {
			return p, fmt.Errorf("锚点字段须为日期或时间")
		}
		pathOffset := strings.Contains(d.OffsetField, ".")
		if !slices.Contains([]string{"minutes", "hours", "days"}, d.Unit) || d.Offset < 0 || d.Offset > 100000 || d.OffsetField != "" && (!pathOffset && f.Fields[d.OffsetField].Kind != "number" || d.Offset != 0) {
			return p, fmt.Errorf("偏移须使用有效单位和一个非负常数、数值字段或关联表数值路径")
		}
		if pathOffset {
			if p.OffsetPath, p.OffsetTarget, err = OffsetPath(forms, table, d.OffsetField); err != nil {
				return p, err
			}
		}
		if !slices.Contains([]string{"once", "daily", "weekly", "monthly"}, d.Period) {
			return p, fmt.Errorf("无效周期")
		}
	}
	if d.Subject != "" && (!meta.UIPlainText(d.Subject, 200) || d.Recipient == "") {
		return p, fmt.Errorf("消息主题须为通知使用的短文本")
	}
	if d.ActionID < 0 || d.ActionID == 0 && d.Recipient == "" || (d.Recipient == "") != (strings.TrimSpace(d.Message) == "") || len(d.Message) > 2000 {
		return p, fmt.Errorf("须配置受管动作或接收人与消息模板")
	}
	if strings.ContainsAny(strings.NewReplacer("{record}", "", "{due}", "", "{rule}", "").Replace(d.Subject+d.Message), "{}") {
		return p, fmt.Errorf("消息模板只支持 {record}、{due}、{rule}")
	}
	if p.Active != "" && f.Fields[p.Active].Kind == "" {
		return p, fmt.Errorf("表单缺少审批映射的启用字段")
	}
	if d.EscalateMinutes < 0 || d.EscalateMinutes > 100000 || (d.EscalateMinutes == 0) != (d.EscalateTo == "") || d.EscalateTo != "" && d.Recipient == "" {
		return p, fmt.Errorf("升级须配置通知、正数间隔及升级接收人")
	}
	if p.RecipientPath, err = RecipientPath(forms, table, d.Recipient); err != nil {
		return p, err
	}
	if p.EscalationPath, err = RecipientPath(forms, table, d.EscalateTo); err != nil {
		return p, err
	}
	if d.Condition != "" {
		related := map[string]formrules.Form{}
		for key, field := range f.Fields {
			target := forms[field.Target]
			if target.Name != "" && target.Storage == target.Name && meta.OrdinaryLogicalTarget(target.Name) {
				related[key] = target
			}
		}
		p.Predicate, p.Arguments, p.Fields, p.References, err = fieldcalc.ConditionFields(f, d.Condition, bindings, related)
		if err != nil {
			return p, err
		}
	}
	keys := append([]string{d.AnchorField, d.OffsetField}, d.AnchorFields...)
	if len(p.OffsetPath) > 0 {
		keys[1] = p.OffsetPath[0].Field // later hops are authorized per row at scan time
	}
	for _, key := range keys {
		if key != "" && !slices.Contains(p.Fields, key) {
			p.Fields = append(p.Fields, key)
		}
	}
	return p, nil
}

func ParseAnchor(value string, loc *time.Location) (time.Time, error) {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", time.DateOnly} {
		if t, err := time.ParseInLocation(layout, value, loc); err == nil {
			return t.In(loc), nil
		}
	}
	return time.Time{}, fmt.Errorf("锚点日期无效")
}

// PickAnchor chooses the later or earlier of the non-empty anchor values.
func PickAnchor(values []*string, pick string, loc *time.Location) (time.Time, bool, error) {
	var best time.Time
	found := false
	for _, v := range values {
		if v == nil || *v == "" {
			continue
		}
		t, err := ParseAnchor(*v, loc)
		if err != nil {
			return time.Time{}, false, err
		}
		if !found || pick == "latest" && t.After(best) || pick == "earliest" && t.Before(best) {
			best, found = t, true
		}
	}
	return best, found, nil
}

// Ordinals always refer to the original anchor, including after short months.
func (p Plan) Occurrence(anchor time.Time, offset, ordinal int, kind string) time.Time {
	t := anchor
	switch p.Period {
	case "daily":
		t = t.AddDate(0, 0, ordinal)
	case "weekly":
		t = t.AddDate(0, 0, 7*ordinal)
	case "monthly":
		first := time.Date(t.Year(), t.Month(), 1, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location()).AddDate(0, ordinal, 0)
		last := first.AddDate(0, 1, -1).Day()
		t = first.AddDate(0, 0, min(t.Day(), last)-1)
	}
	if kind == "escalate" {
		return t.Add(time.Duration(p.EscalateMinutes) * time.Minute)
	}
	if p.Before {
		offset = -offset
	}
	switch p.Unit {
	case "days":
		return t.AddDate(0, 0, offset)
	case "hours":
		return t.Add(time.Duration(offset) * time.Hour)
	default:
		return t.Add(time.Duration(offset) * time.Minute)
	}
}
