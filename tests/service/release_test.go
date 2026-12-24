//go:build integration

package service

import (
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

// CHARLOTTE_BIN must be built with -tags embedweb, as deploy/check.sh does.
func TestEmbeddedWorkbench(t *testing.T) {
	db := database(t)
	fetch := func(method, address string) (*http.Response, string) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, address, nil)
		must(t, err)
		res, err := http.DefaultClient.Do(req)
		must(t, err)
		defer res.Body.Close()
		body, err := io.ReadAll(res.Body)
		must(t, err)
		return res, string(body)
	}
	store := t.TempDir()
	attachments := `CHARLOTTE_ATTACHMENTS={"store":"file","path":"` + store + `","scanner":"format-only"}`
	api, _ := start(t, "api", 200, attachments)
	worker, _ := start(t, "worker", 200, attachments)

	home, body := fetch("GET", api+"/")
	script := regexp.MustCompile(`/assets/[^"]+\.js`).FindString(body)
	if home.StatusCode != 200 || script == "" {
		t.Fatalf("the binary has no workbench (%d), build it with -tags embedweb", home.StatusCode)
	}
	if csp := home.Header.Get("Content-Security-Policy"); csp == "" || strings.Contains(csp, "unsafe") || strings.Contains(body, "<style") {
		t.Errorf("unsafe page policy %q", csp)
	}
	for _, tc := range []struct {
		method, address string
		status          int
		cache           string
	}{
		{"GET", api + script, 200, "public, max-age=31536000, immutable"},
		{"HEAD", api + script, 200, "public, max-age=31536000, immutable"},
		{"GET", api + "/cases/some-id", 200, "no-cache"},
		{"GET", api + "/assets/", 404, "no-store"},
		{"GET", api + "/api/v1/unknown", 404, ""},
		{"GET", api + "/mcp", 405, ""},
		{"GET", worker + "/", 404, ""},
		{"GET", worker + script, 404, ""},
		{"GET", worker + "/api/v1/me", 404, ""},
	} {
		res, _ := fetch(tc.method, tc.address)
		if res.StatusCode != tc.status || res.Header.Get("Cache-Control") != tc.cache {
			t.Errorf("%s %s: got %d, cache %q", tc.method, res.Request.URL.Path, res.StatusCode, res.Header.Get("Cache-Control"))
		}
	}

	if os.Getenv("CHARLOTTE_BROWSER") != "1" {
		t.Skip("requires CHARLOTTE_BROWSER=1")
	}
	const password = "synthetic-smoke"
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	must(t, err)
	seed, err := os.ReadFile("../../deploy/smoke.sql")
	must(t, err)
	_, err = db.Exec(t.Context(), strings.ReplaceAll(string(seed), ":'hash'", "'"+string(hash)+"'"))
	must(t, err)
	state := t.TempDir()
	for _, step := range []string{"file", "trace"} {
		check := exec.Command("node", "../../deploy/smoke.mjs", step, state)
		check.Env = append(os.Environ(), "BASE_URL="+api, "SMOKE_PASSWORD="+password)
		check.Stdout, check.Stderr = os.Stdout, os.Stderr
		must(t, check.Run())
	}
}
