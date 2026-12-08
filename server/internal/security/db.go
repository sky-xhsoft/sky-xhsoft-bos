package security

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"xh-sky/server/internal/meta"
)

type DB interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
	Begin(context.Context) (pgx.Tx, error)
}
type Error struct {
	Status  int
	Message string
}

func (e *Error) SafeMessage() string { return e.Message }
func (e *Error) Error() string       { return e.Message }
func Deny(message string) error      { return &Error{403, message} }
func Invalid(message string) error   { return &Error{422, message} }
func Conflict(message string) error  { return &Error{409, message} }
func Missing(message string) error   { return &Error{404, message} }

type Versions struct {
	Policy  int64 `json:"policy_version"`
	Schema  int64 `json:"schema_version"`
	Context int64 `json:"context_version"`
}

func Version(ctx context.Context, db DB) (Versions, error) {
	if snap := readSnapshot(ctx); snap != nil {
		return snap.version, nil
	}
	var v Versions
	e := db.QueryRow(ctx, "select policy_version,schema_version,context_version from b_policy_state where id=1").Scan(&v.Policy, &v.Schema, &v.Context)
	return v, e
}
func Bump(ctx context.Context, db DB) error {
	_, e := db.Exec(ctx, `update b_policy_state set policy_version=policy_version+1,
 schema_version=schema_version+1,context_version=context_version+1 where id=1`)
	return e
}
func LoadSubject(ctx context.Context, db DB, id int64) (Subject, error) {
	if snap := readSnapshot(ctx); snap != nil && snap.subject.UserID == id {
		return snap.subject, nil
	}
	var s Subject
	registry, err := meta.TransactionRegistry(ctx, db)
	if err != nil {
		return s, err
	}
	s.registry = registry
	s.bindOrganizations(ctx, db)
	if VariableResolver != nil {
		s.variable = func(name string) (string, bool) { return VariableResolver(ctx, db, id, name) }
	}
	e := db.QueryRow(ctx, `select id,coalesce(sys_client_id,0),coalesce(sys_org_id,0),coalesce(sgrade,0),exists(select from`+
		` public.b_security_admin where user_id=$1)
 from public.xhsky_user where id=$1 and isactive`, id).Scan(&s.UserID, &s.ClientID, &s.OrgID, &s.Grade, &s.securityAdmin)
	if e == pgx.ErrNoRows {
		return s, Deny("会话已失效，请重新登录")
	}
	return s, e
}
func Capability(ctx context.Context, db DB, subject Subject, capability string) error {
	switch capability {
	case "permission.manage", "user.resetPassword", "user.disable", "user.manageMembership", "user.grade", "metadata.publish":
	default:
		return Deny("未注册的管理能力")
	}
	var yes bool
	e := db.QueryRow(ctx, "select exists(select 1 from public.b_security_admin where user_id=$1)", subject.UserID).Scan(&yes)
	if e != nil {
		return e
	}
	if !yes {
		return Deny("此操作需要管理员权限：" + capability)
	}
	return nil
}
func AuditEvent(ctx context.Context, db DB, actor int64, operation string, target int64, details any) error {
	_, e := db.Exec(ctx, "insert into b_audit(actor_id,operation,target_id,details) values($1,$2,$3,$4)", actor, operation, target, details)
	return e
}
func OperationFor(mask string) (Operation, error) {
	operations := map[string]Operation{"Q": Query, "A": Create, "M": Modify, "D": Delete, "V": Void,
		"S": Post, "P": Unpost, "U": Unpost, "G": BatchPost, "E": BulkExport}
	if op, ok := operations[mask]; ok {
		return op, nil
	}
	return "", fmt.Errorf("unknown operation %s", mask)
}

// BeginPolicy is the cross-stream transaction boundary. Hold the version lock
// until business changes commit; never authorize on a different pool connection.
func BeginPolicy(ctx context.Context, db DB, write bool) (pgx.Tx, error) {
	tx, e := lockPolicy(ctx, db, write)
	if e != nil {
		return nil, e
	}
	r, e := meta.TransactionRegistry(ctx, tx)
	if e != nil {
		tx.Rollback(ctx)
		return nil, e
	}
	return &policyTx{Tx: tx, registry: r, readPolicy: !write}, nil
}

func (s *Subject) bindOrganizations(ctx context.Context, db DB) {
	s.organizations = nil
	if tx, ok := db.(*policyTx); ok {
		s.organizations = func(client, org int64, ancestors bool) (string, error) {
			return tx.organizationIDs(ctx, client, org, ancestors)
		}
	}
}

type policyTx struct {
	readPolicy    bool
	organizations *organizationSet
	pgx.Tx
	registry *meta.Registry
}

func (t *policyTx) MetadataRegistry() *meta.Registry { return t.registry }
func (t *policyTx) Begin(ctx context.Context) (pgx.Tx, error) {
	nested, err := t.Tx.Begin(ctx)
	if err != nil {
		return nil, err
	}
	return &policyTx{Tx: nested, registry: t.registry, readPolicy: t.readPolicy}, nil
}

// BeginPublication acquires the write lock without relying on a previous
// business registry. This also permits installing the first publication.
func BeginPublication(ctx context.Context, db DB) (pgx.Tx, error) { return lockPolicy(ctx, db, true) }

func lockPolicy(ctx context.Context, db DB, write bool) (pgx.Tx, error) {
	tx, e := db.Begin(ctx)
	if e != nil {
		return nil, e
	}
	lock := " FOR SHARE"
	if write {
		lock = " FOR UPDATE"
	}
	var id int64
	if e = tx.QueryRow(ctx, "select id from b_policy_state where id=1"+lock).Scan(&id); e != nil {
		tx.Rollback(ctx)
		return nil, e
	}
	return tx, nil
}
