package system

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string                 { return e.Message }
func problem(status int, message string) error { return &Error{status, message} }
func conflict() error                          { return problem(409, "记录已变化，请刷新后重试") }
func ident(s string) string                    { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }
func integer(v any) int64 {
	switch value := v.(type) {
	case int64:
		return value
	case int:
		return int64(value)
	case float64:
		return int64(value)
	case json.Number:
		n, _ := value.Int64()
		return n
	}
	n, _ := strconv.ParseInt(fmt.Sprint(v), 10, 64)
	return n
}
func textValue(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}
func bodyJSON(v any) []byte { b, _ := json.Marshal(v); return b }

type Resource struct {
	Table string
	ID    int64
}
type Authorizer interface {
	Authorize(context.Context, pgx.Tx, Subject, Resource, string) error
}

type registered struct {
	spec    HandlerSpec
	handler LocalHandler
}
type Service struct {
	// The application supplies the common AK/dynamic-reference resolver inside
	// this service's locked save transaction, before C's domain validation.
	ResolveReferences func(context.Context, pgx.Tx, Subject, string, int64, map[string]any) error
	ReferenceInputs   func(context.Context, pgx.Tx, Subject, string, map[string]any) (map[string]any, error)
	WorkerPoll        time.Duration
	DB                *pgxpool.Pool
	Auth              Authorizer
	Sender            Sender
	Attachments       AttachmentPort
	mu                sync.RWMutex
	registry          map[string]registered
	Lease             time.Duration
	RetryDelay        time.Duration
	WorkerTag         string
}

func NewService(db *pgxpool.Pool) *Service {
	s := &Service{DB: db, Auth: unifiedPermissions{}, registry: map[string]registered{}, Lease: 3 * time.Second, RetryDelay: 100 * time.Millisecond}
	s.Sender = RecordingSender{}
	_ = s.RegisterLocal(HandlerSpec{Key: "notice.generate", Version: "1", Timeout: 30 * time.Second, MaxAttempts: 1},
		handlerFunc(func(ctx context.Context, tx pgx.Tx, rc RunContext) (JobResult, error) {
			err := s.generateDueTx(ctx, tx, rc.Subject.TenantID)
			return JobResult{Message: "通知单扫描完成"}, err
		}))
	_ = s.RegisterLocal(HandlerSpec{Key: "system.echo", Version: "1", Timeout: 30 * time.Second, MaxAttempts: 1}, handlerFunc(s.echo))
	_ = s.RegisterLocal(HandlerSpec{Key: "message.dispatch", Version: "1", Timeout: 30 * time.Second, MaxAttempts: 1}, handlerFunc(s.dispatch))
	return s
}

type handlerFunc func(context.Context, pgx.Tx, RunContext) (JobResult, error)

