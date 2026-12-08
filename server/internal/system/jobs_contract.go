package system

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
)

// JobsPort is implemented by Service and shared with C/D producers.
// Enqueue and cancellation participate in the caller transaction.
// Authorization and CSRF remain at the shared application boundary.
type JobsPort interface {
	EnqueueTx(context.Context, pgx.Tx, EnqueueRequest) (RunRef, error)
	CancelTx(context.Context, pgx.Tx, Subject, string, int64) error
}

// Subject comes from the authenticated app or a reauthorized persisted runAs identity,
// never directly from HTTP JSON. Zero tenant/user IDs are invalid for runtime work.
type Subject struct {
	TenantID int64
	OrgID    int64
	UserID   int64
}

type EnqueueRequest struct {
	ProcessID      int64
	NotBefore      time.Time
	Subject        Subject
	QueueID        int64
	HandlerKey     string
	HandlerVersion string
	Params         json.RawMessage
	IdempotencyKey string
	RequestHash    string
}

type RunStatus struct {
	State, Message string
}

type RunRef struct {
	RunID  string `json:"run_id"`
	Status string `json:"status"`
}

// RegistryPort is implemented by the same C jobs service as JobsPort.
// RegisterLocal rejects duplicate key/version and invalid retry/timeout policies.
type RegistryPort interface {
	RegisterLocal(HandlerSpec, LocalHandler) error
}

type HandlerSpec struct {
	PolicyWrite bool
	Key         string
	Version     string
	Timeout     time.Duration
	RetrySafe   bool
	MaxAttempts int // Includes the first attempt; compatibility default is one.
}

// RunLogger is attempt-scoped and fenced. C preserves buffered failure logs after
// the business transaction rolls back; callers must not log raw credentials or addresses.
type RunLogger interface {
	Append(context.Context, string, string) error // level, message
}

// LocalHandler executes business writes using the supplied transaction. C's worker
// commits those writes, the receipt and the fenced terminal state together, or rolls
// them all back. Logs of failed attempts use a separate transaction after rollback.
type LocalHandler interface {
	Run(context.Context, pgx.Tx, RunContext) (JobResult, error)
}

type RunContext struct {
	Logger    RunLogger
	Subject   Subject
	CycleID   string
	RunID     string
	AttemptID string
	Fence     int64
	Params    json.RawMessage
	Deadline  time.Time
}

type JobResult struct {
	Message      string
	ArtifactRefs []string // E owns file metadata and download authorization.
	Receipt      json.RawMessage
}

// DomainHandler binds infrastructure jobs to a fixed queue and domain-owned B authorization.
// Only registered Go handlers can implement this; HTTP cannot supply or override it.
type DomainHandler interface {
	LocalHandler
	QueueID() int64
	AuthorizeJob(context.Context, pgx.Tx, Subject, json.RawMessage) error
}

type boundDomainHandler interface {
	LocalHandler
	AuthorizeTarget(ctx context.Context, tx pgx.Tx, sub Subject, queueID, processID, runID int64, params json.RawMessage) error
}
