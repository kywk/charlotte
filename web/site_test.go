package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestSite(t *testing.T) {
	api := http.NewServeMux()
	api.HandleFunc("GET /api/v1/me", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "api") })
	api.HandleFunc("GET /metrics", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "counters") })
	api.HandleFunc("POST /mcp", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "mcp") })
	site, err := handler(api, fstest.MapFS{
		"index.html":           {Data: []byte("<!doctype html>home")},
		"robots.txt":           {Data: []byte("robots")},
		"assets/app-1a2b.js":   {Data: []byte("script")},
		"assets/_help-1a2b.js": {Data: []byte("helper")},
	})
	if err != nil {
		t.Fatal(err)
	}
	const page, forever = "no-cache", "public, max-age=31536000, immutable"
	for _, tc := range []struct {
		method, path string
		status       int
		body, cache  string
	}{
		{"GET", "/", 200, "home", page},
		{"GET", "/index.html", 200, "home", page},
		{"GET", "/cases/some-id", 200, "home", page},
		{"GET", "/auth/callback?code=synthetic", 200, "home", "no-store"},
		{"GET", "/robots.txt", 200, "robots", page},
		{"GET", "/assets/app-1a2b.js", 200, "script", forever},
		{"GET", "/assets/_help-1a2b.js", 200, "helper", forever},
		{"HEAD", "/", 200, "", page},
		{"HEAD", "/assets/app-1a2b.js", 200, "", forever},
		{"GET", "/assets", 404, "not found", "no-store"},
		{"GET", "/assets/", 404, "not found", "no-store"},
		{"GET", "/assets/gone-1a2b.js", 404, "not found", "no-store"},
		{"GET", "/assets/gone", 404, "not found", "no-store"},
		{"GET", "/favicon.ico", 404, "not found", "no-store"},
		{"GET", "/../embed.go", 404, "not found", "no-store"},
		{"POST", "/", 405, "not allowed", ""},
		{"GET", "/api/v1/me", 200, "api", ""},
		{"GET", "/api", 404, "not found", ""},
		{"GET", "/api/v1/unknown", 404, "not found", ""},
		{"GET", "/mcp", 405, "Not Allowed", ""},
		{"POST", "/mcp", 200, "mcp", ""},
		{"GET", "/metrics", 200, "counters", ""},
		{"GET", "/readyz", 404, "not found", ""},
	} {
		w := httptest.NewRecorder()
		site.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		h := w.Header()
		if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.body) || h.Get("Cache-Control") != tc.cache ||
			tc.method == "HEAD" && (w.Body.Len() != 0 || h.Get("Content-Length") == "0") {
			t.Errorf("%s %s: got %d %q, cache %q", tc.method, tc.path, w.Code, w.Body, h.Get("Cache-Control"))
		}
		if csp := h.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'self'") ||
			!strings.Contains(csp, "frame-ancestors 'none'") || strings.Contains(csp, "unsafe") || h.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s %s: unsafe headers %v", tc.method, tc.path, h)
		}
	}

	w := httptest.NewRecorder()
	site.ServeHTTP(w, httptest.NewRequest("GET", "/cases", nil))
	again := httptest.NewRequest("GET", "/cases", nil)
	again.Header.Set("If-None-Match", w.Header().Get("ETag"))
	w = httptest.NewRecorder()
	site.ServeHTTP(w, again)
	if w.Code != 304 {
		t.Errorf("an unchanged page must revalidate, got %d", w.Code)
	}
	if _, err := handler(api, fstest.MapFS{}); err == nil {
		t.Error("a build without index.html must not start")
	}
}

func TestPackedFiles(t *testing.T) {
	site, err := handler(http.NewServeMux(), fstest.MapFS{
		"index.html":            {Data: []byte("<!doctype html>home")},
		"index.html.gz":         {Data: []byte("home-gz")},
		"assets/app-1.js":       {Data: []byte("plain")},
		"assets/app-1.js.br":    {Data: []byte("small-br")},
		"assets/app-1.js.gz":    {Data: []byte("small-gz")},
		"assets/tiny-1.js":      {Data: []byte("tiny")},
		"assets/style-1.css":    {Data: []byte("plain")},
		"assets/style-1.css.br": {Data: []byte("css-br")},
	})
	if err != nil {
		t.Fatal(err)
	}
	get := func(path string, headers ...string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		for i := 0; i < len(headers); i += 2 {
			r.Header.Set(headers[i], headers[i+1])
		}
		w := httptest.NewRecorder()
		site.ServeHTTP(w, r)
		return w
	}
	for _, tc := range []struct{ path, accept, coding, body, kind string }{
		{"/assets/app-1.js", "gzip, deflate, br, zstd", "br", "small-br", "javascript"},
		{"/assets/app-1.js", "gzip", "gzip", "small-gz", "javascript"},
		{"/assets/app-1.js", "br;q=0, gzip;q=0.5", "gzip", "small-gz", "javascript"},
		{"/assets/app-1.js", "br; q=0", "", "plain", "javascript"},
		{"/assets/app-1.js", "", "", "plain", "javascript"},
		{"/assets/app-1.js", "brotli", "", "plain", "javascript"},
		{"/assets/style-1.css", "br", "br", "css-br", "text/css"},
		{"/cases/some-id", "gzip", "gzip", "home-gz", "text/html"},
	} {
		w := get(tc.path, "Accept-Encoding", tc.accept)
		h := w.Header()
		if w.Code != 200 || w.Body.String() != tc.body || h.Get("Content-Encoding") != tc.coding ||
			!strings.Contains(h.Get("Content-Type"), tc.kind) || h.Get("Vary") != "Accept-Encoding" {
			t.Errorf("%s with %q: got %d %q %v", tc.path, tc.accept, w.Code, w.Body, h)
		}
	}
	if w := get("/assets/tiny-1.js", "Accept-Encoding", "br"); w.Header().Get("Content-Encoding") != "" || w.Body.String() != "tiny" {
		t.Error("a file without a packed sibling must be served as it is")
	}
	for _, path := range []string{"/assets/app-1.js.br", "/assets/app-1.js.gz", "/index.html.gz"} {
		if w := get(path); w.Code != 404 {
			t.Errorf("%s must not have its own address, got %d", path, w.Code)
		}
	}
	// Each coding revalidates against its own tag.
	packed := get("/cases", "Accept-Encoding", "gzip").Header().Get("ETag")
	if packed == get("/cases").Header().Get("ETag") {
		t.Error("codings must not share a tag")
	}
	if w := get("/cases", "Accept-Encoding", "gzip", "If-None-Match", packed); w.Code != 304 {
		t.Errorf("an unchanged packed page must revalidate, got %d", w.Code)
	}
}
