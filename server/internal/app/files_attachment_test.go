package app

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

var testPDF = []byte("%PDF-1.4\n1 0 obj<</Type /Catalog>>endobj\n%%EOF\n")

func attachmentZip(t *testing.T, entries map[string][]byte) []byte {
	t.Helper()
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	for name, data := range entries {
		f, e := z.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = f.Write(data); e != nil {
			t.Fatal(e)
		}
	}
	if e := z.Close(); e != nil {
		t.Fatal(e)
	}
	return out.Bytes()
}

func officeFixture(name string) []byte {
	data := make([]byte, 1536)
	copy(data, []byte{0xd0, 0xcf, 0x11, 0xe0, 0xa1, 0xb1, 0x1a, 0xe1})
	put := func(at int, v uint32) { binary.LittleEndian.PutUint32(data[at:at+4], v) }
	binary.LittleEndian.PutUint16(data[28:30], 0xfffe)
	binary.LittleEndian.PutUint16(data[30:32], 9)
	put(44, 1)
	put(48, 1)
	put(76, 0)
	put(512, 0xfffffffd)
	put(516, 0xfffffffe)
	for i, r := range name {
		binary.LittleEndian.PutUint16(data[1024+i*2:], uint16(r))
	}
	binary.LittleEndian.PutUint16(data[1088:], uint16((len(name)+1)*2))
	data[1090] = 2
	return data
}

func TestAttachmentSniff(t *testing.T) {
	cases := []struct {
		name string
		data []byte
		want string
	}{
		{"PDF", testPDF, "application/pdf"}, {"PNG", testPNG, "image/png"}, {"JPEG", []byte("\xff\xd8\xffabc"), "image/jpeg"},
		{"GIF", []byte("GIF89a"), "image/gif"}, {"WebP", testWebP, "image/webp"},
		{"TXT", []byte("中文说明\n第二行"), "text/plain; charset=utf-8"},
		{"CSV", []byte("姓名,年龄\n张三,20"), "text/plain; charset=utf-8"},

		{"DOC", officeFixture("WordDocument"), "application/msword"},
		{"XLS", officeFixture("Workbook"), "application/vnd.ms-excel"},
		{"PPT", officeFixture("PowerPoint Document"), "application/vnd.ms-powerpoint"},
		{"ZIP", attachmentZip(t, map[string][]byte{"说明.txt": []byte("使用说明")}), "application/zip"},
	}
	for _, tc := range []struct{ path, root, mime string }{
		{"word/document.xml", "document", "application/vnd.openxmlformats-officedocument.wordprocessingml.document"},
		{"xl/workbook.xml", "workbook", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"},
		{"ppt/presentation.xml", "presentation", "application/vnd.openxmlformats-officedocument.presentationml.presentation"},
	} {
		content := attachmentZip(t, map[string][]byte{
			"[Content_Types].xml": []byte("<Types/>"), "_rels/.rels": []byte("<Relationships/>"), tc.path: []byte("<" + tc.root + "/>"),
		})
		cases = append(cases, struct {
			name string
			data []byte
			want string
		}{tc.path, content, tc.mime})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := sniffAttachment(tc.data); got != tc.want {
				t.Fatalf("want %q got %q", tc.want, got)
			}
		})
	}
	for name, data := range map[string][]byte{
		"HTML": []byte("\n<html><body>x</body></html>"), "SVG": []byte("<svg/>"), "JS": []byte("const x = 1;"),
		"EXE": []byte("MZ\x00\x01\x00"), "shell": []byte("#!/bin/sh\necho hi"), "python": []byte("import os\nos.system('x')"),
		"UTF16": {0xff, 0xfe, 0x2d, 0x4e}, "binary": {0, 1, 2}, "empty": {}, "fakePDF": []byte("%PDF-fake"), "badOLE": officeFixture("NotOffice"),
		"fakeOOXML": attachmentZip(t, map[string][]byte{
			"[Content_Types].xml": []byte("const x=1"), "_rels/.rels": []byte("<Relationships/>"), "word/document.xml": []byte("<document/>"),
		}),
		"xmlHTML": attachmentZip(t, map[string][]byte{
			"[Content_Types].xml": []byte("<Types/>"), "_rels/.rels": []byte("<Relationships/>"), "word/document.xml": []byte("<html/>"),
		}),
		"badZIP": []byte("PK\x03\x04bad"), "zipHTML": attachmentZip(t, map[string][]byte{"a.txt": []byte("<html>hi</html>")}),
		"zipBomb":      attachmentZip(t, map[string][]byte{"a.txt": bytes.Repeat([]byte("a"), 41<<20)}),
		"zipTraversal": attachmentZip(t, map[string][]byte{"../x.txt": []byte("x")}),
		"macro": attachmentZip(t, map[string][]byte{"[Content_Types].xml": []byte("<Types/>"), "_rels/.rels": []byte("<Relationships/>"),
			"word/document.xml": []byte("<document/>"), "word/vbaProject.bin": officeFixture("VBA")}),
	} {
		t.Run(name, func(t *testing.T) {
			if got := sniffAttachment(data); got != "" {
				t.Fatalf("unsafe content accepted: %s", got)
			}
		})
	}
}

