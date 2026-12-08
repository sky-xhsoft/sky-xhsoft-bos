package catalog

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
	"xh-sky/server/migrations"
)

func value(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}
func integer(v any) int64 { n, _ := strconv.ParseInt(value(v), 10, 64); return n }

// ValidateSave is called before DML. Callback failures roll back the whole object.
func ValidateSave(ctx context.Context, db security.DB, actor int64, table string, id int64, vals map[string]any) error {
	s, e := security.LoadSubject(ctx, db, actor)
	if e != nil {
		return e
	}
	if table == "sys_table" || table == "sys_column" || table == "ad_v_column" {
		if e = security.Capability(ctx, db, s, "metadata.publish"); e != nil {
			return e
		}
	}
	if table == "sys_users" || table == "sys_groups" || table == "sys_columnsgrade" {
		cap := "user.manageMembership"
		if table == "sys_columnsgrade" {
			cap = "permission.manage"
		}
		if e = security.Capability(ctx, db, s, cap); e != nil {
			return e
		}
	}
	if table == "sys_users" {
		// Username '@', e-mail and Webpos checks are USERS_AC / USERS_AM (Z, 0802), run once after
		// the write in the same transaction. DISCOUNTLIMIT is an inactive source field (403 through
		// the API); this pre-write check stays for direct callers and is repeated by USERS_AC/AM.
		if discount, ok := vals["discountlimit"]; ok {
			n, e := strconv.ParseFloat(value(discount), 64)
			if e != nil || n < 0 {
				return security.Invalid("用户零售最低折扣不允许为负!")
			}
		}
		for _, key := range []string{"hr_employee_id", "areamng_id", "c_customer_id", "c_customerup_id", "c_store_id"} {
			if value(vals[key]) != "" {
				return security.Invalid("业务关联尚未发布适配器：" + key)
			}
		}
		if _, ok := vals["sgrade"]; ok {
			if e = security.Capability(ctx, db, s, "user.grade"); e != nil {
				return e
			}
		}
	}
	if v, ok := vals["sgrade"]; ok {
		n, e := strconv.Atoi(value(v))
		if e != nil || n < 0 || n > 999 {
			return security.Invalid("字段访问级别须为0到999的整数")
		}
	}
	if e = guardRoleIdentity(ctx, db, table, id, vals); e != nil {
		return e
	}
	var role string
	if e = db.QueryRow(ctx, "select public.xhsky_form_role($1)", table).Scan(&role); e != nil {
		return e
	}
	switch role {
	case "system.parameter":
		kind := value(vals["valuetype"])
		required := value(vals["value_required"]) == "Y"
		if id > 0 {
			var stored bool
			if e = db.QueryRow(ctx, "select valuetype,value_required='Y' from sys_param where id=$1", id).Scan(&kind, &stored); e != nil {
				return e
			}
			if _, given := vals["value_required"]; !given {
				required = stored
			}
		}
		for _, key := range []string{"value", "defaultvalue"} {
			if v, ok := vals[key]; ok {
				if e = ValidateParameter(kind, value(v)); e != nil {
					return e
				}
			}
		}
		// SYS_PARAM.VALUE_REQUIRED (1062): the value cannot be cleared and the
		// parameter cannot be disabled.
		if required {
			if v, ok := vals["value"]; ok && strings.TrimSpace(value(v)) == "" || id == 0 && !ok {
				return security.Invalid("必填参数的值不能为空")
			}
			if v, ok := vals["isactive"]; ok && value(v) == "N" {
				return security.Invalid("必填参数不能停用")
			}
		}
	case "catalog.action":
		return ValidateAction(vals)
	case "catalog.relation":
		return validateRefByTable(ctx, db, s, id, vals)
	}
	switch table {
	case "sys_accordion":
		if v, ok := vals["orderno"]; ok && value(v) != "" {
			if _, err := strconv.ParseInt(value(v), 10, 64); err != nil {
				return security.Invalid("折叠分类排序号须为整数")
			}
		}
	case "sys_columnsgrade":
		if id == 0 {
			var yes bool
			e = db.QueryRow(ctx, "select exists(select 1 from sys_column where id=$1 and sys_table_id=$2)", vals["sys_column_id"], vals["sys_table_id"]).Scan(&yes)
			if e != nil {
				return e
			}
			if !yes {
				return security.Invalid("字段不属于所选表")
			}
		}
	case "sys_user_attr":
		if v, ok := vals["name"]; ok {
			v = strings.ToUpper(value(v))
			if !regexp.MustCompile(`^[A-Z][A-Z_0-9]*$`).MatchString(value(v)) {
				return security.Invalid("变量名称无效")
			}
			switch v {
			case "USERID", "USER_ID", "SYS_CLIENT_ID", "SYS_ORG_ID", "SGRADE", "OPERATORID":
				return security.Invalid("不能覆盖系统用户变量")
			}
			vals["name"] = v
		}
		if v, ok := vals["value"]; ok {
			parts := strings.Split(value(v), ".")
			if len(parts) != 2 || parts[0] != "SYS_USERS" {
				return security.Invalid("变量来源须为已发布的 SYS_USERS 字段")
			}
			key := strings.ToLower(parts[1])
			if meta.Check("sys_users", key) != nil || CredentialField("sys_users", key) {
				return security.Invalid("变量来源字段未发布")
			}
		}
	case "sys_table":
		if selected, ok := vals["form_profile_id"]; ok && selected != nil && value(selected) != "" {
			var available bool
			if err := db.QueryRow(ctx, "select exists(select from xhsky_meta_runtime.sys_form_profile where id=$1 and enabled)", selected).Scan(&available); err != nil {
				return err
			}
			if !available {
				return security.Invalid("新建默认值模板尚未发布或已停用")
			}
		}
		if err := mergeFormSharing(ctx, db, id, vals); err != nil {
			return err
		}
		if name, supplied := vals["name"]; id == 0 || supplied {
			if err := validateFormName(ctx, db, id, value(name)); err != nil {
				return err
			}
		}
		if raw, ok := vals["filter"]; ok && value(raw) != "" {
			var name string
			if id > 0 {
				if e = db.QueryRow(ctx, "select lower(name) from sys_table where id=$1", id).Scan(&name); e != nil {
					return e
				}
			} else {
				name = strings.ToLower(value(vals["name"]))
			}
			scope, e := security.ParseTableScope(name, value(raw))
			if e != nil {
				return e
			}
			if _, _, e = security.CompileScope(scope, name, "", s, 0); e != nil {
				return e
			}
		}
	case "sys_column", "ad_v_column":
		if err := validateBoundaryRemoval(ctx, db, id, vals); err != nil {
			return err
		}
		if _, renamed := vals["dbname"]; renamed || vals["sys_table_id"] != nil {
			key := value(vals["dbname"])
			if id != 0 && key == "" {
				if err := db.QueryRow(ctx, "select dbname from public.sys_column where id=$1", id).Scan(&key); err != nil {
					return err
				}
			}
			if migrations.SensitiveColumn(key) {
				if id == 0 {
					return security.Invalid("禁止登记敏感字段：" + key)
				}
				var table string
				var existing bool
				err := db.QueryRow(ctx, `select lower(t.name), lower(c.dbname)=lower($2) and
				 ($3::bigint is null or c.sys_table_id=$3) from xhsky_meta_runtime.sys_column c
				 join xhsky_meta_runtime.sys_table t on t.id=c.sys_table_id where c.id=$1`, id, key, vals["sys_table_id"]).Scan(&table, &existing)
				if err != nil && err != pgx.ErrNoRows {
					return err
				}
				if !existing || !migrations.ExistingSensitiveColumn(table, key, id) {
					return security.Invalid("禁止登记敏感字段：" + key)
				}
			}
		}
		if err := validateNewFormColumn(ctx, db, id, vals); err != nil {
			return err
		}
		if raw, ok := vals["props"]; ok {
			var v map[string]any
			if value(raw) != "" && json.Unmarshal([]byte(value(raw)), &v) != nil {
				return security.Invalid("字段属性 JSON 无效")
			}
			var oldGrade int
			if id > 0 {
				e = db.QueryRow(ctx, `select coalesce(nullif(props,'')::jsonb->>'sgrade','0')::int from sys_column where id=$1`, id).Scan(&oldGrade)
				if e != nil {
					return e
				}
			}
			if grade, ok := v["sgrade"]; ok {
				n, err := strconv.Atoi(value(grade))
				if err != nil || n < 0 || n > 999 {
					return security.Invalid("字段级别无效")
				}
				if e = security.Capability(ctx, db, s, "permission.manage"); e != nil {
					return e
				}
			} else if oldGrade != 0 {
				// Clearing/replacing props must not silently remove a protected grade.
				if e = security.Capability(ctx, db, s, "permission.manage"); e != nil {
					return e
				}
			}
		}
	}
	return nil
}
func ValidateParameter(kind, v string) error {
	switch kind {
	case "S":
		return nil
	case "N":
		if n, e := strconv.ParseFloat(v, 64); e == nil && !math.IsInf(n, 0) && !math.IsNaN(n) {
			return nil
		}
	case "D":
		if _, e := time.Parse("2006-01-02", v); e == nil {
			return nil
		}
	case "B":
		if v == "Y" || v == "N" || v == "true" || v == "false" {
			return nil
		}
	default:
		return security.Invalid("参数值类型未注册")
	}
	return security.Invalid("参数值与值类型不符")
}
func AfterSave(ctx context.Context, db security.DB, actor int64, table string, id int64) error {
	switch table {
	// sys_columnsgrade (AD_COLUMNSGRADE_AC) and sys_groups (GROUPS_AM) run as ported routines
	// from xhsky_legacy.callback (migration 0801), dispatched once by the generic save path.
	case "sys_users":
		// ISSMS without a mobile number is reset by USERS_AC / USERS_AM (Z, 0802).
	}
	if e := security.AuditEvent(ctx, db, actor, "save:"+table, id, map[string]any{}); e != nil {
		return e
	}
	if meta.IsConfiguration(table) {
		return nil
	}
	return security.Bump(ctx, db)
}
func AfterDelete(ctx context.Context, db security.DB, actor int64, table string, id int64) error {
	if e := security.AuditEvent(ctx, db, actor, "delete:"+table, id, map[string]any{}); e != nil {
		return e
	}
	// A still-published field with a deleted live policy fails closed. Expire
	// cached capabilities immediately even though the structure is still a draft.
	if meta.IsConfiguration(table) && table != "sys_column" && table != "ad_v_column" {
		return nil
	}
	return security.Bump(ctx, db)
}

