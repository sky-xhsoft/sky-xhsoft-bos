package listops

import (
	"bytes"
	"context"
	"fmt"
	"html/template"
	"strings"
	"time"
)

type Artifact struct {
	ID          string `json:"id"`
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	Size        int    `json:"size"`
	Rows        int    `json:"rows"`
}
type ExportRequest struct {
	Query     Query    `json:"query"`
	Format    string   `json:"format"`
	Columns   []string `json:"columns"`
	Filename  string   `json:"filename"`
	Separator string   `json:"separator"`
}

// ExportFile is one file of the user's export directory (原系统“导出目录”).
type ExportFile struct {
	ID          string    `json:"id"`
	Filename    string    `json:"filename"`
	Description string    `json:"description"`
	Size        int       `json:"size"`
	CreatedAt   time.Time `json:"created_at"`
}
type ExportDirectory struct {
	Files []ExportFile `json:"files"`
	Quota int          `json:"quota"`
	Used  int          `json:"used"`
}

func Separator(raw string) (rune, error) {
	if raw == "" {
		return ',', nil
	}
	if raw == "tab" || raw == "\\t" {
		return '\t', nil
	}
	r := []rune(raw)
	if len(r) != 1 || r[0] == '"' || r[0] == '\n' || r[0] == '\r' || r[0] == 0 {
		return 0, Reject(422, "分隔符须为一个有效字符")
	}
	return r[0], nil
}
func (e *Engine) Publish(ctx context.Context, table string, columns []string, name, kind string,
	content []byte, requireExport bool, source ...Query) (Artifact, error) {
	sourceQuery := Query{}
	if len(source) > 0 {
		sourceQuery = source[0]
	}
	return e.publishArtifact(ctx, table, columns, name, kind, content, requireExport, artifactSource{Query: sourceQuery})
}

type artifactSource struct {
	Query
	Preview         *previewChecks `json:"preview_checks,omitempty"`
	RowsCaptured    bool           `json:"rows_captured,omitempty"`
	ReferenceDigest string         `json:"reference_digest,omitempty"`
}

func (e *Engine) publishArtifact(ctx context.Context, table string, columns []string, name, kind string, content []byte, requireExport bool,
	source artifactSource) (Artifact, error) {
	artifact := Artifact{ID: NewID(), Filename: name, ContentType: kind, Size: len(content)}
	_, err := e.DB.Exec(ctx, `insert into a_list_artifact(id,actor_id,table_name,columns,filename,content_type,content,require_export,source_query)
 values($1,$2,$3,$4,$5,$6,$7,$8,$9)`, artifact.ID, e.Actor, table, encode(columns), name, kind, content, requireExport, encode(source))
	return artifact, err
}

// ExportBlockReason also checks the projection used by a parent record's child list.
func (f FieldSpec) ExportBlockReason(child bool) string {
	if f.ExportBlocked != "" {
		return f.ExportBlocked
	}
	if f.Key == "id" {
		return "主键不导出"
	}
	if !f.Export || !f.Read {
		return "字段不可导出或无读取权限"
	}
	if child && !f.ChildRead {
		return "明细列表未显示（字段 MASK 第 6 位未开启）"
	}
	return ""
}

