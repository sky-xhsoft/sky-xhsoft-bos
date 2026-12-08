package published

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
	"xh-sky/server/internal/sequenceformat"
	"xh-sky/server/migrations"
)

func text(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}
func integer(v any) int64 {
	switch n := v.(type) {
	case json.Number:
		id, _ := n.Int64()
		return id
	case float64:
		return int64(n)
	case int64:
		return n
	case int:
		return int64(n)
	}
	var n int64
	fmt.Sscan(text(v), &n)
	return n
}
func index(rows []map[string]any) map[int64]map[string]any {
	out := map[int64]map[string]any{}
	for _, r := range rows {
		out[integer(r["id"])] = r
	}
	return out
}
func object(v any) map[string]any { m, _ := v.(map[string]any); return m }

var fieldMaskRE = regexp.MustCompile(`^[01]{10}$`)

// Validate checks a candidate against PostgreSQL and the preceding publication.
func Validate(ctx context.Context, db security.DB, s Snapshot) ([]Issue, error) {
	var previous []byte
	var before Snapshot
	err := db.QueryRow(ctx, "select snapshot from xhsky_meta_published order by version desc limit 1").Scan(&previous)
	if err != nil && err != pgx.ErrNoRows {
		return nil, err
	}
	if err == nil {
		if err = decodeSnapshot(previous, &before); err != nil {
			return nil, err
		}
	}
	issues, _, err := validate(ctx, db, s, before, definitionIndex{}, false)
	if err != nil {
		return nil, err
	}
	_, more, err := compileSaveRules(ctx, db, s)
	if err != nil {
		return nil, err
	}
	issues = append(issues, more...)
	_, more, err = compileFieldCalculations(ctx, db, s)
	if err != nil {
		return nil, err
	}
	issues = append(issues, more...)
	_, more, err = compileStateWorkflow(ctx, db, s)
	if err != nil {
		return nil, err
	}
	issues = append(issues, more...)
	_, more, err = compileTimeRules(ctx, db, s)
	if err != nil {
		return nil, err
	}
	issues = append(issues, more...)
	more, err = validateBindingChanges(ctx, db, before, s)
	return append(issues, more...), err
}

type fieldSet map[string]map[string]bool

func (f fieldSet) has(table, key string) bool { return f[table][key] }

// Enabled forms must be validated before storage exists. Inactive editor drafts
// with no physical id cannot enter the registry.
func validateForm(t map[string]any, declared, physical fieldSet) bool {
	name := strings.ToLower(text(t["name"]))
	return t["isactive"] == "Y" || declared.has(name, "id") && physical.has(name, "id")
}

func enabledFields(s Snapshot) fieldSet {
	return snapshotFields(s, nil)
}

func snapshotFields(s Snapshot, physical fieldSet) fieldSet {
	fields := fieldSet{}
	tables := index(s["sys_table"])
	for _, c := range s["sys_column"] {
		if c["isactive"] != "Y" {
			continue
		}
		tableID := integer(c["sys_table_id"])
		t := tables[tableID]
		name := strings.ToLower(text(t["name"]))
		key, ok := meta.PhysicalColumn(text(c["dbname"]))
		if !ok || migrations.SensitiveColumn(key) {
			continue
		}
		if physical != nil && tableID >= meta.FirstUserTableID && meta.IsIsolationColumn(key) {
			// Legacy active publications checked all their declared physical fields.
			// An inactive draft could have declared a boundary before creating it.
			built, observed := c["xhsky_physical"].(bool)
			if !observed {
				built = c["xhsky_unbuilt_boundary"] != true && (t["isactive"] == "Y" || physical.has(name, key))
			}
			if !built {
				continue
			}
		}
		if fields[name] == nil {
			fields[name] = map[string]bool{}
		}
		fields[name][key] = true
	}
	return fields
}

type definitionIndex struct {
	tables, columns map[int64]map[string]any
}

type legacyDefinitions struct{ published, install definitionIndex }

// Existing unresolved references and presentation expressions can be retained
// on their original field. Deployment SQL supplies the initial definitions.
func (d legacyDefinitions) field(table, column map[string]any) (map[string]any, definitionIndex) {
	tableID, columnID := integer(table["id"]), integer(column["id"])
	base := d.published
	if base.columns[columnID] == nil && d.install.columns[columnID] != nil {
		base = d.install
	}
	f := base.columns[columnID]
	if integer(f["sys_table_id"]) != tableID || !strings.EqualFold(text(base.tables[tableID]["name"]), text(table["name"])) ||
		text(f["dbname"]) != text(column["dbname"]) {
		return nil, base
	}
	return f, base
}

