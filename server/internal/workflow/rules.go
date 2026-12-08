package workflow

import (
	"context"
	"encoding/json"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
	"xh-sky/server/migrations"
)

// Publication validates against the candidate's enabled physical fields in
// this transaction. Workflow edits and runtime checks use the published whitelist.
func conditionFieldAvailable(ctx context.Context, tx pgx.Tx, tableID int64, key string) bool {
	if ctx.Value(publicationValidationKey{}) != true {
		return meta.Check(meta.TableName(tableID), key) == nil
	}
	if name, ok := meta.PhysicalColumn(key); !ok || name != key || migrations.SensitiveColumn(key) {
		return false
	}
	var exists bool
	err := tx.QueryRow(ctx, `select exists(
 select from public.sys_column c join public.sys_table t on t.id=c.sys_table_id
 join pg_attribute a on a.attrelid=to_regclass('public.'||quote_ident(lower(t.name))) and a.attname=$2
 join pg_attribute pk on pk.attrelid=a.attrelid and pk.attname='id' and pk.attnum>0 and not pk.attisdropped
 where t.id=$1 and c.isactive='Y' and lower(c.dbname)=$2 and a.attnum>0 and not a.attisdropped
   and exists(select from public.sys_column i where i.sys_table_id=t.id and lower(i.dbname)='id' and i.isactive='Y')
 )`, tableID, key).Scan(&exists)
	return err == nil && exists
}

// Conditions use the existing R0 filter object, not legacy XML/SQL. This adapter
// validates storage only; B will supply the shared evaluator for D04 activation.
func ValidateCondition(ctx context.Context, tx pgx.Tx, target int64, raw string) error {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var filters map[string]json.RawMessage
	if len(raw) > 12000 || json.Unmarshal([]byte(raw), &filters) != nil || filters == nil {
		return invalid("filterobj", "条件格式无效，请使用条件编辑器")
	}
	for key, value := range filters {
		if !conditionFieldAvailable(ctx, tx, target, key) {
			return invalid("filterobj", "条件字段未发布："+key)
		}
		var coltype string
		var reference int64
		if err := tx.QueryRow(ctx, `select coltype,coalesce((xhsky_source->>'reference_table')::bigint,0)
 from `+meta.DataRelation(ctx, "sys_column")+` where sys_table_id=$1 and lower(dbname)=$2 and isactive='Y'`, target, key).Scan(&coltype,
			&reference); err != nil {
			return invalid("filterobj", "条件字段未启用："+key)
		}
		scalar := func(value any) error {
			if value == nil || value == "" {
				return nil
			}
			switch meta.Type(coltype) {
			case "number":
				if !regexp.MustCompile(`^-?\d+(\.\d+)?$`).MatchString(textValue(value)) {
					return invalid("filterobj", "条件数值无效："+key)
				}
			case "date":
				if _, err := time.Parse("2006-01-02", textValue(value)); err != nil {
					if _, err = time.Parse(time.RFC3339, textValue(value)); err != nil {
						return invalid("filterobj", "条件日期无效："+key)
					}
				}
			default:
				if _, ok := value.(string); !ok {
					return invalid("filterobj", "条件文本无效："+key)
				}
			}
			return nil
		}
		var v any
		if err := json.Unmarshal(value, &v); err != nil {
			return err
		}
		if v == nil {
			continue
		}
		switch v := v.(type) {
		case string, float64:
			if err := scalar(v); err != nil {
				return err
			}
		case map[string]any:
			for op, x := range v {
				switch op {
				case "min", "max":
					if meta.Type(coltype) == "text" || reference > 0 {
						return invalid("filterobj", "字段不支持范围："+key)
					}
					if err := scalar(x); err != nil {
						return err
					}
					switch x.(type) {
					case nil, string, float64:
					default:
						return invalid("filterobj", "范围值无效")
					}
				case "ids":
					if reference == 0 {
						return invalid("filterobj", "只有引用字段支持多选")
					}
					ids, ok := x.([]any)
					if !ok || len(ids) > 1000 {
						return invalid("filterobj", "引用选择无效")
					}
					for _, id := range ids {
						if intValue(id) < 1 {
							return invalid("filterobj", "引用ID无效")
						}
					}
				case "exclude":
					if _, ok := v["ids"]; !ok {
						return invalid("filterobj", "排除选项须与引用选择一同设置")
					}
					if _, ok := x.(bool); !ok {
						return invalid("filterobj", "排除选项无效")
					}
				case "labels": // R0 reference selection labels are display-only.
					if _, ok := x.([]any); !ok {
						return invalid("filterobj", "引用说明无效")
					}
				default:
					return invalid("filterobj", "条件操作未发布："+op)
				}
			}
		default:
			return invalid("filterobj", "条件值无效")
		}
	}
	return nil
}
func validateUsers(ctx context.Context, tx pgx.Tx, raw string) error {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var rule struct {
		IDs []int64 `json:"ids"`
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&rule) != nil || dec.Decode(&struct{}{}) != io.EOF || rule.IDs == nil || len(rule.IDs) > 1000 {
		return invalid("userfilter", "请选择有效的审批人")
	}
	for _, id := range rule.IDs {
		var active bool
		if id < 1 || tx.QueryRow(ctx, "select isactive from xhsky_user where id=$1", id).Scan(&active) != nil || !active {
			return invalid("userfilter", "审批人不存在或已停用")
		}
	}
	return nil
}

// A user link is a sequence of published field names, with SYS_USERS as its endpoint.
func validateUserLink(ctx context.Context, tx pgx.Tx, target int64, raw string) error {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	keys := strings.Split(strings.ToLower(raw), ";")
	if len(keys) > 8 {
		return invalid("userlink", "动态关联用户最多8级")
	}
	for i, key := range keys {
		if !conditionFieldAvailable(ctx, tx, target, key) {
			return invalid("userlink", "动态关联用户字段未发布")
		}
		var next int64
		err := tx.QueryRow(ctx, `select coalesce((xhsky_source->>'reference_table')::bigint,0)
   from `+meta.DataRelation(ctx, "sys_column")+` where sys_table_id=$1 and lower(dbname)=$2 and isactive='Y'`, target, key).Scan(&next)
		if err != nil || next == 0 {
			return invalid("userlink", "动态关联用户必须是有效的引用链")
		}
		if i == len(keys)-1 && next != 10085 {
			return invalid("userlink", "动态关联用户必须指向用户")
		}
		target = next
	}
	return nil
}
