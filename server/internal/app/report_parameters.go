package app

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/report"
	"xh-sky/server/internal/security"
)

func (a *App) reportReadParameters(r *http.Request, id int64) ([]report.Parameter, error) {
	m, err := a.reportModel(r, "re_cxtab_jpara", "Q")
	if err != nil {
		return nil, err
	}
	for _, key := range []string{"name", "description", "paratype", "defaultvalue", "sys_column_id", "selectiontype", "nullable"} {
		if f := m.field(key); f == nil || f.Expr == "" {
			return nil, fail(403, "参数定义字段不可访问")
		}
	}
	if err = a.reportCheckDefinitionRows(r, id, "re_cxtab_jpara", "Q"); err != nil {
		return nil, err
	}
	var data []byte
	if err = a.db(r.Context()).QueryRow(r.Context(),
		"select coalesce(jsonb_agg(to_jsonb(p) order by orderno nulls last,id),'[]') from "+reportConfigRelation(r, "re_cxtab_jpara")+" p wh"+
			"ere re_cxtab_id=$1 and isactive='Y'", id).Scan(&data); err != nil {
		return nil, err
	}
	out := []report.Parameter{}
	err = json.Unmarshal(data, &out)
	return out, err
}

func (a *App) reportParameterFilters(v report.DefinitionView, input report.RunInput) ([]report.Filter, error) {
	out := []report.Filter{}
	known := map[string]bool{}
	for _, p := range v.Parameters {
		known[p.Name] = true
		values, provided := input.Parameters[p.Name]
		if !provided && p.Default != "" {
			values = []string{p.Default}
		}
		if len(values) == 0 || len(values) == 1 && values[0] == "" {
			if p.Nullable != "Y" {
				return nil, fail(422, "请填写参数："+p.Description)
			}
			continue
		}
		if p.Selection != "M" && len(values) != 1 {
			return nil, fail(422, "参数只允许单值："+p.Description)
		}
		key := ""
		for _, f := range v.Fields {
			if f.ID == p.ColumnID && f.ID != 0 {
				key = f.Key
			}
		}
		if key == "" {
			return nil, fail(422, "未迁移：参数未映射到可访问的事实字段："+p.Name)
		}
		op := "eq"
		if len(values) > 1 {
			op = "in"
		}
		out = append(out, report.Filter{Field: strings.ToUpper(v.SourceTable + "." + key), Op: op, Values: values})
	}
	for key := range input.Parameters {
		if !known[key] {
			return nil, fail(422, "未知参数："+key)
		}
	}
	return out, nil
}

func (a *App) reportRecognize(r *http.Request, tx pgx.Tx, id int64, input reportActionInput) (any, error) {
	parameters, err := report.RecognizeParameters(input.XML)
	if err != nil {
		return nil, fail(422, err.Error())
	}
	old, err := a.reportReadParameters(r, id)
	if err != nil {
		return nil, err
	}
	existing := map[string]report.Parameter{}
	for _, p := range old {
		existing[strings.ToUpper(p.Name)] = p
	}
	added, kept, conflicts := []report.Parameter{}, []report.Parameter{}, []string{}
	for _, p := range parameters {
		if !reportParameterName.MatchString(p.Name) {
			return nil, fail(422, "参数名无效")
		}
		if prev, ok := existing[strings.ToUpper(p.Name)]; ok {
			kept = append(kept, prev)
			if prev.Type != p.Type {
				conflicts = append(conflicts, p.Name)
			}
		} else {
			added = append(added, p)
		}
	}
	if input.Apply {
		if len(conflicts) > 0 {
			return nil, fail(422, "参数类型冲突，请先处理："+strings.Join(conflicts, ","))
		}
		if err = a.allow(r, "re_cxtab_jpara", "A"); err != nil {
			return nil, err
		}
		for _, p := range added {
			var child int64
			err = tx.QueryRow(r.Context(), `insert into re_cxtab_jpara(re_cxtab_id,sys_client_id,sys_org_id,name,description,paratype,nullable,selectiontype,
 ownerid,modifierid,creationdate,modifieddate) select id,sys_client_id,sys_org_id,$2,$2,$3,'Y','S',$4,$4,now(),now()
 from re_v_cxtab where id=$1 returning id`, id, p.Name, p.Type, current(r).ID).Scan(&child)
			if err != nil {
				return nil, err
			}
			if err = a.authorizeRecord(r, "re_cxtab_jpara", "A", child); err != nil {
				return nil, err
			}
		}
	}
	return map[string]any{"added": added, "kept": kept, "conflicts": conflicts, "applied": input.Apply,
		"notice": "只识别声明，保留已有参数；新参数须映射事实字段。JRXML表达式、默认值表达式和版式不执行。"}, nil
}

func (a *App) reportAssign(r *http.Request, tx pgx.Tx, id, target int64) (any, error) {
	m, err := a.reportModel(r, reportTemplate, "M")
	if err != nil {
		return nil, err
	}
	if f := m.field("ownerid_assign"); f == nil || !f.Modifiable || !bit(f.Mask, 3) {
		return nil, fail(403, "无权指派创建人")
	}
	var owner int64
	if err = a.db(r.Context()).QueryRow(r.Context(), "select coalesce(ownerid,0) from re_v_cxtab where id=$1", id).Scan(&owner); err != nil {
		return nil, err
	}
	if target <= 0 || target == owner {
		return nil, fail(422, "指派人不可为空或输入指派人不可以为原创建人！")
	}
	if err := a.authorizeRecord(r, "sys_users", "Q", target); err != nil {
		return nil, err
	}
	subject, err := security.LoadSubject(r.Context(), tx, target)
	if err != nil {
		return nil, fail(422, "目标用户未启用登录")
	}
	actor, err := security.LoadSubject(r.Context(), tx, current(r).ID)
	if err != nil {
		return nil, err
	}
	if actor.ClientID != subject.ClientID || actor.OrgID != subject.OrgID {
		return nil, fail(403, "只能指派到同公司、同组织的用户")
	}
	// The selected template alone is affected; other users' private derivatives
	// must be explicitly selected and authorized instead of silently reassigned.
	if _,
		err = tx.Exec(r.Context(),
		"update re_v_cxtab set ownerid=$2,ownerid_assign=$2,modifierid=$3,modifieddate=now() where id=$1",
		id,
		target,
		current(r).ID); err != nil {
		return nil, err
	}
	return map[string]any{"id": id, "owner_id": target, "notice": "修改指派人成功！仅影响当前模板。"}, nil
}
