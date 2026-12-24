// Package web serves the built Vue workbench from the API's own origin.
package web

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

// Vue sets styles through the CSSOM, which needs no 'unsafe-inline'.
const policy = "default-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

type file struct {
	body []byte
	etag string
}

func handler(api http.Handler, dist fs.FS) (http.Handler, error) {
	files := map[string]file{}
	err := fs.WalkDir(dist, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		body, err := fs.ReadFile(dist, name)
		files["/"+name] = file{body, fmt.Sprintf(`"%x"`, sha256.Sum256(body))}
		return err
	})
	if err != nil {
		return nil, err
	}
	index, ok := files["/index.html"]
	if !ok {
		return nil, fmt.Errorf("web: index.html is missing from the build")
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", policy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		top, _, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
		switch top {
		case "metrics":
			// The router also has a /metrics page. Only a browser asks for HTML.
			h.Add("Vary", "Accept")
			if strings.Contains(r.Header.Get("Accept"), "text/html") {
				break
			}
			fallthrough
		case "api", "mcp", "livez", "readyz":
			api.ServeHTTP(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			h.Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		name := r.URL.Path
		f, ok := files[name]
		if !ok {
			// Only the router's own pages fall back. A missing script answered
			// with HTML would hide a broken release.
			if top == "assets" || strings.Contains(path.Base(name), ".") {
				h.Set("Cache-Control", "no-store")
				http.NotFound(w, r)
				return
			}
			name, f = "/index.html", index
		}
		switch {
		case top == "assets":
			h.Set("Cache-Control", "public, max-age=31536000, immutable")
		case top == "auth":
			// The sign-in callback carries a one-time code in its address.
			h.Set("Cache-Control", "no-store")
		default:
			h.Set("Cache-Control", "no-cache")
		}
		h.Set("ETag", f.etag)
		http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(f.body))
	}), nil
}
