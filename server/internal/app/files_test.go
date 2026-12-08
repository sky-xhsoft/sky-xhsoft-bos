package app

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

var (
	testPNG  = append([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"), make([]byte, 32)...)
	testWebP = []byte("RIFF\x24\x00\x00\x00WEBPVP8 \x18\x00\x00\x00")
)

func TestImageFieldValue(t *testing.T) {
	image := Field{Label: "照片", Type: "text", DisplayType: "image", MaxLength: 255}
	for _, v := range []string{
		"https://example.com/a.png",
		"http://example.com:8080/a?x=1",
		"/api/files/0123456789abcdef0123456789abcdef",
		"",
	} {
		if _, e := validateType(image, v); e != nil {
			t.Fatalf("%q: %v", v, e)
		}
	}
	for _, v := range []string{
		"javascript:alert(1)",
		"data:image/png;base64,AAAA",
		"/images/a.png",
		"/api/files/../../etc",
		"/api/files/0123456789ABCDEF0123456789ABCDEF",
		"//example.com/a.png",
		"https://",
		"https://user:pw@example.com/a.png",
		"https://example.com/a b.png",
		"ftp://example.com/a.png",
	} {
		if _, e := validateType(image, v); e == nil {
			t.Fatalf("%q accepted", v)
		}
	}
	// Other display types keep plain text.
	if _, e := validateType(Field{Type: "text"}, "javascript:x"); e != nil {
		t.Fatal(e)
	}
	for data, want := range map[string]string{
		string(testPNG):                    "image/png",
		"\xff\xd8\xff\xe0\x00\x10JFIF\x00": "image/jpeg",
		"GIF89a\x01\x00\x01\x00":           "image/gif",
		string(testWebP):                   "image/webp",
		`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`: "",
		"<!DOCTYPE html><html><script>x</script>":                                 "",
		"plain text": "",
	} {
		if got := sniffImage([]byte(data)); got != want {
			t.Fatalf("%q: want %q got %q", data[:min(len(data), 12)], want, got)
		}
	}
}

func multipartImage(t *testing.T, field, filename string, data []byte) (*bytes.Buffer, string) {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, e := form.CreateFormFile(field, filename)
	if e != nil {
		t.Fatal(e)
	}
	_, _ = part.Write(data)
	_ = form.Close()
	return &body, form.FormDataContentType()
}

func TestFileUpload(t *testing.T) {
	c := newAPITest(t)
	upload := func(cookie bool, csrf string, field, filename string, data []byte) *httptest.ResponseRecorder {
		body, contentType := multipartImage(t, field, filename, data)
		r := httptest.NewRequest("POST", "/api/files", body)
		r.Header.Set("Content-Type", contentType)
		if cookie {
			r.AddCookie(c.cookie)
			r.Header.Set("X-XHSKY-CSRF", csrf)
		}
		w := httptest.NewRecorder()
		c.app.ServeHTTP(w, r)
		return w
	}
	get := func(cookie bool, path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		if cookie {
			r.AddCookie(c.cookie)
		}
		w := httptest.NewRecorder()
		c.app.ServeHTTP(w, r)
		return w
	}
	// A distinct PNG per run so the dedup path and the insert path are both exercised.
	png := append(append([]byte{}, testPNG...), []byte(randomFileID())...)
	w := upload(true, c.csrf, "file", "photo.txt", png)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var out struct {
		URL         string `json:"url"`
		ContentType string `json:"content_type"`
	}
	if e := json.Unmarshal(w.Body.Bytes(), &out); e != nil || !uploadedFileURL.MatchString(out.URL) || out.ContentType != "image/png" {
		t.Fatal(w.Body.String())
	}
	t.Cleanup(func() {
		execSQL(t, c, "delete from xhsky_upload_file where id=$1", strings.TrimPrefix(out.URL, "/api/files/"))
	})
	// Same content again: the same address, with a renewed grace period.
	fileID := strings.TrimPrefix(out.URL, uploadPath+"/")
	execSQL(t, c, "update xhsky_upload_file set creationdate=now()-interval '48 hours',last_uploaded_at=now()-interval '48 hours' where id=$1", fileID)
	w = upload(true, c.csrf, "file", "again.png", png)
	if w.Code != 200 || !strings.Contains(w.Body.String(), out.URL) {
		t.Fatal(w.Code, w.Body.String())
	}

	var renewed bool
	if err := c.db.QueryRow(context.Background(), "select last_uploaded_at>now()-interval '1 minute' from xhsky_upload_file where id=$1", fileID).
		Scan(&renewed); err != nil || !renewed {
		t.Fatal("重复上传没有刷新宽限期", err)
	}

	read := get(true, out.URL)
	if read.Code != 200 || !bytes.Equal(read.Body.Bytes(), png) {
		t.Fatal(read.Code, read.Body.String())
	}
	h := read.Header()
	if h.Get("Content-Type") != "image/png" || h.Get("X-Content-Type-Options") != "nosniff" ||
		!strings.Contains(h.Get("Cache-Control"), "private") || !strings.Contains(h.Get("Content-Security-Policy"), "sandbox") {
		t.Fatal(h)
	}
	if code := get(false, out.URL).Code; code != 401 {
		t.Fatal("read without login", code)
	}
	if code := get(true, "/api/files/ffffffffffffffffffffffffffffffff").Code; code != 404 {
		t.Fatal("missing file", code)
	}
	if code := get(true, "/api/files/not-an-id").Code; code != 404 {
		t.Fatal("bad id", code)
	}

	for name, tc := range map[string]struct {
		w    *httptest.ResponseRecorder
		code int
	}{
		"未登录":       {upload(false, "", "file", "a.png", png), 401},
		"CSRF":      {upload(true, "wrong", "file", "a.png", png), 403},
		"SVG":       {upload(true, c.csrf, "file", "a.png", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)), 415},
		"HTML":      {upload(true, c.csrf, "file", "a.png", []byte("<html><script>alert(1)</script></html>")), 415},
		"缺少字段":      {upload(true, c.csrf, "other", "a.png", png), 400},
		"空文件":       {upload(true, c.csrf, "file", "a.png", nil), 422},
		"超过5MB":     {upload(true, c.csrf, "file", "a.png", append(append([]byte{}, testPNG...), make([]byte, maxUploadImage)...)), 413},
		"刚好超过5MB帧内": {upload(true, c.csrf, "file", "a.png", append(append([]byte{}, testPNG...), make([]byte, maxUploadImage-len(testPNG)+1)...)), 413},
		"6MB请求体":    {upload(true, c.csrf, "file", "a.png", append(append([]byte{}, testPNG...), make([]byte, 6<<20)...)), 413},
	} {
		if tc.w.Code != tc.code {
			t.Fatalf("%s: want %d got %d: %s", name, tc.code, tc.w.Code, tc.w.Body.String())
		}
	}
	// JSON instead of multipart.
	r := httptest.NewRequest("POST", "/api/files", strings.NewReader(`{}`))
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(c.cookie)
	r.Header.Set("X-XHSKY-CSRF", c.csrf)
	rw := httptest.NewRecorder()
	c.app.ServeHTTP(rw, r)
	if rw.Code != http.StatusUnsupportedMediaType {
		t.Fatal(rw.Code, rw.Body.String())
	}

	// Saving an image field accepts the uploaded address and rejects script URLs.
	var created map[string]any
	c.json("POST", "/data/q4_test_fields", map[string]any{"name": "图片上传测试", "photo": out.URL}, 201, &created)
	id := created["id"]
	t.Cleanup(func() { execSQL(t, c, "delete from q4_test_fields where id=$1", id) })
	c.json("PATCH", "/data/q4_test_fields/"+str(id), map[string]any{"photo": "javascript:alert(1)"}, 422, nil)
	c.json("PATCH", "/data/q4_test_fields/"+str(id), map[string]any{"photo": "https://example.com/a.png"}, 200, nil)
}
