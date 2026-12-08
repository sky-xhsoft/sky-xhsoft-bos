package workflow

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	maputil "maps"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

// All commands reuse the application's authenticated principal and pgx transaction.
// The transport never accepts actor, tenant, program names, or timeout actions.
type Command struct {
	Action   string `json:"action"`
	Table    string `json:"table,omitempty"`
	ID       int64  `json:"id,omitempty"`
	Version  int64  `json:"version"`
	PhaseID  int64  `json:"phaseId,omitempty"`
	SlotID   int64  `json:"slotId,omitempty"`
	TargetID int64  `json:"targetId,omitempty"`
	Comments string `json:"comments,omitempty"`
	IsOut    bool   `json:"isOut,omitempty"`
}
type Result struct {
	DocumentID  int64   `json:"documentId,omitempty"`
	Table       string  `json:"table,omitempty"`
	RoundID     int64   `json:"roundId,omitempty"`
	PhaseID     int64   `json:"phaseId,omitempty"`
	Version     int64   `json:"version"`
	Status      int64   `json:"status,omitempty"`
	Approval    string  `json:"approval,omitempty"`
	ExecutionID int64   `json:"executionId,omitempty"`
	Execution   string  `json:"execution,omitempty"`
	Slots       []int64 `json:"slots,omitempty"`
	Message     string  `json:"message"`
	UIEffect    string  `json:"uiEffect"`
}
type Runtime struct {
	DocumentLabels func(context.Context, pgx.Tx, int64, string, security.Decision) (LabelProjection, error)
	BeforeSubmit   func(context.Context, pgx.Tx, int64, string, int64) error
	PhaseLabels    func(context.Context, pgx.Tx, int64, []int64) (map[int64]string, error)
	StageAction    func(context.Context, pgx.Tx, int64, string, int64, int64, string) error
	StateOutcome   func(context.Context, pgx.Tx, int64, string, int64, string, string) error
	ManagedEvent   func(context.Context, pgx.Tx, int64, string, int64, string, string) error
	DB             security.DB
	Tasks          TaskPort
	Notices        NoticePort
	Submitters     map[string]DocumentSubmitter
	Programs       map[string]PhaseProgram
	// Program runs a generic document's submit program (undo=false: SYS_TABLE.PROC_SUBMIT or
	// <TABLE>SUBMIT) or its cancel program (undo=true: <TABLE>UNSUBMIT, optional).
	Program func(ctx context.Context, tx pgx.Tx, table string, id, actor int64, undo bool) (string, error)
	Now     func() time.Time
}

func NewRuntime(db security.DB) *Runtime {
	return &Runtime{DB: db, Now: time.Now,
		Submitters: map[string]DocumentSubmitter{"au_process_tpl": TemplateSubmitter{}},
		Programs:   LocalPrograms()}
}

