package app

import (
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/jrxml"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

type printReportConfig struct {
	tableID, masterID                           int64
	table, name, kind, master, auto, foreground string
}

func (a *App) printConfig(r *http.Request, id int64) (printReportConfig, error) {
	c := printReportConfig{}
	if err := a.printFilePermission(r, id, "Q"); err != nil {
		return c, err
	}
	err := a.db(r.Context()).QueryRow(r.Context(), `select coalesce(t.id,0),coalesce(lower(t.name),''),r.name,r.reporttype,
 r.ismaster,coalesce(r.master_template_id,0),r.auto_update,r.allow_fg from `+meta.DataRelation(r.Context(), "re_report")+` r
 left join xhsky_meta_runtime.sys_table t on t.id=r.sys_table_id
 where r.id=$1 and r.isactive='Y'`, id).Scan(&c.tableID, &c.table, &c.name, &c.kind, &c.master, &c.masterID, &c.auto, &c.foreground)
	if err == pgx.ErrNoRows {
		return c, fail(422, "模板已停用或不存在")
	}
	return c, err
}
func (a *App) printGenerate(r *http.Request, id int64, c printReportConfig) ([]byte, error) {
	if c.master == "Y" || c.masterID == 0 || c.table == "" {
		return nil, fail(422, "请选择有所属表及主模板的派生模板")
	}
	master, err := a.printConfig(r, c.masterID)
	if err != nil {
		return nil, err
	}
	if master.master != "Y" || master.tableID != 0 || master.kind != c.kind {
		return nil, fail(422, "主模板必须是同类型、无所属表的启用主模板")
	}
	_, raw, err := a.printReadFile(r, c.masterID)
	if err != nil {
		return nil, err
	}
	request := r.Clone(r.Context())
	request.SetPathValue("table", c.table)
	model, err := a.load(request, "Q")
	if err != nil {
		return nil, err
	}
	scene := 9
	if c.kind == "L" {
		scene = 7
	}
	if c.kind == "S" {
		scene = 8
	}
	fields := []jrxml.MasterField{}
	// A presentational field can have a print mask without a queryable expression.
	for _, f := range model.Fields {
		if f.Expr != "" && bit(f.Mask, scene) && (listopsKernel{app: a, request: request}).visibleField(request, model, f) {
			fields = append(fields, jrxml.MasterField{Name: f.Key, Label: f.Label})
		}
	}
	subject, err := security.LoadSubject(r.Context(), a.db(r.Context()), current(r).ID)
	if err != nil {
		return nil, err
	}
	return jrxml.ExpandMaster(raw, jrxml.MasterContext{Name: c.name, Description: model.Label, Company: str(subject.ClientID), Type: c.kind, Fields: fields})
}
func (a *App) printReportData(r *http.Request, id, style int64) ([]byte, error) {
	c, err := a.printConfig(r, id)
	if err != nil {
		return nil, err
	}
	if c.master == "Y" {
		return nil, fail(422, "主模板不能直接打印，请创建有所属表的派生模板")
	}
	var raw []byte
	override := style != 0 && style != c.masterID
	if style != 0 {
		c.masterID = style
	}
	var generated bool
	var fileTime time.Time
	err = a.db(r.Context()).QueryRow(r.Context(), "select content,modified_at,generated from xhsky_meta_runtime.bc_report_file where report_id=$1", id).Scan(&raw, &fileTime, &generated)
	missing := err == pgx.ErrNoRows
	if err != nil && !missing {
		return nil, err
	}
	if c.masterID > 0 && (missing || c.auto == "Y") {
		// Recheck the master's row and tenant permission even when its timestamp is inspected.
		if _, err = a.printConfig(r, c.masterID); err != nil {
			return nil, err
		}
		var changed bool
		err = a.db(r.Context()).QueryRow(r.Context(), `select coalesce((select modified_at>$3 from xhsky_meta_runtime.bc_report_file where report_id=$1),false)
   or coalesce((select modifieddate>$3 from xhsky_meta_runtime.sys_table where id=$2),false)`, c.masterID, c.tableID, fileTime).Scan(&changed)
		if err != nil {
			return nil, err
		}
		if missing || changed || (override && generated) {
			return a.printGenerate(r, id, c)
		}
	}
	if missing {
		return nil, fail(422, "模板尚未上传 JRXML 定义文件")
	}
	return raw, nil
}
func (a *App) printLoadBoundTemplate(r *http.Request, reference string, style int64) (*jrxml.Report, error) {
	source := printReportSource()
	rawID := strings.TrimPrefix(reference, "t")
	if strings.HasPrefix(reference, "ba") {
		source = printCrossSource()
		rawID = strings.TrimPrefix(reference, "ba")
	}
	id, err := rowID(rawID)
	if err != nil {
		return nil, err
	}
	var raw []byte
	if source.table == "re_report" {
		raw, err = a.printReportData(r, id, style)
	} else {
		_, raw, err = a.printReadSource(r, source, id)
	}
	if err != nil {
		return nil, err
	}
	report, err := jrxml.Parse(raw)
	if err != nil {
		return nil, fail(422, err.Error())
	}
	return report, nil
}

func (a *App) printLegacyTemplate(r *http.Request, id int64) (int64, error) {
	var target int64
	err := a.db(r.Context()).QueryRow(r.Context(),
		"select coalesce((select template_id from xhsky_legacy.bc_template_migration where legacy_id=$1),0)", id).Scan(&target)
	return target, err
}

func (a *App) printResolveReference(r *http.Request, reference string) (string, error) {
	if !strings.HasPrefix(reference, "cx") {
		return reference, nil
	}
	id, err := rowID(strings.TrimPrefix(reference, "cx"))
	if err != nil {
		return reference, nil
	}
	target, err := a.printLegacyTemplate(r, id)
	if target != 0 {
		return "ba" + str(target), err
	}
	return reference, err
}
func (a *App) printSync(w http.ResponseWriter, r *http.Request) error {
	id, err := rowID(r.PathValue("id"))
	if err != nil {
		return err
	}
	if err = a.printFilePermission(r, id, "M"); err != nil {
		return err
	}
	c, err := a.printConfig(r, id)
	if err != nil {
		return err
	}
	if c.kind == "O" || c.kind == "L" {
		bindings, err := a.publishedPrintBindings(r, c.tableID)
		if err != nil {
			return err
		}
		use := "object"
		if c.kind == "L" {
			use = "list"
		}
		if b, ok := bindings.choice(use, "report", id, 0); ok && b.Style != 0 {
			c.masterID = b.Style
		}
	}
	data, err := a.printGenerate(r, id, c)
	if err != nil {
		return fail(422, err.Error())
	}
	url, err := a.printSaveFile(r, printReportSource(), id, "generated.jrxml", data, true)
	if err != nil {
		return err
	}
	write(w, 200, map[string]any{"fileurl": url, "warnings": []string{"已按当前授权打印字段生成快照；主模板内SQL和自动关联SQL未执行。"}})
	return nil
}
func (a *App) printParameters(w http.ResponseWriter, r *http.Request) error {
	_, choices, preferred, err := a.printChoices(r)
	if err != nil {
		return err
	}
	ref := r.URL.Query().Get("template")
	if ref == "" {
		ref = printDefault(choices, preferred, "O")
	} else if ref, err = a.printResolveReference(r, ref); err != nil {
		return err
	}
	choice, err := printSelect(choices, ref)
	if err != nil {
		return err
	}
	report, err := a.printLoadBoundTemplate(r, ref, choice.binding.Style)
	if err != nil {
		return err
	}
	write(w, 200, map[string]any{"parameters": report.Parameters()})
	return nil
}
