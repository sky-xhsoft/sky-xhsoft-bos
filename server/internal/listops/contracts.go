package listops

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"time"
	"xh-sky/server/internal/formrules"
	"xh-sky/server/internal/security"
)

type Failure struct {
	Status  int
	Message string
}

func (f *Failure) Error() string          { return f.Message }
func (f *Failure) StatusCode() int        { return f.Status }
func (f *Failure) SafeMessage() string    { return f.Message }
func Reject(status int, msg string) error { return &Failure{status, msg} }
func PublicError(err error) string {
	if v := formrules.AsViolation(err); v != nil {
		return v.SafeMessage()
	}
	var safe interface{ SafeMessage() string }
	if errors.As(err, &safe) {
		return safe.SafeMessage()
	}
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		switch pe.Code {
		case "23505":
			return "记录已存在（唯一键冲突）"
		case "23503":
			return "引用不存在或记录仍被引用"
		case "22P02", "22003", "22007", "22008":
			return "字段类型或数值范围无效"
		}
	}
	return "操作失败，请修正输入或重新校验后重试"
}
func NewID() string {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
func Digest(value any) string {
	raw, _ := json.Marshal(value)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

type FieldSpec struct {
	ChildRead   bool   `json:"-"`
	Linked      bool   `json:"-"` // A secured relationship path supplies the value.
	Mask        string `json:"mask"`
	Key         string `json:"key"`
	Label       string `json:"label"`
	Type        string `json:"type"`
	Create      bool   `json:"create"`
	Modify      bool   `json:"modify"`
	Read        bool   `json:"read"`
	Required    bool   `json:"required"`
	Default     any    `json:"default"`
	Reference   int64  `json:"reference,omitempty"`
	OptionGroup int64  `json:"option_group,omitempty"`
	Obtain      string `json:"obtain"`
	DateTime    bool   `json:"datetime,omitempty"`
	// CopyReset: a G3 workflow-role state column; a copy starts it from its default.
	CopyReset bool `json:"copy_reset,omitempty"`
	// Export: the field can go into an export. Like the original system, an export carries
	// the list's columns, so the field needs the list bit (MASK position 4) and read access.
	// ExportBlocked says why not, for the export page.
	Export             bool   `json:"export"`
	ExportBlocked      string `json:"export_blocked,omitempty"`
	ChildExportBlocked string `json:"child_export_blocked,omitempty"`
}
type Schema struct {
	Table      string      `json:"table"`
	Label      string      `json:"label"`
	Fields     []FieldSpec `json:"fields"`
	UniqueKeys [][]string  `json:"unique_keys"`
	Revision   string      `json:"revision"`
}

func (s Schema) Field(key string) *FieldSpec {
	for i := range s.Fields {
		if s.Fields[i].Key == key {
			return &s.Fields[i]
		}
	}
	return nil
}

type Parent struct {
	RelationID int64  `json:"-"`
	Table      string `json:"table"`
	ID         string `json:"id"`
}
type Query struct {
	ReportMissingCopySources bool `json:"-"`

	Sample          *SampleInfo `json:"-"` // Return the first Limit rows and describe the full result.
	CaptureLinks    bool        `json:"-"`
	PublishedConfig bool
	SourceDigest    string         `json:"source_digest,omitempty"`
	Scene           int            `json:"-"`
	Limit           int            `json:"-"`
	ClientID        *int64         `json:"-"`
	Operation       string         `json:"-"`
	Exact           map[string]any `json:"-"`
	Scope           string         `json:"scope"`
	IDs             []string       `json:"ids,omitempty"`
	Filter          map[string]any `json:"filter"`
	Sort            string         `json:"sort"`
	Direction       string         `json:"direction"`
	Parent          *Parent        `json:"parent,omitempty"`
}
type Record struct {
	LinkSources map[string]string `json:"link_sources,omitempty"` // Internal frozen path digests; stripped from API plans.
	ID          string            `json:"id"`
	Version     string            `json:"version"`
	Values      map[string]any    `json:"values"`
}
type Mutation struct {
	ID       string         `json:"id,omitempty"`
	Version  string         `json:"version,omitempty"`
	Values   map[string]any `json:"values"`
	CopyFrom string         `json:"copy_from,omitempty"`
	Parent   *Parent        `json:"parent,omitempty"`
	// IncludeDetails (copy only): also copy the source's one-to-many detail rows (计划 E 第 4 项).
	IncludeDetails bool `json:"include_details,omitempty"`
}
type Kernel interface {
	WithTx(context.Context, pgx.Tx) context.Context
	Describe(context.Context, string, string) (Schema, error)
	Query(context.Context, string, Query) ([]Record, error)
	Validate(context.Context, pgx.Tx, string, Mutation) error
	Write(context.Context, pgx.Tx, string, Mutation) (string, error)
	Match(context.Context, string, map[string]any, [][]string) (*Record, error)
	Resolve(context.Context, string, string, any) (any, error)
}
type JobStatus struct {
	RunID, State, Message string
}

type Dispatcher interface {
	LegacyResult(context.Context, int64, string, ExecuteRequest) (*Outcome, error)
	Enqueue(context.Context, pgx.Tx, int64, string, ExecuteRequest) (JobStatus, error)
	Status(context.Context, int64, string, string) (JobStatus, error)
}

type Engine struct {
	Templates TemplateRepository
	Cache     *ConfigCache
	DB        security.DB
	Kernel    Kernel
	Actor     int64
	Jobs      Dispatcher
}
type PlanRow struct {
	Index  int            `json:"index"`
	Record Record         `json:"record"`
	Draft  map[string]any `json:"draft"`
	Action string         `json:"action"`
	Error  string         `json:"error,omitempty"`
	// Unchanged (result only): every assigned value equals the old value; execution skips the row.
	Unchanged        bool `json:"unchanged,omitempty"`
	ComparisonHidden bool `json:"comparison_hidden,omitempty"`
	// Details (copy only): the source record's one-to-many detail tables for “同时复制明细”.
	Details []Detail `json:"details,omitempty"`
}
type Assignment struct {
	Mode  string `json:"mode"`
	Value any    `json:"value,omitempty"`
}
type Plan struct {
	CopyUnique    []string              `json:"copy_unique,omitempty"`
	FormulaInputs map[string][]string   `json:"formula_inputs,omitempty"`
	ResumeError   string                `json:"resume_error,omitempty"`
	Headers       []string              `json:"headers,omitempty"`
	ID            string                `json:"id"`
	Table         string                `json:"table"`
	Kind          string                `json:"kind"`
	Revision      string                `json:"revision"`
	Query         Query                 `json:"query"`
	Strategy      string                `json:"strategy"`
	Rows          []PlanRow             `json:"rows"`
	Fields        []FieldSpec           `json:"fields"`
	Assignments   map[string]Assignment `json:"assignments,omitempty"`
	// Unchanged (result only): rows whose assignment changes nothing.
	Unchanged int       `json:"unchanged,omitempty"`
	Created   time.Time `json:"created"`
	Expires   time.Time `json:"expires"`
	State     string    `json:"state"`
}
type RowResult struct {
	Field   string `json:"field,omitempty"`
	Index   int    `json:"index"`
	ID      string `json:"id,omitempty"`
	Action  string `json:"action"`
	Success bool   `json:"success"`
	Error   string `json:"error,omitempty"`
}
type Outcome struct {
	RunID       string      `json:"run_id,omitempty"`
	Message     string      `json:"message,omitempty"`
	OperationID string      `json:"operation_id"`
	State       string      `json:"state"`
	Found       int         `json:"found"`
	Succeeded   int         `json:"succeeded"`
	Failed      int         `json:"failed"`
	Skipped     int         `json:"skipped"`
	RolledBack  bool        `json:"rolled_back"`
	Rows        []RowResult `json:"rows"`
	// Unchanged counts the skipped rows whose assignment changes nothing (part of Skipped).
	Unchanged int `json:"unchanged"`
}
type ExecuteRequest struct {
	AutoBackground bool             `json:"-"`
	Key            string           `json:"key"`
	Rows           []map[string]any `json:"rows,omitempty"`
	SkipInvalid    bool             `json:"skip_invalid"`
	Background     bool             `json:"background"`
	// RetryFailed runs only the rows with a failure receipt from an earlier
	// per-row execution; Indexes narrows it to some of those rows.
	RetryFailed bool  `json:"retry_failed,omitempty"`
	Indexes     []int `json:"indexes,omitempty"`
	// IncludeDetails (copy only, default false) copies the one-to-many details with each record.
	IncludeDetails bool  `json:"include_details,omitempty"`
	DetailRows     []int `json:"detail_rows,omitempty"`
}

func (e *Engine) require(ctx context.Context, table, action string) (Schema, error) {
	return e.Kernel.Describe(ctx, table, action)
}
func encode(v any) []byte { b, _ := json.Marshal(v); return b }
func decodeJSON(raw []byte, v any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	return decoder.Decode(v)
}
func (e *Engine) StorePlan(ctx context.Context, p Plan) (Plan, error) {
	p.ID = NewID()
	p.Created = time.Now().UTC()
	p.Expires = p.Created.Add(time.Hour)
	p.State = "prepared"
	_, err := e.DB.Exec(ctx, `insert into a_list_operation(id,actor_id,table_name,kind,metadata_revision,payload,expires_at)
 values($1,$2,$3,$4,$5,$6,$7)`, p.ID, e.Actor, p.Table, p.Kind, p.Revision, encode(p), p.Expires)
	return p, err
}
func (e *Engine) LoadPlan(ctx context.Context, id string) (Plan, error) {
	var p Plan
	var raw []byte
	var expires time.Time
	err := e.DB.QueryRow(ctx,
		`select payload,state,expires_at from a_list_operation where id=$1 and actor_id=$2`,
		id,
		e.Actor).Scan(&raw,
		&p.State,
		&expires)
	if err == pgx.ErrNoRows {
		return p, Reject(404, "操作不存在")
	}
	if err != nil {
		return p, err
	}
	state := p.State
	if err = decodeJSON(raw, &p); err != nil {
		return p, err
	}
	p.State = state
	p.Expires = expires
	if time.Now().After(expires) {
		return p, Reject(409, "操作计划已过期，请重新准备")
	}
	if _, err = e.require(ctx, p.Table, "Q"); err != nil {
		return p, err
	}
	// Plans prepared before unchanged markers were introduced still carry the
	// frozen source and draft. Recover their markers without reading live values.
	if p.Kind == "result" && p.Unchanged == 0 {
		for i := range p.Rows {
			row := &p.Rows[i]
			row.Unchanged = Unchanged(row.Record.Values, row.Draft, p.Fields)
			if row.Unchanged {
				p.Unchanged++
			}
		}
	}
	return p, nil
}
func fieldKeys(fields []FieldSpec) []string {
	keys := []string{}
	for _, f := range fields {
		keys = append(keys, f.Key)
	}
	return keys
}
func expectedAction(p Plan, row PlanRow) string {
	if p.Kind == "copy" || row.Action == "create" {
		return "A"
	}
	return "M"
}
func fieldError(key string) error { return Reject(422, fmt.Sprintf("字段不可写：%s", key)) }
