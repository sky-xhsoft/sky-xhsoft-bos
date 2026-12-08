// Package workflow implements stream D. It never executes legacy SQL or Java programs.
package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
)

type Error struct {
	Status  int
	Message string
	Field   string
}

func (e *Error) SafeMessage() string      { return e.Message }
func (e *Error) Error() string            { return e.Message }
func invalid(field, message string) error { return &Error{422, message, field} }
func conflict(message string) error       { return &Error{409, message, ""} }
func IsDefinition(table string) bool {
	switch table {
	case "au_process", "au_phase", "au_phase_user", "au_process_tpl":
		return true
	}
	return false
}
func intValue(v any) int64 {
	switch n := v.(type) {
	case float64:
		if n != float64(int64(n)) {
			return 0
		}
		return int64(n)
	case int64:
		return n
	case int:
		return int64(n)
	}
	n, _ := strconv.ParseInt(fmt.Sprint(v), 10, 64)
	return n
}
func textValue(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}
func readRow(ctx context.Context, tx pgx.Tx, table string, id int64, lock bool) (map[string]any, error) {
	if !IsDefinition(table) {
		return nil, invalid("table", "不是工作流定义表")
	}
	query := "select row_to_json(t) from " + meta.Quote(table) + " t where id=$1"
	if lock {
		query += " for update"
	}
	var raw []byte
	if err := tx.QueryRow(ctx, query, id).Scan(&raw); err != nil {
		if err == pgx.ErrNoRows {
			return nil, &Error{404, "记录不存在", ""}
		}
		return nil, err
	}
	var row map[string]any
	err := json.Unmarshal(raw, &row)
	return row, err
}

// BeforeSave runs after core field/reference validation, inside the same transaction.
// The process lock serializes edits to its phases, people and revision snapshot.
func BeforeSave(ctx context.Context, tx pgx.Tx, table string, id, expected int64, vals map[string]any) error {
	if !IsDefinition(table) {
		return nil
	}
	combined := map[string]any{}
	if id > 0 {
		row, err := readRow(ctx, tx, table, id, false)
		if err != nil {
			return err
		}
		combined = row
	}
	for k, v := range vals {
		combined[k] = v
	}
	if err := lockParent(ctx, tx, table, combined); err != nil {
		return err
	}
	if id > 0 {
		row, err := readRow(ctx, tx, table, id, true)
		if err != nil {
			return err
		}
		if expected < 1 || intValue(row["version"]) != expected {
			return conflict("记录已被修改，请刷新后重试；当前修改尚未保存")
		}
		combined = row
		for k, v := range vals {
			combined[k] = v
		}
		vals["version"] = expected + 1
	} else {
		vals["version"] = int64(1)
	}
	return Validate(ctx, tx, table, combined)
}
func lockParent(ctx context.Context, tx pgx.Tx, table string, row map[string]any) error {
	var pid int64
	switch table {
	case "au_phase":
		pid = intValue(row["au_process_id"])
	case "au_phase_user":
		if err := tx.QueryRow(ctx, "select au_process_id from public.au_phase where id=$1", intValue(row["au_phase_id"])).Scan(&pid); err != nil {
			return invalid("au_phase_id", "请选择有效的工作流阶段")
		}
	default:
		return nil
	}
	var archived bool
	if err := tx.QueryRow(ctx, "select archived_at is not null from public.au_process where id=$1 for update", pid).Scan(&archived); err != nil {
		return invalid("au_process_id", "请选择有效的工作流")
	}
	if archived {
		return conflict("工作流已归档，不能修改其阶段或审核人")
	}
	return nil
}