// Only the installer may introduce the original credential definitions.
func (d legacyDefinitions) retainsSensitive(table, column map[string]any) bool {
	tableID, columnID := integer(table["id"]), integer(column["id"])
	name, field := text(table["name"]), text(column["dbname"])
	if !migrations.ExistingSensitiveColumn(name, field, columnID) {
		return false
	}
	base := d.published
	if base.tables[tableID] == nil && base.columns[columnID] == nil {
		base = d.install
	}
	old := base.columns[columnID]
	return strings.EqualFold(text(base.tables[tableID]["name"]), name) &&
		integer(old["sys_table_id"]) == tableID && strings.EqualFold(text(old["dbname"]), field)
}

// RequiresFormSharingLedger also detects a missing ledger after migration 1017 was recorded.
func RequiresFormSharingLedger(ctx context.Context, db security.DB) (bool, error) {
	var required bool
	err := db.QueryRow(ctx, `select to_regclass('public.xhsky_form_sharing_history') is not null
		or exists(select from public.xhsky_migration where name='1017_form_sharing_history.sql')`).Scan(&required)
	return required, err
}

func validate(ctx context.Context, db security.DB, s, before Snapshot, installed definitionIndex, deployment bool) ([]Issue, []int64, error) {
	subject, err := validationSubject(ctx, db)
	if err != nil {
		return nil, nil, err
	}
	issues, err := validateFormRoles(ctx, db, s, before)
	if err != nil {
		return nil, nil, err
	}
	issues = append(issues, uiBindingIssues(s)...)
	issues = append(issues, printBindingIssues(s)...)
	_, smsIssues, err := smsPlans(ctx, db, s)
	if err != nil {
		return nil, nil, err
	}
	issues = append(issues, smsIssues...)
	issues = append(issues, notificationIssues(s)...)
	issues = append(issues, portalBlockIssues(s)...)
	var relation string
	var record map[string]any
	add := func(table, field, reason string) {
		issues = append(issues, recordIssue(relation, record, table, field, reason))
	}
	tables, columns, groups := index(s["sys_table"]), index(s["sys_column"]), index(s["sys_limitvalue_group"])

	physical := fieldSet{}
	declared := enabledFields(s)
	priorTables := index(before["sys_table"])
	priorCols := index(before["sys_column"])
	// Only newly retired targets invalidate existing dependencies. Historical
	// inactive rows can coexist with unrelated upgrades.
	retiredIDs := map[int64]bool{}
	retiredFields := fieldSet{}
	for id, old := range priorCols {
		tableID := integer(old["sys_table_id"])
		if old["isactive"] != "Y" || priorTables[tableID]["isactive"] != "Y" {
			continue
		}
		if columns[id]["isactive"] == "Y" && tables[tableID]["isactive"] == "Y" {
			continue
		}
		retiredIDs[id] = true
		name := strings.ToLower(text(priorTables[tableID]["name"]))
		if retiredFields[name] == nil {
			retiredFields[name] = map[string]bool{}
		}
		retiredFields[name][strings.ToLower(text(old["dbname"]))] = true
	}
	legacy := legacyDefinitions{published: definitionIndex{priorTables, priorCols}, install: installed}
	baseTables := map[string]bool{}
	rr, err := db.Query(ctx, `select c.relname,a.attname,c.relkind in ('r','p') from pg_class c join pg_namespace n on n.oid=c.relnamespace
 join pg_attribute a on a.attrelid=c.oid where n.nspname='public' and c.relkind in ('r','p','v','m','f') and a.attnum>0 and not a.attisdropped`)
	if err != nil {
		return nil, nil, err
	}
	for rr.Next() {
		var t, c string
		var base bool
		if err = rr.Scan(&t, &c, &base); err != nil {
			rr.Close()
			return nil, nil, err
		}
		if physical[t] == nil {
			physical[t] = map[string]bool{}
		}
		physical[t][c] = true
		baseTables[t] = base
	}
	err = rr.Err()
	rr.Close()
	if err != nil {
		return nil, nil, err
	}
	prior := snapshotFields(before, physical)
	var formIDs []int64
	for id := range tables {
		if id >= meta.FirstUserTableID {
			formIDs = append(formIDs, id)
		}
	}
	var publishedSharing map[int64]bool
	trackSharing := len(formIDs) > 0
	if trackSharing && deployment {
		// Historical stages can deploy before migration 1017 creates the ledger.
		// Once the migration is recorded, a missing ledger must still fail publication.
		trackSharing, err = RequiresFormSharingLedger(ctx, db)
		if err != nil {
			return nil, nil, err
		}
	}
	if trackSharing {
		err = db.QueryRow(ctx, `select coalesce(jsonb_object_agg(sys_table_id,cross_tenant_shared),'{}')
			from public.xhsky_form_sharing_history where sys_table_id=any($1)`, formIDs).Scan(&publishedSharing)
		if err != nil {
			return nil, nil, err
		}
	}
	var firstPublicationIDs []int64
	seenNames := map[string]bool{}
	for _, t := range s["sys_table"] {
		relation, record = "sys_table", t
		name := strings.ToLower(text(t["name"]))
		if !meta.ValidIdentifier(name) {
			add(name, "name", "物理表名不是普通标识符")
			continue
		}
		if seenNames[name] {
			add(name, "name", "表名重复，无法确定已发布字段")
		}
		seenNames[name] = true
		if migrations.ForbiddenTable(name) {
			add(name, "name", "禁止登记和发布系统内部表")
			continue
		}
		if meta.RetiredTable(integer(t["id"]), name) {
			add(name, "name", "此表已退役，不能重新发布")
			continue
		}
		// A form url opens a custom page (ns:name?k=v) or stays a web link; the
		// front end reports page keys it does not know.
		if _, _, reason := navURLIssue(s, t["url"]); reason != "" {
			add(name, "url", reason)
		}
		id := integer(t["id"])
		oldName := strings.ToLower(text(priorTables[id]["name"]))
		shared, propErr := meta.CrossTenantShared(text(t["props"]))
		if propErr != nil {
			add(name, "props", propErr.Error())
		}
		if shared && id < meta.FirstUserTableID {
			add(name, "props", "仅自助表单支持跨租户共享标记")
		}
		if original, exists := publishedSharing[id]; exists && shared != original {
			add(name, "props", "表单已发布，变更跨租户共享标记需要迁移")
		}
		validateCandidate := validateForm(t, declared, physical)
		registeredID := declared.has(name, "id") && physical.has(name, "id")
		var preflightHint string
		if id >= meta.FirstUserTableID && registeredID && !shared {
			preflightHint = "。升级前请在副本执行只读定位 SQL：server/internal/published/preflight_form_boundaries.sql"
		}
		if _, recorded := publishedSharing[id]; trackSharing && !recorded && id >= meta.FirstUserTableID && registeredID {
			firstPublicationIDs = append(firstPublicationIDs, id)
		}
		for _, key := range []string{"sys_client_id", "sys_org_id"} {
			if validateCandidate && id >= meta.FirstUserTableID && !shared {
				switch {
				case !declared.has(name, key):
					add(name, key, "自助表单缺少启用的隔离字段，请先恢复并启用该字段定义"+preflightHint)
				case !physical.has(name, key):
					add(name, key, "自助表单缺少对应的物理隔离列，请先在表SQL页签生成并执行创建语句"+preflightHint)
				}
				continue
			}
			if (physical.has(name, key) || prior.has(name, key) || prior.has(oldName, key)) && !(declared.has(name, key) && physical.has(name, key)) {
				add(name, key, "缺少已存在的启用物理隔离字段，请先补登记并核对物理列")
			}
		}
		if !validateCandidate {
			continue
		}
		if physical[name] == nil && meta.FavoriteSource(name) == "" {
			add(name, "name", "物理表或视图不存在，请先在表SQL页签生成并执行创建语句")
		}
		realID := integer(t["realtable_id"])
		if realID != 0 {
			target := tables[realID]
			real := strings.ToLower(text(target["name"]))
			if realID == id || integer(target["realtable_id"]) != 0 || !declared.has(real, "id") || !physical.has(real, "id") ||
				!meta.AllowedLogicalMapping(id, realID, name, real, baseTables[real]) {
				add(name, "realtable_id", "实际表必须是已登记的普通业务基表或既有模块映射")
			}
			for _, key := range []string{"sys_client_id", "sys_org_id"} {
				if physical.has(name, key) != physical.has(real, key) {
					add(name, "realtable_id", "逻辑表与实际表的物理隔离字段不一致："+key)
				}
			}
		}
		for _, key := range []string{"pk_column_id", "ak_column_id", "dk_column_id", "parent_column_id", "summary_column_id"} {
			if id := integer(t[key]); id > 0 {
				if c := columns[id]; c == nil || integer(c["sys_table_id"]) != integer(t["id"]) {
					add(name, key, "字段不存在或不属于本表")
				}
			}
		}
		for _, key := range []string{"parent_table_id", "realtable_id"} {
			if id := integer(t[key]); id > 0 && tables[id] == nil {
				add(name, key, "引用表不存在")
			}
		}
		if scope, e := security.ParseTableScope(name, text(t["filter"])); e != nil {
			add(name, "filter", e.Error())
		} else if _, _, e = security.CompileScopeWithFields(scope, name, name, subject, 0, declared.has); e != nil {
			add(name, "filter", e.Error())
		}
		for _, key := range []string{"props"} {
			if raw := text(t[key]); raw != "" && !json.Valid([]byte(raw)) {
				add(name, key, "JSON 无效")
			}
		}
		if _, ok := t["xhsky_layouts"].([]any); !ok {
			add(name, "xhsky_layouts", "视图布局必须是数组")
		}
	}
	for _, c := range s["sys_column"] {
		relation, record = "sys_column", c
		t := tables[integer(c["sys_table_id"])]
		name := strings.ToLower(text(t["name"]))
		field := text(c["dbname"])
		if t == nil {
			add("SYS_COLUMN", field, "所属表不存在")
			continue
		}
		if migrations.SensitiveColumn(field) && !legacy.retainsSensitive(t, c) {
			add(name, field, "禁止新增敏感字段")
			continue
		}
		if c["isactive"] == "Y" && t["isactive"] == "Y" && retiredIDs[integer(c["ref_column_id"])] {
			add(name, field, "引用目标已停用，请在同次发布中处理 ref_column_id")
		}
		if c["isactive"] != "Y" || !validateForm(t, declared, physical) {
			continue
		}
		src := object(c["xhsky_source"])
		base, baseline := legacy.field(t, c)
		if !fieldMaskRE.MatchString(text(c["mask"])) {
			add(name, field, "MASK 必须为十位 0/1")
		}
		if key, ok := meta.PhysicalColumn(field); ok {
			if meta.IsIsolationColumn(key) {
				mode := strings.ToLower(text(c["obtainmanner"]))
				if mode != "" && mode != "object" && mode != "trigger" && mode != "bypage" {
					add(name, field, "隔离字段由服务器身份赋值，不能配置其它取值规则")
				}
				value := text(c["defaultvalue"])
				if value != "" && !strings.EqualFold(value, "$"+key+"$") {
					// Some original trigger fields have the installation default 1.
					// The writer always supersedes it, including for a global identity.
					if value != "1" || mode != "trigger" || !strings.EqualFold(text(base["obtainmanner"]), "trigger") || text(base["defaultvalue"]) != value {
						add(name, field, "隔离字段默认值与服务器身份冲突")
					}
				}
			}
			if !physical.has(name, key) && meta.FavoriteSource(name) == "" && !migrations.LegacyVirtualColumn(name, key, integer(c["id"])) {
				add(name, field, "物理列不存在，请先在表SQL页签生成并执行创建语句")
			}
		} else if strings.Contains(field, ";") {
			if e := validateChain(t, field, tables, columns); e != "" && !(text(base["dbname"]) == field &&
				validateChain(baseline.tables[integer(c["sys_table_id"])], field, baseline.tables, baseline.columns) != "") {
				add(name, field, e)
			}
		} else if display := text(c["displaytype"]); display != "hr" && display != "blank" && display != "button" &&
			display != "obj_hr" && display != "obj_blank" && display != "obj_button" {
			// Old UI placeholders are not executable expressions. Every actual expression
			// requires a compiler; unknown expressions must never silently reach SQL.
			if text(base["dbname"]) != field || text(object(base["xhsky_source"])["key"]) != text(src["key"]) {
				add(name, field, "表达式字段不能编译；请使用已注册的物理字段或关联字段链")
			}
		}
		if ref := integer(c["ref_column_id"]); ref > 0 && columns[ref] == nil && (ref != integer(base["ref_column_id"]) || baseline.columns[ref] != nil) {
			add(name, field, "引用字段不存在")
		}
		if ref := integer(src["reference_table"]); ref > 0 && tables[ref] == nil && (ref != integer(object(base["xhsky_source"])["reference_table"]) ||
			baseline.tables[ref] != nil) {
			add(name, field, "引用表不存在")
		}
		if group := integer(c["sys_limitvalue_group_id"]); group > 0 && groups[group] == nil {
			add(name, field, "选项组不存在")
		}
		if raw := text(c["props"]); raw != "" {
			var p map[string]any
			if json.Unmarshal([]byte(raw), &p) != nil {
				add(name, field, "字段属性 JSON 无效")
			}
		}
		if raw := text(c["regexpression"]); raw != "" {
			if _, e := regexp.Compile(raw); e != nil {
				add(name, field, "正则表达式不能编译："+e.Error())
			}
		}
	}
	for _, r := range s["sys_refbytable"] {
		relation, record = "sys_refbytable", r
		if r["isactive"] != "Y" {
			continue
		}
		parent, child := tables[integer(r["sys_table_id"])], tables[integer(r["sys_refby_table_id"])]
		name := text(parent["name"])
		field := "关联表 " + text(r["id"])
		if parent == nil || child == nil {
			add(name, field, "关联主表或子表不存在")
			continue
		}
		if id := integer(r["sys_refby_column_id"]); id > 0 {
			if c := columns[id]; c == nil || integer(c["sys_table_id"]) != integer(child["id"]) {
				add(name, field, "关联字段不存在或不属于子表")
			}
		}
	}
	for _, v := range s["sys_limitvalue"] {
		relation, record = "sys_limitvalue", v
		if groups[integer(v["sys_limitvalue_group_id"])] == nil {
			add("SYS_LIMITVALUE", text(v["id"]), "选项组不存在")
		}
	}
	hasField := func(table, key string) bool { return declared.has(table, key) && physical.has(table, key) }
	issues = append(issues, directoryBindingIssues(s, "", 0, hasField)...)
	grantIssues, err := changedGrantIssues(ctx, db, s, before, subject, hasField, retiredFields)
	if err != nil {
		return nil, nil, err
	}
	issues = append(issues, grantIssues...)
	issues = append(issues, validateSequenceFormats(s)...)
	issues = append(issues, virtualSourceIssues(s, physical)...)
	issues = append(issues, validateStructure(s, subject, declared, physical)...)
	referenceIssues, err := validateReferenceConfiguration(ctx, db, s, physical)
	if err != nil {
		return nil, nil, err
	}
	issues = append(issues, referenceIssues...)
	issues = append(issues, validateReports(s)...)
	issues = append(issues, fieldDisplayIssues(s, legacy)...)
	sqlIssues, err := validateSQL(ctx, db, s, subject, declared, physical, legacy)
	if err != nil {
		return nil, nil, err
	}
	issues = append(issues, sqlIssues...)
	return issues, firstPublicationIDs, nil
}

