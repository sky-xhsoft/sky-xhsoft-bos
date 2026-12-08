package security

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"xh-sky/server/internal/meta"
	"xh-sky/server/migrations"
)

// RelationPolicy is the additional row scope of one group/directory grant.
// An enabled, empty policy denies every operation. Rules are alternatives.
type RelationPolicy struct {
	Enabled bool         `json:"enabled"`
	Rules   []AccessRule `json:"rules,omitempty"`
}

// Omitting the switch must never turn a previously restricted grant into a
// legacy grant. Keep numeric predicate constants exact across JSON round trips.
func (p *RelationPolicy) UnmarshalJSON(raw []byte) error {
	var wire struct {
		Enabled *bool        `json:"enabled"`
		Rules   []AccessRule `json:"rules,omitempty"`
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	decoder.UseNumber()
	if err := decoder.Decode(&wire); err != nil {
		return err
	}
	if wire.Enabled == nil {
		return Invalid("关系权限须明确指定是否启用")
	}
	*p = RelationPolicy{Enabled: *wire.Enabled, Rules: wire.Rules}
	return nil
}

type AccessRule struct {
	Operations []Operation  `json:"operations"`
	Condition  Scope        `json:"condition"`
	Path       []AccessStep `json:"path,omitempty"`
}
type AccessStep struct {
	Table     string `json:"table"`
	Direction string `json:"direction"`
	Field     string `json:"field"`
	Condition Scope  `json:"condition"`
}

// AccessField describes an enabled physical field and its published reference to ID.
type AccessField struct{ Kind, RefTable string }

func actionOnly(op Operation) bool { return op == Assign || op == Claim || op == Delegate }

// grantScope is used by ordinary reads, snapshot reads, menu projection and actions.
func grantScope(raw, linked, policy []byte, op Operation) (*Scope, error) {
	var base Scope
	var fks []Scope
	var p RelationPolicy
	if json.Unmarshal(raw, &base) != nil || json.Unmarshal(linked, &fks) != nil || json.Unmarshal(policy, &p) != nil {
		return nil, Invalid("目录行权限配置无效")
	}
	terms := append([]Scope{base}, fks...)
	if !p.Enabled {
		if actionOnly(op) {
			return nil, nil
		}
	} else {
		// Export additionally requires the directory export bit and uses query rows.
		if op == BulkExport {
			op = Query
		}
		var rules []Scope
		for i := range p.Rules {
			if slices.Contains(p.Rules[i].Operations, op) {
				rules = append(rules, Scope{Kind: "accessRelation", relation: &p.Rules[i]})
			}
		}
		if len(rules) == 0 {
			return nil, nil
		}
		terms = append(terms, Scope{Kind: "or", Terms: rules})
	}
	return &Scope{Kind: "and", Terms: terms}, nil
}

func (s Scope) hasAccessRelation() bool {
	if s.relation != nil {
		return true
	}
	return slices.ContainsFunc(s.Terms, Scope.hasAccessRelation)
}

// Validate checks both the matrix save and the candidate metadata publication.
func (p RelationPolicy) Validate(root string, lookup func(string, string) (AccessField, error)) error {
	if !p.Enabled && len(p.Rules) != 0 || len(p.Rules) > 32 {
		return Invalid("关系范围最多32条，停用时须清空规则")
	}
	if !p.Enabled {
		return nil
	}
	field := func(table, key string) (AccessField, error) {
		if !meta.ValidIdentifier(table) || migrations.ForbiddenTable(table) || !meta.ValidIdentifier(key) || migrations.SensitiveColumn(key) {
			return AccessField{}, Invalid("关系表或字段无效：" + table + "." + key)
		}
		return lookup(table, key)
	}
	if _, err := field(root, "id"); err != nil {
		return err
	}
	for _, rule := range p.Rules {
		if len(rule.Operations) == 0 || len(rule.Operations) > 11 || len(rule.Path) > 6 {
			return Invalid("关系规则须选择操作，路径最多6步")
		}
		seen := map[Operation]bool{}
		for _, op := range rule.Operations {
			if _, _, err := Required(op); err != nil || op == BulkExport || seen[op] {
				return Invalid("关系操作无效或重复：" + string(op))
			}
			seen[op] = true
		}
		table := root
		if err := validateAccessCondition(table, rule.Condition, field); err != nil {
			return err
		}
		for _, step := range rule.Path {
			owner, target := table, step.Table
			switch step.Direction {
			case "forward":
			case "reverse":
				owner, target = target, owner
			default:
				return Invalid("关系方向无效")
			}
			f, err := field(owner, step.Field)
			if err != nil {
				return err
			}
			if f.RefTable != target || f.Kind != "number" {
				return Invalid("关系字段未引用目标主键：" + owner + "." + step.Field + " → " + target)
			}
			if _, err := field(step.Table, "id"); err != nil {
				return err
			}
			table = step.Table
			if err := validateAccessCondition(table, step.Condition, field); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateAccessCondition(table string, scope Scope, field func(string, string) (AccessField, error)) error {
	fields := map[string]AccessField{}
	nodes := 0
	var walk func(Scope, int) error
	walk = func(s Scope, depth int) error {
		nodes++
		if nodes > 32 || depth > 6 || s.SQL != "" {
			return Invalid("关系条件过于复杂或含有 SQL")
		}
		if s.Kind != "predicate" && (s.Field != "" || s.Op != "" || s.Context != "" || len(s.Values) > 0) {
			return Invalid("关系逻辑节点不能设置字段条件")
		}
		switch s.Kind {
		case "and", "or", "not":
			for _, t := range s.Terms {
				if err := walk(t, depth+1); err != nil {
					return err
				}
			}
		case "predicate":
			f, err := field(table, s.Field)
			if err != nil {
				return err
			}
			fields[s.Field] = f
			if s.Context != "" && f.Kind != "number" {
				return Invalid("关系上下文须使用数字字段：" + table + "." + s.Field)
			}
			if s.Context == "userId" && f.RefTable != "sys_users" && !(table == "sys_users" && s.Field == "id") {
				return Invalid("当前用户条件须使用用户引用字段：" + table + "." + s.Field)
			}
		case "true", "false":
		default:
			return Invalid("未知关系条件")
		}
		if s.Kind != "and" && s.Kind != "or" && s.Kind != "not" && len(s.Terms) > 0 {
			return Invalid("关系条件结构无效")
		}
		return nil
	}
	if err := walk(scope, 0); err != nil {
		return err
	}
	if _, _, err := CompileScopeWithFields(scope, table, table, Subject{}, 0, func(_, key string) bool { _, ok := fields[key]; return ok }); err != nil {
		return err
	}
	return ValidateScopeTypes(scope, func(key string) (string, error) { return fields[key].Kind, nil })
}

// All joins are correlated to the same chain of witnesses. Bind conditions and
// boundaries to each witness before evaluating the next step.
func compileAccessRule(rule AccessRule, root, outer string, s Subject, offset int, has func(string, string) bool) (string, []any, error) {
	if outer == "" || !has(root, "id") || len(rule.Path) > 6 {
		return "", nil, Invalid("关系权限缺少目录主表或路径过长")
	}
	args := []any{}
	condition := func(c Scope, table, alias string) (string, error) {
		sql, values, err := CompileScopeWithFields(c, table, alias, s, offset+len(args), has)
		args = append(args, values...)
		return sql, err
	}
	first, err := condition(rule.Condition, root, outer)
	if err != nil {
		return "", nil, err
	}
	parts := []string{"(" + first + ")"}
	table, alias := root, outer
	var from []string
	for i, step := range rule.Path {
		next := directoryAlias(fmt.Sprintf("b_access_%d", i), outer)
		parent, key := "id", step.Field
		if step.Direction == "forward" {
			parent, key = key, parent
		} else if step.Direction != "reverse" {
			return "", nil, Invalid("关系方向无效")
		}
		if !meta.ValidIdentifier(step.Table) || migrations.ForbiddenTable(step.Table) || !has(table, parent) || !has(step.Table, key) {
			return "", nil, Invalid("关系路径已失效")
		}
		relation := meta.RuntimeRelation(step.Table)
		if !meta.IsConfiguration(step.Table) {
			relation = "public." + meta.Quote(step.Table)
		}
		from = append(from, relation+" "+meta.Quote(next))
		parts = append(parts, meta.Quote(alias)+"."+meta.Quote(parent)+"="+meta.Quote(next)+"."+meta.Quote(key))
		boundary, values, err := s.relationBoundary(step.Table, next, offset+len(args))
		if err != nil {
			return "", nil, err
		}
		args = append(args, values...)
		parts = append(parts, "("+boundary+")")
		// An organization witness must itself be in the actor's tree. Its
		// sys_org_id can be unset even for a sibling organization.
		if step.Table == "sys_org" || s.registry != nil && s.registry.Storage(step.Table) == "sys_org" {
			org, err := condition(OrganizationScope("id"), step.Table, next)
			if err != nil {
				return "", nil, err
			}
			parts = append(parts, "("+org+")")
		}
		filter, err := condition(step.Condition, step.Table, next)
		if err != nil {
			return "", nil, err
		}
		parts = append(parts, "("+filter+")")
		table, alias = step.Table, next
	}
	where := strings.Join(parts, " AND ")
	if len(from) > 0 {
		where = "EXISTS (SELECT 1 FROM " + strings.Join(from, ", ") + " WHERE " + where + ")"
	}
	return where, args, nil
}