// Export writes the whole query result to the user's export directory, as 更多 → 导出 did:
// the list's columns without the ID, references by display key, options by description.
func (e *Engine) Export(ctx context.Context, table string, request ExportRequest) (Artifact, error) {
	var kind string
	switch request.Format {
	case "xls":
		kind = "application/vnd.ms-excel"
	case "xlsx":
		kind = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	case "csv":
		kind = "text/plain; charset=utf-8"
		request.Separator = ","
	case "txt":
		kind = "text/plain; charset=utf-8"
		if request.Separator == "" {
			return Artifact{}, Reject(422, "split code 不能为空!")
		}
		if strings.ContainsAny(request.Separator, "\r\n") {
			return Artifact{}, Reject(422, "分隔符无效")
		}
	default:
		return Artifact{}, Reject(422, "文件类型无效")
	}
	filename, err := ExportFilename(request.Filename, request.Format)
	if err != nil {
		return Artifact{}, err
	}
	schema, err := e.require(ctx, table, "X")
	if err != nil {
		return Artifact{}, err
	}
	seen := map[string]bool{}
	header := []string{}
	columns := []string{}
	for _, key := range request.Columns {
		f := schema.Field(key)
		if f == nil || seen[key] {
			return Artifact{}, Reject(422, "导出字段不可读或重复："+key)
		}
		seen[key] = true
		if key == "id" {
			continue // the primary key is not exported (the original's pk=no)
		}
		if reason := f.ExportBlockReason(request.Query.Parent != nil); reason != "" {
			return Artifact{}, Reject(422, "字段「"+f.Label+"」不可导出："+reason)
		}
		columns = append(columns, key)
		header = append(header, f.Label)
		request.Query.CaptureLinks = request.Query.CaptureLinks || f.Linked
	}
	if len(columns) == 0 {
		return Artifact{}, Reject(422, "请选择导出字段")
	}
	request.Query.Scope = "result"
	request.Query.IDs = nil
	request.Query.Operation = "X"
	request.Query.Limit = XLSXMaxRows
	if request.Format == "xls" {
		request.Query.Limit = xlsMaxRows
	}
	rows, err := e.Kernel.Query(ctx, table, request.Query)
	if err != nil {
		if request.Format == "xls" && strings.HasPrefix(PublicError(err), "结果超过") {
			return Artifact{}, Reject(422, fmt.Sprintf("文件行数大于%d,请分页导出", xlsMaxRows))
		}
		return Artifact{}, err
	}
	cells := make([][]ExportCell, 0, len(rows))
	for _, record := range rows {
		line := make([]ExportCell, 0, len(columns))
		for _, key := range columns {
			label, hasLabel := record.Values[key+"__label"]
			line = append(line, ExportValue(*schema.Field(key), record.Values[key], label, hasLabel))
		}
		cells = append(cells, line)
	}
	var content []byte
	switch request.Format {
	case "xls":
		content = XLS(header, cells)
	case "xlsx":
		content, err = ExportXLSX(header, cells)
	default:
		content = ExportText(header, cells, request.Separator)
	}
	if err != nil {
		return Artifact{}, err
	}
	var exists bool
	var used int
	if err = e.DB.QueryRow(ctx, `select coalesce(bool_or(filename=$2),false), coalesce(sum(length(content)),0)
 from a_list_artifact where actor_id=$1 and in_export_dir`, e.Actor, filename).Scan(&exists, &used); err != nil {
		return Artifact{}, err
	}
	if exists {
		return Artifact{}, Reject(409, "文件 ("+filename+") 已存在")
	}
	if used+len(content) > ExportQuotaBytes {
		return Artifact{}, Reject(422, "导出目录空间不足，请删除不再需要的文件")
	}
	artifact := Artifact{ID: NewID(), Filename: filename, ContentType: kind, Size: len(content), Rows: len(rows)}
	source := artifactSource{Query: Query{Scope: "accessible", Parent: request.Query.Parent,
		PublishedConfig: request.Query.PublishedConfig}, RowsCaptured: true}
	source.ReferenceDigest = exportReferenceDigest(schema, columns, rows)
	for _, row := range rows {
		source.IDs = append(source.IDs, row.ID)
	}
	_, err = e.DB.Exec(ctx, `insert into a_list_artifact(id,actor_id,table_name,columns,filename,content_type,content,
 require_export,expires_at,in_export_dir,source_query) values($1,$2,$3,$4,$5,$6,$7,true,'9999-12-31',true,$8)`,
		artifact.ID, e.Actor, table, encode(columns), filename, kind, content, encode(source))
	return artifact, err
}