// Validate is also used during template generation, which legacy SQL omitted.
func Validate(ctx context.Context, tx pgx.Tx, table string, row map[string]any) error {
	ctx = meta.WithDraftData(ctx)
	var target int64
	switch table {
	case "au_process":
		target = intValue(row["sys_table_id"])
		if row["archived_at"] != nil {
			return conflict("工作流已归档")
		}
	case "au_phase":
		if err := tx.QueryRow(ctx, "select sys_table_id from public.au_process where id=$1", intValue(row["au_process_id"])).Scan(&target); err != nil {
			return err
		}
		if intValue(row["orderno"]) <= 0 {
			return invalid("orderno", "序号必须为正整数")
		}
		if row["reject_num"] != nil && intValue(row["reject_num"]) < 1 {
			return invalid("reject_num", "最少驳回人数须为空或正整数")
		}
		for _, prefix := range []string{"succ", "fail", "timeout"} {
			if textValue(row[prefix+"_action"]) == "P" && LocalPrograms()[textValue(row[prefix+"_program"])] == nil {
				if _, err := stageBinding(ctx, tx, target, textValue(row[prefix+"_program"]), true); err != nil {
					return invalid(prefix+"_program", "处理程序尚未注册，不能选择程序动作")
				}
			}
		}
	case "au_process_tpl":
		target = intValue(row["sys_table_id"])
	case "au_phase_user":
		if err := tx.QueryRow(ctx, `select p.sys_table_id from public.au_phase h join public.au_process p on p.id=h.au_process_id where h.id=$1`,
			intValue(row["au_phase_id"])).Scan(&target); err != nil {
			return err
		}
		if id := intValue(row["sys_user_id"]); id > 0 {
			var active bool
			if err := tx.QueryRow(ctx, "select isactive from xhsky_user where id=$1", id).Scan(&active); err != nil || !active {
				return invalid("sys_user_id", "审核人不存在或已停用")
			}
		}
	}
	if table == "au_phase" || table == "au_process_tpl" {
		if intValue(row["permit_num"]) < 1 {
			return invalid("permit_num", "最少批准人数必须为正整数")
		}
		if intValue(row["waittime"]) < 0 || intValue(row["waittime"]) > 36500 {
			return invalid("waittime", "待批天数须在0至36500之间")
		}
		for i := 1; i <= 3; i++ {
			key := fmt.Sprintf("sys_column%d_id", i)
			if fid := intValue(row[key]); fid > 0 {
				var owner int64
				if err := tx.QueryRow(ctx, "select sys_table_id from public.sys_column where id=$1 and isactive='Y'", fid).Scan(&owner); err != nil || owner != target {
					return invalid(key, fmt.Sprintf("字段%d必须来自流程上指定的表", i))
				}
			}
		}
	}
	if err := ValidateCondition(ctx, tx, target, textValue(row["filterobj"])); err != nil {
		return err
	}
	if err := validateUsers(ctx, tx, textValue(row["userfilter"])); err != nil {
		return err
	}
	if err := validateUserLink(ctx, tx, target, textValue(row["userlink"])); err != nil {
		return err
	}
	if table == "au_process" && intValue(row["id"]) > 0 {
		rows, err := tx.Query(ctx, "select id from public.au_phase where au_process_id=$1 order by id", intValue(row["id"]))
		if err != nil {
			return err
		}
		ids := []int64{}
		for rows.Next() {
			var id int64
			if err = rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, id)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		for _, id := range ids {
			phase, err := readRow(ctx, tx, "au_phase", id, false)
			if err != nil {
				return err
			}
			// Explicitly compare against the proposed process target before the parent UPDATE.
			for i := 1; i <= 3; i++ {
				key := fmt.Sprintf("sys_column%d_id", i)
				if fid := intValue(phase[key]); fid > 0 {
					var owner int64
					if err = tx.QueryRow(ctx, "select sys_table_id from public.sys_column where id=$1", fid).Scan(&owner); err != nil {
						return err
					}
					if owner != target {
						return invalid("sys_table_id", "已有阶段摘要字段不属于所选表，请先调整阶段")
					}
				}
			}
			if err = ValidateCondition(ctx, tx, target, textValue(phase["filterobj"])); err != nil {
				return err
			}
		}
	}
	return nil
}
