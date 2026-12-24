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

	for accept, want := range map[string]string{
		"text/html,application/xhtml+xml,*/*;q=0.8":     "home",
		"application/openmetrics-text,text/plain;q=0.5": "counters",
		"": "counters",
	} {
		r := httptest.NewRequest("GET", "/metrics", nil)
		r.Header.Set("Accept", accept)
		w := httptest.NewRecorder()
		site.ServeHTTP(w, r)
		if !strings.Contains(w.Body.String(), want) || w.Header().Get("Vary") != "Accept" {
			t.Errorf("/metrics for %q: got %q", accept, w.Body)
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