// ExportDirectory lists the user's exported files, newest first, with the space used.
func (e *Engine) ExportDirectory(ctx context.Context) (ExportDirectory, error) {
	out := ExportDirectory{Files: []ExportFile{}, Quota: ExportQuotaBytes}
	rows, err := e.DB.Query(ctx, `select id,filename,length(content),created_at from a_list_artifact
 where actor_id=$1 and in_export_dir order by created_at desc, filename`, e.Actor)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var f ExportFile
		if err = rows.Scan(&f.ID, &f.Filename, &f.Size, &f.CreatedAt); err != nil {
			return out, err
		}
		out.Used += f.Size
		out.Files = append(out.Files, f)
	}
	return out, rows.Err()
}

// DeleteExports removes the selected files from the user's own export directory.
func (e *Engine) DeleteExports(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return Reject(422, "请选择要删除的文件")
	}
	_, err := e.DB.Exec(ctx, "delete from a_list_artifact where actor_id=$1 and in_export_dir and id=any($2)", e.Actor, ids)
	return err
}
func (e *Engine) Download(ctx context.Context, id string) (Artifact, []byte, error) {
	var artifact Artifact
	var content, raw, source []byte
	var table string
	var expires time.Time
	var export, exportDir bool
	err := e.DB.QueryRow(ctx, `select filename,content_type,content,table_name,columns,expires_at,require_export,source_query,
 in_export_dir from a_list_artifact where id=$1 and actor_id=$2`,
		id,
		e.Actor).Scan(&artifact.Filename,
		&artifact.ContentType,
		&content,
		&table,
		&raw,
		&expires,
		&export, &source, &exportDir)
	if err != nil {
		return artifact, nil, Reject(404, "文件不存在或无权访问")
	}
	if !exportDir && time.Now().After(expires) {
		return artifact, nil, Reject(410, "文件已过期，请重新生成")
	}
	action := "Q"
	if export {
		action = "X"
	}
	sceneAction := action
	if strings.HasPrefix(artifact.ContentType, "text/html") {
		sceneAction = "print"
	}
	schema, err := e.require(ctx, table, sceneAction)
	if err != nil {
		return artifact, nil, err
	}
	var keys []string
	if err = decodeJSON(raw, &keys); err != nil {
		return artifact, nil, err
	}
	var query artifactSource
	if err = decodeJSON(source, &query); err != nil {
		return artifact, nil, err
	}
	if exportDir && !query.RowsCaptured {
		return artifact, nil, Reject(403, "文件缺少来源记录，请重新生成")
	}
	if exportDir && len(query.IDs) > 0 && query.ReferenceDigest == "" {
		return artifact, nil, Reject(403, "文件缺少可复核的关联来源，请重新生成")
	}
	for _, key := range keys {
		f := schema.Field(key)
		if f == nil || !f.Read || exportDir && f.ExportBlockReason(query.Parent != nil) != "" {
			return artifact, nil, Reject(403, "文件包含当前不可读取字段，请重新生成")
		}
		query.CaptureLinks = query.CaptureLinks || query.ReferenceDigest != "" && f.Linked
	}
	query.Operation = action
	if sceneAction == "print" {
		query.Scene = 7
	}
	if query.Preview != nil {
		if schema.Revision != query.Preview.Revision {
			return artifact, nil, previewAccessError()
		}
	} else if export && strings.Contains(artifact.Filename, "-修改预览-") {
		// Older temporary previews have no record of the proposed references.
		return artifact, nil, previewAccessError()
	}
	currentRows, err := e.checkArtifactRows(ctx, table, query)
	if err != nil {
		return artifact, nil, err
	}
	if query.ReferenceDigest != "" && exportReferenceDigest(schema, keys, currentRows) != query.ReferenceDigest {
		return artifact, nil, Reject(403, "文件的关联来源或标签已变化，请重新生成")
	}
	artifact.ID = id
	artifact.Size = len(content)
	return artifact, content, nil
}

