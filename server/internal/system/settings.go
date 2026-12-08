package system

import (
	"context"
	"encoding/json"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/security"
)

// OptionDefinition is rendered from SYS_OPTION: choices come from its option group,
// DisplayType "check" is a switch and LegacyName mirrors the chosen label.
type OptionDefinition struct {
	LegacyName  string            `json:"legacy_name,omitempty"`
	Name        string            `json:"name"`
	Label       string            `json:"label"`
	Type        string            `json:"type"`
	Length      int               `json:"length"`
	Default     string            `json:"default"`
	Required    bool              `json:"required"`
	Choices     map[string]string `json:"choices,omitempty"`
	Comments    string            `json:"comments"`
	Group       string            `json:"group_key"`
	Unit        string            `json:"unit,omitempty"`
	Hint        string            `json:"hint,omitempty"`
	DisplayType string            `json:"display_type,omitempty"`
	// SYS_OPTION.VALUE_MIN / VALUE_MAX: an integer range checked on save.
	Min *int64 `json:"min,omitempty"`
	Max *int64 `json:"max,omitempty"`
	// SYS_OPTION.LEGACY_VALUES: stored values of older clients and their current value.
	legacyValues map[string]string
}
type OptionGroup struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Hint  string `json:"hint"`
}
type Options struct {
	UserID      int64              `json:"user_id"`
	Groups      []OptionGroup      `json:"groups"`
	Definitions []OptionDefinition `json:"definitions"`
	Values      map[string]string  `json:"values"`
	Sources     map[string]string  `json:"sources"`
	Version     int64              `json:"version"`
}

