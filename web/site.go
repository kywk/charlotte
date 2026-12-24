// Package web serves the built Vue workbench from the API's own origin.
package web

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"
)

// Vue sets styles through the CSSOM, which needs no 'unsafe-inline'.
const policy = "default-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

type file struct {
	body []byte
	etag string
	// Written by the build next to the original, keyed by content coding.
	packed map[string]file
}

// Best first. The build writes one sibling file for each of them.
var codings = []struct{ name, suffix string }{{"br", ".br"}, {"gzip", ".gz"}}

func load(body []byte) file {
	return file{body: body, etag: fmt.Sprintf(`"%x"`, sha256.Sum256(body))}
}

// accepts reads one Accept-Encoding header. A weight of zero is a refusal.
func accepts(header, coding string) bool {
	for item := range strings.SplitSeq(header, ",") {
		name, params, _ := strings.Cut(item, ";")
		if !strings.EqualFold(strings.TrimSpace(name), coding) {
			continue
		}
		weight, found := strings.CutPrefix(strings.ToLower(strings.TrimSpace(params)), "q=")
		if !found {
			return true
		}
		q, err := strconv.ParseFloat(weight, 64)
		return err == nil && q > 0
	}
	return false
}

func handler(api http.Handler, dist fs.FS) (http.Handler, error) {
	files := map[string]file{}
	err := fs.WalkDir(dist, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		body, err := fs.ReadFile(dist, name)
		files["/"+name] = load(body)
		return err
	})
	if err != nil {
		return nil, err
	}
	for name, f := range files {
		for _, c := range codings {
			packed, ok := files[name+c.suffix]
			if !ok {
				continue
			}
			if f.packed == nil {
				f.packed = map[string]file{}
			}
			f.packed[c.name] = packed
			files[name] = f
			// Only served as the coding of its original, never by its own address.
			delete(files, name+c.suffix)
		}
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
		case "api", "mcp", "livez", "readyz", "metrics":
			api.ServeHTTP(w, r)
			return
		}
		// Telemetry names requests after the pattern, never the address.
		r.Pattern = "/"
		if top == "assets" {
			r.Pattern = "/assets/"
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
		if f.packed != nil {
			h.Add("Vary", "Accept-Encoding")
			for _, c := range codings {
				if packed, ok := f.packed[c.name]; ok && accepts(r.Header.Get("Accept-Encoding"), c.name) {
					h.Set("Content-Encoding", c.name)
					// Without this the type would be sniffed from compressed bytes.
					h.Set("Content-Type", mime.TypeByExtension(path.Ext(name)))
					f = packed
					break
				}
			}
		}
		h.Set("ETag", f.etag)
		http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(f.body))
	}), nil
}
