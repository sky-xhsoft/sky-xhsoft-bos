package app

import (
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"xh-sky/server/internal/jrxml"
	"xh-sky/server/internal/listops"
	"xh-sky/server/internal/security"
)

type printTemplateChoice struct {
	Reference         string `json:"reference"`
	Name              string `json:"name"`
	Type              string `json:"type"`
	FileURL           string `json:"fileurl"`
	AllowFG           bool   `json:"allow_fg"`
	ConfiguredDefault bool   `json:"is_default,omitempty"`
	binding           printBinding
	order             int64
}

func (a *App) registerPrint() {
	a.route("GET /api/bc/print/{table}/templates", true, a.printTemplates)
	a.route("POST /api/bc/print/{table}/preview", true, a.printPreview)
	a.route("PUT /api/bc/print/{table}/preference", true, a.printPreference)
	a.route("DELETE /api/bc/print/{table}/preference", true, a.printPreference)
	a.route("GET /api/bc/print/{table}/parameters", true, a.printParameters)
	a.route("POST /api/bc/reports/{id}/sync", true, a.printSync)
	a.route("GET /api/bc/cxtabs/{id}/file", true, a.printFile)
	a.route("PUT /api/bc/cxtabs/{id}/file", true, a.printFile)
	a.route("GET /api/bc/templates/{id}/file", true, a.printFile)
	a.route("PUT /api/bc/templates/{id}/file", true, a.printFile)
	a.route("GET /api/bc/reports/{id}/file", true, a.printFile)
	a.route("PUT /api/bc/reports/{id}/file", true, a.printFile)
}
func (a *App) printChoices(r *http.Request) (*Model, []printTemplateChoice, string, error) {
	m, err := a.load(r, "Q")
	if err != nil {
		return nil, nil, "", err
	}
	choices, err := a.printCandidates(r, m, false)
	if err != nil {
		return nil, nil, "", err
	}
	var preferred string
	err = a.db(r.Context()).QueryRow(r.Context(), `select coalesce((select value from ad_user_pref
 where sys_user_id=$1 and module=$2 and name='template'),'')`,
		current(r).ID, m.Name+".print").Scan(&preferred)
	if err == nil {
		preferred, err = a.printResolveReference(r, preferred)
	}
	return m, choices, preferred, err
}

