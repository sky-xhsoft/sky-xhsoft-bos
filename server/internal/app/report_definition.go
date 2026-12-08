package app

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/report"
)

func (a *App) registerBAReports() {
	a.route("GET /api/e/config/templates/{id}/definition", true, a.reportGetDefinition)
	a.registerBARuntime()
	a.route("PUT /api/e/config/templates/{id}/definition", true, a.reportSaveDefinition)
}
func (a *App) reportModel(r *http.Request, table, action string) (*Model, error) {
	copy := r.Clone(r.Context())
	copy.SetPathValue("table", table)
	return a.load(copy, action)
}
func (a *App) reportDefinitionAccess(r *http.Request, id int64, action string) error {
	if _, err := a.reportModel(r, reportTemplate, action); err != nil {
		return err
	}
	if err := a.authorizeRecord(r, reportTemplate, action, id); err != nil {
		return err
	}
	keys := map[string][]string{
		reportTemplate:       {"name", "sys_table_id", "filter", "pre_procedure", "attr1", "attr2", "isactive", "reporttype", "maxrows"},
		"re_cxtab_dimension": {"re_cxtab_id", "columnlink", "description", "position_", "orderno", "hidehtml", "measure_order", "isactive"},
		"re_cxtab_fact": {"re_cxtab_id",
			"sys_column_id",
			"description",
			"function_",
			"valuename",
			"userfact",
			"valueformat",
			"sgrade",
			"orderno",
			"isactive"},
	}
	for table, fields := range keys {
		m, err := a.reportModel(r, table, "Q")
		if err != nil {
			return err
		}
		for _, key := range fields {
			f := m.field(key)
			if f == nil || f.Expr == "" {
				return fail(403, "定义字段不可访问："+key)
			}
		}
		if action == "M" && table != reportTemplate {
			for _, op := range []string{"A", "M", "D"} {
				if err := a.allow(r, table, op); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// reportConfigRelation keeps the designer on draft rows; execution explicitly pins published rows.
func reportConfigRelation(r *http.Request, table string) string {
	if published, _ := r.Context().Value(reportPublishedKey{}).(bool); published {
		return meta.RuntimeRelation(table)
	}
	return "public." + meta.Quote(table)
}

type reportPublishedKey struct{}

func (a *App) reportReadDefinition(r *http.Request, id int64) (report.DefinitionView, error) {
	return a.reportReadDefinitionWithIDs(r, id, false)
}

func (a *App) reportReadDefinitionWithIDs(r *http.Request, id int64, withIDs bool) (report.DefinitionView, error) {
	out := report.DefinitionView{RuntimeStatus: "ready", Warnings: []string{}}
	if err := a.reportDefinitionAccess(r, id, "Q"); err != nil {
		return out, err
	}
	var tableID int64
	var filter, pre, attr1, attr2 string
	var options []byte
	err := a.db(r.Context()).QueryRow(r.Context(), `select name,sys_table_id,ba_revision,coalesce(filter,''),
  coalesce(pre_procedure,''),coalesce(attr1,''),coalesce(attr2,''),ba_options from `+reportConfigRelation(r, "re_v_cxtab")+` where id=$1`, id).
		Scan(&out.Name, &tableID, &out.Revision, &filter, &pre, &attr1, &attr2, &options)
	if err != nil {
		return out, err
	}
	if err = json.Unmarshal(options, &out.Definition); err != nil {
		return out, err
	}
	out.SourceTable = meta.TableName(tableID)
	out.CanModify = a.authorizeRecord(r, reportTemplate, "M", id) == nil
	out.CanExport = a.authorizeRecord(r, reportTemplate, "X", id) == nil && a.allow(r, out.SourceTable, "X") == nil
	source, err := a.reportModel(r, out.SourceTable, "Q")
	if err != nil {
		return out, err
	}
	out.Fields = []report.DefinitionField{}
	for _, f := range source.Fields {
		if f.Physical && f.Expr != "" && (bit(f.Mask, 2) || bit(f.Mask, 4) || bit(f.Mask, 6)) && meta.Check(source.Name, f.Key) == nil {
			out.Fields = append(out.Fields, report.DefinitionField{ID: f.ID, Key: f.Key, Label: f.Label, Type: f.Type})
		}
	}
	for _, table := range []string{"re_cxtab_dimension", "re_cxtab_fact"} {
		if err = a.reportCheckDefinitionRows(r, id, table, "Q"); err != nil {
			return out, err
		}
	}
	var raw []byte
	err = a.db(r.Context()).QueryRow(r.Context(), `select coalesce(jsonb_agg(
  case when $2 then to_jsonb(d) else to_jsonb(d)-'id' end order by orderno nulls last,id),'[]')
  from `+reportConfigRelation(r, "re_cxtab_dimension")+` d where re_cxtab_id=$1`, id, withIDs).Scan(&raw)
	if err != nil {
		return out, err
	}
	if err = json.Unmarshal(raw, &out.Dimensions); err != nil {
		return out, err
	}
	err = a.db(r.Context()).QueryRow(r.Context(), `select coalesce(jsonb_agg(
  case when $2 then to_jsonb(f) else to_jsonb(f)-'id' end order by orderno nulls last,id),'[]')
  from `+reportConfigRelation(r, "re_cxtab_fact")+` f where re_cxtab_id=$1`, id, withIDs).Scan(&raw)
	if err != nil {
		return out, err
	}
	if err = json.Unmarshal(raw, &out.Facts); err != nil {
		return out, err
	}
	if err = a.reportResolveDimensions(r, source, out.Definition, &out.Fields); err != nil {
		return out, err
	}
	availableIDs := map[int64]bool{}
	for _, field := range out.Fields {
		availableIDs[field.ID] = true
	}
	for _, fact := range out.Facts {
		if fact.ColumnID != 0 && !availableIDs[fact.ColumnID] {
			return out, fail(403, "模板度量包含未发布或当前无权访问的事实字段")
		}
	}
	out.Parameters, err = a.reportReadParameters(r, id)
	if err != nil {
		return out, err
	}
	for _, p := range out.Parameters {
		if p.ColumnID == 0 || !availableIDs[p.ColumnID] {
			out.Warnings = append(out.Warnings, "未迁移：参数未映射到可访问的事实字段："+p.Name)
		}
	}
	if filter != "" {
		out.Warnings = append(out.Warnings, "未迁移：模板过滤条件尚未转换为受控过滤定义。")
	}
	out.UsesPreprocess = pre != ""
	if out.UsesPreprocess {
		out.Warnings = append(out.Warnings, "未迁移：预计算程序只保存名称，不执行。")
	}
	if attr1 != "" || attr2 != "" {
		out.Warnings = append(out.Warnings, "未迁移：Excel/Jasper版式路径只保存为配置，不读取服务器文件。")
	}
	for _, f := range out.Facts {
		if f.UserFact != "" && !strings.HasPrefix(f.UserFact, "=") {
			out.Warnings = append(out.Warnings, "未迁移：自定义计算列不执行SQL或脚本。")
			break
		}
	}
	if len(out.Warnings) > 0 {
		out.RuntimeStatus = "unmigrated"
	} else if len(out.Facts) == 0 {
		out.RuntimeStatus = "empty"
	}
	return out, nil
}
func (a *App) reportCheckDefinitionRows(r *http.Request, id int64, table, action string) error {
	rows, err := a.db(r.Context()).Query(r.Context(), "select id from "+reportConfigRelation(r, table)+" where re_cxtab_id=$1", id)
	if err != nil {
		return err
	}
	ids := []int64{}
	for rows.Next() {
		var child int64
		if err = rows.Scan(&child); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, child)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, child := range ids {
		if err = a.authorizeRecord(r, table, action, child); err != nil {
			return err
		}
	}
	return nil
}
func (a *App) reportGetDefinition(w http.ResponseWriter, r *http.Request) error {
	if r.URL.Query().Get("published") == "1" {
		r = r.WithContext(context.WithValue(r.Context(), reportPublishedKey{}, true))
	}
	id, err := rowID(r.PathValue("id"))
	if err != nil {
		return err
	}
	// A consistent definition/revision snapshot; a writer cannot replace children halfway through this read.
	tx, err := a.db(r.Context()).Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context())
	r = r.WithContext(context.WithValue(r.Context(), transactionKey{}, tx))
	if err = a.reportDefinitionAccess(r, id, "Q"); err != nil {
		return err
	}
	var locked int64
	if err = tx.QueryRow(r.Context(), "select id from "+reportConfigRelation(r, "re_v_cxtab")+" where id=$1 for share", id).Scan(&locked); err != nil {
		return err
	}
	out, err := a.reportReadDefinition(r, id)
	if err != nil {
		return err
	}
	if err = tx.Commit(r.Context()); err != nil {
		return err
	}
	write(w, 200, out)
	return nil
}
func (a *App) reportSaveDefinition(w http.ResponseWriter, r *http.Request) error {
	id, err := rowID(r.PathValue("id"))
	if err != nil {
		return err
	}
	var input report.Definition
	if err = decode(w, r, &input); err != nil {
		return err
	}
	tx, err := a.db(r.Context()).Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context())
	r = r.WithContext(context.WithValue(r.Context(), transactionKey{}, tx))
	if err = a.reportDefinitionAccess(r, id, "M"); err != nil {
		return err
	}
	var revision int64
	if err = tx.QueryRow(r.Context(), "select ba_revision from re_v_cxtab where id=$1 for update", id).Scan(&revision); err != nil {
		return err
	}
	if input.Revision <= 0 || input.Revision != revision {
		return fail(409, "报表配置已修改，请重新加载后保存")
	}
	existing, err := a.reportReadDefinition(r, id)
	if err != nil {
		return err
	}
	source, err := a.reportModel(r, existing.SourceTable, "Q")
	if err != nil {
		return err
	}
	if err = a.reportResolveDimensions(r, source, input, &existing.Fields); err != nil {
		return err
	}
	if _, err = a.reportCompileFilters(r, source, input.Filters, &source.Args); err != nil {
		return err
	}
	if err = report.ValidateDefinition(input, existing.SourceTable, existing.Fields); err != nil {
		return fail(422, err.Error())
	}
	for _, table := range []string{"re_cxtab_dimension", "re_cxtab_fact"} {
		if err = a.reportCheckDefinitionRows(r, id, table, "D"); err != nil {
			return err
		}
		if _, err = tx.Exec(r.Context(), "delete from "+meta.Quote(table)+" where re_cxtab_id=$1", id); err != nil {
			return err
		}
	}
	for _, d := range input.Dimensions {
		var child int64
		err = tx.QueryRow(r.Context(), `insert into re_cxtab_dimension
   (re_cxtab_id,sys_client_id,sys_org_id,columnlink,description,position_,orderno,hidehtml,measure_order,isactive,ba_bucket,
    ownerid,modifierid,creationdate,modifieddate)
   select id,sys_client_id,sys_org_id,$2,$3,$4,nullif($5,0),$6,nullif($7,''),$8,$10,$9,$9,now(),now()
   from re_v_cxtab where id=$1 returning id`, id, strings.ToUpper(d.ColumnLink), d.Description, d.Position, d.Order,
			d.HideHTML, d.MeasureOrder, d.Active, current(r).ID, d.Bucket).Scan(&child)
		if err != nil {
			return err
		}
		if err = a.authorizeRecord(r, "re_cxtab_dimension", "A", child); err != nil {
			return err
		}
	}
	for _, f := range input.Facts {
		var child int64
		err = tx.QueryRow(r.Context(), `insert into re_cxtab_fact
   (re_cxtab_id,sys_client_id,sys_org_id,sys_column_id,description,function_,valuename,valueformat,sgrade,orderno,isactive,userfact,
    ownerid,modifierid,creationdate,modifieddate)
   select id,sys_client_id,sys_org_id,nullif($2,0),$3,$4,$5,nullif($6,''),$7,nullif($8,0),$9,nullif($11,''),$10,$10,now(),now()
   from re_v_cxtab where id=$1 returning id`, id, f.ColumnID, f.Description, f.Function, f.ValueName, f.Format, f.Grade, f.Order,
			f.Active, current(r).ID, f.UserFact).Scan(&child)
		if err != nil {
			return err
		}
		if err = a.authorizeRecord(r, "re_cxtab_fact", "A", child); err != nil {
			return err
		}
	}
	options, err := json.Marshal(map[string]any{"filters": input.Filters, "row_totals": input.RowTotals, "column_totals": input.ColumnTotals})
	if err != nil {
		return err
	}
	if _, err = tx.Exec(r.Context(), "update re_v_cxtab set ba_options=$2 where id=$1", id, options); err != nil {
		return err
	}
	// Bump even when both old/new definitions are empty, so stale saves are never accepted.
	if _, err = tx.Exec(r.Context(), "update re_v_cxtab set modifierid=$2,modifieddate=now() where id=$1", id, current(r).ID); err != nil {
		return err
	}
	model, err := a.reportModel(r, reportTemplate, "M")
	if err != nil {
		return err
	}
	if err = a.recordObjectLog(r, tx, model, id, "M"); err != nil {
		return err
	}
	if err = tx.QueryRow(r.Context(), "select ba_revision from re_v_cxtab where id=$1", id).Scan(&revision); err != nil {
		return err
	}
	if err = tx.Commit(r.Context()); err != nil {
		return err
	}
	write(w, 200, map[string]any{"id": id, "revision": revision})
	return nil
}

// The generic writer must take the same parent-first lock as the definition editor.
func (a *App) reportLockConfiguration(r *http.Request, tx pgx.Tx, m *Model, id int64) error {
	table := m.Name
	if m.formRole == "report.category" {
		_, err := tx.Exec(r.Context(), "select pg_advisory_xact_lock(170000,1)")
		return err
	}
	if m.formRole == "report.child" && id != 0 {
		return a.reportAuthorizeParent(r, tx, table, id)
	}
	return nil
}
