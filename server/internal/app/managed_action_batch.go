package app

import (
	"net/http"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/meta"
)

// removeInTx deletes one row inside the caller's transaction with the checks and side effects of
// the generic delete (references, callbacks, parent recalculation, object log) but without the
// HTTP response, own commit or workflow-definition handling; see remove.
func (a *App) removeInTx(r *http.Request, tx pgx.Tx, m *Model, id int64) error {
	ctx := r.Context()
	if err := a.reportLockConfiguration(r, tx, m, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "select set_config('xhsky.interface_delete','on',true)"); err != nil {
		return err
	}
	if _, err := a.lockTree(r, tx, m.Name); err != nil {
		return err
	}
	if err := a.authorizeRecord(r, m.Name, "D", id); err != nil {
		return err
	}
	if err := a.checkTreeDelete(r, tx, m, id); err != nil {
		return err
	}
	var lockedID int64
	if err := tx.QueryRow(ctx, "select id from "+meta.Quote(m.Name)+" where id=$1 for update", id).Scan(&lockedID); err != nil {
		if err == pgx.ErrNoRows {
			return fail(404, "记录不存在")
		}
		return err
	}
	registry, err := meta.TransactionRegistry(ctx, tx)
	if err != nil {
		return err
	}
	target := deletionTarget{registry.Storage(m.Name), id}
	aliases := deletionAliases(registry, target.table)
	if err = clearReferenceSets(ctx, tx, aliases, id); err != nil {
		return err
	}
	if err = catalog.BeforeDelete(ctx, tx, current(r).ID, m.Name, id); err != nil {
		return err
	}
	if err = a.legacyCallback(r, tx, m.Name, "BD", id); err != nil {
		return err
	}
	if err = a.applyDeleteReferences(r, tx, registry, target, aliases, map[deletionTarget]bool{}); err != nil {
		return err
	}
	if err = a.authorizeRecord(r, m.Name, "D", id); err != nil {
		return err
	}
	link, err := a.detailParent(r, tx, m.Name)
	if err != nil {
		return err
	}
	parentID, err := link.rowID(r, tx, id)
	if err != nil {
		return err
	}
	if err = a.lockWritableParent(r, tx, link.table, parentID); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, "delete from "+meta.Quote(registry.Storage(m.Name))+" where id=$1", id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fail(404, "记录不存在")
	}
	if err = a.parentAM(r, tx, link, parentID); err != nil {
		return err
	}
	if err = a.queueDispatch(r, tx, m.Name, id, "D"); err != nil {
		return err
	}
	if err = catalog.AfterDelete(ctx, tx, current(r).ID, m.Name, id); err != nil {
		return err
	}
	if err = a.recordObjectLog(r, tx, m, id, "D"); err != nil {
		return err
	}
	// The flag only permits this delete; later statements of the action keep the default.
	_, err = tx.Exec(ctx, "select set_config('xhsky.interface_delete','off',true)")
	return err
}