func (f handlerFunc) Run(ctx context.Context, tx pgx.Tx, rc RunContext) (JobResult, error) {
	return f(ctx, tx, rc)
}
func (s *Service) RegisterLocal(spec HandlerSpec, h LocalHandler) error {
	if spec.Key == "" || spec.Version == "" || h == nil || spec.Timeout <= 0 {
		return problem(422, "处理器必须声明版本和超时")
	}
	if spec.MaxAttempts == 0 {
		spec.MaxAttempts = 1
	}
	if spec.MaxAttempts < 1 || spec.MaxAttempts > 10 || (!spec.RetrySafe && spec.MaxAttempts > 1) {
		return problem(422, "重试策略无效")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key := spec.Key + "@" + spec.Version
	if _, ok := s.registry[key]; ok {
		return problem(409, "处理器版本已注册")
	}
	s.registry[key] = registered{spec, h}
	return nil
}
func (s *Service) resolve(key, version string) (registered, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	h, ok := s.registry[key+"@"+version]
	if !ok {
		return h, problem(422, "HANDLER_NOT_AVAILABLE：处理器尚未注册")
	}
	return h, nil
}
func (s *Service) ResolveSubject(ctx context.Context, user int64) (Subject, error) {
	var subject Subject
	// Identity and tenant context come from B's single identity store.
	err := s.db(ctx).QueryRow(ctx, `select id,coalesce(sys_client_id,0),coalesce(sys_org_id,0) from xhsky_user u where id=$1 and isactive`, user).
		Scan(&subject.UserID, &subject.TenantID, &subject.OrgID)
	if errors.Is(err, pgx.ErrNoRows) {
		return subject, problem(401, "会话已失效")
	}
	return subject, err
}
func (s *Service) transact(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := security.BeginPolicy(ctx, s.db(ctx), false)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func Owned(table string) bool {
	if table == "sys_param" {
		return true
	}
	_, ok := tableEvidence(table)
	return ok
}
func tableEvidence(table string) (TableEvidence, bool) {
	m, _ := MetadataEvidence()
	for _, t := range m.Tables {
		if t.Name == table {
			return t, true
		}
	}
	return TableEvidence{}, false
}
func Storage(table string) string {
	if table == "sys_v_param" {
		return "sys_param"
	}
	return table
}

// Scope is generated only from fixed domain identifiers, never B's source SQL or request text.
func Scope(table string, s Subject, start int) (string, []any) {
	client, org := fmt.Sprintf("$%d", start), fmt.Sprintf("$%d", start+1)
	var sql string
	if meta.IsOrganizationConfiguration(Storage(table)) {
		sql = "coalesce(sys_client_id,0) in (0," + client + ") and " + security.ConfigurationReadPredicate("sys_org_id", client, org)
	} else {
		sql = "sys_client_id=" + client + " and " + security.BusinessOrganizationPredicate("sys_org_id", client, org)
	}
	if table == "sys_v_param" {
		sql += " AND is_show='Y' AND isactive='Y'"
	}
	return sql, []any{s.TenantID, s.OrgID}
}

func (s *Service) Authorize(ctx context.Context, subject Subject, table, op string) error {
	return s.transact(ctx, func(tx pgx.Tx) error { return s.Auth.Authorize(ctx, tx, subject, Resource{Table: table}, op) })
}
func (s *Service) scopedRow(ctx context.Context, tx pgx.Tx, sub Subject, table string, id int64, lock bool) (map[string]any, error) {
	where, args := Scope(table, sub, 2)
	args = append([]any{id}, args...)
	query := "select to_jsonb(t) from " + ident(Storage(table)) + " t where id=$1 AND " + where
	if lock {
		query += " for update"
	}
	var b []byte
	if err := tx.QueryRow(ctx, query, args...).Scan(&b); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, problem(404, "记录不存在或不可访问")
		}
		return nil, err
	}
	var row map[string]any
	err := json.Unmarshal(b, &row)
	return row, err
}
func (s *Service) echo(ctx context.Context, tx pgx.Tx, rc RunContext) (JobResult, error) {
	if rc.Logger != nil {
		_ = rc.Logger.Append(ctx, "info", "本地任务开始")
	}
	return JobResult{Message: "本地任务完成", Receipt: json.RawMessage(`{"local":true}`)}, nil
}

// runtimeRow overlays published configuration on live execution state. Configuration
// editors keep scopedRow so their displayed values and optimistic versions are drafts.
func (s *Service) runtimeRow(ctx context.Context, tx pgx.Tx, sub Subject, table string, id int64, lock bool) (map[string]any, error) {
	if !meta.IsConfiguration(Storage(table)) {
		return s.scopedRow(ctx, tx, sub, table, id, lock)
	}
	where, args := Scope(table, sub, 2)
	args = append([]any{id}, args...)
	var raw []byte
	if err := tx.QueryRow(ctx, "select to_jsonb(t) from "+meta.RuntimeRelation(Storage(table))+" t where id=$1 AND "+where, args...).Scan(&raw); err != nil {
		return nil, err
	}
	var row map[string]any
	if err := json.Unmarshal(raw, &row); err != nil {
		return nil, err
	}
	if Storage(table) == "sys_processqueue" {
		query := "select to_jsonb(t) from xhsky_meta_state.sys_processqueue t where id=$1"
		if lock {
			query += " for update"
		}
		if err := tx.QueryRow(ctx, query, id).Scan(&raw); err != nil {
			return nil, err
		}
		var state map[string]any
		if err := json.Unmarshal(raw, &state); err != nil {
			return nil, err
		}
		for key, value := range state {
			row[key] = value
		}
	}
	return row, nil
}