func BeforeDelete(ctx context.Context, db security.DB, actor int64, table string, id int64) error {
	if err := guardRoleIdentity(ctx, db, table, id, nil); err != nil {
		return err
	}
	if table == "sys_table" || table == "sys_column" || table == "ad_v_column" {
		if err := security.Capability(ctx, db, security.Subject{UserID: actor}, "metadata.publish"); err != nil {
			return err
		}
		if table != "sys_table" {
			return validateBoundaryRemoval(ctx, db, id, nil)
		}
		return nil
	}
	dependency := ""
	if table == "sys_listuiconf" {
		dependency = "select exists(select 1 from b_display_binding where list_ui_id=$1)"
	} else if table == "sys_objuiconf" {
		dependency = "select exists(select 1 from sys_table where sys_objuiconf_id=$1)"
	}
	if dependency != "" {
		var used bool
		if err := db.QueryRow(ctx, dependency, id).Scan(&used); err != nil {
			return err
		}
		if used {
			return security.Conflict("显示配置仍被表布局引用")
		}
	}
	if table == "sys_sequence" {
		// The use check is AD_SEQUENCE_BD (migration 0801), run right after this hook.
		_, e := db.Exec(ctx, "delete from b_sequence_request where sequence_id=$1", id)
		return e
	}
	if table != "sys_groups" {
		return nil
	}
	s, e := security.LoadSubject(ctx, db, actor)
	if e != nil {
		return e
	}
	if e = security.Capability(ctx, db, s, "user.manageMembership"); e != nil {
		return e
	}
	rows, e := db.Query(ctx, "select user_id from xhsky_group_user where group_id=$1 order by user_id", id)
	if e != nil {
		return e
	}
	members := []int64{}
	for rows.Next() {
		var user int64
		if e = rows.Scan(&user); e != nil {
			rows.Close()
			return e
		}
		members = append(members, user)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	for _, user := range members {
		if e = ChangeMembership(ctx, db, actor, user, id, false); e != nil {
			return e
		}
	}
	if _, e = db.Exec(ctx, "delete from xhsky_group_permission where group_id=$1", id); e != nil {
		return e
	}
	_, e = db.Exec(ctx, "delete from b_groupperm where group_id=$1", id)
	return e
}