func (s *Service) options(ctx context.Context, tx pgx.Tx, sub Subject) (Options, error) {
	out := Options{UserID: sub.UserID, Groups: []OptionGroup{}, Definitions: []OptionDefinition{}, Values: map[string]string{}, Sources: map[string]string{}, Version: 1}
	// A snapshot published before 1056 has no group table.
	var grouped bool
	if err := tx.QueryRow(ctx, "select to_regclass('xhsky_meta_runtime.sys_option_group') is not null").Scan(&grouped); err != nil {
		return out, err
	}
	known := map[string]bool{}
	if grouped {
		rows, err := tx.Query(ctx, `select group_key,title,coalesce(hint,'') from xhsky_meta_runtime.sys_option_group
 where isactive='Y' order by order_no,id`)
		if err != nil {
			return out, err
		}
		out.Groups, err = pgx.CollectRows(rows, pgx.RowToStructByPos[OptionGroup])
		if err != nil {
			return out, err
		}
		for _, g := range out.Groups {
			known[g.Key] = true
		}
	}
	scope, args := Scope("sys_option", sub, 1)
	rows, err := tx.Query(ctx, `select o.name,o.description,o.valuetype,o.valuelength,coalesce(o.valuedefault,''),o.nullable,
 coalesce(o.comments,''),coalesce(o.group_key,''),coalesce(o.unit,''),coalesce(o.hint,''),coalesce(o.displaytype,''),
 coalesce(o.legacy_name,''),coalesce((select jsonb_object_agg(v.value,coalesce(v.description,v.value))
   from xhsky_meta_runtime.sys_limitvalue v where v.sys_limitvalue_group_id=o.sys_limitvalue_group_id and v.isactive='Y'),'{}'),
 (to_jsonb(o)->>'value_min')::numeric,(to_jsonb(o)->>'value_max')::numeric,coalesce(to_jsonb(o)->>'legacy_values','')
 from xhsky_meta_runtime.sys_option o where o.isactive='Y' and `+scope+
		` order by o.orderno,o.id`, args...)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var d OptionDefinition
		var nullable, legacy string
		var lo, hi pgtype.Numeric
		if err = rows.Scan(&d.Name, &d.Label, &d.Type, &d.Length, &d.Default, &nullable, &d.Comments,
			&d.Group, &d.Unit, &d.Hint, &d.DisplayType, &d.LegacyName, &d.Choices, &lo, &hi, &legacy); err != nil {
			rows.Close()
			return out, err
		}
		d.Min, d.Max = optionBound(lo), optionBound(hi)
		if legacy != "" {
			// Publication rejects a malformed map; an unreadable one maps nothing.
			_ = json.Unmarshal([]byte(legacy), &d.legacyValues)
		}
		d.Required = nullable != "Y"
		if len(d.Choices) == 0 {
			d.Choices = nil
		}
		// Options of an unknown or inactive group are listed in the last group.
		if !known[d.Group] && len(out.Groups) > 0 {
			d.Group = out.Groups[len(out.Groups)-1].Key
		}
		out.Definitions = append(out.Definitions, d)
		out.Values[d.Name] = d.Default
		out.Sources[d.Name] = "default"
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	rows, err = tx.Query(ctx, "select name,value from ad_user_pref where sys_user_id=$1 and module='sys_option'", sub.UserID)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var k, v string
		if err = rows.Scan(&k, &v); err != nil {
			rows.Close()
			return out, err
		}
		if _, exists := out.Values[k]; exists {
			out.Values[k] = v
			out.Sources[k] = "user"
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	for _, d := range out.Definitions {
		if d.LegacyName != "" {
			out.Values[d.LegacyName] = choiceLabel(d, out.Values[d.Name])
		}
	}
	err = tx.QueryRow(ctx, "select version from xhsky_c_option_version where user_id=$1", sub.UserID).Scan(&out.Version)
	if err == pgx.ErrNoRows {
		err = nil
	}
	return out, err
}
func (s *Service) GetOptions(ctx context.Context, sub Subject) (Options, error) {
	var out Options
	err := s.transact(ctx, func(tx pgx.Tx) error { var err error; out, err = s.options(ctx, tx, sub); return err })
	return out, err
}
func (s *Service) SaveOptions(ctx context.Context, sub Subject, values map[string]string, version int64) (Options, error) {
	var out Options
	normalized := map[string]string{}
	for k, v := range values {
		normalized[k] = v
	}
	values = normalized
	err := s.transact(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `insert into xhsky_c_option_version(user_id) values($1) on conflict do nothing`, sub.UserID); err != nil {
			return err
		}
		var current int64
		if err := tx.QueryRow(ctx, "select version from xhsky_c_option_version where user_id=$1 for update", sub.UserID).Scan(&current); err != nil {
			return err
		}
		if version != current {
			return conflict()
		}
		defs, err := s.options(ctx, tx, sub)
		if err != nil {
			return err
		}
		for _, d := range defs.Definitions {
			if mapped, ok := d.legacyValues[values[d.Name]]; ok {
				values[d.Name] = mapped
			}
		}
		for _, d := range defs.Definitions {
			v, ok := values[d.LegacyName]
			if d.LegacyName == "" || !ok {
				continue
			}
			delete(values, d.LegacyName)
			if strings.TrimSpace(v) == "" || utf8.RuneCountInString(v) > d.Length {
				return problem(422, d.Label+"必填且不超过"+strconv.Itoa(d.Length)+"字")
			}
			alias, ok := choiceValue(d, v)
			if !ok {
				return problem(422, d.Label+"选项无效")
			}
			// Older clients edit the canonical key; JSP-shaped clients edit the alias.
			// Prefer the one changed from the version-locked current value.
			if canonical, ok := values[d.Name]; ok && canonical != alias && alias == defs.Values[d.Name] {
				alias = canonical
			}
			values[d.Name] = alias
		}
		allowed := map[string]OptionDefinition{}
		for _, d := range defs.Definitions {
			allowed[d.Name] = d
		}
		if len(values) == 0 {
			return problem(422, "没有可保存的选项")
		}
		for key, value := range values {
			d, ok := allowed[key]
			if !ok {
				return problem(422, "未知或停用选项："+key)
			}
			if err = validateTyped(d.Type, value, d.Required, d.Length, false); err != nil {
				return err
			}
			if d.Choices != nil {
				if _, ok = d.Choices[value]; !ok {
					return problem(422, d.Label+"选项无效")
				}
			}
			if d.Min != nil || d.Max != nil {
				n, e := strconv.ParseInt(value, 10, 64)
				if e != nil || d.Min != nil && n < *d.Min || d.Max != nil && n > *d.Max {
					return problem(422, d.Label+"超出范围")
				}
			}
		}
		for key, value := range values {
			_, err = tx.Exec(ctx, `insert into ad_user_pref(sys_user_id,module,name,value,version)
 values($1,'sys_option',$2,$3,$4) on conflict(sys_user_id,module,name) do update set value=excluded.value,version=excluded.version`,
				sub.UserID, key, value, current+1)
			if err != nil {
				return err
			}
		}
		if _, err = tx.Exec(ctx, "update xhsky_c_option_version set version=version+1 where user_id=$1", sub.UserID); err != nil {
			return err
		}
		out, err = s.options(ctx, tx, sub)
		return err
	})
	return out, err
}

// optionBound reads an integer bound; NULL or a fraction means no bound
// (publication rejects fractions).
func optionBound(n pgtype.Numeric) *int64 {
	if !n.Valid {
		return nil
	}
	v, err := n.Int64Value()
	if err != nil || !v.Valid {
		return nil
	}
	return &v.Int64
}

// choiceLabel is the legacy representation of an option value: its choice label.
func choiceLabel(d OptionDefinition, value string) string {
	if label, ok := d.Choices[value]; ok {
		return label
	}
	return value
}

// choiceValue accepts a choice value or its label.
func choiceValue(d OptionDefinition, v string) (string, bool) {
	if _, ok := d.Choices[v]; ok || d.Choices == nil {
		return v, true
	}
	for value, label := range d.Choices {
		if label == v {
			return value, true
		}
	}
	return "", false
}

var decimalRE = regexp.MustCompile(`^-?\d+(\.\d+)?$`)

