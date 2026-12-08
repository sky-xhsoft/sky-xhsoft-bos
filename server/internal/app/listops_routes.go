package app

import (
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"xh-sky/server/internal/listops"
)

func (a *App) listopsEngine(r *http.Request) *listops.Engine {
	engine := &listops.Engine{DB: a.db(r.Context()), Kernel: listopsKernel{a, r}, Actor: current(r).ID, Cache: a.listopsConfig, Jobs: applicationJobs{a}}

	return engine
}
func (a *App) registerListops() {
	a.route("GET /api/a/lists/{table}/capabilities", true, a.listopsCapabilities)
	a.route("POST /api/a/lists/{table}/plans/{kind}", true, a.listopsPrepare)
	a.route("GET /api/a/operations/{operation}", true, a.listopsOperation)
	a.route("POST /api/a/operations/{operation}/execute", true, a.listopsExecute)
	a.route("GET /api/a/operations/{operation}/errors", true, a.listopsErrors)
	a.route("POST /api/a/operations/{operation}/preview-export", true, a.listopsPreviewExport)
	a.route("GET /api/a/lists/{table}/operations", true, a.listopsRecent)
	a.route("POST /api/a/lists/{table}/exports/preview", true, a.listopsExportSample)
	a.route("POST /api/a/lists/{table}/exports", true, a.listopsExport)
	a.route("POST /api/a/lists/{table}/print", true, a.listopsPrint)
	a.route("GET /api/a/lists/{table}/templates", true, a.listopsTemplates)
	a.route("POST /api/a/lists/{table}/templates", true, a.listopsAutoTemplate)
	a.route("GET /api/a/files/{artifact}", true, a.listopsDownload)
	a.route("GET /api/a/exports", true, a.listopsExportDirectory)
	a.route("GET /api/a/lists/{table}/export-presets", true, a.listopsExportPresets)
	a.route("POST /api/a/lists/{table}/export-presets", true, a.listopsSaveExportPreset)
	a.route("DELETE /api/a/lists/{table}/export-presets/{preset}", true, a.listopsDeleteExportPreset)
	a.route("POST /api/a/exports/delete", true, a.listopsDeleteExports)
	a.route("GET /api/a/lists/{table}/import-template", true, a.listopsImportTemplate)
	a.route("POST /api/a/lists/{table}/imports", true, a.listopsImport)
	a.route("POST /api/a/configs/{table}/{id}/clear", true, a.listopsClearConfig)
	a.route("GET /api/a/portal", true, a.listopsPortals)
	a.route("GET /api/a/portal/{id}", true, a.listopsPortal)
	for _, method := range []string{"GET", "PUT", "DELETE"} {
		a.route(method+" /api/a/portal/{id}/layout", true, a.portalLayout)
	}
}
func (a *App) listopsCapabilities(w http.ResponseWriter, r *http.Request) error {
	engine := a.listopsEngine(r)
	table := r.PathValue("table")
	schema, err := engine.Kernel.Describe(r.Context(), table, "Q")
	if err != nil {
		return err
	}
	for i, field := range schema.Fields {
		if field.Export {
			schema.Fields[i].ChildExportBlocked = field.ExportBlockReason(true)
		}
	}
	_, addErr := engine.Kernel.Describe(r.Context(), table, "A")
	_, modifyErr := engine.Kernel.Describe(r.Context(), table, "M")
	_, exportErr := engine.Kernel.Describe(r.Context(), table, "X")
	write(w,
		200,
		map[string]any{"schema": schema,
			"create": addErr == nil,
			"modify": modifyErr == nil,
			"export": exportErr == nil,
			"formats": []string{"csv",
				"xlsx",
				"txt"}})
	return nil
}
func (a *App) listopsPrepare(w http.ResponseWriter, r *http.Request) error {
	var body listops.PrepareRequest
	if err := decode(w, r, &body); err != nil {
		return err
	}
	plan, err := a.listopsEngine(r).Prepare(r.Context(), r.PathValue("table"), r.PathValue("kind"), body)
	if err != nil {
		return err
	}
	write(w, 200, plan)
	return nil
}
func (a *App) listopsOperation(w http.ResponseWriter, r *http.Request) error {
	engine := a.listopsEngine(r)
	plan, err := engine.ReadPlan(r.Context(), r.PathValue("operation"))
	if err != nil {
		return err
	}
	status, err := engine.Status(r.Context(), plan.ID)
	if err != nil {
		return err
	}
	write(w, 200, map[string]any{"plan": plan, "outcome": plan.VisibleOutcome(status)})
	return nil
}
func (a *App) listopsExecute(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		listops.ExecuteRequest
		Background *bool `json:"background"`
	}
	if err := decode(w, r, &body); err != nil {
		return err
	}
	body.AutoBackground = body.Background == nil
	if body.Background != nil {
		body.ExecuteRequest.Background = *body.Background
	}
	out, err := a.listopsEngine(r).Execute(r.Context(), r.PathValue("operation"), body.ExecuteRequest)
	if err != nil {
		return err
	}
	write(w, 200, out)
	return nil
}
func (a *App) listopsErrors(w http.ResponseWriter, r *http.Request) error {
	engine := a.listopsEngine(r)
	plan, err := engine.ReadPlan(r.Context(), r.PathValue("operation"))
	if err != nil {
		return err
	}
	status, err := engine.Status(r.Context(), plan.ID)
	if err != nil {
		return err
	}
	content, err := listops.CSV(listops.ErrorReport(plan, status.Rows), ',')
	if err != nil {
		return err
	}
	artifact, err := engine.Publish(r.Context(), plan.Table, []string{}, "import-errors.csv", "text/csv; charset=utf-8", content, false)
	if err != nil {
		return err
	}
	write(w, 200, artifact)
	return nil
}
func (a *App) listopsPreviewExport(w http.ResponseWriter, r *http.Request) error {
	var body listops.PreviewExportRequest
	if err := decode(w, r, &body); err != nil {
		return err
	}
	artifact, err := a.listopsEngine(r).PreviewExport(r.Context(), r.PathValue("operation"), body)
	if err != nil {
		return err
	}
	write(w, 200, artifact)
	return nil
}
func (a *App) listopsRecent(w http.ResponseWriter, r *http.Request) error {
	operations, err := a.listopsEngine(r).Recent(r.Context(), r.PathValue("table"), r.URL.Query().Get("kind"))
	if err != nil {
		return err
	}
	write(w, 200, map[string]any{"operations": operations})
	return nil
}
func (a *App) listopsExport(w http.ResponseWriter, r *http.Request) error {
	var body listops.ExportRequest
	if err := decode(w, r, &body); err != nil {
		return err
	}
	artifact, err := a.listopsEngine(r).Export(r.Context(), r.PathValue("table"), body)
	if err != nil {
		return err
	}
	write(w, 200, artifact)
	return nil
}
func (a *App) listopsExportSample(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Query listops.Query `json:"query"`
	}
	if err := decode(w, r, &body); err != nil {
		return err
	}
	sample, err := a.listopsEngine(r).ExportSample(r.Context(), r.PathValue("table"), body.Query)
	if err != nil {
		return err
	}
	write(w, 200, sample)
	return nil
}