func TestAttachmentUploadAndSave(t *testing.T) {
	c := newAPITest(t)
	upload := func(name string, data []byte, csrf string) *httptest.ResponseRecorder {
		body, ct := multipartImage(t, "file", name, data)
		r := httptest.NewRequest("POST", "/api/files?kind=attachment", body)
		r.Header.Set("Content-Type", ct)
		r.AddCookie(c.cookie)
		r.Header.Set("X-XHSKY-CSRF", csrf)
		w := httptest.NewRecorder()
		c.app.ServeHTTP(w, r)
		return w
	}
	get := func(path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		r.AddCookie(c.cookie)
		w := httptest.NewRecorder()
		c.app.ServeHTTP(w, r)
		return w
	}
	name := "操作 手册-" + randomFileID() + ".pdf"
	w := upload(name, testPDF, c.csrf)
	var info struct {
		URL      string `json:"url"`
		Filename string `json:"filename"`
		Size     int    `json:"size"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &info) != nil || info.Filename != name || info.Size != len(testPDF) {
		t.Fatal(w.Code, w.Body.String())
	}
	id := strings.TrimPrefix(info.URL, uploadPath+"/")
	t.Cleanup(func() {
		execSQL(t, c, "delete from xhsky_upload_file where filename=$1 or filename=$2", name, "other-"+name)
	})
	w = upload(name, testPDF, c.csrf)
	if w.Code != 200 || !strings.Contains(w.Body.String(), info.URL) {
		t.Fatal("dedup", w.Code, w.Body)
	}
	w = upload("other-"+name, testPDF, c.csrf)
	if w.Code != 200 || strings.Contains(w.Body.String(), info.URL) {
		t.Fatal("name overwritten", w.Code, w.Body)
	}
	w = get(info.URL)
	h := w.Header()
	expected := "attachment; filename*=UTF-8''" + strings.ReplaceAll(url.QueryEscape(name), "+", "%20")
	if w.Code != 200 || h.Get("Content-Disposition") != expected || h.Get("Content-Type") != "application/pdf" ||
		h.Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(h.Get("Content-Security-Policy"), "sandbox") {
		t.Fatal(w.Code, h)
	}
	w = get(info.URL + "?metadata=1")
	if w.Code != 200 || !strings.Contains(w.Body.String(), name) || !strings.Contains(w.Header().Get("Cache-Control"), "private") {
		t.Fatal(w.Code, w.Body)
	}
	for _, tc := range []struct {
		name string
		data []byte
		code int
	}{
		{"fake.pdf", []byte("<html>test</html>"), 415}, {"fake.txt", []byte("<svg/>"), 415},
		{"a.exe", []byte("MZ\x00\x00"), 415}, {"empty", nil, 422}, {"large.pdf", append(bytes.Clone(testPDF), make([]byte, maxUploadAttachment)...), 413},
		{"large-frame.pdf", bytes.Repeat([]byte("a"), maxUploadAttachment+1), 413},
	} {
		w = upload(tc.name, tc.data, c.csrf)
		if w.Code != tc.code {
			t.Fatalf("%s: %d %s", tc.name, w.Code, w.Body)
		}
	}
	if w = upload(name, testPDF, "wrong"); w.Code != 403 {
		t.Fatal("csrf", w.Code)
	}
	// 5MB image uploads still fail there; attachments can exceed 5MB, up to20MB inclusive.
	big := append(bytes.Clone(testPDF), bytes.Repeat([]byte(" "), maxUploadAttachment-len(testPDF))...)
	w = upload(name, big, c.csrf)
	if w.Code != 200 {
		t.Fatal("20MB boundary", w.Code, w.Body)
	}
	var created map[string]any
	c.json("POST", "/data/q4_test_fields", map[string]any{"name": "CX2附件" + randomFileID(), "attachment": info.URL}, 201, &created)
	record := created["id"]
	t.Cleanup(func() { execSQL(t, c, "delete from q4_test_fields where id=$1", record) })
	for _, value := range []string{"javascript:alert(1)", "data:text/html,x", "//example.com/x", "/api/files/../x", "/other", "https://u:p@example.com/x"} {
		c.json("PATCH", "/data/q4_test_fields/"+str(record), map[string]any{"attachment": value}, 422, nil)
	}
	c.json("PATCH", "/data/q4_test_fields/"+str(record), map[string]any{"attachment": "https://example.com/manual.pdf"}, 200, nil)
	c.json("PATCH", "/data/q4_test_fields/"+str(record), map[string]any{"attachment": uploadPath + "/" + randomFileID()}, 422, nil)
	c.json("POST", "/data/q4_test_fields", map[string]any{"name": "拒绝附件作图片", "photo": info.URL}, 422, nil)
	execSQL(t, c, "update xhsky_upload_file set sys_client_id=999999 where id=$1", id)
	if w = get(info.URL); w.Code != 404 {
		t.Fatal("tenant read", w.Code)
	}
	if w = get(info.URL + "?metadata=1"); w.Code != 404 {
		t.Fatal("tenant metadata", w.Code)
	}
	c.json("PATCH", "/data/q4_test_fields/"+str(record), map[string]any{"attachment": info.URL}, 422, nil)
	if cleanUploadFilename("C:\\tmp\\手册\r\n.pdf") != "手册.pdf" || cleanUploadFilename("../") != "附件" {
		t.Fatal("filename sanitization")
	}
}

func TestAttachmentCleanupReference(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	tx, err := c.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	id := cleanupTestFile(t, tx, "48 hours")
	if _, err = tx.Exec(ctx, "update xhsky_upload_file set kind='attachment',filename='手册.pdf' where id=$1", id); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, "insert into q4_test_fields(name,attachment,isactive) values($1,$2,'N')", "附件引用"+id, uploadPath+"/"+id); err != nil {
		t.Fatal(err)
	}
	if _, _, err = cleanupImages(ctx, tx); err != nil {
		t.Fatal(err)
	}
	var exists bool
	if err = tx.QueryRow(ctx, "select exists(select 1 from xhsky_upload_file where id=$1)", id).Scan(&exists); err != nil || !exists {
		t.Fatal("file reference lost", err)
	}
	if _, err = tx.Exec(ctx, "update q4_test_fields set attachment=null where attachment=$1", uploadPath+"/"+id); err != nil {
		t.Fatal(err)
	}
	if _, _, err = cleanupImages(ctx, tx); err != nil {
		t.Fatal(err)
	}
	if err = tx.QueryRow(ctx, "select exists(select 1 from xhsky_upload_file where id=$1)", id).Scan(&exists); err != nil || exists {
		t.Fatal("unreferenced attachment retained", err)
	}
}

func TestAttachmentImageIsolation(t *testing.T) {
	c := newAPITest(t)
	var paths []string
	for _, kind := range []string{"image", "attachment"} {
		body, ct := multipartImage(t, "file", "同一图片.png", testPNG)
		r := httptest.NewRequest("POST", "/api/files?kind="+kind, body)
		r.AddCookie(c.cookie)
		r.Header.Set("X-XHSKY-CSRF", c.csrf)
		r.Header.Set("Content-Type", ct)
		w := httptest.NewRecorder()
		c.app.ServeHTTP(w, r)
		var out struct {
			URL string `json:"url"`
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil {
			t.Fatal(w.Code, w.Body)
		}
		paths = append(paths, out.URL)
		r = httptest.NewRequest("GET", out.URL, nil)
		r.AddCookie(c.cookie)
		w = httptest.NewRecorder()
		c.app.ServeHTTP(w, r)
		expected := "inline"
		if kind == "attachment" {
			expected = "attachment;"
		}
		if !strings.HasPrefix(w.Header().Get("Content-Disposition"), expected) {
			t.Fatal(w.Header())
		}
	}
	if paths[0] == paths[1] {
		t.Fatal("attachment changed image response semantics")
	}
	t.Cleanup(func() {
		execSQL(t, c, "delete from xhsky_upload_file where id=$1 or id=$2", strings.TrimPrefix(paths[0], uploadPath+"/"), strings.TrimPrefix(paths[1], uploadPath+"/"))
	})
}

func TestAttachmentCValidation(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	tx, err := c.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `update sys_column set displaytype='file' where dbname='DESCRIPTION'
 and sys_table_id=(select id from sys_table where name='SYS_PROCESS')`); err != nil {
		t.Fatal(err)
	}
	sub, err := taskSubject(ctx, tx, 1)
	if err != nil {
		t.Fatal(err)
	}
	publishTestMetadata(t, tx)
	err = c.app.systemResolveReferences(ctx, tx, sub, "sys_process", 0, map[string]any{"description": uploadPath + "/" + randomFileID()})
	if err == nil || !strings.Contains(err.Error(), "请重新上传") {
		t.Fatalf("C attachment save: %v", err)
	}
}
