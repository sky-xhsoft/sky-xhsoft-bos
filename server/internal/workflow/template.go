package workflow

import (
	"context"
	"encoding/json"
	"unicode/utf8"

	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"xh-sky/server/internal/security"
)

type GenerateResult struct {
	ProcessID        int64   `json:"processId"`
	PhaseIDs         []int64 `json:"phaseIds"`
	TemplateRetained bool    `json:"templateRetained"`
	Message          string  `json:"message"`
	UIEffect         string  `json:"uiEffect"`
}

const GenerationMessage = "创建了与当前模板同名的工作流。当前模板被保留，您可以调整内容创建新的工作流；已保存为草稿，需在‘重新装载系统结构’后生效"

// GenerateFromTemplate is shared by the button and direct template submission.
// Caller has already applied session, CSRF, table capability and entry permissions.
func GenerateFromTemplate(ctx context.Context, db security.DB, id, version, actor int64, key string) (GenerateResult, error) {
	var result GenerateResult
	if len(key) < 1 || len(key) > 128 {
		return result, invalid("Idempotency-Key", "请提供有效的操作幂等键")
	}
	tx, err := security.BeginPolicy(ctx, db, true)
	if err != nil {
		return result, err
	}
	defer tx.Rollback(ctx)
	for _, action := range []string{"Q", "M", "S"} {
		if err = authorize(ctx, tx, actor, "au_process_tpl", action, id); err != nil {
			return result, err
		}
	}
	// Serialize retries even when two distinct templates reuse a key accidentally.
	if _, err = tx.Exec(ctx, "select pg_advisory_xact_lock($1,hashtext($2))", int32(actor), key); err != nil {
		return result, err
	}
	var raw []byte
	var savedID, savedVersion int64
	err = tx.QueryRow(ctx, `select template_id,expected_version,result from au_template_operation where actor_id=$1 and idempotency_key=$2`,
		actor, key).Scan(&savedID, &savedVersion, &raw)
	if err == nil {
		if savedID != id || savedVersion != version {
			return result, conflict("幂等键已用于不同的请求")
		}
		err = json.Unmarshal(raw, &result)
		return result, err
	}
	if err != pgx.ErrNoRows {
		return result, err
	}
	row, err := readRow(ctx, tx, "au_process_tpl", id, true)
	if err != nil {
		return result, err
	}
	if intValue(row["version"]) != version {
		return result, conflict("模板已被修改，请刷新后重试")
	}
	if textValue(row["isactive"]) != "Y" || intValue(row["status"]) != 1 {
		return result, conflict("模板已作废或不是未提交状态")
	}
	result, err = generateTemplateTx(ctx, tx, row, actor)
	if err != nil {
		return result, err
	}
	raw, err = json.Marshal(result)
	if err != nil {
		return result, err
	}
	if _, err = tx.Exec(ctx, `insert into au_template_operation(actor_id,idempotency_key,template_id,expected_version,result) values($1,$2,$3,$4,$5)`,
		actor, key, id, version, raw); err != nil {
		return result, err
	}
	if err = tx.Commit(ctx); err != nil {
		return result, err
	}
	return result, nil
}
func generateTemplateTx(ctx context.Context, tx pgx.Tx, row map[string]any, actor int64) (GenerateResult, error) {
	var result GenerateResult
	var err error
	id := intValue(row["id"])
	if utf8.RuneCountInString(textValue(row["name"])) > 80 {
		return result, invalid("name", "流程及阶段名称最多80个字符，请调整模板名称")
	}
	if err = Validate(ctx, tx, "au_process_tpl", row); err != nil {
		return result, err
	}
	if err = tx.QueryRow(ctx, generateProcessSQL, id, actor).Scan(&result.ProcessID); err != nil {
		return result, generationError(err)
	}
	phase := map[string]any{}
	for k, v := range row {
		phase[k] = v
	}
	phase["au_process_id"] = result.ProcessID
	phase["orderno"] = int64(10)
	phase["fail_action"] = "A"
	phase["timeout_action"] = "R"
	if err = Validate(ctx, tx, "au_phase", phase); err != nil {
		return result, err
	}
	var phaseID int64
	if err = tx.QueryRow(ctx, generatePhaseSQL, id, result.ProcessID, actor).Scan(&phaseID); err != nil {
		return result, generationError(err)
	}
	if textValue(row["userlink"]) != "" {
		if _, err = tx.Exec(ctx, generateUserSQL, id, phaseID, actor); err != nil {
			return result, err
		}
	}
	if err = snapshot(ctx, tx, result.ProcessID, actor, false); err != nil {
		return result, err
	}
	result.PhaseIDs = []int64{phaseID}
	result.TemplateRetained = true
	result.Message = GenerationMessage
	result.UIEffect = "close-and-refresh"
	return result, nil
}
func generationError(err error) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return conflict("同名工作流或阶段已存在，请检查")
	}
	return err
}

const generateProcessSQL = `insert into au_process
 (sys_client_id,sys_org_id,name,sys_table_id,priority,filterobj,ownerid,modifierid,creationdate,modifieddate,isactive)
 select sys_client_id,sys_org_id,name,sys_table_id,priority,filterobj,$2,$2,now(),now(),'Y'
 from au_process_tpl where id=$1 returning id`
const generatePhaseSQL = `insert into au_phase
 (sys_client_id,sys_org_id,au_process_id,name,orderno,permit_num,succ_action,fail_action,filterobj,userfilter,
  sys_column1_id,sys_column2_id,sys_column3_id,waittime,timeout_action,auto_assign,ownerid,modifierid,creationdate,modifieddate,isactive)
 select sys_client_id,sys_org_id,$2,name,10,permit_num,succ_action,'A',filterobj,userfilter,
  sys_column1_id,sys_column2_id,sys_column3_id,waittime,'R','Y',$3,$3,now(),now(),'Y'
 from au_process_tpl where id=$1 returning id`
const generateUserSQL = `insert into au_phase_user
 (sys_client_id,sys_org_id,au_phase_id,userlink,ownerid,modifierid,creationdate,modifieddate,isactive)
 select sys_client_id,sys_org_id,$2,userlink,$3,$3,now(),now(),'Y' from au_process_tpl where id=$1`
