package catalog

import (
	"context"
	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/published"
	"xh-sky/server/internal/security"
)

func ValidateDirectorySave(ctx context.Context, db security.DB, table string, id int64, vals map[string]any) error {
	if id == 0 {
		return nil
	}
	var role string
	if err := db.QueryRow(ctx, "select public.xhsky_form_role($1)", table).Scan(&role); err != nil {
		return err
	}
	if role != "catalog.directory" {
		return nil
	}
	if name, changed := vals["name"]; changed {
		var old string
		var used bool
		err := db.QueryRow(ctx, `select name,exists(select 1 from public.sys_table where sys_directory_id=$1)
 or exists(select 1 from public.b_groupperm where sys_directory_id=$1) from public.sys_directory where id=$1`, id).Scan(&old, &used)
		if err != nil {
			return err
		}
		if used && value(name) != old {
			return security.Invalid("目录已被表或权限引用，不能更改名称")
		}
	}
	return nil
}

// ValidateDirectoryBindings runs after proposed DML in the same transaction.
// A failure rolls back both the definition and its publication version.
func ValidateDirectoryBindings(ctx context.Context, db security.DB, table string, id, _ int64) error {
	if table != "sys_directory" && table != "sys_table" {
		return nil
	}
	registry, err := meta.TransactionRegistry(ctx, db)
	if err != nil {
		return err
	}
	if table == "sys_directory" {
		var master int64
		if err := db.QueryRow(ctx, "select coalesce(sys_table_id,0) from public.sys_directory where id=$1", id).Scan(&master); err != nil {
			return err
		}
		if master != 0 && registry.TableName(master) == "" {
			return security.Invalid("目录主表未发布")
		}
	} else {
		seen := map[int64]bool{}
		parent := id
		for parent != 0 {
			if seen[parent] || len(seen) > 64 {
				return security.Invalid("表父链存在循环或超过64层")
			}
			seen[parent] = true
			if err := db.QueryRow(ctx, "select coalesce(parent_table_id,0) from public.sys_table where id=$1", parent).Scan(&parent); err != nil {
				if err == pgx.ErrNoRows {
					return security.Invalid("parent_table_id：父表不存在")
				}
				return err
			}
		}
	}
	return published.CheckDraftDirectoryBindings(ctx, db, table, id)
}
