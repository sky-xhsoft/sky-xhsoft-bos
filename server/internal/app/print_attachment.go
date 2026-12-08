package app

import (
	"mime"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/jrxml"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
)

type printSource struct{ table, field, files, key, route string }

type printFileMetadata struct {
	Filename   string    `json:"filename"`
	SizeBytes  int       `json:"size_bytes"`
	ModifiedAt time.Time `json:"modified_at"`
}

func printReportSource() printSource {
	return printSource{"re_report", "fileurl", "bc_report_file", "report_id", "reports"}
}
func printCrossSource() printSource {
	return printSource{reportTemplate, "attr2", "bc_ba_template_file", "cxtab_id", "templates"}
}
func (a *App) printFilePermission(r *http.Request, id int64, action string) error {
	return a.printSourcePermission(r, printReportSource(), id, action)
}
func (a *App) printSourcePermission(r *http.Request, source printSource, id int64, action string) error {
	request := r.Clone(r.Context())
	request.SetPathValue("table", source.table)
	m, err := a.load(request, action)
	if err != nil {
		return err
	}
	f := m.field(source.field)
	if f == nil || !bit(f.Mask, 6) {
		return fail(403, "无定义文件字段权限")
	}
	if action == "M" {
		raw, err := a.model(r.Context(), source.table)
		if err != nil {
			return err
		}
		field := raw.field(source.field)
		// FILEURL is server-owned for ordinary CRUD; its edit MASK governs attachment replacement.
		if field == nil || !field.Modifiable || !bit(field.Mask, 3) {
			return fail(403, "定义文件不允许修改")
		}
	}
	if err = a.authorizeRecord(request, source.table, action, id); err != nil {
		return err
	}
	subject, err := security.LoadSubject(r.Context(), a.db(r.Context()), current(r).ID)
	if err != nil {
		return err
	}
	kind := "'O'"
	if source.table == reportTemplate {
		kind = "reporttype"
	}
	var tenant *int64
	var reportType string
	if err = a.db(r.Context()).QueryRow(r.Context(), "select sys_client_id,"+kind+" from "+meta.DataRelation(r.Context(), source.table)+" where id=$1", id).
		Scan(&tenant, &reportType); err != nil {
		return err
	}
	if tenant == nil || *tenant != subject.ClientID {
		return fail(403, "模板不属于当前租户")
	}
	if source.table == reportTemplate && reportType != "P" && reportType != "L" {
		return fail(422, "只有列表打印和单对象打印模板可以使用 JRXML 附件")
	}
	return nil
}
func (a *App) printReadFile(r *http.Request, id int64) (string, []byte, error) {
	return a.printReadSource(r, printReportSource(), id)
}
func (a *App) printReadSource(r *http.Request, source printSource, id int64) (string, []byte, error) {
	if err := a.printSourcePermission(r, source, id, "Q"); err != nil {
		return "", nil, err
	}
	var filename string
	var content []byte
	err := a.db(r.Context()).QueryRow(r.Context(), "select filename,content from "+meta.DataRelation(r.Context(), source.files)+" where "+source.key+"=$1", id).
		Scan(&filename, &content)
	if err == pgx.ErrNoRows {
		return "", nil, fail(422, "模板尚未上传 JRXML 定义文件；FILEURL 文本不代表附件已存在")
	}
	return filename, content, err
}

func (a *App) printReadFileMetadata(r *http.Request, source printSource, id int64) (*printFileMetadata, error) {
	if err := a.printSourcePermission(r, source, id, "Q"); err != nil {
		return nil, err
	}
	var file printFileMetadata
	err := a.db(r.Context()).QueryRow(r.Context(), "select filename,octet_length(content),modified_at from "+
		meta.DataRelation(r.Context(), source.files)+" where "+source.key+"=$1", id).
		Scan(&file.Filename, &file.SizeBytes, &file.ModifiedAt)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	return &file, err
}

func (a *App) printFile(w http.ResponseWriter, r *http.Request) error {
	source := printReportSource()
	id, err := rowID(r.PathValue("id"))
	if err != nil {
		return err
	}
	switch {
	case strings.HasPrefix(r.URL.Path, "/api/bc/templates/"):
		source = printCrossSource()
	case strings.HasPrefix(r.URL.Path, "/api/bc/cxtabs/"):
		source = printCrossSource()
		target, err := a.printLegacyTemplate(r, id)
		if err != nil {
			return err
		}
		if target == 0 {
			return fail(404, "未找到迁移后的打印模板")
		}
		id = target
	}
	if r.Method == "GET" {
		view := r.URL.Query().Get("view")
		w.Header().Set("Cache-Control", "no-store")
		if view == "metadata" {
			file, err := a.printReadFileMetadata(r, source, id)
			if err != nil {
				return err
			}
			write(w, 200, map[string]*printFileMetadata{"file": file})
			return nil
		}
		filename, content, err := a.printReadSource(r, source, id)
		if err != nil {
			return err
		}
		if view == "preview" {
			write(w, 200, map[string]string{"content": string(content)})
			return nil
		}
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
		w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
		_, err = w.Write(content)
		return err
	}
	if err = a.printSourcePermission(r, source, id, "M"); err != nil {
		return err
	}
	var body struct {
		Filename string `json:"filename"`
		Content  string `json:"content"`
	}
	if err = decode(w, r, &body); err != nil {
		return err
	}
	if len(body.Filename) > 180 || path.Base(body.Filename) != body.Filename || strings.ContainsAny(body.Filename, "\\\r\n") ||
		!strings.HasSuffix(strings.ToLower(body.Filename), ".jrxml") {
		return fail(422, "文件名必须是不含路径的 .jrxml 名称")
	}
	data := []byte(body.Content)
	var report *jrxml.Report
	if source.table == "re_report" {
		var master string
		if err = a.db(r.Context()).QueryRow(r.Context(), "select ismaster from re_report where id=$1", id).Scan(&master); err != nil {
			return err
		}
		if master == "Y" {
			data, err = jrxml.ExpandMaster(data, jrxml.MasterContext{
				Name: "master", Description: "表", Company: "租户", Fields: []jrxml.MasterField{{Name: "name", Label: "名称"}},
			})
			if err != nil {
				return fail(422, err.Error())
			}
		}
	}
	report, err = jrxml.Parse(data)
	if err != nil {
		return fail(422, err.Error())
	}
	url, err := a.printSaveFile(r, source, id, body.Filename, []byte(body.Content), false)
	if err != nil {
		return err
	}
	write(w, 200, map[string]any{"fileurl": url, "filename": body.Filename, "warnings": report.Warnings})
	return nil
}
func (a *App) printSaveFile(r *http.Request, source printSource, id int64, filename string, data []byte, generated bool) (string, error) {
	db := a.db(r.Context())
	extra, values, update := "", "", ""
	args := []any{id, filename, data}
	if source.table == "re_report" {
		extra = ",generated"
		values = ",$4"
		update = ",generated=excluded.generated"
		args = append(args, generated)
	}
	_, err := db.Exec(r.Context(), "insert into "+source.files+"("+source.key+",filename,content"+extra+") values($1,$2,$3"+values+") on conflict("+source.key+")"+
		" do update set filename=excluded.filename,content=excluded.content,modified_at=now()"+update,
		args...)
	if err != nil {
		return "", err
	}
	url := "/api/bc/" + source.route + "/" + str(id) + "/file"
	_, err = db.Exec(r.Context(), "update "+source.table+" set "+source.field+"=$2,modifierid=$3,modifieddate=now() where id=$1", id, url, current(r).ID)
	return url, err
}
