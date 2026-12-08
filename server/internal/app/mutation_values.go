package app

import (
	"github.com/jackc/pgx/v5"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/fieldcalc"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

// prepareMutation is shared by ordinary saves, import validation and batch writes.
func (a *App) prepareMutation(r *http.Request, tx pgx.Tx, m *Model, id int64,
	body map[string]any, parent *Field, pid int64, preserveEmpty bool) (map[string]any, error) {
	update := id != 0
	var e error
	vals := map[string]any{}
	// Legacy FK__AK input and typed AK input converge before common validation.
	body, e = a.referenceInputs(r, m, body)
	if e != nil {
		return nil, e
	}
	for key, value := range body {
		f := m.field(key)
		index := 1
		if update {
			index = 3
		}
		if f == nil || !f.Physical || !bit(f.Mask, index) || (update && !f.Modifiable) || f.Obtain == "trigger" || f.Obtain == "operate" || f.Obtain == "sysdate" {
			if f == nil {
				return nil, fail(403, "字段不可写："+key)
			}
			return nil, fail(422, "字段不可写："+key)
		}
		vals[key] = value
	}
	if parent != nil {
		if v, ok := vals[parent.Key]; ok && number(v) != pid {
			return nil, fail(422, "子表不能更换固定父记录")
		}
		vals[parent.Key] = pid
	}
	if !update {
		for _, f := range m.Fields {
			if _, ok := vals[f.Key]; !ok && f.Default != nil {
				vals[f.Key] = f.Default
			}
		}
	}
	subject, e := security.LoadSubject(r.Context(), tx, current(r).ID)
	if e != nil {
		return nil, e
	}
	registry, e := meta.TransactionRegistry(r.Context(), tx)
	if e != nil {
		return nil, e
	}
	if !registry.HasTable(m.Name) {
		return nil, fail(404, "未发布的逻辑表")
	}
	configOrg := registry.HasColumn(m.Name, "sys_org_id") && meta.IsOrganizationConfiguration(registry.Storage(m.Name))
	for key, identity := range map[string]int64{"sys_client_id": subject.ClientID, "sys_org_id": subject.OrgID} {
		if key == "sys_org_id" && registry.HasColumn(m.Name, key) {
			if m.Name == "sys_users" {
				if _, provided := body[key]; !update && !provided {
					vals[key] = subject.OrgID
				}
				continue
			}
			if configOrg {
				if _, provided := body[key]; !provided {
					delete(vals, key)
				}
				continue
			}
			if !update {
				if err := security.CheckBusinessOrganization(r.Context(), tx, subject.ClientID, subject.OrgID); err != nil {
					return nil, err
				}
			}
		}
		if update {
			if _, supplied := vals[key]; supplied {
				return nil, fail(422, "隔离字段不能修改")
			}
		} else if registry.HasColumn(m.Name, key) {
			vals[key] = nil
			if identity != 0 {
				vals[key] = str(identity)
			}
		}
	}
	if org, provided := vals["sys_org_id"]; m.Name == "sys_users" && provided && (org == nil || str(org) == "" || str(org) == "0") {
		return nil, fail(422, "所属组织为必填项")
	}
	if e = a.resolveMutationReferences(r, tx, m, id, vals); e != nil {
		return nil, e
	}
	if configOrg {
		org, supplied := vals["sys_org_id"]
		if !update || supplied {
			if !supplied {
				org = subject.OrgID
			}
			selected, err := security.ConfigurationOrganization(r.Context(), tx, subject, org)
			if err != nil {
				return nil, err
			}
			if update && selected != 0 && registry.HasColumn(m.Name, "sys_client_id") {
				var same bool
				if err = tx.QueryRow(r.Context(), "select coalesce(sys_client_id::text,'0')=$2 from "+meta.Quote(registry.Storage(m.Name))+" where id=$1",
					id, str(subject.ClientID)).Scan(&same); err != nil {
					return nil, err
				}
				if !same {
					return nil, fail(422, "所属组织必须与配置同租户")
				}
			}
			vals["sys_org_id"] = str(selected)
		}
	}
	if m.Name == "sys_users" {
		if err := validateUserOrganization(r, tx, subject, id, vals); err != nil {
			return nil, err
		}
	}
	for _, f := range m.Fields {
		if !f.Physical || f.Key == "id" {
			continue
		}
		// Boundary columns already have their authoritative value, including NULL
		// for the global identity. Ignore configured obtain rules even on old versions.
		if meta.IsIsolationColumn(f.Key) {
			// ConfigurationOrganization already normalized the optional organization, including global zero.
			if update || configOrg && f.Key == "sys_org_id" {
				continue
			}
			if vals[f.Key] != nil {
				value, err := validateType(f, vals[f.Key])
				if err != nil {
					return nil, err
				}
				vals[f.Key] = value
			} else if f.Required {
				return nil, fail(422, f.Label+"为必填项")
			}
			continue
		}
		if f.Obtain == "operate" {
			if !update || f.Key == "modifierid" || f.obtainOnModify {
				vals[f.Key] = str(current(r).ID)
			}
		}
		if f.Obtain == "sysdate" {
			if !update || f.Key == "modifieddate" || f.obtainOnModify {
				vals[f.Key] = time.Now().UTC().Format(time.RFC3339)
			}
		}
		// ShtNoColumnObtain: a sheetNo field left empty on create takes the next number of its
		// SYS_SEQUENCE (SEQUENCENAME). Field rules make it server-filled (the original also kept
		// a number sent by the page).
		if !update && f.Obtain == "sheetNo" && (vals[f.Key] == nil || vals[f.Key] == "") {
			number, err := a.sheetNumber(r, tx, f)
			if err != nil {
				return nil, err
			}
			vals[f.Key] = number
		}
		value, provided := vals[f.Key]
		empty := value == nil || value == ""
		if f.DisplayType == "check" && (!update || provided) {
			if empty {
				value, vals[f.Key], provided, empty = "N", "N", true, false
			}
			if value != "Y" && value != "N" {
				return nil, fail(422, f.Label+"必须是Y或N")
			}
		}
		requiredEmpty := empty || (f.Type == "text" && strings.TrimSpace(str(value)) == "")
		if f.Required && (!update || provided) && requiredEmpty {
			return nil, fail(422, f.Label+"为必填项")
		}
		if !provided {
			continue
		}
		if empty && !(preserveEmpty && value == "" && f.Type == "text") {
			vals[f.Key] = nil
			continue
		}
		normalized, e := validateType(f, value)
		if e != nil {
			return nil, e
		}
		if f.DisplayType == "image" || f.DisplayType == "file" {
			if err := validateUploadedField(r, tx, subject, normalized, f.DisplayType); err != nil {
				return nil, err
			}
		}
		if f.DisplayType == "richtext" {
			for _, fileURL := range richtextFileURLs(str(normalized)) {
				if err := validateUploadedField(r, tx, subject, fileURL, "image"); err != nil {
					return nil, err
				}
			}
		}
		if m.Name == "sys_table" && f.Key == "show_legends" {
			normalized, e = normalizeLegendSelection(r.Context(), tx, id, str(normalized))
			if e != nil {
				return nil, e
			}
		}
		vals[f.Key] = normalized
		if f.OptionGroup > 0 && multipleOptions(f) {
			vals[f.Key], e = normalizeOptions(r.Context(), tx, f, value)
			if e != nil {
				return nil, e
			}
		} else if f.OptionGroup > 0 {
			var exists bool
			e = tx.QueryRow(r.Context(), validOptionSQL, f.OptionGroup, str(value)).Scan(&exists)
			if e != nil {
				return nil, e
			}
			if !exists {
				return nil, fail(422, f.Label+"不是有效选项")
			}
		}
		if f.Reference > 0 {
			var exists bool
			target := registry.TableName(f.Reference)
			if target != "" {
				if e = a.allow(r, target, "Q"); e != nil {
					return nil, e
				}
				referenceID, _ := strconv.ParseInt(str(value), 10, 64)
				if e = a.authorizeRecord(r, target, "Q", referenceID); e != nil {
					return nil, fail(422, f.Label+"引用不存在或不在允许范围内")
				}
				exists = true
			} else if m.Name == "sys_columnsgrade" && (f.Key == "sys_table_id" || f.Key == "sys_column_id") {
				target := "sys_table"
				if f.Key == "sys_column_id" {
					target = "sys_column"
				}
				referenceID, _ := strconv.ParseInt(str(value), 10, 64)
				if e = a.authorizeRecord(r, target, "Q", referenceID); e != nil {
					return nil, fail(422, f.Label+"引用不存在或不在允许范围内")
				}
				exists = true
			} else if f.Reference == 10085 {
				e = tx.QueryRow(r.Context(), "select exists(select 1 from xhsky_user where id=$1)", str(value)).Scan(&exists)
			} else {
				e = tx.QueryRow(r.Context(), "select exists(select 1 from "+meta.DataRelation(r.Context(), "xhsky_lookup")+" where table_id=$1 and id=$2)",
					f.Reference, str(value)).
					Scan(&exists)
			}
			if e != nil {
				return nil, e
			}
			if !exists {
				return nil, fail(422, f.Label+"引用不存在")
			}
		}
	}
	if m.Name == "sys_column" {
		if v, ok := vals["mask"]; ok && !regexp.MustCompile(`^[01]{10}$`).MatchString(str(v)) {
			return nil, fail(422, "字段MASK须为十位0/1")
		}

	}
	if m.Name == "sys_table" {
		if v, ok := vals["mask"]; ok && !regexp.MustCompile(`^[AMDQSPUGV]+$`).MatchString(str(v)) {
			return nil, fail(422, "表MASK无效")
		}

	}
	if id != 0 && registry.Storage(m.Name) == "sys_org" && vals["issummary"] == "Y" {
		if err := checkOrganizationPromotion(r.Context(), tx, id, false); err != nil {
			return nil, err
		}
	}
	if len(vals) == 0 {
		return nil, fail(422, "没有可保存的字段")
	}
	// Maintenance checks, workflow preflight and G2 import preview must see
	// the same derived values as the authoritative database write trigger.
	if e = fieldcalc.Preview(r.Context(), tx, m.Name, id, vals); e != nil {
		return nil, e
	}
	if e = catalog.ValidateDirectorySave(r.Context(), tx, m.Name, id, vals); e != nil {
		return nil, e
	}
	if e = catalog.ValidateSave(r.Context(), tx, current(r).ID, m.Name, id, vals); e != nil {
		return nil, e
	}
	if e = a.validateListopsMaintenance(r, tx, m, id, vals); e != nil {
		return nil, e
	}
	if e = a.validateBAConfiguration(r, tx, m, id, vals); e != nil {
		return nil, e
	}
	if e = a.validateBCReport(r, tx, m, id, vals); e != nil {
		return nil, e
	}
	return vals, nil
}

func validateUserOrganization(r *http.Request, tx pgx.Tx, subject security.Subject, id int64, vals map[string]any) error {
	org, supplied := vals["sys_org_id"]
	if id != 0 {
		var retained, tenant int64
		if err := tx.QueryRow(r.Context(), "select coalesce(sys_org_id,0),coalesce(sys_client_id,0) from xhsky_user where id=$1", id).Scan(&retained,
			&tenant); err != nil {
			return err
		}
		if tenant != subject.ClientID {
			return fail(422, "所属组织必须与用户同租户")
		}
		if !supplied {
			org = retained
		}
	}
	if number(org) <= 0 {
		return fail(422, "所属组织为必填项")
	}
	// Recheck the picker's assignment boundary while locking the selected row through commit.
	where, args, err := security.CompileScope(userOrganizationScope(subject), "sys_org", "sys_org", subject, 1)
	if err != nil {
		return err
	}
	var locked int64
	err = tx.QueryRow(r.Context(), "select id from sys_org where id=$1 and "+where+" for share", append([]any{number(org)}, args...)...).Scan(&locked)
	if err == pgx.ErrNoRows {
		return fail(422, "所属组织不存在或不在允许范围内")
	}
	return err
}
