// Package formrules compiles published form constraints from a closed vocabulary.
// Identifiers come from the candidate catalog; editable values are SQL parameters.
package formrules

import (
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"strings"

	"xh-sky/server/internal/meta"
)

type Condition struct {
	Field string `json:"field"`
	Op    string `json:"op"`
	Value string `json:"value,omitempty"`
}
type Options struct {
	Min          string   `json:"min,omitempty"`
	Max          string   `json:"max,omitempty"`
	ExclusiveMin bool     `json:"exclusive_min,omitempty"`
	ExclusiveMax bool     `json:"exclusive_max,omitempty"`
	MIME         []string `json:"mime_types,omitempty"`
}
type Rule struct {
	Code       string      `json:"code"`
	Event      string      `json:"event,omitempty"`
	Assertion  string      `json:"assertion,omitempty"`
	Fields     []string    `json:"fields"`
	Condition  []Condition `json:"condition"`
	Partition  []string    `json:"partition_keys"`
	Path       []string    `json:"reference_path"`
	Options    Options     `json:"options"`
	ErrorField string      `json:"error_field"`
	Message    string      `json:"message"`
}
type Field struct{ Kind, Target, Display string }
type Form struct {
	Name, Storage string
	Tenant        bool
	Fields        map[string]Field
}
type Plan struct {
	Predicate  string
	Preview    string
	GroupScan  string
	Scan       string
	Event      string
	Serialize  bool
	References map[string]string
}
type ConfigError struct{ Field, Message string }

func (e *ConfigError) Error() string    { return e.Message }
func invalid(key, message string) error { return &ConfigError{key, message} }

const Validation = "sys_validation_rule"
const Unique = "sys_unique_rule"

var codePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
var decimalPattern = regexp.MustCompile(`^-?[0-9]{1,50}(\.[0-9]{1,30})?$`)
var mimePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9.+-]*/[a-z0-9][a-z0-9.+-]*$`)

func conditionSQL(alias string, conditions []Condition) string {
	clauses := []string{"true"}
	for i, c := range conditions {
		field := alias + "." + meta.Quote(c.Field)
		value := fmt.Sprintf("($2::jsonb->'condition'->%d->>'value')", i)
		switch c.Op {
		case "eq":
			clauses = append(clauses, field+"::text = coalesce("+value+",'')")
		case "ne":
			clauses = append(clauses, field+"::text <> coalesce("+value+",'')")
		case "empty":
			clauses = append(clauses, "nullif(btrim("+field+"::text),'') is null")
		case "present":
			clauses = append(clauses, "nullif(btrim("+field+"::text),'') is not null")
		}
	}
	return strings.Join(clauses, " and ")
}

func checkKeys(form Form, keys []string, label string) error {
	seen := map[string]bool{}
	for _, k := range keys {
		if _, ok := form.Fields[k]; !ok || !meta.ValidIdentifier(k) || seen[k] {
			return invalid(label, "字段必须是本表已启用的物理字段，且不得重复")
		}
		seen[k] = true
	}
	return nil
}

func Compile(forms map[string]Form, name, source string, r Rule) (Plan, error) {
	var p Plan
	f, ok := forms[name]
	if !ok || !meta.ValidIdentifier(name) {
		return p, invalid("sys_table_id", "所属表单未启用或尚未建表")
	}
	if !codePattern.MatchString(r.Code) {
		return p, invalid("code", "规则编码须以小写字母开头，最长63位")
	}
	if strings.TrimSpace(r.Message) == "" || len([]rune(r.Message)) > 300 {
		return p, invalid("message", "请填写不超过300字的错误文案")
	}
	if err := checkKeys(f, []string{r.ErrorField}, "error_field"); err != nil {
		return p, err
	}
	if len(r.Fields) > 32 || len(r.Partition) > 16 || len(r.Condition) > 32 {
		return p, invalid("fields", "规则字段或条件过多")
	}
	if err := checkKeys(f, r.Fields, "fields"); err != nil {
		return p, err
	}
	if err := checkKeys(f, r.Partition, "partition_keys"); err != nil {
		return p, err
	}
	for _, c := range r.Condition {
		if err := checkKeys(f, []string{c.Field}, "condition"); err != nil {
			return p, err
		}
		if !slices.Contains([]string{"eq", "ne", "empty", "present"}, c.Op) || len(c.Value) > 2048 || (c.Op == "empty" || c.Op == "present") && c.Value != "" {
			return p, invalid("condition", "有效条件的运算符或比较值无效")
		}
	}
	p.Event = r.Event
	kind := r.Assertion
	if source == Unique {
		if kind != "" || r.Event != "" {
			return p, invalid("assertion", "唯一规则仅使用组合字段、分区键与有效条件")
		}
		kind = "unique"
		p.Event = "save"
	} else if source != Validation || !slices.Contains([]string{"save", "submit", "action"}, r.Event) || kind == "unique" {
		return p, invalid("event", "规则事件或类型无效")
	}
	quota := kind == "count_limit" || kind == "sum_limit"
	o := r.Options
	if len(r.Partition) > 0 && !quota && kind != "unique" || len(r.Path) > 0 && !quota && kind != "reference_equal" ||
		len(o.MIME) > 0 && kind != "attachment_type" || o.Min != "" && kind != "range" || o.Max != "" && kind != "range" && !quota ||
		(o.ExclusiveMin || o.ExclusiveMax) && kind != "range" {
		return p, invalid("options", "当前断言不支持所填选项")
	}
	n := len(r.Fields)
	if n == 0 && kind != "count_limit" {
		return p, invalid("fields", "请选择断言字段")
	}
	local := func(i int) string { return "r." + meta.Quote(r.Fields[i]) }
	args := "$2::jsonb->'options'"
	p.References = map[string]string{}
	for _, k := range append(slices.Clone(r.Fields), r.Partition...) {
		if target := f.Fields[k].Target; target != "" {
			p.References[k] = target
		}
	}
	test := ""
	switch kind {
	case "required", "exactly_one":
		parts := []string{}
		for _, k := range r.Fields {
			parts = append(parts, "nullif(btrim(r."+meta.Quote(k)+"::text),'')")
		}
		expect := n
		if kind == "exactly_one" {
			if n < 2 {
				return p, invalid("fields", "互斥组至少需要两个字段")
			}
			expect = 1
		}
		test = fmt.Sprintf("num_nonnulls(%s) = %d", strings.Join(parts, ","), expect)
	case "date_order":
		if n != 2 || f.Fields[r.Fields[0]].Kind != "date" || f.Fields[r.Fields[1]].Kind != "date" {
			return p, invalid("fields", "请按开始、结束顺序选择两个日期字段")
		}
		test = local(0) + " is null or " + local(1) + " is null or " + local(0) + " <= " + local(1)
	case "range":
		if n != 1 || f.Fields[r.Fields[0]].Kind != "number" || o.Min == "" && o.Max == "" {
			return p, invalid("fields", "区间需要一个数值字段及至少一个边界")
		}
		if o.Min != "" && !decimalPattern.MatchString(o.Min) || o.Max != "" && !decimalPattern.MatchString(o.Max) || o.ExclusiveMin && o.Min == "" || o.ExclusiveMax && o.Max == "" {
			return p, invalid("options", "数值边界无效")
		}
		if o.Min != "" && o.Max != "" {
			min, _ := new(big.Rat).SetString(o.Min)
			max, _ := new(big.Rat).SetString(o.Max)
			if min.Cmp(max) > 0 || min.Cmp(max) == 0 && (o.ExclusiveMin || o.ExclusiveMax) {
				return p, invalid("options", "数值区间为空")
			}
		}
		parts := []string{}
		if o.Min != "" {
			op := ">="
			if o.ExclusiveMin {
				op = ">"
			}
			parts = append(parts, local(0)+op+"("+args+"->>'min')::numeric")
		}
		if o.Max != "" {
			op := "<="
			if o.ExclusiveMax {
				op = "<"
			}
			parts = append(parts, local(0)+op+"("+args+"->>'max')::numeric")
		}
		test = local(0) + " is null or (" + strings.Join(parts, " and ") + ")"
	case "attachment_type":
		if n != 1 || !slices.Contains([]string{"file", "obj_file"}, f.Fields[r.Fields[0]].Display) || len(o.MIME) == 0 || len(o.MIME) > 32 {
			return p, invalid("options", "请选择附件字段及允许的 MIME 类型")
		}
		for _, m := range o.MIME {
			if len(m) > 150 || !mimePattern.MatchString(m) {
				return p, invalid("options", "无效的 MIME 类型")
			}
		}
		tenant := ""
		if f.Tenant {
			tenant = " and u.sys_client_id=r.sys_client_id"
		}
		test = "nullif(" + local(0) + ",'') is null or exists(select from public.xhsky_upload_file u where '/api/files/'||u.id=" + local(0) + tenant + " and (" + args + "->'mime_types') ? split_part(u.content_type,';',1))"
	case "reference_equal":
		if n != 1 {
			return p, invalid("fields", "请选择用于比较的本表字段")
		}
		ref, terminal, err := reference(forms, f, r.Path)
		if err != nil {
			return p, err
		}
		if terminal.Kind != f.Fields[r.Fields[0]].Kind || terminal.Target != f.Fields[r.Fields[0]].Target {
			return p, invalid("reference_path", "引用终点必须与比较字段类型和引用对象一致")
		}
		p.References[r.Path[0]] = f.Fields[r.Path[0]].Target
		test = "r." + meta.Quote(r.Path[0]) + " is null or (" + local(0) + " is not null and " + local(0) + " = " + ref + ")"
	case "unique", "count_limit", "sum_limit":
		keys := slices.Clone(r.Partition)
		if kind == "unique" {
			keys = append(keys, r.Fields...)
			if err := checkKeys(f, keys, "partition_keys"); err != nil {
				return p, err
			}
		}
		if f.Tenant && !slices.Contains(keys, "sys_client_id") {
			keys = append(keys, "sys_client_id")
		}
		where := []string{conditionSQL("x", r.Condition)}
		for _, k := range keys {
			q := meta.Quote(k)
			where = append(where, "x."+q+" is not distinct from r."+q)
		}
		from := " from public." + meta.Quote(name) + " x where " + strings.Join(where, " and ")
		if kind == "unique" {
			group := []string{}
			for _, k := range keys {
				group = append(group, "x."+meta.Quote(k))
			}
			cond := strings.ReplaceAll(conditionSQL("x", r.Condition), "$2", "$1")
			p.GroupScan = "select exists(select from public." + meta.Quote(name) + " x where " + cond + " and $1::jsonb is not null group by " + strings.Join(group, ",") + " having count(*)>1)"
			test = "not exists(select" + from + " and x.id<>r.id)"
		} else {
			agg := "count(*)"
			if kind == "sum_limit" {
				if n != 1 || f.Fields[r.Fields[0]].Kind != "number" {
					return p, invalid("fields", "合计额度需要一个数值字段")
				}
				agg = "coalesce(sum(x." + meta.Quote(r.Fields[0]) + "),0)"
			} else if n != 0 {
				return p, invalid("fields", "计数额度请在分区键中选择分组字段")
			}
			var limit string
			if len(r.Path) > 0 {
				ref, end, err := reference(forms, f, r.Path)
				if err != nil {
					return p, err
				}
				if end.Kind != "number" || o.Max != "" {
					return p, invalid("reference_path", "引用额度须为数值字段且与固定上限二选一")
				}
				limit = ref
				p.References[r.Path[0]] = f.Fields[r.Path[0]].Target
			} else {
				if !decimalPattern.MatchString(o.Max) || strings.HasPrefix(o.Max, "-") {
					return p, invalid("options", "请提供非负额度上限或引用路径")
				}
				limit = "(" + args + "->>'max')::numeric"
			}
			test = "(select " + agg + from + ") <= " + limit
			// The tightest applicable limit governs a group. A signed reversal
			// can raise the total if it is removed or moves to another group.
			group := []string{}
			for _, k := range keys {
				group = append(group, "r."+meta.Quote(k))
			}
			grouped := ""
			if len(group) > 0 {
				grouped = " group by " + strings.Join(group, ",")
			}
			amount := strings.ReplaceAll(agg, "x.", "r.")
			p.GroupScan = "select exists(select from public." + meta.Quote(name) + " r where $2::jsonb is not null and " + conditionSQL("r", r.Condition) + grouped +
				" having count(*)>0 and (count(" + limit + ")<count(*) or " + amount + ">min(" + limit + ")))"
			p.GroupScan = strings.ReplaceAll(p.GroupScan, "$2", "$1")

		}
		p.Serialize = true
	default:
		return p, invalid("assertion", "未知断言类型")
	}
	invalidRow := "(" + test + ") is not true"
	p.Scan = "select exists(select from public." + meta.Quote(name) + " r where $2::jsonb is not null and " + conditionSQL("r", r.Condition) + " and " + invalidRow + ")"
	p.Scan = strings.ReplaceAll(p.Scan, "$2", "$1")
	p.Predicate = "select (" + test + ") is not true from public." + meta.Quote(name) + " r where r.id=$1 and " + conditionSQL("r", r.Condition)
	relation := "public." + meta.Quote(name)
	// Preview overlays normalized input on the authorized original row. The
	// candidate participates in the same count/sum as it would after DML.
	preview := strings.Replace(p.Predicate, " from "+relation+" r where r.id=$1", " from candidate r where r.id=$1", 1)
	preview = strings.ReplaceAll(preview, " from "+relation+" x where ", " from population x where ")
	p.Preview = "with candidate as (select v.* from jsonb_populate_record(null::" + relation +
		",coalesce((select to_jsonb(b) from " + relation + " b where b.id=$1),'{}'::jsonb) || $3::jsonb || jsonb_build_object('id',$1::bigint)) v), " +
		"population as (select * from " + relation + " where id<>$1 union all select * from candidate) " + preview
	return p, nil
}

// A path follows a declared foreign key to a scalar field on its target.
func reference(forms map[string]Form, f Form, path []string) (string, Field, error) {
	var end Field
	if len(path) != 2 {
		return "", end, invalid("reference_path", "引用路径格式为本表外键、目标字段")
	}
	if err := checkKeys(f, path[:1], "reference_path"); err != nil {
		return "", end, err
	}
	target, ok := forms[f.Fields[path[0]].Target]
	if !ok {
		return "", end, invalid("reference_path", "路径起点必须引用已启用表单的主键")
	}
	if err := checkKeys(target, path[1:], "reference_path"); err != nil {
		return "", end, err
	}
	where := "t.id=r." + meta.Quote(path[0])
	if target.Tenant {
		if !f.Tenant {
			return "", end, invalid("reference_path", "引用租户表需要本表租户字段")
		}
		where += " and t.sys_client_id is not distinct from r.sys_client_id"
	}
	relation := "public." + meta.Quote(target.Name)
	if !meta.IsConfiguration(f.Name) && meta.IsConfiguration(target.Name) {
		relation = meta.RuntimeRelation(target.Name)
	}
	return "(select t." + meta.Quote(path[1]) + " from " + relation + " t where " + where + ")", target.Fields[path[1]], nil
}
