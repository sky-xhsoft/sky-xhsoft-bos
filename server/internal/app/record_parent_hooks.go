package app

import (
	"net/http"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
)

// SYS_TABLE.PARENT_TABLE_ID as in the original (ObjectCreate / ObjectModify / ObjectDelete):
// after a detail row is created, modified or deleted, the parent table's AM program runs for
// the parent rows (DefaultWebEventHelper.getParentTablePKIDs: the detail's column that refers
// to the parent's PK), to recompute totals. Only when the parent has an AM program; the parent
// rows must still be modifiable (checkTableRowsModifiable: not submitted).

type detailParent struct {
	table, key, storage string
	hasAM               bool
}

func (a *App) detailParent(r *http.Request, tx pgx.Tx, child string) (link detailParent, err error) {
	registry, err := meta.TransactionRegistry(r.Context(), tx)
	if err != nil {
		return link, err
	}
	err = tx.QueryRow(r.Context(), `select lower(p.name), coalesce((select lower(c.dbname) from xhsky_meta_runtime.sys_column c
 where c.sys_table_id=t.id and c.isactive='Y' and c.ref_column_id=p.pk_column_id order by c.orderno nulls last,c.id limit 1),''),
 xhsky_legacy.callback_name(lower(p.name),'AM') is not null
 from xhsky_meta_runtime.sys_table t join xhsky_meta_runtime.sys_table p on p.id=t.parent_table_id and p.isactive='Y' where lower(t.name)=$1`, child).
		Scan(&link.table, &link.key, &link.hasAM)
	if err == pgx.ErrNoRows || err == nil && (link.key == "" || registry.Check(child, link.key) != nil || !registry.HasTable(link.table)) {
		return detailParent{}, nil
	}
	link.storage = registry.Storage(child)
	return link, err
}

func (link detailParent) rowID(r *http.Request, tx pgx.Tx, id int64) (int64, error) {
	if link.table == "" || id == 0 {
		return 0, nil
	}
	var pid *int64
	err := tx.QueryRow(r.Context(), "select "+meta.Quote(link.key)+" from "+meta.Quote(link.storage)+" where id=$1", id).Scan(&pid)
	if err == pgx.ErrNoRows || err == nil && pid == nil {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return *pid, nil
}

func (a *App) lockWritableParent(r *http.Request, tx pgx.Tx, parent string, pid int64) error {
	if parent == "" || pid == 0 {
		return nil
	}
	if err := a.authorizeRecord(r, parent, "M", pid); err != nil {
		return err
	}
	registry, err := meta.TransactionRegistry(r.Context(), tx)
	if err != nil {
		return err
	}
	modifiable := "true"
	status := "status"
	if key := registry.WorkflowRoles(registry.Storage(parent))["status"]; key != "" {
		status = key
	}
	if registry.HasColumn(registry.Storage(parent), status) {
		modifiable = "coalesce(" + meta.Quote(status) + ",1)=1"
	}
	var canModify bool
	err = tx.QueryRow(r.Context(), "select "+modifiable+" from "+meta.Quote(registry.Storage(parent))+" where id=$1 for update",
		pid).Scan(&canModify)
	if err == pgx.ErrNoRows || err == nil && !canModify {
		return fail(409, "父记录不存在或已提交，不能修改明细")
	}
	if err != nil {
		return err
	}
	return a.authorizeRecord(r, parent, "M", pid)
}

func (a *App) parentAM(r *http.Request, tx pgx.Tx, link detailParent, pid int64) error {
	if !link.hasAM || pid == 0 {
		return nil
	}
	if err := a.lockWritableParent(r, tx, link.table, pid); err != nil {
		return err
	}
	if err := a.legacyCallback(r, tx, link.table, "AM", pid); err != nil {
		return err
	}
	return a.authorizeWritten(r, link.table, "M", pid)
}

// afterDetailChange checks the persisted parent, including links supplied by callbacks.
func (a *App) afterDetailChange(r *http.Request, tx pgx.Tx, child string, id int64) error {
	link, err := a.detailParent(r, tx, child)
	if err != nil {
		return err
	}
	pid, err := link.rowID(r, tx, id)
	if err != nil {
		return err
	}
	if !link.hasAM {
		return a.lockWritableParent(r, tx, link.table, pid)
	}
	if err = a.parentAM(r, tx, link, pid); err != nil {
		return err
	}
	finalParent, err := link.rowID(r, tx, id)
	if err != nil || finalParent == pid {
		return err
	}
	return a.lockWritableParent(r, tx, link.table, finalParent)
}