func genericDocument(published *meta.Registry, table string) bool {
	return len(published.WorkflowRoles(table)) != 0
}
func runtimeTable(db meta.Querier, table string) bool {
	return table == "au_process_tpl" || genericDocument(boundRegistry(db), table)
}
func runtimeTableID(db meta.Querier, table string) int64 {
	if table == "au_process_tpl" {
		return 130013
	}
	for id, name := range boundRegistry(db).TableNames() {
		if name == table {
			return id
		}
	}
	return 0
}
func jsonRow(ctx context.Context, tx pgx.Tx, query string, args ...any) (map[string]any, error) {
	var raw []byte
	if err := tx.QueryRow(ctx, query, args...).Scan(&raw); err != nil {
		if err == pgx.ErrNoRows {
			return nil, &Error{404, "记录不存在", ""}
		}
		return nil, err
	}
	var row map[string]any
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	err := dec.Decode(&row)
	return row, err
}
func document(ctx context.Context, tx pgx.Tx, table string, id int64, lock bool) (map[string]any, error) {
	if !runtimeTable(tx, table) {
		return nil, invalid("table", "单据未注册提交处理器")
	}
	q := "select to_jsonb(d) from " + meta.Quote(table) + " d where id=$1"
	if lock {
		q += " for update"
	}
	row, err := jsonRow(ctx, tx, q, id)
	if err != nil {
		return nil, err
	}
	roles := boundRegistry(tx).WorkflowRoles(table)
	if len(roles) != 0 {
		row["_workflow_original"] = maputil.Clone(row)
	}
	for role, key := range roles {
		row[role] = row[key]
	}
	return row, nil
}
func authorize(ctx context.Context, tx pgx.Tx, actor int64, table, action string, ids ...int64) error {
	if IsDefinition(table) {
		ctx = meta.WithDraftData(ctx)
	}
	op, err := security.OperationFor(action)
	if err != nil {
		return err
	}
	resource := security.Resource{Table: table}
	if len(ids) > 0 {
		resource.ObjectID = &ids[0]
	}
	d, err := (security.Service{DB: tx}).Authorize(ctx, security.Subject{UserID: actor}, resource, op)
	if err != nil {
		return err
	}
	if !d.Allowed {
		return &Error{403, d.Reason, ""}
	}
	return nil
}
func activeUser(ctx context.Context, tx pgx.Tx, id int64) error {
	if _, err := security.LoadSubject(ctx, tx, id); err != nil {
		return &Error{403, "用户不存在或已停用", ""}
	}
	return nil
}
func checkVersion(row map[string]any, version int64) error {
	if version < 1 || intValue(row["version"]) != version {
		return conflict("记录已变更，请刷新后重试；当前输入尚未提交")
	}
	return nil
}
func (s *Runtime) Execute(ctx context.Context, actor int64, c Command, key string) (Result, error) {
	tx, err := security.BeginPolicy(ctx, s.DB, true)
	if err != nil {
		return Result{}, err
	}
	defer tx.Rollback(ctx)
	out, err := s.executeTx(ctx, tx, actor, c, key)
	if err != nil {
		return out, err
	}
	err = tx.Commit(ctx)
	return out, err
}
func (s *Runtime) executeTx(ctx context.Context, tx pgx.Tx, actor int64, c Command, key string) (Result, error) {
	var out Result
	switch c.Action {
	case "submit", "retry", "void", "unvoid", "unsubmit", "withdraw", "comment":
		if c.Table == "" {
			return out, invalid("table", "请选择单据表")
		}
		if !runtimeTable(tx, c.Table) {
			return out, invalid("table", "单据未注册提交处理器")
		}
	}
	if c.Table == "au_process_tpl" {
		var capability string
		if err := tx.QueryRow(ctx, "select public.xhsky_submit_capability($1)", c.Table).Scan(&capability); err != nil {
			return out, err
		}
		if capability != "workflow.template.submit" {
			return out, &Error{403, "模板提交能力未登记", "table"}
		}
	}
	if len(key) < 1 || len(key) > 160 {
		return out, invalid("Idempotency-Key", "请提供操作幂等键")
	}
	if utf8.RuneCountInString(c.Comments) > 255 {
		return out, invalid("comments", "意见最多255个字符")
	}
	var err error
	if err = activeUser(ctx, tx, actor); err != nil {
		return out, err
	}
	switch c.Action {
	case "submit", "retry":
		err = authorize(ctx, tx, actor, c.Table, "S", c.ID)
	case "void", "unvoid":
		err = authorize(ctx, tx, actor, c.Table, "V", c.ID)
	case "unsubmit", "withdraw":
		err = authorize(ctx, tx, actor, c.Table, "U", c.ID)
	case "comment":
		err = s.canReadDocument(ctx, tx, actor, c.Table, c.ID)
	case "accept", "reject", "assign", "cancel_assign":
		err = s.authorizePhase(ctx, tx, actor, c.PhaseID)
	case "settings":
	default:
		err = invalid("action", "操作未注册")
	}
	if err != nil {
		return out, err
	}
	raw, _ := json.Marshal(c)
	digest := sha256.Sum256(raw)
	hash := hex.EncodeToString(digest[:])
	if _, err = tx.Exec(ctx, "select pg_advisory_xact_lock(hashtextextended($1,130004))", fmt.Sprint(actor)+":"+key); err != nil {
		return out, err
	}
	var savedHash string
	err = tx.QueryRow(ctx, "select request_hash,result from d_workflow_operation where actor_id=$1 and idempotency_key=$2", actor, key).Scan(&savedHash, &raw)
	if err == nil {
		if savedHash != hash {
			return out, conflict("幂等键已用于不同的请求")
		}
		err = json.Unmarshal(raw, &out)
		if err == nil && (out.RoundID != 0 || out.ExecutionID != 0) {
			// A saved result can contain the program message, even after the actor moves tenants.
			var owned bool
			err = tx.QueryRow(ctx, `select exists(select from d_workflow_round r
 join xhsky_user u on u.id=$1 and u.sys_client_id=r.tenant_id
 where r.document_table=$2 and r.document_id=$3 and ($4::bigint=0 or r.id=$4)
 and ($5::bigint=0 or exists(select from d_business_execution e where e.id=$5 and e.round_id=r.id)))`,
				actor, out.Table, out.DocumentID, out.RoundID, out.ExecutionID).Scan(&owned)
			if err != nil {
				return Result{}, err
			}
			if !owned {
				return Result{}, security.Deny("无权读取该审批轮次")
			}
		}
		return out, err
	}
	if err != pgx.ErrNoRows {
		return out, err
	}
	switch c.Action {
	case "submit":
		out, err = s.submit(ctx, tx, actor, c)
	case "accept", "reject", "assign", "cancel_assign":
		out, err = s.phaseCommand(ctx, tx, actor, c)
	case "settings":
		out, err = s.setOut(ctx, tx, actor, c)
	case "comment":
		out, err = s.addComment(ctx, tx, actor, c)
	default:
		out, err = s.documentCommand(ctx, tx, actor, c)
	}
	if err != nil {
		return out, err
	}
	out.UIEffect = "refresh"
	raw, err = json.Marshal(out)
	if err != nil {
		return out, err
	}
	if _, err = tx.Exec(ctx, `insert into d_workflow_operation(actor_id,idempotency_key,request_hash,result) values($1,$2,$3,$4)`,

		actor, key, hash, raw); err != nil {
		return out, err
	}
	return out, nil
}
func (s *Runtime) result(ctx context.Context, tx pgx.Tx, actor int64, table string, id, round int64, message string) (Result, error) {
	row, err := document(ctx, tx, table, id, false)
	if err != nil {
		return Result{}, err
	}
	r := Result{Table: table, DocumentID: id, RoundID: round, PhaseID: intValue(row["au_pi_id"]), Version: intValue(row["version"]),
		Status: intValue(row["status"]), Approval: textValue(row["au_state"]), Message: message}
	if intValue(row["execution_id"]) > 0 {
		var message string
		err = tx.QueryRow(ctx, `select e.id,e.state,e.message from d_workflow_round w join d_business_execution e on e.round_id=w.id
 join xhsky_user u on u.id=$1 and u.sys_client_id=w.tenant_id where w.document_table=$2 and w.document_id=$3
 and (($4::bigint=0 and w.round_no=$5) or w.id=$4)`, actor, table, id, round, intValue(row["round_no"])).Scan(&r.ExecutionID, &r.Execution, &message)
		if err == pgx.ErrNoRows {
			return r, nil
		}
		if err != nil {
			return r, err
		}
		if r.Execution == "failed" {
			r.Message = "审批已通过，提交失败：" + message + "；可重试提交程序"
		} else if table == "au_process_tpl" && r.Execution == "succeeded" {
			r.Message = message
		}
	}
	return r, nil
}
func syncDocument(ctx context.Context, tx pgx.Tx, table string, id, phase, actor int64, state string) error {
	status := int64(1)
	if state == "W" {
		status = 3
	}
	err := writeDocument(ctx, tx, table, "{status}=$2,{au_state}=$3,{au_pi_id}=nullif($4,0),modifierid=$5,modifieddate=now(),{version}={version}+1", id, status, state, phase, actor)
	return err
}

// The generic CRUD hook locks the same document used by submit and decide.
func BeforeDocumentSave(ctx context.Context, tx pgx.Tx, table string, id, expected, actor int64, vals map[string]any) error {
	if !runtimeTable(tx, table) {
		return nil
	}
	if id > 0 {
		row, err := document(ctx, tx, table, id, true)
		if err != nil {
			return err
		}
		// Generic object/list editors send an optional revision; retain unversioned API compatibility.
		if !genericDocument(boundRegistry(tx), table) || expected != 0 {
			if err = checkVersion(row, expected); err != nil {
				return err
			}
		}
		if !genericDocument(boundRegistry(tx), table) || boundRegistry(tx).StateField(table) == "" || (intValue(row["status"]) == 1 && intValue(row["execution_id"]) > 0) {
			var reason *string
			if err = tx.QueryRow(ctx, `select xhsky_state.workflow_lock($1,'{"status":"status","execution_id":"execution_id","round_no":"round_no"}',$2,'M')`, table, row).Scan(&reason); err != nil {
				return err
			}
			if reason != nil {
				return conflict(*reason)
			}
		}
	}

	return nil
}
