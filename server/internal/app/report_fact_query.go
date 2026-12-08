package app

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"xh-sky/server/internal/report"
)

func (a *App) registerBAQueries() {
	a.route("GET /api/e/queries/{id}/definition", true, a.reportFactQuery)
	a.route("PUT /api/e/queries/{id}/definition", true, a.reportFactQuery)
	a.route("POST /api/e/queries/{id}/run", true, a.reportFactQuery)
	a.route("POST /api/e/queries/{id}/export", true, a.reportFactQuery)
}

func (a *App) reportFactQuery(w http.ResponseWriter, r *http.Request) error {
	id, err := rowID(r.PathValue("id"))
	if err != nil {
		return err
	}
	if r.Method == "POST" || r.Method == "GET" && r.URL.Query().Get("published") == "1" {
		r = r.WithContext(context.WithValue(r.Context(), reportPublishedKey{}, true))
	}
	action := "Q"
	if r.Method == "PUT" {
		action = "M"
	}
	m, err := a.reportModel(r, "re_query", action)
	if err != nil {
		return err
	}
	if err = a.authorizeRecord(r, "re_query", action, id); err != nil {
		return err
	}
	for _, key := range []string{"name", "re_cxtab_id", "query", "queryparam", "isactive"} {
		if f := m.field(key); f == nil || f.Expr == "" {
			return fail(403, "多维查询配置字段不可访问")
		}
	}
	if strings.HasSuffix(r.URL.Path, "/export") {
		if err = a.authorizeRecord(r, "re_query", "X", id); err != nil {
			return err
		}
	}
	tx, err := a.db(r.Context()).Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context())
	r = r.WithContext(context.WithValue(r.Context(), transactionKey{}, tx))
	lock := "for share"
	if action == "M" {
		lock = "for update"
	}
	var template, revision int64
	var name, rawQuery, params, active string
	var data []byte
	err = tx.QueryRow(r.Context(), `select coalesce(re_cxtab_id,0),ba_revision,name,coalesce(query,''),coalesce(queryparam,''),isactive,ba_definition
 from `+reportConfigRelation(r, "re_query")+` where id=$1 `+lock, id).Scan(&template, &revision, &name, &rawQuery, &params, &active, &data)
	if err != nil {
		return err
	}
	if template == 0 {
		return fail(422, "未迁移：请先关联受控报表模板；原立方体/MDX不执行")
	}
	if err = a.reportDefinitionAccess(r, template, "Q"); err != nil {
		return err
	}
	var locked int64
	if err = tx.QueryRow(r.Context(), "select id from "+reportConfigRelation(r, "re_v_cxtab")+" where id=$1 for share", template).Scan(&locked); err != nil {
		return err
	}
	v, err := a.reportReadDefinition(r, template)
	if err != nil {
		return err
	}
	templateRevision := v.Revision
	if len(data) > 0 {
		if err = json.Unmarshal(data, &v.Definition); err != nil {
			return err
		}
	}
	v.Revision, v.Name = revision+templateRevision, name
	v.CanModify = a.authorizeRecord(r, "re_query", "M", id) == nil
	v.CanExport = v.CanExport && a.authorizeRecord(r, "re_query", "X", id) == nil
	source, err := a.reportModel(r, v.SourceTable, "Q")
	if err != nil {
		return err
	}
	if err = a.reportResolveDimensions(r, source, v.Definition, &v.Fields); err != nil {
		return err
	}
	if rawQuery != "" || params != "" {
		v.RuntimeStatus = "unmigrated"
		v.Warnings = append(v.Warnings, "未迁移：原MDX/查询参数文本不执行；请归档后清空并保存结构化定义。")
	}
	if err = report.ValidateDefinition(v.Definition, v.SourceTable, v.Fields); err != nil {
		return fail(422, err.Error())
	}
	if r.Method == "GET" {
		write(w, 200, v)
		return nil
	}
	if r.Method == "POST" {
		if active != "Y" {
			return fail(422, "多维查询不可用")
		}
		var input report.RunInput
		if err = decode(w, r, &input); err != nil {
			return err
		}
		return a.reportExecute(w, r, template, v, input)
	}
	var input report.Definition
	if err = decode(w, r, &input); err != nil {
		return err
	}
	if input.Revision != revision+templateRevision || revision <= 0 {
		return fail(409, "多维查询已修改，请重新加载")
	}
	if err = a.reportResolveDimensions(r, source, input, &v.Fields); err != nil {
		return err
	}
	if err = report.ValidateDefinition(input, v.SourceTable, v.Fields); err != nil {
		return fail(422, err.Error())
	}
	args := []any{}
	if _, err = a.reportCompileFilters(r, source, input.Filters, &args); err != nil {
		return err
	}
	data, err = json.Marshal(input)
	if err != nil {
		return err
	}
	if err = tx.QueryRow(r.Context(), "update re_query set ba_definition=$2,modifierid=$3,modifieddate=now() where id=$1 returning ba_revision",
		id, data, current(r).ID).Scan(&revision); err != nil {
		return err
	}
	if err = a.recordObjectLog(r, tx, m, id, "M"); err != nil {
		return err
	}
	if err = tx.Commit(r.Context()); err != nil {
		return err
	}
	write(w, 200, map[string]any{"id": id, "revision": revision + templateRevision})
	return nil
}