func (a *App) listopsExportPresets(w http.ResponseWriter, r *http.Request) error {
	presets, err := a.listopsEngine(r).ExportPresets(r.Context(), r.PathValue("table"))
	if err != nil {
		return err
	}
	write(w, 200, map[string]any{"presets": presets})
	return nil
}
func (a *App) listopsSaveExportPreset(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		listops.ExportPreset
		Parent *listops.Parent `json:"parent,omitempty"`
	}
	if err := decode(w, r, &body); err != nil {
		return err
	}
	preset, err := a.listopsEngine(r).SaveExportPreset(r.Context(), r.PathValue("table"), body.ExportPreset, body.Parent)
	if err != nil {
		return err
	}
	write(w, 200, preset)
	return nil
}
func (a *App) listopsDeleteExportPreset(w http.ResponseWriter, r *http.Request) error {
	if err := a.listopsEngine(r).DeleteExportPreset(r.Context(), r.PathValue("table"), r.PathValue("preset")); err != nil {
		return err
	}
	write(w, 200, map[string]any{"ok": true})
	return nil
}
func (a *App) listopsExportDirectory(w http.ResponseWriter, r *http.Request) error {
	dir, err := a.listopsEngine(r).ExportDirectory(r.Context())
	if err != nil {
		return err
	}
	write(w, 200, dir)
	return nil
}
func (a *App) listopsDeleteExports(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		IDs []string `json:"ids"`
	}
	if err := decode(w, r, &body); err != nil {
		return err
	}
	if err := a.listopsEngine(r).DeleteExports(r.Context(), body.IDs); err != nil {
		return err
	}
	write(w, 200, map[string]any{"ok": true})
	return nil
}
func (a *App) listopsDownload(w http.ResponseWriter, r *http.Request) error {
	artifact, content, err := a.listopsEngine(r).Download(r.Context(), r.PathValue("artifact"))
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", artifact.ContentType)
	disposition := "attachment"
	if r.URL.Query().Get("inline") == "1" && strings.HasPrefix(artifact.ContentType, "text/html") {
		disposition = "inline"
	}
	w.Header().Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": artifact.Filename}))
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	w.WriteHeader(200)
	_, err = w.Write(content)
	return err
}
func (a *App) listopsImportTemplate(w http.ResponseWriter, r *http.Request) error {
	mode := r.URL.Query().Get("mode")
	if mode == "" {
		mode = "create"
	}
	action := "A"
	if mode != "create" {
		action = "M"
	}
	engine := a.listopsEngine(r)
	schema, err := engine.Kernel.Describe(r.Context(), r.PathValue("table"), action)
	if err != nil {
		return err
	}
	headers, required, err := listops.ImportTemplate(schema, mode)
	if err != nil {
		return err
	}
	// As the original system: an Excel 97-2003 file named and sheeted after the table.
	name := strings.ToUpper(schema.Table)
	if mode != "create" {
		name += "-update"
	}
	format := r.URL.Query().Get("format")
	contentType := "application/vnd.ms-excel"
	var content []byte
	if format == "xlsx" {
		format = "xlsx"
		content, err = listops.XLSX([][]string{headers})
		contentType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	} else {
		format = "xls"
		content = listops.XLSTemplate(strings.ToUpper(schema.Table), headers, required)
	}
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name + "." + format}))
	_, err = w.Write(content)
	return err
}
func (a *App) listopsImport(w http.ResponseWriter, r *http.Request) error {
	r.Body = http.MaxBytesReader(w, r.Body, listops.MaxUploadBytes+1<<20)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		return fail(413, "上传内容无效或超过20MB")
	}
	defer r.MultipartForm.RemoveAll()
	file, header, err := r.FormFile("file")
	if err != nil {
		return fail(422, "请选择导入文件")
	}
	defer file.Close()
	content, err := io.ReadAll(io.LimitReader(file, listops.MaxUploadBytes+1))
	if err != nil {
		return err
	}
	separator, err := listops.Separator(r.FormValue("separator"))
	if err != nil {
		return err
	}
	sheet, err := listops.ParseFile(header.Filename, content, separator)
	if err != nil {
		return err
	}
	var options listops.ImportOptions
	if err = json.Unmarshal([]byte(r.FormValue("options")), &options); err != nil {
		return fail(400, "导入参数无效")
	}
	if options.Mode == "inspect" {
		if _, err := a.listopsEngine(r).Kernel.Describe(r.Context(), r.PathValue("table"), "Q"); err != nil {
			return err
		}
		if len(sheet.Rows) == 0 {
			return fail(422, "文件没有表头")
		}
		write(w, 200, map[string]any{"headers": sheet.Rows[0], "sheet": sheet.Name})
		return nil
	}
	plan, err := a.listopsEngine(r).PrepareImport(r.Context(), r.PathValue("table"), sheet, options)
	if err != nil {
		return err
	}
	write(w, 200, map[string]any{"plan": plan, "sheet": sheet.Name, "headers": sheet.Rows[0]})
	return nil
}
func (a *App) listopsTemplates(w http.ResponseWriter, r *http.Request) error {

	m, err := a.load(r, "Q")
	if err != nil {
		return err
	}
	if err = a.allow(r, m.Name, "X"); err != nil {
		return err
	}
	g, err := a.gridTemplates(r, m)
	if err != nil {
		return err
	}
	rows, err := g.List(r.Context(), str(m.ID))
	if err != nil {
		return err
	}
	var preferred string
	_ = a.db(r.Context()).QueryRow(r.Context(),
		"select template_id::text from a_print_preference where user_id=$1 and table_name=$2",
		current(r).ID,
		m.Name).Scan(&preferred)
	_, generate := g.bindings.choice("generate", "grid", 0, 0)
	write(w, 200, map[string]any{"rows": rows, "preferred": preferred, "can_generate": generate})
	return nil
}
func (a *App) listopsAutoTemplate(w http.ResponseWriter, r *http.Request) error {
	m, err := a.load(r, "Q")
	if err != nil {
		return err
	}
	if err = a.allow(r, m.Name, "X"); err != nil {
		return err
	}
	engine := a.listopsEngine(r)
	tx, err := a.db(r.Context()).Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context())
	g, err := a.gridTemplates(r, m)
	if err != nil {
		return err
	}
	config, ok := g.bindings.choice("generate", "grid", 0, 0)
	if !ok {
		return fail(403, "表单已停用列表模板生成")
	}
	values := map[string]any{"auto_update": "Y", "orientation": "portrait", "layout_title": m.Label}
	if config.Style != 0 {
		style, err := g.KernelTemplates.Get(r.Context(), str(config.Style))
		if err != nil {
			return err
		}
		for _, key := range []string{"orientation", "layout_title"} {
			if v := style.Values[key]; v != nil {
				values[key] = v
			}
		}
		if config.Columns == "template" {
			values["auto_update"] = "N"
			if str(style.Values["columns"]) == "" {
				return fail(422, "样式模板未提供可读的打印列")
			}
			values["columns"] = style.Values["columns"]
		}
	}
	mutation := listops.Mutation{Values: values}
	if config.Template != 0 {
		output, err := g.KernelTemplates.Get(r.Context(), str(config.Template))
		if err != nil {
			return err
		}
		mutation.ID = output.ID
		if err = a.authorizeRecord(r, "re_print_template", "M", config.Template); err != nil {
			return err
		}
		// Published projection rows have their own xmin. Compare the actual
		// definitions before locking the draft version passed to the writer.
		err = tx.QueryRow(r.Context(), `select d.xmin::text from public.re_print_template d join xhsky_meta_runtime.re_print_template p on p.id=d.id
        where d.id=$1 and d.sys_table_id=$2 and d.reporttype='L' and d.isactive='Y' and to_jsonb(d)=to_jsonb(p) for update of d`, config.Template, m.ID).Scan(&mutation.Version)
		if err == pgx.ErrNoRows {
			return fail(409, "输出模板已有草稿变更，请先发布或恢复")
		}
		if err != nil {
			return err
		}
	} else {
		values["sys_table_id"] = m.ID
		values["reporttype"] = "L"
		values["allow_fg"] = "Y"
		values["ismaster"] = "N"
		values["name"] = "auto-" + m.Name + "-" + listops.NewID()[:8]
	}
	id, err := engine.Kernel.Write(r.Context(), tx, "re_print_template", mutation)
	if err != nil {
		return err
	}
	if err = tx.Commit(r.Context()); err != nil {
		return err
	}
	w.Header().Set("X-XHSKY-Metadata-Draft", "true")
	write(w, 201, map[string]string{"id": id})
	return nil
}
func (a *App) listopsPrint(w http.ResponseWriter, r *http.Request) error {
	var body listops.PrintRequest
	if err := decode(w, r, &body); err != nil {
		return err
	}
	m, err := a.load(r, "Q")
	if err != nil {
		return err
	}
	engine := a.listopsEngine(r)
	engine.Templates, err = a.gridTemplates(r, m)
	if err != nil {
		return err
	}
	artifact, err := engine.Print(r.Context(), r.PathValue("table"), body)
	if err != nil {
		return err
	}
	if body.Remember {
		if _, err = a.db(r.Context()).Exec(r.Context(), `insert into a_print_preference(user_id,table_name,template_id) values($1,$2,$3)
 on conflict(user_id,table_name) do update set template_id=excluded.template_id`, current(r).ID, r.PathValue("table"), body.TemplateID); err != nil {
			return err
		}
	}
	write(w, 200, artifact)
	return nil
}
func (a *App) listopsClearConfig(w http.ResponseWriter, r *http.Request) error {
	revision, err := a.listopsEngine(r).ClearConfig(r.Context(), r.PathValue("table"), r.PathValue("id"))
	if err != nil {
		return err
	}
	write(w, 200, map[string]any{"revision": revision})
	return nil
}
func (a *App) listopsPortals(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	db := a.db(ctx)
	rows, err := db.Query(ctx, `select p.id,coalesce(p.title,''),coalesce(p.dataconf_id,0),coalesce(p.listuiconf_id,0),
 coalesce(p.objuiconf_id,0),coalesce(t.id,0),coalesce(lower(t.name),'')
 from xhsky_meta_runtime.sys_portal p
 left join xhsky_meta_runtime.sys_listdataconf d on d.id=p.dataconf_id
 left join xhsky_meta_runtime.sys_table t on t.id=d.sys_table_id and t.isactive='Y'
 where p.isactive='Y' order by p.id`)
	if err != nil {
		return err
	}
	type portalChoice struct {
		ID    int64  `json:"id"`
		Title string `json:"title"`
	}
	type candidate struct {
		choice    portalChoice
		placement managedPlacement
	}
	candidates, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (candidate, error) {
		var c candidate
		p := &c.placement
		err := row.Scan(&p.portal, &c.choice.Title, &p.dataConfig, &p.listConfig, &p.objectConfig, &p.sourceID, &p.portalSource)
		c.choice.ID = p.portal
		return c, err
	})
	if err != nil {
		return err
	}
	choices := []portalChoice{}
	for _, c := range candidates {
		if err := a.managedPortalAccess(r, c.placement); err != nil {
			if managedDenied(err) {
				continue
			}
			return err
		}
		d, err := a.decision(r, "sys_portal", "Q", &c.choice.ID)
		if err != nil {
			return err
		}
		if !d.Allowed || !d.Fields["title"].Allowed || !bit(d.Fields["title"].Mask, 4) {
			c.choice.Title = ""
		}
		choices = append(choices, c.choice)
		if len(choices) == 100 {
			break
		}
	}
	write(w, 200, map[string]any{"rows": choices})
	return nil
}

func (a *App) listopsPortal(w http.ResponseWriter, r *http.Request) error {
	id, err := rowID(r.PathValue("id"))
	if err != nil {
		return err
	}
	var active bool
	if err := a.db(r.Context()).QueryRow(r.Context(), "select exists(select from xhsky_meta_runtime.sys_portal where id=$1 and isactive='Y')", id).Scan(&active); err != nil {
		return err
	}
	if !active {
		return fail(404, "门户尚未发布或已停用")
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	portal, err := a.listopsEngine(r).Portal(r.Context(), r.PathValue("id"), listops.PortalRequest{Page: page, Search: r.URL.Query().Get("search")})
	if err != nil {
		return err
	}
	write(w, 200, portal)
	return nil
}