func validateTyped(kind, value string, required bool, length int, parameter bool) error {
	if value == "" {
		if required {
			return problem(422, "必填值不能为空")
		}
		return nil
	}
	if length > 0 && utf8.RuneCountInString(value) > length {
		return problem(422, "值超出最大长度")
	}
	switch kind {
	case "N":
		if !decimalRE.MatchString(value) {
			return problem(422, "值必须是数字")
		}
		if _, ok := new(big.Rat).SetString(value); !ok {
			return problem(422, "数字无效")
		}
	case "D":
		if _, err := time.Parse("2006-01-02", value); err != nil {
			return problem(422, "日期无效，格式为YYYY-MM-DD")
		}
	case "B":
		if parameter && value != "true" && value != "false" && value != "Y" && value != "N" {
			return problem(422, "值必须是布尔值")
		}
	case "S":
	default:
		return problem(422, "未知值类型")
	}
	return nil
}
func (s *Service) ChangePassword(ctx context.Context, sub Subject, old, p1, p2 string) error {
	tx, err := security.BeginPolicy(ctx, s.db(ctx), true)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = catalog.ChangePassword(ctx, tx, sub.UserID, sub.UserID, catalog.PasswordChange{Current: old, Password: p1, Confirm: p2}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func parameterDefaults(values map[string]any) {
	if _, ok := values["apply_mode"]; !ok {
		values["apply_mode"] = "unverified"
	}
}
func (s *Service) EffectiveParameter(ctx context.Context, sub Subject, id int64, entry ...string) (map[string]any, error) {
	table := "sys_v_param"
	if len(entry) > 0 && entry[0] == "sys_param" {
		table = "sys_param"
	}
	var out map[string]any
	err := s.transact(ctx, func(tx pgx.Tx) error {
		if err := s.Auth.Authorize(ctx, tx, sub, Resource{Table: table, ID: id}, "Q"); err != nil {
			return err
		}
		d, err := (unifiedPermissions{}).decision(ctx, tx, sub, Resource{Table: table, ID: id}, "Q")
		if err != nil {
			return err
		}
		if !d.Fields["value"].Visible || !d.Fields["effective_value"].Visible {
			return security.Deny("系统参数值不可读")
		}
		row, err := s.scopedRow(ctx, tx, sub, table, id, false)
		if err != nil {
			return err
		}
		out = map[string]any{"saved_value": row["value"], "effective_value": row["effective_value"], "apply_mode": row["apply_mode"],
			"desired_version": row["version"], "applied_version": row["applied_version"], "restart_required": row["apply_mode"] == "restart"}
		return nil
	})
	return out, err
}

// ResolveParameter shares B's authorized scope, precedence and NULL fallback semantics.
func (s *Service) ResolveParameter(ctx context.Context, sub Subject, name, fallback string) (string, error) {
	var value string
	err := s.transact(ctx, func(tx pgx.Tx) error {
		subject, err := security.LoadSubject(ctx, tx, sub.UserID)
		if err != nil {
			return err
		}
		if subject.ClientID != sub.TenantID || subject.OrgID != sub.OrgID {
			return security.Deny("执行身份范围已变化")
		}
		value, err = catalog.Parameter(ctx, tx, subject, name, &fallback)
		return err
	})
	return value, err
}
func decodeParams(raw json.RawMessage) (map[string]any, error) {
	var p map[string]any
	err := json.Unmarshal(raw, &p)
	if err != nil || p == nil {
		return nil, problem(422, "参数快照无效")
	}
	return p, nil
}

func (s *Service) LoadWorkerSettings(ctx context.Context, worker string) (time.Duration, error) {
	poll := 200 * time.Millisecond
	var id, version int64
	var value string
	err := s.db(ctx).QueryRow(ctx, `select id,value,version from public.sys_param
 where name='jobs.poll_ms' and sys_client_id=1 and isactive='Y' order by coalesce(sys_org_id,0) desc,id limit 1`).Scan(&id, &value, &version)
	if err == pgx.ErrNoRows {
		return poll, nil
	}
	if err != nil {
		return 0, err
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < 20 || n > 60000 {
		return 0, problem(422, "任务轮询配置无效")
	}
	poll = time.Duration(n) * time.Millisecond
	_, err = s.DB.Exec(ctx, "update sys_param set effective_value=$2,applied_version=$3 where id=$1", id, value, version)
	return poll, err
}

var numericType = regexp.MustCompile(`(?i)^NUMBER\((\d+)(?:,(\d+))?\)$`)

func validatePrecision(value, typ string) error {
	parts := numericType.FindStringSubmatch(typ)
	if parts == nil {
		return nil
	}
	precision, _ := strconv.Atoi(parts[1])
	scale := 0
	if parts[2] != "" {
		scale, _ = strconv.Atoi(parts[2])
	}
	digits := strings.Split(strings.TrimPrefix(value, "-"), ".")
	fraction := 0
	if len(digits) > 1 {
		fraction = len(digits[1])
	}
	if fraction > scale || len(strings.TrimLeft(digits[0], "0")) > precision-scale {
		return problem(422, "数字精度或小数位数超出字段范围")
	}
	return nil
}