func exportReferenceDigest(schema Schema, columns []string, rows []Record) string {
	type referenceColumn struct {
		Key    string
		Target int64
		Linked bool
	}
	fields := []referenceColumn{}
	for _, key := range columns {
		f := schema.Field(key)
		if f.Reference > 0 || f.Linked {
			fields = append(fields, referenceColumn{key, f.Reference, f.Linked})
		}
	}
	values := make(map[string][]any)
	if len(fields) > 0 {
		for _, row := range rows {
			for _, f := range fields {
				label, present := row.Values[f.Key+"__label"]
				values[row.ID] = append(values[row.ID], row.Values[f.Key], label, present, row.LinkSources[f.Key])
			}
		}
	}
	return Digest([]any{fields, values})
}

func (e *Engine) checkArtifactRows(ctx context.Context, table string, query artifactSource) ([]Record, error) {
	query.CaptureLinks = query.CaptureLinks || query.Preview != nil && len(query.Preview.Links) > 0
	currentRows := []Record{}
	batchSize := 100
	if query.RowsCaptured {
		batchSize = MaxScopeRows
	}
	if len(query.IDs) > 0 {
		allIDs := query.IDs
		for begin := 0; begin < len(allIDs); begin += batchSize {
			end := min(begin+batchSize, len(allIDs))
			query.IDs = allIDs[begin:end]
			rows, queryErr := e.Kernel.Query(ctx, table, query.Query)
			if queryErr != nil {
				return nil, Reject(403, "来源记录当前不可读取，请重新生成文件")
			}
			if query.RowsCaptured {
				missing := make(map[string]bool, len(query.IDs))
				for _, id := range query.IDs {
					missing[id] = true
				}
				for _, row := range rows {
					delete(missing, row.ID)
				}
				if len(missing) > 0 {
					return nil, Reject(403, "来源记录当前不可读取，请重新生成文件")
				}
			}
			if query.SourceDigest != "" || query.Preview != nil || query.ReferenceDigest != "" {
				currentRows = append(currentRows, rows...)
			}
		}
	}
	if query.Preview != nil {
		if err := query.Preview.check(ctx, e, table, query.PublishedConfig, currentRows); err != nil {
			return nil, err
		}
	}
	if query.SourceDigest != "" && Digest(currentRows) != query.SourceDigest {
		return nil, Reject(403, "来源记录或字段权限已变化，请重新生成文件")
	}
	return currentRows, nil
}

type PrintRequest struct {
	Query      Query  `json:"query"`
	TemplateID string `json:"template_id"`
	Remember   bool   `json:"remember"`
}
type TemplateRepository interface {
	List(context.Context, string) ([]Record, error)
	Get(context.Context, string) (Record, error)
}
type KernelTemplates struct{ Kernel Kernel }

func (r KernelTemplates) List(ctx context.Context, table string) ([]Record, error) {
	return r.Kernel.Query(ctx,
		"re_print_template",
		Query{PublishedConfig: true, Scope: "result",
			Filter: map[string]any{"isactive": "Y",
				"reporttype": "L"},
			Exact: map[string]any{"sys_table_id": table}})
}
func (r KernelTemplates) Get(ctx context.Context, id string) (Record, error) {
	rows, err := r.Kernel.Query(ctx, "re_print_template", Query{PublishedConfig: true, Scope: "selected", IDs: []string{id}})
	if err != nil {
		return Record{}, err
	}
	if len(rows) != 1 {
		return Record{}, Reject(404, "打印模板不存在")
	}
	return rows[0], nil
}

var printPage = template.Must(template.New("print").Parse(`<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<title>{{.Title}}</title>
<style>@page{size:A4 {{.Orientation}};
margin:12mm}body{font-family:Arial,sans-serif;
color:#111}table{border-collapse:collapse;
width:100%}th,td{border:1px solid #aaa;
padding:6px;
text-align:left;
white-space:pre-wrap}h1{font-size:20px}</style>
</head>
<body>
<h1>{{.Title}}</h1>
<p>共 {{len .Rows}} 条 · 文件已生成，浏览器打印结果由用户确认</p>
<table>
<thead>
<tr>{{range .Headers}}<th>{{.}}</th>{{end}}</tr>
</thead>
<tbody>{{range .Rows}}<tr>{{range .}}<td>{{.}}</td>{{end}}</tr>{{end}}</tbody>
</table>
</body>
</html>`))

