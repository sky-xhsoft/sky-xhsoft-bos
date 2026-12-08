package system

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
	"xh-sky/server/internal/formrules"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

func SourceMask(table string) string {
	if table == "sys_param" {
		return "AMQ"
	}
	t, _ := tableEvidence(table)
	return t.LegacyMask
}

// publishedFields reads the table's published SYS_COLUMN rows, shaped like seed rows.
func publishedFields(ctx context.Context, tx pgx.Tx, table string) ([]map[string]any, error) {
	var raw []byte
	if err := tx.QueryRow(ctx, `select coalesce(jsonb_agg(to_jsonb(c) order by c.id),'[]') from xhsky_meta_runtime.sys_column c
 where c.sys_table_id=(select t.id from xhsky_meta_runtime.sys_table t where lower(t.name)=lower($1) order by t.id limit 1)`, table).Scan(&raw); err != nil {
		return nil, err
	}
	out := []map[string]any{}
	return out, json.Unmarshal(raw, &out)
}

// publishedOption checks a value against the published option group.
func publishedOption(ctx context.Context, db meta.Querier, group int64, value string) (bool, error) {
	var valid bool
	err := db.QueryRow(ctx, `select exists(select 1 from xhsky_meta_runtime.sys_limitvalue where sys_limitvalue_group_id=$1 and value=$2)`,
		group, value).Scan(&valid)
	return valid, err
}
func (s *Service) Capabilities(ctx context.Context, sub Subject, table string) string {
	mask := ""
	for _, op := range SourceMask(table) {
		if s.Authorize(ctx, sub, table, string(op)) == nil {
			mask += string(op)
		}
	}
	if table == "sys_message_addr" || table == "sys_pinstance_log" {
		return "Q"
	}
	return mask
}
func (s *Service) CheckParent(ctx context.Context, tx pgx.Tx, sub Subject, table string, values map[string]any, write bool) error {
	m, _ := MetadataEvidence()
	for _, parent := range m.Tables {
		for _, tab := range parent.Tabs {
			if tab.Table != table {
				continue
			}
			value := integer(values[tab.ForeignKey])
			if value <= 0 {
				continue
			}
			if err := s.Auth.Authorize(ctx, tx, sub, Resource{Table: parent.Name, ID: value}, "Q"); err != nil {
				return err
			}
			row, err := s.scopedRow(ctx, tx, sub, parent.Name, value, write)
			if err != nil {
				return err
			}
			if write {
				if parent.Name == "sys_process" && table == "sys_process_para" {
					if err := s.Auth.Authorize(ctx, tx, sub, Resource{Table: parent.Name, ID: value}, "M"); err != nil {
						return err
					}
				}
				if status, ok := row["status"]; ok && integer(status) != 1 {
					return problem(409, "已提交主单不可修改明细")
				}
				if parent.Name == "sys_pinstance" {
					if err = s.guardInstance(ctx, tx, value); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}
func (s *Service) guardInstance(ctx context.Context, tx pgx.Tx, id int64) error {
	var busy bool
	err := tx.QueryRow(ctx, `select exists(select 1 from xhsky_c_job_run where instance_id=$1
 and status in('queued','running','retry_wait','unknown'))`, id).Scan(&busy)
	if err != nil {
		return err
	}
	if busy {
		return problem(409, "活动任务不可修改或删除")
	}
	return nil
}

// RecordStatusLock supplies the same reason to the object editor and the locked write.
func RecordStatusLock(table string, status any, operation string) string {
	if integer(status) == 1 {
		return ""
	}
	if operation == "D" {
		return "已提交对象不可删除"
	}
	if table != "sys_param" && table != "sys_v_param" {
		return "当前状态不可修改"
	}
	return ""
}

func requireSystemRole(ctx context.Context, tx pgx.Tx, table string) error {
	var role string
	if err := tx.QueryRow(ctx, "select public.xhsky_form_role($1)", table).Scan(&role); err != nil {
		return err
	}
	expected := "system.parameter"
	if table != "sys_param" {
		t, ok := tableEvidence(table)
		if !ok {
			return problem(403, "未登记的系统适配器")
		}
		expected = t.FormRole
	}
	if role == "" || role != expected {
		return problem(403, "表单未绑定系统存储适配器")
	}
	return nil
}

func (s *Service) Save(ctx context.Context, sub Subject, table string, id int64, body map[string]any) (map[string]any, error) {
	if meta.IsConfiguration(table) {
		ctx = meta.WithDraftData(ctx)
	}
	var result map[string]any
	if !Owned(table) {
		return nil, problem(404, "未发布的C对象")
	}
	op := "A"
	if id > 0 {
		op = "M"
	}
	if !strings.Contains(SourceMask(table), op) {
		return nil, problem(403, "此对象不支持写入")
	}
	err := s.transact(ctx, func(tx pgx.Tx) error {
		if err := requireSystemRole(ctx, tx, table); err != nil {
			return err
		}
		if err := s.Auth.Authorize(ctx, tx, sub, Resource{Table: table, ID: id}, op); err != nil {
			return err
		}
		if s.ReferenceInputs != nil {
			normalized, err := s.ReferenceInputs(ctx, tx, sub, table, body)
			if err != nil {
				return err
			}
			body = normalized
		}
		if policy, ok := s.Auth.(fieldAuthorizer); ok {
			keys := []string{}
			for key := range body {
				if key != "version" && !isParentKey(table, key) {
					keys = append(keys, key)
				}
			}
			if e := policy.CheckFields(ctx, tx, sub, Resource{Table: table, ID: id}, op, keys); e != nil {
				return e
			}
		}
		old := map[string]any{}
		var err error
		if id > 0 {
			old, err = s.scopedRow(ctx, tx, sub, table, id, true)
			if err != nil {
				return err
			}
			if integer(body["version"]) != integer(old["version"]) {
				return conflict()
			}
			if status, ok := old["status"]; ok {
				if reason := RecordStatusLock(table, status, "M"); reason != "" {
					return problem(409, reason)
				}
			}
		}
		if table == "sys_pinstance" {
			if err = s.guardInstance(ctx, tx, id); err != nil {
				return err
			}
		}
		values := map[string]any{}
		fields, err := publishedFields(ctx, tx, table)
		if err != nil {
			return err
		}
		registry, err := meta.TransactionRegistry(ctx, tx)
		if err != nil {
			return err
		}
		known := map[string]map[string]any{}
		for _, f := range fields {
			key := strings.ToLower(textValue(f["dbname"]))
			if f["isactive"] == "Y" && registry.HasColumn(table, key) {
				known[key] = f
			}
		}
		configOrg := meta.IsOrganizationConfiguration(Storage(table))
		if err = checkLiveFields(ctx, tx, fields, body, table, op); err != nil {
			return err
		}
		for key, value := range body {
			if key == "version" {
				continue
			}
			f, exists := known[key]
			if !exists {
				return problem(422, "字段未发布："+key)
			}
			if id > 0 && isParentKey(table, key) && integer(value) == integer(old[key]) {
				continue
			}
			if configOrg && key == "sys_org_id" {
				values[key] = value
				continue // checkLiveFields already checked the effective field mask.
			}
			mask := textValue(f["mask"])
			bit := 1
			if id > 0 {
				bit = 3
			}
			obtain := textValue(f["obtainmanner"])
			if len(mask) != 10 || (mask[bit] != '1' && !(id == 0 && isParentKey(table, key))) || (id > 0 && f["modifiable"] != "Y") ||
				obtain == "trigger" || obtain == "operate" || obtain == "sysdate" || obtain == "pk" {
				return problem(422, "字段不可写："+key)
			}
			values[key] = value
		}
		if id == 0 {
			for key, f := range known {
				if _, ok := values[key]; !ok && f["defaultvalue"] != nil && key != "sys_org_id" {
					value := textValue(f["defaultvalue"])
					if !strings.Contains(value, "$") {
						values[key] = value
					}
				}
			}
		}
		if s.ResolveReferences != nil {
			if err = s.ResolveReferences(ctx, tx, sub, table, id, values); err != nil {
				return err
			}
		}
		if actor, provided := values["sys_user_id"]; provided && integer(actor) != sub.UserID {
			return problem(403, "不能指定他人执行身份")
		}
		if table == "sys_pinstance" && id == 0 {
			values["state"] = "U"
			values["sys_user_id"] = sub.UserID
		}
		if table == "sys_notice2" && id == 0 {
			values["status"] = 1
			values["no"] = fmt.Sprintf("N-%d-%d", sub.TenantID, time.Now().UnixNano())
		}
		// Audit/tenant values always come from the trusted subject, never the JSON body.
		values["modifierid"] = sub.UserID
		values["modifieddate"] = time.Now()
		if id == 0 {
			values["ownerid"] = sub.UserID
			values["creationdate"] = time.Now()
			values["sys_client_id"] = sub.TenantID
			if !configOrg {
				if err = security.CheckBusinessOrganization(ctx, tx, sub.TenantID, sub.OrgID); err != nil {
					return err
				}
				values["sys_org_id"] = sub.OrgID
			}
		}
		if org, supplied := values["sys_org_id"]; configOrg && (id == 0 || supplied) {
			subject, err := security.LoadSubject(ctx, tx, sub.UserID)
			if err != nil {
				return err
			}
			if !supplied {
				org = subject.OrgID
			}
			selected, err := security.ConfigurationOrganization(ctx, tx, subject, org)
			if err != nil {
				return err
			}
			if id != 0 && selected != 0 && integer(old["sys_client_id"]) != subject.ClientID {
				return problem(422, "所属组织必须与配置同租户")
			}
			values["sys_org_id"] = selected
		}
		merged := map[string]any{}
		for k, v := range old {
			merged[k] = v
		}
		for k, v := range values {
			merged[k] = v
		}
		for key, f := range known {
			value, provided := values[key]
			if !provided {
				if id == 0 && f["nullable"] == "N" && key != "id" {
					return problem(422, textValue(f["description"])+"为必填项")
				}
				continue
			}
			if value == nil || value == "" {
				if f["nullable"] == "N" {
					return problem(422, textValue(f["description"])+"为必填项")
				}
				values[key] = nil
				continue
			}
			typ := strings.ToUpper(textValue(f["coltype"]))
			v := textValue(value)
			switch {
			case strings.HasPrefix(typ, "NUMBER"):
				if !decimalRE.MatchString(v) {
					return problem(422, "字段必须是数字："+key)
				}
				if err = validatePrecision(v, typ); err != nil {
					return err
				}
				values[key] = v
			case strings.HasPrefix(typ, "DATE"):
				if _, ok := value.(time.Time); !ok {
					if _, e := time.Parse("2006-01-02", v); e != nil {
						if _, e = time.Parse(time.RFC3339, v); e != nil {
							return problem(422, "日期无效："+key)
						}
					}
				}
			default:
				if _, ok := value.(string); !ok {
					return problem(422, "字段必须是文本："+key)
				}
				if match := varcharLength.FindStringSubmatch(typ); match != nil {
					n, _ := strconv.Atoi(match[1])
					if utf8.RuneCountInString(v) > n {
						return problem(422, "字段超长："+key)
					}
				}
			}
			if _, providedByClient := body[key]; providedByClient && !(configOrg && key == "sys_org_id") && value != nil && value != "" && !isParentKey(table, key) {
				if err = s.validateReference(ctx, tx, registry, sub, f, integer(value)); err != nil {
					return err
				}
			}
			if group := integer(f["sys_limitvalue_group_id"]); group > 0 {
				ok, err := publishedOption(ctx, tx, group, v)
				if err != nil {
					return err
				}
				if !ok {
					return problem(422, "无效选项："+key)
				}
			}
		}
		if err = s.CheckParent(ctx, tx, sub, table, merged, true); err != nil {
			return err
		}
		// A changed parent is forbidden even outside a child-tab URL.
		for _, parent := range mustManifest().Tables {
			for _, tab := range parent.Tabs {
				if tab.Table == table && id > 0 && integer(old[tab.ForeignKey]) != integer(merged[tab.ForeignKey]) {
					return problem(422, "子表不能更换固定父记录")
				}
			}
		}
		if err = s.validateDomain(ctx, tx, sub, table, id, values, merged, old); err != nil {
			return err
		}
		keys := []string{}
		for key := range values {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		cols, marks, sets := []string{}, []string{}, []string{}
		args := []any{}
		for i, key := range keys {
			cols = append(cols, ident(key))
			marks = append(marks, fmt.Sprintf("$%d", i+1))
			sets = append(sets, ident(key)+"="+marks[i])
			args = append(args, values[key])
		}
		storage := ident(Storage(table))
		if id == 0 {
			err = tx.QueryRow(ctx, "insert into "+storage+"("+strings.Join(cols, ",")+") values("+strings.Join(marks, ",")+") returning id", args...).Scan(&id)
		} else {
			args = append(args, id)
			_, err = tx.Exec(ctx, "update "+storage+" set "+strings.Join(sets, ",")+",version=version+1 where id="+fmt.Sprintf("$%d", len(args)), args...)
		}
		if err != nil {
			return err
		}
		if table == "sys_param" || table == "sys_v_param" {
			_, err = tx.Exec(ctx, `update sys_param set
 effective_value=case when apply_mode='immediate' then value else effective_value end,
 applied_version=case when apply_mode='immediate' then version else applied_version end where id=$1`, id)
			if err != nil {
				return err
			}
		}
		if err = bumpParameterParent(ctx, tx, table, merged); err != nil {
			return err
		}
		// Deactivation exits the visible parameter view after authorizing the original row.
		checkID := id
		if table == "sys_v_param" && values["isactive"] == "N" {
			checkID = 0
		}
		if err = s.Auth.Authorize(ctx, tx, sub, Resource{Table: table, ID: checkID}, op); err != nil {
			return err
		}
		if policy, ok := s.Auth.(fieldAuthorizer); ok {
			keys := []string{}
			for key := range body {
				if key != "version" && !isParentKey(table, key) {
					keys = append(keys, key)
				}
			}
			if err = policy.CheckFields(ctx, tx, sub, Resource{Table: table, ID: checkID}, op, keys); err != nil {
				return err
			}
		}
		if err = formrules.Check(ctx, tx, sub.UserID, table, id, "save"); err != nil {
			return err
		}
		result = map[string]any{"id": id, "requested_id": id}
		if table == "sys_v_param" && values["isactive"] == "N" {
			result["exited_view"] = true
		}
		return nil
	})
	return result, err
}
func mustManifest() Manifest { m, _ := MetadataEvidence(); return m }
func (s *Service) validateDomain(ctx context.Context, tx pgx.Tx, sub Subject, table string, id int64, values, merged, old map[string]any) error {
	switch table {
	case "sys_trigger":
		if _, err := ParseCron(textValue(merged["cron"]), textValue(merged["timezone"])); err != nil {
			return err
		}
		if id > 0 {
			var used bool
			if err := tx.QueryRow(ctx, "select exists(select 1 from public.sys_processqueue where sys_trigger_id=$1 and enabled)", id).Scan(&used); err != nil {
				return err
			}
			if used {
				return problem(409, "请先停止引用此定时器的队列")
			}
		}
	case "sys_processqueue":
		if id == 120250 && merged["issystem"] != "Y" {
			return problem(409, "本地消息系统队列不能取消系统标记")
		}
		if id > 0 {
			var busy bool
			if err := tx.QueryRow(ctx, "select exists(select 1 from xhsky_c_job_run where queue_id=$1 and status in('running','retry_wait','unknown'))",
				id).Scan(&busy); err != nil {
				return err
			}
			if busy {
				return problem(409, "队列有活动任务，请等待停止完成")
			}
		}
		if id > 0 && old["enabled"] == true {
			return problem(409, "请先停止队列后修改配置")
		}
		if _, err := s.scopedRow(ctx, tx, sub, "sys_trigger", integer(merged["sys_trigger_id"]), false); err != nil {
			return err
		}
		var visible bool
		if err := tx.QueryRow(ctx, "select exists(select from public.sys_trigger t where t.id=$1 and "+queueTriggerPredicate("$2::bigint", "$3::bigint")+")",
			integer(merged["sys_trigger_id"]), integer(merged["sys_client_id"]), integer(merged["sys_org_id"])).Scan(&visible); err != nil {
			return err
		}
		if !visible {
			return problem(422, "队列的定时器已停用或不在队列组织范围内")
		}
	case "sys_process":
		if key := textValue(merged["handler_key"]); key != "" {
			if _, err := s.resolve(key, textValue(merged["handler_version"])); err != nil {
				return err
			}
		}
	case "sys_pinstance":
		for _, ref := range []string{"sys_processqueue", "sys_process"} {
			row, err := s.runtimeRow(ctx, tx, sub, ref, integer(merged[ref+"_id"]), false)
			if err != nil {
				return err
			}
			if row["isactive"] != "Y" {
				return problem(422, "引用配置已停用")
			}
		}
	case "sys_option", "sys_process_para":
		length := integer(merged["valuelength"])
		if length < 1 || length > 1000000 || (merged["valuetype"] == "S" && length > 4000) {
			return problem(422, "参数长度无效")
		}
		if err := validateTyped(textValue(merged["valuetype"]), textValue(merged["valuedefault"]), false, int(integer(merged["valuelength"])), false); err != nil {
			return err
		}
	case "sys_param", "sys_v_param":
		mode := "unverified"
		if merged["name"] == "portal.message_title" {
			mode = "immediate"
		}
		if merged["name"] == "jobs.poll_ms" {
			mode = "restart"
			n, e := strconv.Atoi(textValue(merged["value"]))
			if e != nil || n < 20 || n > 60000 {
				return problem(422, "轮询毫秒须为20至60000")
			}
		}
		values["apply_mode"] = mode
		if val, supplied := values["defaultvalue"]; supplied && val != nil {
			if err := validateTyped(textValue(merged["valuetype"]), textValue(val), false, 4000, true); err != nil {
				return err
			}
		}
		if err := validateTyped(textValue(merged["valuetype"]), textValue(merged["value"]), true, 4000, true); err != nil {
			return err
		}
		// SYS_PARAM.VALUE_REQUIRED (1062): a required parameter stays available.
		if textValue(merged["value_required"]) == "Y" && textValue(merged["isactive"]) == "N" {
			return problem(422, "必填参数不能停用")
		}
	case "sys_notice2":
		recipients, err := decodeRecipients(textValue(merged["recipients"]))
		if err != nil {
			return err
		}
		values["recipients_desc"] = fmt.Sprintf("本地接收人 %d 个", len(recipients))
	}
	return nil
}
func (s *Service) catalogReference(ctx context.Context, tx pgx.Tx, table, id int64) error {
	var ok bool
	err := tx.QueryRow(ctx, "select exists(select 1 from xhsky_meta_runtime.xhsky_lookup where table_id=$1 and id=$2)", table, id).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return problem(422, "业务引用未就绪或不在本地受控目录")
	}
	return nil
}
func (s *Service) Delete(ctx context.Context, sub Subject, table string, id, version int64) error {
	if meta.IsConfiguration(table) {
		ctx = meta.WithDraftData(ctx)
	}
	if !strings.Contains(SourceMask(table), "D") {
		return problem(403, "此对象不允许删除")
	}
	return s.transact(ctx, func(tx pgx.Tx) error {
		if err := requireSystemRole(ctx, tx, table); err != nil {
			return err
		}
		if err := s.Auth.Authorize(ctx, tx, sub, Resource{Table: table, ID: id}, "D"); err != nil {
			return err
		}
		row, err := s.scopedRow(ctx, tx, sub, table, id, true)
		if err != nil {
			return err
		}
		if integer(row["version"]) != version {
			return conflict()
		}
		if table == "sys_processqueue" && (row["issystem"] == "Y" || row["enabled"] == true) {
			return problem(409, "系统队列或启用队列禁止删除")
		}
		if table == "sys_pinstance" {
			if err = s.guardInstance(ctx, tx, id); err != nil {
				return err
			}
		}
		if status, ok := row["status"]; ok {
			if reason := RecordStatusLock(table, status, "D"); reason != "" {
				return problem(409, reason)
			}
		}
		if err = s.CheckParent(ctx, tx, sub, table, row, true); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "delete from "+ident(Storage(table))+" where id=$1", id); err != nil {
			return err
		}
		if err = bumpParameterParent(ctx, tx, table, row); err != nil {
			return err
		}
		return nil
	})
}
func (s *Service) Reference(ctx context.Context, sub Subject, table, search string, limit int) ([]map[string]any, error) {
	out := []map[string]any{}
	err := s.transact(ctx, func(tx pgx.Tx) error {
		if err := s.Auth.Authorize(ctx, tx, sub, Resource{Table: table}, "Q"); err != nil {
			return err
		}
		where, args, err := s.readScope(ctx, tx, sub, table, 0)
		if err != nil {
			return err
		}
		label := "name"
		if table == "sys_pinstance" {
			label = "coalesce(record_no,id::text)"
		} else if table == "sys_message" {
			label = "coalesce(subject,id::text)"
		}
		d, err := (unifiedPermissions{}).decision(ctx, tx, sub, Resource{Table: table}, "Q")
		if err != nil {
			return err
		}
		labelKey := "name"
		switch table {
		case "sys_pinstance":
			labelKey = "record_no"
		case "sys_message":
			labelKey = "subject"
		}
		if !d.Fields[labelKey].Allowed || !d.Fields[labelKey].Visible {
			label = "id::text"
		}
		args = append(args, "%"+search+"%", limit)
		query := fmt.Sprintf("select id,%s from %s where %s and %s ilike $%d order by id limit $%d",
			label, ident(table), where, label, len(args)-1, len(args))
		rows, err := tx.Query(ctx, query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			var name *string
			if err = rows.Scan(&id, &name); err != nil {
				return err
			}
			value := fmt.Sprint(id)
			if name != nil {
				value = *name
			}
			out = append(out, map[string]any{"id": id, "label": value})
		}
		return rows.Err()
	})
	return out, err
}
func decodeObject(raw []byte) (map[string]any, error) {
	var row map[string]any
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.UseNumber()
	err := decoder.Decode(&row)
	return row, err
}

func isParentKey(table, key string) bool {
	for _, parent := range mustManifest().Tables {
		for _, tab := range parent.Tabs {
			if tab.Table == table && tab.ForeignKey == key {
				return true
			}
		}
	}
	return false
}

func (s *Service) validateReference(ctx context.Context, tx pgx.Tx, registry *meta.Registry, sub Subject, field map[string]any, id int64) error {
	source, _ := field["xhsky_source"].(map[string]any)
	reference := integer(source["reference_table"])
	if reference == 0 && integer(field["ref_column_id"]) != 0 {
		if err := tx.QueryRow(ctx, "select sys_table_id from xhsky_meta_runtime.sys_column where id=$1",
			integer(field["ref_column_id"])).Scan(&reference); err != nil && err != pgx.ErrNoRows {
			return err
		}
	}
	if reference == 0 {
		return nil
	}
	if id <= 0 {
		return problem(422, "引用ID无效")
	}
	table := registry.TableName(reference)
	if Owned(table) {
		if e := s.Auth.Authorize(ctx, tx, sub, Resource{Table: table, ID: id}, "Q"); e != nil {
			return e
		}
		_, e := s.scopedRow(ctx, tx, sub, table, id, false)
		return e
	}
	if reference == 10085 {
		if id != sub.UserID {
			return problem(403, "不能指定他人执行身份")
		}
		return nil
	}
	if table != "" {
		if e := s.Auth.Authorize(ctx, tx, sub, Resource{Table: table, ID: id}, "Q"); e != nil {
			return e
		}
		var exists bool
		if e := tx.QueryRow(ctx, "select exists(select 1 from "+meta.Quote(table)+" where id=$1)", id).Scan(&exists); e != nil {
			return e
		}
		if !exists {
			return problem(422, "引用不存在")
		}
		return nil
	}
	return s.catalogReference(ctx, tx, reference, id)
}

// Live MASK/required/obtain decisions supplement the published physical fields.
// SHARE locks prevent metadata writes from changing those decisions within this save.
func checkLiveFields(ctx context.Context, tx pgx.Tx, fields []map[string]any, body map[string]any, table, op string) error {
	byID := map[int64]map[string]any{}
	ids := []int64{}
	for _, f := range fields {
		key := strings.ToLower(textValue(f["dbname"]))
		if _, exists := body[key]; exists && key != "version" && !isParentKey(table, key) {
			id := integer(f["id"])
			byID[id] = f
			ids = append(ids, id)
		}
	}
	rows, err := tx.Query(ctx, `select id,coalesce(mask,''),coalesce(modifiable,'N'),coalesce(nullable,'Y'),coalesce(obtainmanner,'byPage')
 from xhsky_meta_runtime.sys_column where id=any($1::bigint[]) and isactive='Y' for share`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	seen := 0
	for rows.Next() {
		var id int64
		var mask, modifiable, nullable, obtain string
		if err = rows.Scan(&id, &mask, &modifiable, &nullable, &obtain); err != nil {
			return err
		}
		seen++
		f := byID[id]
		key := strings.ToLower(textValue(f["dbname"]))
		if key == "sys_org_id" && meta.IsOrganizationConfiguration(Storage(table)) {
			var editable bool
			mask, obtain, editable = meta.OrganizationInput(mask, obtain, modifiable == "Y")
			if editable {
				modifiable = "Y"
			}
			nullable = "Y"
		}
		bit := 1
		if op == "M" {
			bit = 3
		}
		if len(mask) != 10 || mask[bit] != '1' || (op == "M" && modifiable != "Y") ||
			obtain == "trigger" || obtain == "operate" || obtain == "sysdate" || obtain == "pk" {
			return problem(403, "字段当前不可写："+key)
		}
		if nullable == "N" && (body[key] == nil || textValue(body[key]) == "") {
			return problem(422, "必填值不能为空："+key)
		}
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if seen != len(ids) {
		return problem(422, "字段已停用或未发布")
	}
	return nil
}

func (s *Service) ValidateReadRows(ctx context.Context, sub Subject, table string, rows []map[string]any) error {
	return s.transact(ctx, func(tx pgx.Tx) error {
		for _, row := range rows {
			if err := s.CheckParent(ctx, tx, sub, table, row, false); err != nil {
				return err
			}
		}
		return nil
	})
}

func bumpParameterParent(ctx context.Context, tx pgx.Tx, table string, row map[string]any) error {
	parent, key := "", ""
	switch table {
	case "sys_process_para":
		parent, key = "sys_process", "sys_process_id"
	case "sys_pinstance_para":
		parent, key = "sys_pinstance", "sys_pinstance_id"
	}
	if parent == "" {
		return nil
	}
	_, err := tx.Exec(ctx, "update "+ident(parent)+" set version=version+1,modifieddate=now() where id=$1", integer(row[key]))
	return err
}
