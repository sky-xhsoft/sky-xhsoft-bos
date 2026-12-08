package security

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// ApplyRelationAction checks the exact object before and after a managed action.
// A caller already using a policy transaction gets a savepoint. The mutation and
// both decisions share the policy lock and commit or roll back together.
func (p Service) ApplyRelationAction(ctx context.Context, subject Subject, table string, id int64, op Operation, mutate func(context.Context, pgx.Tx) error) error {
	if !actionOnly(op) || id <= 0 || mutate == nil {
		return Invalid("关系动作须指定分配、领取或转授及对象")
	}
	if readSnapshot(ctx) != nil {
		return Invalid("关系动作不能使用只读授权快照")
	}
	tx, err := BeginPolicy(ctx, p.DB, true)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	p.DB = tx
	check := func() error {
		d, err := p.Authorize(ctx, subject, Resource{Table: table, ObjectID: &id}, op)
		if err != nil {
			return err
		}
		if !d.Allowed {
			return Deny(d.Reason)
		}
		return nil
	}
	if err := check(); err != nil {
		return err
	}
	if err := mutate(ctx, tx); err != nil {
		return err
	}
	if err := check(); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