func RenderPrint(title, orientation string, headers []string, rows [][]string) ([]byte, error) {
	if orientation != "portrait" && orientation != "landscape" {
		return nil, Reject(422, "纸张方向无效")
	}
	var out bytes.Buffer
	err := printPage.Execute(&out, map[string]any{"Title": title, "Orientation": orientation, "Headers": headers, "Rows": rows})
	return out.Bytes(), err
}
func (e *Engine) Print(ctx context.Context, table string, request PrintRequest) (Artifact, error) {
	if request.Query.Scope != "page" && request.Query.Scope != "selected" && request.Query.Scope != "result" {
		return Artifact{}, Reject(400, "操作范围无效")
	}
	schema, err := e.require(ctx, table, "print")
	if err != nil {
		return Artifact{}, err
	}
	repository := e.Templates
	if repository == nil {
		repository = KernelTemplates{Kernel: e.Kernel}
	}
	source, err := repository.Get(ctx, request.TemplateID)
	if err != nil {
		return Artifact{}, err
	}
	tpl := source.Values
	if CellText(tpl["reporttype"]) != "L" || CellText(tpl["isactive"]) != "Y" {
		return Artifact{}, Reject(422, "请选择启用的列表打印模板")
	}
	// Resolve target by metadata ID, not by a filename or browser-supplied SQL.
	target, err := e.Kernel.Query(ctx, "sys_table", Query{PublishedConfig: true, Scope: "selected", IDs: []string{CellText(tpl["sys_table_id"])}})
	if err != nil {
		return Artifact{}, err
	}
	if len(target) != 1 || strings.ToLower(CellText(target[0].Values["name"])) != table {
		return Artifact{}, Reject(422, "打印模板不属于当前表")
	}
	columns := []string{}
	if CellText(tpl["auto_update"]) == "Y" || CellText(tpl["columns"]) == "" {
		for _, f := range schema.Fields {
			if f.Read && f.Key != "id" && len(f.Mask) == 10 && f.Mask[7] == '1' {
				columns = append(columns, f.Key)
			}
		}
	} else {
		columns = strings.Split(CellText(tpl["columns"]), ",")
	}
	headers := []string{}
	for _, key := range columns {
		f := schema.Field(strings.TrimSpace(key))
		if f == nil || !f.Read || len(f.Mask) != 10 || f.Mask[7] != '1' {
			return Artifact{}, Reject(422, "模板字段已失效，请修改模板或启用自动更新")
		}
		headers = append(headers, f.Label)
	}
	request.Query.Operation = "X"
	request.Query.Scene = 7
	records, err := e.Kernel.Query(ctx, table, request.Query)
	if err != nil {
		return Artifact{}, err
	}
	rows := [][]string{}
	for _, record := range records {
		row := []string{}
		for _, key := range columns {
			value := record.Values[key]
			if label, ok := record.Values[key+"__label"]; ok {
				value = label
			}
			row = append(row, CellText(value))
		}
		rows = append(rows, row)
	}
	title := CellText(tpl["layout_title"])
	if title == "" {
		title = schema.Label
	}
	content, err := RenderPrint(title, CellText(tpl["orientation"]), headers, rows)
	if err != nil {
		return Artifact{}, err
	}
	name := fmt.Sprintf("%s-%s.html", table, NewID()[:8])
	artifact, err := e.Publish(ctx, table, columns, name, "text/html; charset=utf-8", content, true, artifactQuery(request.Query, records))
	artifact.Rows = len(rows)
	return artifact, err
}

func artifactQuery(query Query, records []Record) Query {
	query.SourceDigest = Digest(records)
	query.Scope = "selected"
	query.Filter = nil
	query.Sort = ""
	query.Direction = ""
	query.IDs = []string{}
	for _, record := range records {
		query.IDs = append(query.IDs, record.ID)
	}
	return query
}
