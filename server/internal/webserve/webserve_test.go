package webserve

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHandler(t *testing.T) {
	dist := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dist, "assets"), 0o755)
	_ = os.WriteFile(filepath.Join(dist, "index.html"), []byte("<html>app</html>"), 0o644)
	js := strings.Repeat("console.log('xh-sky');", 200)
	_ = os.WriteFile(filepath.Join(dist, "assets", "index-abc.js"), []byte(js), 0o644)
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("api:" + r.URL.Path + "?" + r.URL.RawQuery))
	}))
	defer api.Close()
	target, _ := url.Parse(api.URL)
	h, err := Handler(dist, target)
	if err != nil {
		t.Fatal(err)
	}
	get := func(p string, gz bool) *http.Response {
		req := httptest.NewRequest("GET", p, nil)
		if gz {
			req.Header.Set("Accept-Encoding", "gzip, deflate")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w.Result()
	}
	// Hashed assets: one-year immutable cache, gzip when accepted.
	res := get("/assets/index-abc.js", true)
	if res.Header.Get("Cache-Control") != "public, max-age=31536000, immutable" || res.Header.Get("Content-Encoding") != "gzip" {
		t.Fatal("asset headers", res.Header)
	}
	r, _ := gzip.NewReader(res.Body)
	if body, _ := io.ReadAll(r); string(body) != js {
		t.Fatal("gzip body")
	}
	if res = get("/assets/index-abc.js", false); res.Header.Get("Content-Encoding") != "" {
		t.Fatal("gzip without Accept-Encoding")
	}
	// index.html and unknown routes: revalidated SPA entry.
	for _, p := range []string{"/", "/some/route"} {
		res = get(p, false)
		body, _ := io.ReadAll(res.Body)
		if string(body) != "<html>app</html>" || res.Header.Get("Cache-Control") != "no-cache" {
			t.Fatal("spa fallback", p, string(body), res.Header)
		}
	}
	if res = get("/assets/missing.js", false); res.StatusCode != 404 {
		t.Fatal("missing asset", res.StatusCode)
	}
	// /api is forwarded with its query.
	res = get("/api/menu?x=1", false)
	if body, _ := io.ReadAll(res.Body); string(body) != "api:/api/menu?x=1" {
		t.Fatal("proxy", string(body))
	}
	if _, err = Handler(t.TempDir(), target); err == nil {
		t.Fatal("missing index.html must fail")
	}
}
