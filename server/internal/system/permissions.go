package system

import (
	"context"
	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/security"
)

type transactionContext struct{}

func WithTx(ctx context.Context, tx pgx.Tx) context.Context {
	return context.WithValue(ctx, transactionContext{}, tx)
}
func (s *Service) db(ctx context.Context) security.DB {
	if tx, ok := ctx.Value(transactionContext{}).(pgx.Tx); ok {
		return tx
	}
	return s.DB
}

type unifiedPermissions struct{}

func (unifiedPermissions) decision(ctx context.Context, tx pgx.Tx, sub Subject, r Resource, action string) (security.Decision, error) {
	if _, err := tx.Exec(ctx, "select id from b_policy_state where id=1 for share"); err != nil {
		return security.Decision{}, err
	}
	subject, err := security.LoadSubject(ctx, tx, sub.UserID)
	if err != nil {
		return security.Decision{}, err
	}
	if subject.ClientID != sub.TenantID || subject.OrgID != sub.OrgID {
		return security.Decision{}, security.Deny("执行身份范围已变化")
	}
	op, err := security.OperationFor(action)
	if err != nil {
		return security.Decision{}, err
	}
	resource := security.Resource{Table: r.Table}
	if r.ID > 0 {
		resource.ObjectID = &r.ID
	}
	d, err := (security.Service{DB: tx}).Authorize(ctx, subject, resource, op)
	if err == nil && !d.Allowed {
		err = security.Deny(d.Reason)
	}
	return d, err
}
func (p unifiedPermissions) Authorize(ctx context.Context, tx pgx.Tx, sub Subject, r Resource, action string) error {
	_, err := p.decision(ctx, tx, sub, r, action)
	return err
}

type fieldAuthorizer interface {
	CheckFields(context.Context, pgx.Tx, Subject, Resource, string, []string) error
}

func (p unifiedPermissions) CheckFields(ctx context.Context, tx pgx.Tx, sub Subject, r Resource, action string, keys []string) error {
	d, err := p.decision(ctx, tx, sub, r, action)
	if err != nil {
		return err
	}
	for _, key := range keys {
		f := d.Fields[key]
		if !f.Allowed || action == "A" && !f.CreateWritable || action == "M" && !f.EditWritable {
			return security.Deny("字段不可写：" + key)
		}
	}
	return nil
}
func (s *Service) readScope(ctx context.Context, tx pgx.Tx, sub Subject, table string, offset int) (string, []any, error) {
	p := unifiedPermissions{}
	d, err := p.decision(ctx, tx, sub, Resource{Table: table}, "Q")
	if err != nil {
		return "", nil, err
	}
	subject, err := security.LoadSubject(ctx, tx, sub.UserID)
	if err != nil {
		return "", nil, err
	}
	return (security.Service{DB: tx}).Where(ctx, subject, table, d, offset)
}
