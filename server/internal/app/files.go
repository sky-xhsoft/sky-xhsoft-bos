package app

// Uploaded images and attachments for display controls image/file.
// The original stored attachments per table/column/record on disk; here an upload is
// independent of a record (a new object has no id yet): it returns a URL that the form saves
// as the field value, like a hand-typed address.

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/security"
)

const (
	maxUploadImage      = 5 << 20
	maxUploadAttachment = 20 << 20
	uploadPath          = "/api/files"
)

var uploadedFileURL = regexp.MustCompile(`^/api/files/[0-9a-f]{32}$`)

// sniffImage trusts only the leading bytes: the file name and the browser's declared type are
// ignored, and SVG/HTML (which can carry script) never pass.
func sniffImage(data []byte) string {
	switch t := http.DetectContentType(data); t {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		return t
	}
	return ""
}

// validImageValue: an image field holds an absolute http(s) address or an uploaded file.
func validImageValue(s string) bool {
	if uploadedFileURL.MatchString(s) {
		return true
	}
	if strings.ContainsAny(s, "\\ \t\r\n") {
		return false
	}
	u, e := url.Parse(s)
	return e == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.Hostname() != "" && u.User == nil
}

// Each upload purpose has an independent size limit.
func uploadLimit(r *http.Request) (int, string) {
	if r.URL.Query().Get("kind") == "attachment" {
		return maxUploadAttachment, "附件不能超过 20MB"
	}
	return maxUploadImage, "图片不能超过 5MB"
}

// Buffer before taking the policy snapshot so a slow upload never holds its lock.
func bufferUpload(w http.ResponseWriter, r *http.Request) error {
	limit, message := uploadLimit(r)
	data, e := io.ReadAll(http.MaxBytesReader(w, r.Body, int64(limit+(64<<10))))
	if e != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(e, &tooLarge) {
			return fail(413, message)
		}
		return fail(400, "上传中断，请重试")
	}
	r.Body = io.NopCloser(bytes.NewReader(data))
	return nil
}

func (a *App) uploadFile(w http.ResponseWriter, r *http.Request) error {
	kind := r.URL.Query().Get("kind")
	if kind == "" {
		kind = "image"
	}
	if kind != "image" && kind != "attachment" {
		return fail(400, "上传用途无效")
	}
	limit, message := uploadLimit(r)
	filename := ""
	media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if media != "multipart/form-data" {
		return fail(415, "请使用 multipart/form-data 上传文件")
	}
	reader, e := r.MultipartReader()
	if e != nil {
		return fail(400, "上传内容无效")
	}
	var data []byte
	for {
		part, e := reader.NextPart()
		if e == io.EOF {
			break
		}
		if e != nil {
			return fail(400, "上传内容无效")
		}
		if part.FormName() != "file" || data != nil {
			continue
		}
		filename = cleanUploadFilename(part.FileName())
		data, e = io.ReadAll(io.LimitReader(part, int64(limit+1)))
		if e != nil {
			return fail(400, "上传内容无效")
		}
		if len(data) > limit {
			return fail(413, message)
		}
	}
	if data == nil {
		return fail(400, "请选择文件")
	}
	if len(data) == 0 {
		return fail(422, "文件为空")
	}
	contentType := sniffImage(data)
	if kind == "attachment" {
		contentType = sniffAttachment(data)
	}
	if contentType == "" {
		if kind == "attachment" {
			return fail(415, "文件类型不支持：请上传 PDF、Office 文档、文本、CSV、ZIP 或常见图片；不支持网页、脚本或可执行文件")
		}
		return fail(415, "只支持 PNG、JPEG、GIF、WebP 图片")
	}
	// Preserve existing image deduplication across names.
	if kind == "image" {
		filename = ""
	}
	subject, e := security.LoadSubject(r.Context(), a.db(r.Context()), current(r).ID)
	if e != nil {
		return e
	}
	sum := sha256.Sum256(data)
	digest := hex.EncodeToString(sum[:])
	db := a.db(r.Context())
	var id string
	e = db.QueryRow(r.Context(), `insert into xhsky_upload_file(id,sha256,content_type,size,data,sys_client_id,ownerid,kind,filename)
 values($1,$2,$3,$4,$5,$6,$7,$8,$9) on conflict (sys_client_id,sha256,kind,filename) do update set last_uploaded_at=now() returning id`,
		randomFileID(), digest, contentType, len(data), data, subject.ClientID, current(r).ID, kind, filename).Scan(&id)
	if e != nil {
		return e
	}
	write(w, 200, map[string]any{"url": uploadPath + "/" + id, "content_type": contentType, "filename": filename, "size": len(data), "kind": kind})
	return nil
}

func (a *App) readFile(w http.ResponseWriter, r *http.Request) error {
	id := r.PathValue("id")
	if !uploadedFileURL.MatchString(uploadPath + "/" + id) {
		return fail(404, "文件不存在")
	}
	subject, e := security.LoadSubject(r.Context(), a.db(r.Context()), current(r).ID)
	if e != nil {
		return e
	}
	var contentType, filename, kind string
	var size int
	metadata := r.URL.Query().Get("metadata") == "1"
	var data []byte
	e = a.db(r.Context()).QueryRow(r.Context(), `select content_type,filename,kind,size,case when $3 then null else data end
 from xhsky_upload_file where id=$1 and sys_client_id=$2`, id, subject.ClientID, metadata).
		Scan(&contentType, &filename, &kind, &size, &data)
	if errors.Is(e, pgx.ErrNoRows) {
		return fail(404, "文件不存在")
	}
	if e != nil {
		return e
	}
	if metadata {
		w.Header().Set("Cache-Control", "private, max-age=300")
		write(w, 200, map[string]any{"url": uploadPath + "/" + id, "filename": filename, "kind": kind, "size": size, "content_type": contentType})
		return nil
	}
	h := w.Header()
	h.Set("Content-Type", contentType)
	h.Set("Content-Length", strconv.Itoa(len(data)))
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Disposition", "inline")
	if kind == "attachment" {
		h.Set("Content-Disposition", "attachment; filename*=UTF-8''"+strings.ReplaceAll(url.QueryEscape(filename), "+", "%20"))
	}
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	// The content behind an id never changes; only the signed-in browser may keep it.
	h.Set("Cache-Control", "private, max-age=31536000, immutable")
	_, e = w.Write(data)
	return e
}

func randomFileID() string {
	b := make([]byte, 16)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return hex.EncodeToString(b)
}

// Browsers may send a Windows path; strip paths and control characters before
// persisting or constructing headers. Unicode names are retained (bounded).
func cleanUploadFilename(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	parts := strings.Split(name, "/")
	name = parts[len(parts)-1]
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	runes := []rune(name)
	if len(runes) > 200 {
		name = string(runes[:200])
	}
	if name == "" || name == "." || name == ".." {
		return "附件"
	}
	return name
}
