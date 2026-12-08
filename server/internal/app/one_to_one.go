package app

import (
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
)

// Legacy ASSOCTYPE is descriptive, not a database constraint. Enforce its
// cardinality on the shared write path as well as on the demo's physical key.
// Do not use the user's visible tabs/row scope: an unreadable child still exists.
func (a *App) lockOneToOne(r *http.Request, tx pgx.Tx, m *Model) ([]string, error) {
	registry, err := meta.TransactionRegistry(r.Context(), tx)
	if err != nil {
		return nil, err
	}
	storage := registry.Storage(m.Name)
	rows, err := tx.Query(r.Context(), `select distinct lower(coalesce(
 (select dbname from xhsky_meta_runtime.sys_column where id=r.sys_refby_column_id),
 (select x.dbname from xhsky_meta_runtime.sys_column x where x.sys_table_id=c.id and x.ref_column_id=p.pk_column_id
  order by x.orderno,x.id limit 1)))
 from xhsky_meta_runtime.sys_refbytable r join xhsky_meta_runtime.sys_table c on c.id=r.sys_refby_table_id
 join xhsky_meta_runtime.sys_table p on p.id=r.sys_table_id
 where `+refByTenantSQL+` and r.isactive='Y' and r.assoctype='1' and c.isactive='Y'
 and (lower(c.name)=$1 or lower(c.name)=$3)`, m.Name, current(r).ID, storage)
	if err != nil {
		return nil, err
	}
	var keys []string
	for rows.Next() {
		var key *string
		if err = rows.Scan(&key); err != nil {
			rows.Close()
			return nil, err
		}
		if key != nil {
			if err = registry.Check(storage, *key); err != nil {
				rows.Close()
				return nil, fail(422, "一对一关联字段未发布")
			}
			keys = append(keys, *key)
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	if len(keys) > 0 {
		// Lock before either parent or child row locks. A table-level advisory lock
		// also covers defaults and AK resolution and avoids a parent/FK lock inversion.
		_, err = tx.Exec(r.Context(), "select pg_advisory_xact_lock(hashtextextended($1,0))", "xhsky:one-to-one:"+storage)
	}
	return keys, err
}

func checkOneToOne(r *http.Request, tx pgx.Tx, m *Model, id int64, values map[string]any, keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	registry, err := meta.TransactionRegistry(r.Context(), tx)
	if err != nil {
		return err
	}
	storage := registry.Storage(m.Name)
	for _, key := range keys {
		value, supplied := values[key]
		if !supplied && id != 0 {
			if err := tx.QueryRow(r.Context(), "select "+meta.Quote(key)+" from "+meta.Quote(storage)+" where id=$1", id).
				Scan(&value); err != nil {
				return err
			}
		}
		if value == nil || str(value) == "" {
			continue
		}
		var exists bool
		statement := fmt.Sprintf("select exists(select 1 from %s where %s=$1 and id<>$2)", meta.Quote(storage), meta.Quote(key))
		if err := tx.QueryRow(r.Context(), statement, value, id).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return fail(409, "一对一关联记录已存在，不能为同一父记录保存第二条；请刷新后查看")
		}
	}
	return nil
}
