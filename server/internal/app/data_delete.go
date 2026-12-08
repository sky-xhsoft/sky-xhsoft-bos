package app

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5"

	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/meta"
)

type deletionTarget struct {
	table string
	id    int64
}

func deletionAliases(registry *meta.Registry, table string) []int64 {
	var aliases []int64
	for tid, name := range registry.TableNames() {
		if registry.Storage(name) == table {
			aliases = append(aliases, tid)
		}
	}
	return aliases
}

func clearReferenceSets(ctx context.Context, tx pgx.Tx, aliases []int64, id int64) error {
	var linked bool
	if err := tx.QueryRow(ctx, "select exists(select 1 from w_reference_link where target_table_id=ANY($1) and target_id=$2)", aliases,
		id).Scan(&linked); err != nil {
		return err
	}
	if linked {
		return fail(409, "记录仍被多值引用，请先清理引用")
	}
	if _, err := tx.Exec(ctx, "delete from w_reference_set where owner_id=$1 and column_id in (select id from xhsky_meta_runtime.sys_column"+
		" where sys_table_id=ANY($2))",
		id, aliases); err != nil {
		return err
	}
	return nil
}

// Resolve ordinary ref_column_id and older source-only references against the
// pinned publication. Both declarations may describe the same relationship.
func (a *App) applyDeleteReferences(r *http.Request, tx pgx.Tx, registry *meta.Registry, target deletionTarget, aliases []int64,
	path map[deletionTarget]bool) error {
	if path[target] {
		return fail(409, "引用联动存在循环，请先清理引用")
	}
	path[target] = true
	defer delete(path, target)
	ctx := r.Context()
	rows, err := tx.Query(ctx, `select c.sys_table_id,lower(c.dbname),
		case when rc.sys_table_id=any($1) then lower(rc.dbname) else 'id' end,
		upper(coalesce(c.ondelete,'')),coalesce(c.nullable,'Y')='Y'
		from xhsky_meta_runtime.sys_column c left join xhsky_meta_runtime.sys_column rc on rc.id=c.ref_column_id
		where c.isactive='Y'
		  and (rc.sys_table_id=any($1::bigint[]) or c.xhsky_source->>'reference_table' in
		    (select unnest($1::bigint[])::text))
		order by c.id`, aliases)
	if err != nil {
		return err
	}
	type reference struct {
		tableID                  int64
		key, targetKey, onDelete string
		nullable                 bool
	}
	refs, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (reference, error) {
		var ref reference
		err := row.Scan(&ref.tableID, &ref.key, &ref.targetKey, &ref.onDelete, &ref.nullable)
		return ref, err
	})
	if err != nil {
		return err
	}
	for _, ref := range refs {
		table := registry.TableName(ref.tableID)
		if registry.Check(table, ref.key) != nil {
			continue // Virtual fields cannot contain stored references.
		}
		match := meta.Quote(ref.key) + "=$1"
		if ref.targetKey != "id" {
			if registry.Check(target.table, ref.targetKey) != nil {
				return fail(409, "引用目标字段不可用，请先核对已发布定义")
			}
			match = meta.Quote(ref.key) + "=(select " + meta.Quote(ref.targetKey) + " from " + meta.Quote(target.table) + " where id=$1)"
		}
		var exists bool
		if err := tx.QueryRow(ctx, "select exists(select 1 from "+meta.Quote(table)+" where "+match+")", target.id).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			continue
		}
		var action string
		switch ref.onDelete {
		case "SETNULL", "SET NULL":
			if !ref.nullable {
				return fail(409, "记录仍被引用，且引用字段不允许为空")
			}
			action = "M"
		case "CASCADE", "CASCASE":
			action = "D"
		default:
			return fail(409, "记录仍被引用，请先清理子表或引用")
		}
		if err := a.linkedMutation(r, tx, table, ref.key, match, action, target.id, registry, path); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) remove(w http.ResponseWriter, r *http.Request) error {
	m, e := a.load(r, "D")
	if e != nil {
		return e
	}
	id, e := rowID(r.PathValue("id"))
	if e != nil {
		return e
	}
	if e = a.authorizeRecord(r, m.Name, "D", id); e != nil {
		return e
	}
	parent, pid, e := a.parent(r, m)
	if e != nil {
		return e
	}
	if parent != nil {
		var matches bool
		if e = a.db(r.Context()).QueryRow(r.Context(), "select exists(select 1 from "+meta.Quote(m.Name)+
			" where id=$1 and "+meta.Quote(parent.Key)+"=$2)", id, pid).Scan(&matches); e != nil {
			return e
		}
		if !matches {
			return fail(404, "记录不存在或不属于该父记录")
		}
	}
	tx, e := a.db(r.Context()).Begin(r.Context())
	if e != nil {
		return e
	}
	defer tx.Rollback(r.Context())
	if e = a.reportLockConfiguration(r, tx, m, id); e != nil {
		return e
	}
	if _, e = tx.Exec(r.Context(), "select set_config('xhsky.interface_delete','on',true)"); e != nil {
		return e
	}
	r = r.Clone(context.WithValue(r.Context(), transactionKey{}, tx))
	if _, e = a.lockTree(r, tx, m.Name); e != nil {
		return e
	}
	if e = a.authorizeRecord(r, m.Name, "D", id); e != nil {
		return e
	}
	if e = a.checkTreeDelete(r, tx, m, id); e != nil {
		return e
	}
	var lockedID int64
	if e = tx.QueryRow(r.Context(), "select id from "+meta.Quote(m.Name)+" where id=$1 for update", id).Scan(&lockedID); e != nil {
		if e == pgx.ErrNoRows {
			return fail(404, "记录不存在")
		}
		return e
	}
	if e = a.authorizeRecord(r, m.Name, "D", id); e != nil {
		return e
	}
	registry, e := meta.TransactionRegistry(r.Context(), tx)
	if e != nil {
		return e
	}
	target := deletionTarget{registry.Storage(m.Name), id}
	aliases := deletionAliases(registry, target.table)
	if e = clearReferenceSets(r.Context(), tx, aliases, id); e != nil {
		return e
	}
	if e = catalog.BeforeDelete(r.Context(), tx, current(r).ID, m.Name, id); e != nil {
		return e
	}
	if e = a.legacyCallback(r, tx, m.Name, "BD", id); e != nil {
		return e
	}
	if e = a.checkTreeDelete(r, tx, m, id); e != nil {
		return e
	}
	if handled, err := a.deleteWorkflow(w, r, tx, m, id); handled {
		return err
	}
	if e = a.applyDeleteReferences(r, tx, registry, target, aliases, map[deletionTarget]bool{}); e != nil {
		return e
	}
	if e = a.authorizeRecord(r, m.Name, "D", id); e != nil {
		return e
	}
	// ObjectDelete: the parent row is read before the detail goes, its AM runs after.
	link, e := a.detailParent(r, tx, m.Name)
	if e != nil {
		return e
	}
	parentID, e := link.rowID(r, tx, id)
	if e != nil {
		return e
	}
	if e = a.lockWritableParent(r, tx, link.table, parentID); e != nil {
		return e
	}
	tag, e := tx.Exec(r.Context(), "delete from "+meta.Quote(registry.Storage(m.Name))+" where id=$1", id)
	if e != nil {
		return e
	}
	if tag.RowsAffected() == 0 {
		return fail(404, "记录不存在")
	}
	if e = a.parentAM(r, tx, link, parentID); e != nil {
		return e
	}
	if e = a.queueDispatch(r, tx, m.Name, id, "D"); e != nil {
		return e
	}
	if e = catalog.AfterDelete(r.Context(), tx, current(r).ID, m.Name, id); e != nil {
		return e
	}
	if e = a.recordObjectLog(r, tx, m, id, "D"); e != nil {
		return e
	}
	if e = tx.Commit(r.Context()); e != nil {
		return e
	}
	write(w, 200, map[string]bool{"ok": true})
	return nil
}
