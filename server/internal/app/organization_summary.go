package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
)

// Lock first so a concurrent assignment or business insert cannot pass the
// non-summary check between the count and promotion.
func checkOrganizationPromotion(ctx context.Context, tx pgx.Tx, id int64, creating bool) error {
	var client int64
	var summary string
	if err := tx.QueryRow(ctx, "select sys_client_id,issummary from public.sys_org where id=$1 for update", id).Scan(&client, &summary); err != nil {
		return err
	}
	if !creating && summary == "Y" {
		return nil
	}
	// Count stored rows, including inactive/unpublished business tables. Views
	// such as SYS_USERS and SYS_V_PARAM and partition children would double-count.
	rows, err := tx.Query(ctx, `select t.relname,exists(select from pg_attribute a where a.attrelid=t.oid and a.attname='sys_client_id' and not a.attisdropped)
	from pg_class t join pg_attribute org on org.attrelid=t.oid and org.attname='sys_org_id' and not org.attisdropped
	where t.relnamespace='public'::regnamespace and t.relkind in ('r','p') and not t.relispartition and t.relname<>'xhsky_user'`)
	if err != nil {
		return err
	}
	var counts []string
	for rows.Next() {
		var table string
		var hasTenant bool
		if err = rows.Scan(&table, &hasTenant); err != nil {
			rows.Close()
			return err
		}
		if meta.IsOrganizationConfiguration(table) {
			continue
		}
		query := "select count(*) as n from " + pgx.Identifier{"public", table}.Sanitize() + " where sys_org_id::text=$1::text"
		if hasTenant {
			query += " and (sys_client_id is null or sys_client_id::text in ('0',$2::text))"
		}
		counts = append(counts, query)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return err
	}
	counts = append(counts, "select 0 as n")
	var users, business int64
	err = tx.QueryRow(ctx, "select (select count(*) from public.xhsky_user where sys_org_id=$1::text::bigint and sys_client_id=$2::text::bigint)"+
		", (select sum(n) from ("+
		strings.Join(counts, " union all ")+") occupied)", str(id), str(client)).Scan(&users, &business)
	if err != nil {
		return err
	}
	if users+business > 0 {
		return fail(422, fmt.Sprintf("组织下已有 %d 个用户、%d 条业务数据，不能设为汇总组织", users, business))
	}
	return nil
}