func (a *App) printCandidates(r *http.Request, m *Model, listOnly bool) ([]printTemplateChoice, error) {
	subject, err := security.LoadSubject(r.Context(), a.db(r.Context()), current(r).ID)
	if err != nil {
		return nil, err
	}
	bindings, err := a.publishedPrintBindings(r, m.ID)
	if err != nil {
		return nil, err
	}
	conditions := map[string]any{"sys_table_id": m.ID, "isactive": "Y"}
	if listOnly {
		conditions["reporttype"] = "L"
	}
	choices := []printTemplateChoice{}
	for _, source := range []printSource{printCrossSource(), printReportSource()} {
		if err := a.allow(r, source.table, "Q"); err != nil {
			var denied *apiError
			if errors.As(err, &denied) && denied.status == 403 {
				continue
			}
			return nil, err
		}
		if listOnly {
			sourceModel, err := a.reportModel(r, source.table, "Q")
			if err != nil {
				return nil, err
			}
			if field := sourceModel.field(source.field); field == nil || !bit(field.Mask, 6) {
				continue
			}
		}
		records, err := (listopsKernel{app: a, request: r}).Query(r.Context(), source.table,
			listops.Query{Scope: "result", PublishedConfig: true, Scene: 6, ClientID: &subject.ClientID, Exact: conditions})
		if err != nil {
			return nil, err
		}
		for _, record := range records {
			v := record.Values
			kind := str(v["reporttype"])
			if str(v["name"]) == "" || str(v["sys_table_id"]) != str(m.ID) {
				continue
			}
			prefix := "t"
			if source.table == reportTemplate {
				if kind != "P" && kind != "L" {
					continue
				}
				prefix = "ba"
				if kind == "P" {
					kind = "O"
				}
			} else if (kind != "O" && kind != "L") || str(v["ismaster"]) == "Y" {
				continue
			}
			family, use := "report", "object"
			if prefix == "ba" {
				family = "cross"
			}
			if kind == "L" {
				use = "list"
			}
			binding, ok := bindings.choice(use, family, number(record.ID), 0)
			if !ok {
				continue
			}
			order, _ := strconv.ParseInt(str(v["orderno"]), 10, 64)
			choices = append(choices, printTemplateChoice{Reference: prefix + record.ID,
				Name: str(v["name"]), Type: kind, FileURL: str(v[source.field]), AllowFG: str(v["allow_fg"]) == "Y",
				ConfiguredDefault: binding.Default, binding: binding, order: order})
		}
	}
	sort.SliceStable(choices, func(i, j int) bool {
		x, y := choices[i], choices[j]
		if x.binding.Default != y.binding.Default {
			return x.binding.Default
		}
		xConfigured, yConfigured := x.binding.ID != 0 && !x.binding.Inherited, y.binding.ID != 0 && !y.binding.Inherited
		if xConfigured != yConfigured {
			return xConfigured
		}
		if xConfigured && x.binding.Priority != y.binding.Priority {
			return x.binding.Priority < y.binding.Priority
		}
		cx, cy := strings.HasPrefix(x.Reference, "ba"), strings.HasPrefix(y.Reference, "ba")
		if cx != cy {
			return cx
		}
		if cx && x.order != y.order {
			return x.order < y.order
		}
		if !cx && x.Name != y.Name {
			return x.Name > y.Name
		}
		xi, _ := strconv.ParseInt(strings.TrimLeft(x.Reference, "bat"), 10, 64)
		yi, _ := strconv.ParseInt(strings.TrimLeft(y.Reference, "bat"), 10, 64)
		return xi < yi
	})
	return choices, nil
}
func printDefault(choices []printTemplateChoice, preferred, kind string) string {
	if preferred != "" {
		found := false
		for _, c := range choices {
			if c.Reference == preferred {
				found = true
				if c.Type == kind {
					return preferred
				}
				break
			}
		}
		if !found && kind == "O" {
			return preferred
		}
	}
	for _, c := range choices {
		if c.Type == kind {
			return c.Reference
		}
	}
	return ""
}
func printSelect(choices []printTemplateChoice, reference string) (printTemplateChoice, error) {
	for _, c := range choices {
		if c.Reference == reference {
			return c, nil
		}
	}
	return printTemplateChoice{}, fail(422, "未设置打印模板，或所选/偏好模板已停用、跨表或无权限；请选择当前可用模板")
}
func (a *App) printTemplates(w http.ResponseWriter, r *http.Request) error {
	m, choices, preferred, err := a.printChoices(r)
	if err != nil {
		return err
	}
	kind, notice := "O", "优先使用个人偏好，其次使用表单的默认模板和顺序。"
	if r.URL.Query().Get("mode") == "L" {
		if err = a.allow(r, m.Name, "X"); err != nil {
			return err
		}
		kind, notice = "L", "列表打印使用已应用的查询和排序，最多 100 条。"
		filtered := make([]printTemplateChoice, 0, len(choices))
		for _, choice := range choices {
			if choice.Type == kind {
				filtered = append(filtered, choice)
			}
		}
		choices = filtered
	}
	write(w, 200, map[string]any{"templates": choices, "preferred": preferred,
		"default": printDefault(choices, preferred, kind), "notice": notice})
	return nil
}
func (a *App) printPreference(w http.ResponseWriter, r *http.Request) error {
	m, choices, _, err := a.printChoices(r)
	if err != nil {
		return err
	}
	if r.Method == "DELETE" {
		_, err = a.db(r.Context()).Exec(r.Context(), "delete from ad_user_pref where sys_user_id=$1 and module=$2 and name in ('template','format')",
			current(r).ID, m.Name+".print")
	} else {
		var body struct {
			Template string `json:"template"`
			Format   string `json:"format"`
		}
		if err = decode(w, r, &body); err != nil {
			return err
		}
		if body.Template, err = a.printResolveReference(r, body.Template); err != nil {
			return err
		}
		if _, err = printSelect(choices, body.Template); err != nil {
			return err
		}
		if body.Format != "htm" {
			return fail(422, "仅支持 htm；可由浏览器打印或另存 PDF")
		}
		_, err = a.db(r.Context()).Exec(r.Context(), `insert into ad_user_pref(sys_user_id,module,name,value)
 values($1,$2,'template',$3),($1,$2,'format','htm') on conflict(sys_user_id,module,name)
 do update set value=excluded.value,version=ad_user_pref.version+1`, current(r).ID, m.Name+".print", body.Template)
	}
	if err != nil {
		return err
	}
	write(w, 200, map[string]bool{"saved": true})
	return nil
}
func (a *App) printPreview(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		IDs        []string       `json:"ids"`
		Mode       string         `json:"mode"`
		Template   string         `json:"template"`
		Format     string         `json:"format"`
		Parameters map[string]any `json:"parameters"`
		Direct     bool           `json:"direct"`
		Query      *struct {
			Filter    map[string]any `json:"filter"`
			Sort      string         `json:"sort"`
			Direction string         `json:"direction"`
		} `json:"query"`
	}
	if err := decode(w, r, &body); err != nil {
		return err
	}
	resultScope := body.Query != nil
	if resultScope && (body.Mode != "L" || len(body.IDs) != 0) {
		return fail(422, "当前查询仅用于列表打印，且不能同时指定记录")
	}
	if (body.Mode != "O" && body.Mode != "L") || !resultScope && len(body.IDs) == 0 || len(body.IDs) > jrxml.MaxRows || (body.Mode == "O" && len(body.IDs) != 1) {
		return fail(422, "请选择1–100条已保存的记录；对象打印只接受当前一条记录")
	}
	m, choices, preferred, err := a.printChoices(r)
	if err != nil {
		return err
	}
	if body.Format == "" {
		err = a.db(r.Context()).QueryRow(r.Context(), `select coalesce((select value from ad_user_pref
 where sys_user_id=$1 and module=$2 and name='format'),'htm')`, current(r).ID, m.Name+".print").Scan(&body.Format)
		if err != nil {
			return err
		}
	}
	if body.Format != "htm" {
		return fail(422, "当前打印格式尚不支持；请选择 htm，可由浏览器打印或另存 PDF")
	}
	if body.Template == "" {
		kind := "O"
		if resultScope {
			kind = "L"
		}
		body.Template = printDefault(choices, preferred, kind)
		if body.Mode == "L" && !resultScope && preferred != "" {
			body.Template = preferred
		}
	} else if body.Template, err = a.printResolveReference(r, body.Template); err != nil {
		return err
	}
	choice, err := printSelect(choices, body.Template)
	if err != nil {
		return err
	}
	if body.Mode == "O" && choice.Type != "O" {
		return fail(422, "对象打印请选择单对象模板")
	}
	if resultScope && choice.Type != "L" {
		return fail(422, "打印当前查询请选择列表打印模板")
	}
	scene, operation := 9, "Q"
	if body.Mode == "L" {
		scene, operation = 7, "X"
		if err = a.allow(r, m.Name, operation); err != nil {
			return err
		}
	}
	if body.Direct && !choice.AllowFG {
		return fail(403, "该模板未启用 ALLOW_FG，不能直接预览")
	}
	report, err := a.printLoadBoundTemplate(r, choice.Reference, choice.binding.Style)
	if err != nil {
		return err
	}
	if err = report.ValidateParameters(body.Parameters); err != nil {
		return fail(422, err.Error())
	}
	report.LoadSubreport = a.printSubreports(r, m.Name, body.Mode == "L", []string{choice.Reference})
	// The kernel applies Q plus X row scopes in SQL and requires every selected ID to resolve.
	// Keep the object-specific authorization and avoid a separate policy query per list row.
	if body.Mode == "O" {
		id, err := rowID(body.IDs[0])
		if err != nil {
			return err
		}
		if err = a.authorizeRecord(r, m.Name, "Q", id); err != nil {
			return err
		}
	}
	query := listops.Query{Scope: "selected", IDs: body.IDs, Scene: scene, Operation: operation, Limit: jrxml.MaxRows}
	if resultScope {
		query.Scope = "result"
		query.Filter, query.Sort, query.Direction = body.Query.Filter, body.Query.Sort, body.Query.Direction
	}
	records, err := (listopsKernel{app: a, request: r}).Query(r.Context(), m.Name, query)
	if err != nil {
		return err
	}
	if len(records) == 0 {
		return fail(422, "当前查询没有可打印的记录")
	}
	subject, err := security.LoadSubject(r.Context(), a.db(r.Context()), current(r).ID)
	if err != nil {
		return err
	}
	params := map[string]any{"user": current(r).Username, "userid": str(current(r).ID), "sys_client_id": str(subject.ClientID)}
	if len(body.Parameters) > 50 {
		return fail(422, "参数超过50项")
	}
	for k, v := range body.Parameters {
		if k == "objectid" || k == "user" || k == "userid" || k == "sys_client_id" {
			return fail(422, "不能覆盖系统参数："+k)
		}
		switch v.(type) {
		case nil, string, float64, bool:
		default:
			return fail(422, "模板参数仅接受标量值")
		}
		if len(fmt.Sprint(v)) > 4096 {
			return fail(422, "参数值过长")
		}
		params[k] = v
	}
	rows := []map[string]any{}
	for _, record := range records {
		rows = append(rows, record.Values)
	}
	var rendered string
	if choice.Type == "O" {
		rendered, err = report.RenderObjects(rows, params)
	} else {
		rendered, err = report.Render(rows, params)
	}
	if err != nil {
		return fail(422, err.Error())
	}
	// PROPS printcnt_column: each printed record counts one print (PrintJasper).
	printed := make([]int64, 0, len(records))
	for _, record := range records {
		if id, e := strconv.ParseInt(record.ID, 10, 64); e == nil {
			printed = append(printed, id)
		}
	}
	if err = a.countPrints(r, m, printed); err != nil {
		return err
	}
	write(w, 200, map[string]any{"html": rendered, "template": choice.Reference, "rows": len(rows), "warnings": report.Warnings})
	return nil
}
