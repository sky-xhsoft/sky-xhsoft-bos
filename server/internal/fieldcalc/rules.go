package fieldcalc

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"xh-sky/server/internal/formrules"
	"xh-sky/server/internal/meta"
)

type Definition struct {
	Mode          string `json:"mode"`
	Expression    string `json:"expression,omitempty"`
	SourceForm    string `json:"source_form,omitempty"`
	SourceField   string `json:"source_field,omitempty"`
	Relation      string `json:"relation,omitempty"`
	Filter        string `json:"filter,omitempty"`
	Aggregate     string `json:"aggregate,omitempty"`
	Precision     *int   `json:"precision,omitempty"`
	Timing        string `json:"timing"`
	AllowOverride bool   `json:"allow_override,omitempty"`
}
type Parameter struct {
	Type            string  `json:"type"`
	Value           *string `json:"value,omitempty"`
	TenantParameter string  `json:"tenant_parameter,omitempty"`
	// BusinessReadable lets users with query permission on the form read the
	// current value through GET /api/form-parameters/{table}/{code}. Default: no.
	BusinessReadable bool `json:"business_readable,omitempty"`
}

var parameterTypes = map[string]struct{ kind, cast string }{
	"N": {"number", "numeric"}, "S": {"text", "text"}, "D": {"date", "date"}, "B": {"bool", "boolean"},
}
var codeRE = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

func (p Parameter) Validate(code string, f formrules.Form) error {
	if !codeRE.MatchString(code) || f.Name == "" || parameterTypes[p.Type].kind == "" || (p.Value == nil) == (p.TenantParameter == "") {
		return fmt.Errorf("参数需要有效的编码、类型和唯一取值来源")
	}
	if p.Value == nil {
		if !f.Tenant || len(p.TenantParameter) > 255 {
			return fmt.Errorf("租户参数须绑定有租户字段的表单及有效名称")
		}
		return nil
	}
	v := *p.Value
	if len(v) > 2048 {
		return fmt.Errorf("参数值过长")
	}
	switch p.Type {
	case "N":
		if !decimal.MatchString(v) {
			return fmt.Errorf("无效十进制参数")
		}
	case "B":
		if !slices.Contains([]string{"true", "false", "Y", "N"}, v) {
			return fmt.Errorf("无效布尔参数")
		}
	case "D":
		if _, err := time.Parse(time.DateOnly, v); err != nil {
			return fmt.Errorf("无效日期参数")
		}
	}
	return nil
}

type Plan struct {
	Definition
	Target, Form, ValueSQL           string
	Dependencies, Watched, Arguments []string
	TenantBound                      bool
}

func (p Plan) Key() string { return p.Form + "." + p.Target }

type DependencyError struct{ Target, Reason string }

func (e *DependencyError) Error() string { return e.Reason + "：" + e.Target }

