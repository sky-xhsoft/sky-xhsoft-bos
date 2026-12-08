package app

import (
	"fmt"
	"github.com/jackc/pgx/v5"
	"net/http"
	"xh-sky/server/internal/meta"
)

// Lock the same physical tree for every logical entry point, before row locks.
// Advisory locks are transaction-scoped, so a failed callback rolls back all work.
func (a *App) lockTree(r *http.Request, tx pgx.Tx, table string) (*TreeConfig, error) {
	registry, err := meta.TransactionRegistry(r.Context(), tx)
	if err != nil {
		return nil, err
	}
	real := registry.Storage(table)
	var tid int64
	for id, name := range registry.TableNames() {
		if name == real {
			tid = id
			break
		}
	}
	config, err := a.treeDefinition(r.Context(), tid)
	if err != nil || config == nil {
		return config, err
	}
	_, err = tx.Exec(r.Context(), "select pg_advisory_xact_lock(1710820,$1::int)", tid)
	return config, err
}

// These checks enforce structure even if the caller cannot display tree fields.
// No hidden ancestor IDs or child counts are returned in validation errors.
func (a *App) checkTreeRow(r *http.Request, tx pgx.Tx, m *Model, id int64) error {
	config, err := a.lockTree(r, tx, m.Name)
	if err != nil || config == nil {
		return err
	}
	if err = a.authorizeRecord(r, m.Name, "Q", id); err != nil {
		return err
	}
	registry, err := meta.TransactionRegistry(r.Context(), tx)
	if err != nil {
		return err
	}
	table := meta.Quote(registry.Storage(m.Name))
	parent, summary := meta.Quote(config.Parent), meta.Quote(config.Summary)
	var pid int64
	var flag string
	err = tx.QueryRow(r.Context(), "select coalesce("+parent+",0),coalesce("+summary+",'N') from "+table+" where id=$1", id).Scan(&pid, &flag)
	if err != nil {
		return err
	}
	var children bool
	err = tx.QueryRow(r.Context(), "select exists(select 1 from "+table+" where "+parent+"=$1)", id).Scan(&children)
	if err != nil {
		return err
	}
	if flag != "Y" && flag != "N" {
		return fail(422, "汇总标识必须是Y或N")
	}
	if children && flag != "Y" {
		return fail(422, "有子节点的记录不能改为明细节点")
	}
	seen := map[int64]bool{id: true}
	for next := pid; next > 0; {
		if seen[next] || len(seen) > 1000 {
			return fail(422, "父节点不能指向自身或后代，层级不得超过1000")
		}
		seen[next] = true
		if err = a.authorizeRecord(r, m.Name, "Q", next); err != nil {
			return fail(403, "父节点路径不在允许范围内")
		}
		if err = tx.QueryRow(r.Context(), "select coalesce("+parent+",0) from "+table+" where id=$1", next).Scan(&next); err != nil {
			return err
		}
	}
	if pid == 0 {
		return nil
	}
	var parentSummary string
	if err = tx.QueryRow(r.Context(), "select coalesce("+summary+",'N') from "+table+" where id=$1", pid).Scan(&parentSummary); err != nil {
		return err
	}
	if parentSummary == "Y" {
		return nil
	}
	// Legacy U_COMMENTCATEGORY_AC/AM promotes the parent without demoting an old parent.
	if err = a.authorizeRecord(r, m.Name, "M", pid); err != nil {
		return fail(403, "父节点不能在当前权限内提升为汇总节点")
	}
	if registry.Storage(m.Name) == "sys_org" {
		if err = checkOrganizationPromotion(r.Context(), tx, pid, false); err != nil {
			return err
		}
	}
	modified := ""
	if registry.HasColumn(registry.Storage(m.Name), "modifieddate") {
		modified = ",modifieddate=now()"
	}
	if _, err = tx.Exec(r.Context(), "update "+table+" set "+summary+"='Y'"+modified+" where id=$1", pid); err != nil {
		return err
	}
	if err = a.authorizeRecord(r, m.Name, "M", pid); err != nil {
		return err
	}
	return a.recordObjectLog(r, tx, m, pid, "M")
}

func (a *App) checkTreeDelete(r *http.Request, tx pgx.Tx, m *Model, id int64) error {
	config, err := a.lockTree(r, tx, m.Name)
	if err != nil || config == nil {
		return err
	}
	registry, err := meta.TransactionRegistry(r.Context(), tx)
	if err != nil {
		return err
	}
	var exists bool
	err = tx.QueryRow(r.Context(), "select exists(select 1 from "+meta.Quote(registry.Storage(m.Name))+" where "+meta.Quote(config.Parent)+
		"=$1)", id).Scan(&exists)
	if err != nil {
		return err
	}
	if exists {
		return fail(409, "节点仍有子节点，不能删除")
	}
	return nil
}

// Cascades through a logical entry cannot mutate referenced records outside policy.
func (a *App) linkedMutation(r *http.Request, tx pgx.Tx, table, key, match, action string, id int64, registry *meta.Registry,
	path map[deletionTarget]bool) error {
	if _, err := a.lockTree(r, tx, table); err != nil {
		return err
	}
	rows, err := tx.Query(r.Context(), "select id from "+meta.Quote(table)+" where "+match+" order by id limit 1001 for update", id)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	if len(ids) > 1000 {
		return fail(409, "引用联动超过1000条，请分批清理")
	}
	m := &Model{Name: table, RealTable: registry.RealTable(table)}
	for tid, name := range registry.TableNames() {
		if name == table {
			m.ID = tid
			break
		}
	}
	for _, linked := range ids {
		if err = a.authorizeRecord(r, table, action, linked); err != nil {
			return fail(403, fmt.Sprintf("引用表 %s 的联动操作超出权限范围", table))
		}
		if action == "D" {
			if err = a.checkTreeDelete(r, tx, m, linked); err != nil {
				return err
			}
			target := deletionTarget{registry.Storage(table), linked}
			aliases := deletionAliases(registry, target.table)
			if err = clearReferenceSets(r.Context(), tx, aliases, linked); err != nil {
				return err
			}
			if err = a.applyDeleteReferences(r, tx, registry, target, aliases, path); err != nil {
				return err
			}
			if err = a.authorizeRecord(r, table, action, linked); err != nil {
				return err
			}
		}
	}
	statement := "delete from " + meta.Quote(registry.Storage(table)) + " where id=ANY($1)"
	if action == "M" {
		statement = "update " + meta.Quote(registry.Storage(table)) + " set " + meta.Quote(key) + "=null where id=ANY($1)"
	}
	if _, err = tx.Exec(r.Context(), statement, ids); err != nil {
		return err
	}
	if action == "M" {
		for _, linked := range ids {
			if err = a.authorizeRecord(r, table, action, linked); err != nil {
				return err
			}
			if err = a.checkTreeRow(r, tx, m, linked); err != nil {
				return err
			}
		}
	}
	return nil
}