func validateSequenceFormats(s Snapshot) []Issue {
	var issues []Issue
	for _, row := range s["sys_sequence"] {
		if _, err := sequenceformat.Render(text(row["vformat"]), 1, time.Time{}); err != nil {
			issues = append(issues, recordIssue("sys_sequence", row, "SYS_SEQUENCE", "vformat", err.Error()))
		}
	}
	return issues
}

func validateChain(root map[string]any, expression string, tables, columns map[int64]map[string]any) string {
	current := integer(root["id"])
	parts := strings.Split(expression, ";")
	if len(parts) > 8 {
		return "关联字段链超过八级"
	}
	for i, part := range parts {
		var found map[string]any
		for _, c := range columns {
			if integer(c["sys_table_id"]) == current && strings.EqualFold(text(c["dbname"]), part) && c["isactive"] == "Y" {
				found = c
				break
			}
		}
		if found == nil {
			return "关联字段链不存在：" + part
		}
		if i == len(parts)-1 {
			return ""
		}
		ref := columns[integer(found["ref_column_id"])]
		current = integer(ref["sys_table_id"])
		if current == 0 {
			current = integer(object(found["xhsky_source"])["reference_table"])
		}
		if tables[current] == nil {
			return "关联字段的目标表不存在：" + part
		}
	}
	return ""
}