func Compile(forms map[string]formrules.Form, formID int64, name, key string, r Definition, params map[string]Parameter) (Plan, error) {
	p := Plan{Definition: r, Form: name, Target: key}
	form := forms[name]
	col, ok := form.Fields[key]
	protected := []string{"id", "sys_client_id", "sys_org_id", "ownerid", "modifierid", "creationdate", "modifieddate", "version", "isactive", "status"}
	if !ok || !meta.ValidIdentifier(name) || !meta.ValidIdentifier(key) || form.Storage != name || slices.Contains(protected, key) || col.Target != "" {
		return p, fmt.Errorf("目标须为可存储的业务字段")
	}
	c := compiler{form: form, formID: formID, params: params, dependencies: map[string]bool{}, arguments: []string{}}
	var result term
	var err error
	if r.Mode != "snapshot" && (r.Timing != "save" || r.AllowOverride) {
		return p, fmt.Errorf("公式与汇总须随保存重算")
	}
	switch r.Mode {
	case "formula":
		if r.SourceForm+r.SourceField+r.Relation+r.Filter+r.Aggregate != "" {
			return p, fmt.Errorf("公式包含无关的关系设置")
		}
		result, err = c.expression(r.Expression)
	case "snapshot":
		if r.Expression+r.Filter+r.Aggregate != "" || !slices.Contains([]string{"insert", "reference_change"}, r.Timing) {
			return p, fmt.Errorf("快照触发时点或来源配置无效")
		}
		source := forms[r.SourceForm]
		if source.Name == "" || form.Fields[r.Relation].Target != source.Name || source.Tenant && !form.Tenant {
			return p, fmt.Errorf("快照须沿当前表单的已登记外键取值")
		}
		value, e := c.field(source, r.SourceField, "d")
		if e != nil {
			return p, e
		}
		c.dependencies[name+"."+r.Relation] = true
		query := "(select " + value.sql + " from public." + meta.Quote(source.Name) + " d where d.id=($1)." + meta.Quote(r.Relation)
		if source.Tenant {
			query += " and d.sys_client_id=($1).sys_client_id"
		}
		result = term{query + ")", value.kind}
	case "aggregate":
		source := forms[r.SourceForm]
		if source.Name == "" || source.Storage != source.Name || source.Fields[r.Relation].Target != name || source.Tenant != form.Tenant {
			return p, fmt.Errorf("汇总须沿租户边界一致的已登记明细外键")
		}
		c.source = source
		c.dependencies[source.Name+"."+r.Relation] = true
		var value term
		switch r.Aggregate {
		case "COUNT":
			if r.SourceField+r.Expression != "" {
				return p, fmt.Errorf("COUNT 仅计行数")
			}
			value = term{"*", "number"}
		case "SUM", "MAX", "MIN":
			if (r.SourceField == "") == (r.Expression == "") {
				return p, fmt.Errorf("请选择一个来源字段或明细表达式")
			}
			if r.SourceField != "" {
				value, err = c.field(source, r.SourceField, "d")
			} else {
				value, err = c.expression(r.Expression)
			}
			if err != nil {
				return p, err
			}
			if value.kind != "number" && (value.kind != "date" || r.Aggregate == "SUM") {
				return p, fmt.Errorf("SUM 需要数字，MAX/MIN 需要数字或日期")
			}
		default:
			return p, fmt.Errorf("未知聚合")
		}
		where := "d." + meta.Quote(r.Relation) + "=($1).id"
		if source.Tenant {
			where += " and d.sys_client_id=($1).sys_client_id"
			c.dependencies[source.Name+".sys_client_id"] = true
		}
		if r.Filter != "" {
			filter, e := c.expression(r.Filter)
			if e != nil {
				return p, e
			}
			if filter.kind != "bool" {
				return p, fmt.Errorf("明细筛选须为布尔表达式")
			}
			where += " and (" + filter.sql + ")"
		}
		agg := r.Aggregate + "(" + value.sql + ")"
		if value.kind == "number" {
			agg = "coalesce(" + agg + ",0)"
		}
		result = term{"(select " + agg + " from public." + meta.Quote(source.Name) + " d where " + where + ")", value.kind}
		p.TenantBound = source.Tenant
	default:
		return p, fmt.Errorf("未知计算模式")
	}
	if err != nil {
		return p, err
	}
	if result.kind != fieldKind(col.Kind) {
		return p, fmt.Errorf("结果类型与目标字段不匹配")
	}
	if r.Precision != nil {
		if result.kind != "number" || *r.Precision < 0 || *r.Precision > 12 {
			return p, fmt.Errorf("数字精度应在 0–12 之间")
		}
		result.sql = "round((" + result.sql + ")::numeric," + strconv.Itoa(*r.Precision) + ")"
	}
	p.ValueSQL = result.sql
	p.Arguments = c.arguments
	p.Dependencies = slices.Sorted(maps.Keys(c.dependencies))
	p.Watched = []string{}
	for _, dep := range p.Dependencies {
		if k, ok := strings.CutPrefix(dep, r.SourceForm+"."); ok {
			p.Watched = append(p.Watched, k)
		}
	}
	return p, nil
}

// Tables can participate at multiple levels; edges are qualified fields, including
// the FK and filter operands, rather than coarse table-to-table dependencies.
func Order(plans []Plan) ([]Plan, error) {
	byKey := map[string]Plan{}
	for _, p := range plans {
		if _, ok := byKey[p.Key()]; ok {
			return nil, &DependencyError{Target: p.Key(), Reason: "重复目标"}
		}
		byKey[p.Key()] = p
	}
	state := map[string]int{}
	out := make([]Plan, 0, len(plans))
	var visit func(string) error
	visit = func(k string) error {
		switch state[k] {
		case 1:
			return &DependencyError{Target: k, Reason: "计算依赖成环"}
		case 2:
			return nil
		}
		p, ok := byKey[k]
		if !ok {
			return nil
		}
		state[k] = 1
		for _, dep := range p.Dependencies {
			if err := visit(dep); err != nil {
				return err
			}
		}
		state[k] = 2
		out = append(out, p)
		return nil
	}
	for _, k := range slices.Sorted(maps.Keys(byKey)) {
		if err := visit(k); err != nil {
			return nil, err
		}
	}
	return out, nil
}
