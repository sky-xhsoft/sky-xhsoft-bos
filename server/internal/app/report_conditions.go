package app

import (
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"xh-sky/server/internal/report"
)

type reportCondition struct {
	Key      string `json:"key"`
	Field    Field  `json:"field"`
	Default  any    `json:"default,omitempty"`
	Required bool   `json:"required"`
	Single   bool   `json:"single,omitempty"`
	Control  string `json:"control,omitempty"`
}

func reportConditionFields(m *Model, parameters []report.Parameter, parameterOnly bool, now time.Time) []reportCondition {
	out := []reportCondition{}
	available := map[int64]Field{}
	for _, f := range m.Fields {
		if !f.Physical || f.Expr == "" || !readableScene(f) || f.Password {
			continue
		}
		available[f.ID] = f
	}
	configured := map[int64]bool{}
	firstDate := true
	dateRange := map[string]any{"input": now.AddDate(0, 0, -7).Format("20060102") + "~" + now.Format("20060102")}
	for _, p := range parameters {
		f, ok := available[p.ColumnID]
		if !ok {
			continue
		}
		key := f.Key
		if configured[p.ColumnID] {
			key = "parameter:" + p.Name
		}
		configured[p.ColumnID] = true
		if p.Description != "" {
			f.Label = p.Description
		}
		c := reportCondition{Key: key, Field: f, Required: p.Nullable != "Y", Single: p.Selection != "M"}
		if p.Default != "" {
			c.Default = reportConditionDefault(f, p.Default)
		}
		if f.Reference == 0 && f.Type == "date" && p.Selection == "M" {
			c.Control = "date-range"
			if firstDate && c.Default == nil {
				c.Default = dateRange
			}
			firstDate = false
		}
		out = append(out, c)
	}
	if parameterOnly {
		return out
	}
	for _, f := range m.Fields {
		if available[f.ID].ID == 0 || !f.Indexed || configured[f.ID] {
			continue
		}
		c := reportCondition{Key: f.Key, Field: f}
		switch {
		case f.Reference > 0:
		case f.Key == "isactive" && f.OptionGroup > 0:
			c.Default = "Y"
		case f.OptionGroup > 0:
		case f.Type == "date":
			c.Control = "date-range"
			if firstDate {
				c.Default = dateRange
				firstDate = false
			}
		case f.Type == "number" && (f.Key == "yearmonth" || f.Key == "year_month"):
			c.Control = "year-month"
		}
		out = append(out, c)
	}
	return out
}

var dashedMonth = regexp.MustCompile(`\b(\d{4})-(\d{2})\b`)
var monthDigits = regexp.MustCompile(`\d+`)

func reportConditionDefault(f Field, raw string) any {
	if f.OptionGroup > 0 && f.Reference == 0 {
		return strings.TrimPrefix(raw, "=")
	}
	return map[string]any{"input": raw}
}

func (a *App) reportConditions(r *http.Request, m *Model, v report.DefinitionView) ([]reportCondition, error) {
	fields := reportConditionFields(m, v.Parameters, v.UsesPreprocess, time.Now())
	for i := range fields {
		c := &fields[i]
		if c.Field.Reference == 0 {
			continue
		}
		var preference string
		if err := a.db(r.Context()).QueryRow(r.Context(), `select coalesce((
			select value from ad_user_pref where sys_user_id=$1 and module='sys_option' and upper(name)=upper($2) order by id limit 1),'')`,
			current(r).ID, c.Field.Original).Scan(&preference); err != nil {
			return nil, err
		}
		if preference != "" {
			c.Default = map[string]any{"input": "=" + preference}
		}
	}
	return fields, nil
}

func (a *App) reportCompileConditions(r *http.Request, m *Model, view report.DefinitionView, input map[string]any) (string, []any, error) {
	fields, err := a.reportConditions(r, m, view)
	if err != nil {
		return "", nil, err
	}
	model := *m
	model.Args, model.Fields = nil, []Field{}
	values := map[string]any{}
	for _, c := range fields {
		f := c.Field
		v, supplied := input[c.Key]
		if !supplied {
			v = c.Default
			input[c.Key] = v
		}
		if v == nil || v == "" {
			if c.Required {
				return "", nil, fail(422, "请填写参数："+f.Label)
			}
			continue
		}
		obj, _ := v.(map[string]any)
		if raw, ok := obj["input"].(string); ok {
			if strings.TrimSpace(raw) == "" || len(obj) != 1 {
				return "", nil, fail(422, "查询输入无效："+f.Label)
			}
			if c.Control == "year-month" {
				raw = dashedMonth.ReplaceAllString(raw, "$1$2")
				for _, digits := range monthDigits.FindAllString(raw, -1) {
					if _, err := time.Parse("200601", digits); err != nil || len(digits) != 6 {
						return "", nil, fail(422, "年月须为有效的 YYYYMM")
					}
				}
				v = map[string]any{"input": raw}
			}
			if f.Reference > 0 {
				if f.RefAKExpr == "" {
					return "", nil, fail(422, f.Label+"不支持输入查询")
				}
				if c.Single && !strings.HasPrefix(raw, "=") {
					raw = "=" + raw
				}
				ak := strings.Trim(f.RefAKExpr, "\"")
				v = map[string]any{"rules": []any{map[string]any{"filter": map[string]any{ak: map[string]any{"input": raw}}}}}
			}
		} else if f.Reference > 0 && obj != nil {
			v, err = reportReference(obj, c.Single)
			if err != nil {
				return "", nil, err
			}
		} else if _, ok := v.(string); !ok || f.OptionGroup == 0 || f.Reference > 0 {
			return "", nil, fail(422, "查询条件无效："+f.Label)
		}
		values[c.Key] = v
		f.Key = c.Key
		model.Fields = append(model.Fields, f)
	}
	for key := range input {
		if !reportHasCondition(fields, key) {
			return "", nil, fail(422, "该字段未配置为报表查询条件："+key)
		}
	}
	raw, err := json.Marshal(values)
	if err != nil {
		return "", nil, err
	}
	return a.compileSelectionFilter(r, &model, url.Values{"filter": {string(raw)}})
}

func reportHasCondition(fields []reportCondition, key string) bool {
	for _, c := range fields {
		if c.Key == key {
			return true
		}
	}
	return false
}

func reportReference(value map[string]any, single bool) (map[string]any, error) {
	ids, _ := value["ids"].([]any)
	excluded, _ := value["excluded_ids"].([]any)
	rules, _ := value["rules"].([]any)
	if single && (len(ids) != 1 || len(rules) != 0 || len(excluded) != 0 || value["exclude"] == true) {
		return nil, fail(422, "引用参数只允许单选")
	}
	if len(rules) == 0 {
		if len(ids) != 0 {
			rules = append(rules, map[string]any{"ids": ids, "exclude": value["exclude"] == true})
		}
		if len(excluded) != 0 {
			rules = append(rules, map[string]any{"ids": excluded, "exclude": true})
		}
	}
	if len(rules) == 0 {
		return nil, fail(422, "引用选择为空")
	}
	return map[string]any{"rules": rules}, nil
}
