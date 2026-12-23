//go:build integration

package service

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
)

type client struct {
	t     *testing.T
	http  *http.Client
	api   string
	token string
}

func browser(t *testing.T, base string) client {
	jar, err := cookiejar.New(nil)
	must(t, err)
	return client{t: t, api: base + "/api/v1", http: &http.Client{
		Jar: jar, Timeout: 5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

type response struct {
	UserID                      string
	TenantID                    string
	TeamIDs, Roles, Permissions []string
	ID                          string
	Active                      bool
	Version                     int
	Items                       []struct{ ID, Name string }
	NextCursor                  string
}

func (c client) request(method, path string, want int, data any, headers ...string) response {
	c.t.Helper()
	var body bytes.Buffer
	if data != nil {
		must(c.t, json.NewEncoder(&body).Encode(data))
	}
	req, err := http.NewRequest(method, c.api+path, &body)
	must(c.t, err)
	req.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	} else {
		req.Header.Set("X-Charlotte-CSRF", "1")
	}
	for i := 0; i < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	res, err := c.http.Do(req)
	must(c.t, err)
	defer res.Body.Close()
	if res.StatusCode != want {
		c.t.Fatalf("%s %s: status %d, want %d", method, req.URL.Path, res.StatusCode, want)
	}
	if want >= 400 {
		var p struct {
			Status                 int
			Code, Title, RequestID string
		}
		must(c.t, json.NewDecoder(res.Body).Decode(&p))
		if p.Status != want || p.Code == "" || p.Title == "" || p.RequestID == "" || !strings.HasPrefix(res.Header.Get("Content-Type"), "application/problem+json") {
			c.t.Fatalf("%s: incomplete Problem", req.URL.Path)
		}
		return response{}
	}
	var result response
	if want != 204 {
		must(c.t, json.NewDecoder(res.Body).Decode(&result))
	}
	if result.Version > 0 && res.Header.Get("ETag") == "" {
		c.t.Error("member response missing ETag")
	}
	return result
}

func (c client) redirect(location string) *url.URL {
	c.t.Helper()
	res, err := c.http.Get(location)
	must(c.t, err)
	defer res.Body.Close()
	if res.StatusCode != 302 {
		c.t.Fatalf("expected redirect, got %d", res.StatusCode)
	}
	u, err := res.Location()
	must(c.t, err)
	return u
}

func TestC29(t *testing.T) {
	origin := "http://" + address(t)
	provider := issuer(t, origin+"/auth/callback")
	data := provision(t, provider)
	base, _ := start(t, "api", 200, "CHARLOTTE_ORIGIN="+origin,
		"CHARLOTTE_OIDC_ISSUER="+provider, "CHARLOTTE_OIDC_CLIENT_ID=workbench", "CHARLOTTE_OIDC_CLIENT_SECRET="+data.password)
	west, east, admin := browser(t, base), browser(t, base), browser(t, base)
	login := map[string]string{"tenant": "west", "username": "alex", "password": data.password}
	west.request("POST", "/auth/login", 403, login, "X-Charlotte-CSRF", "")
	local := west.request("POST", "/auth/login", 200, login)
	login["tenant"] = "east"
	browser(t, base).request("POST", "/auth/login", 401, login)
	auth := east.redirect(east.api + "/auth/oidc/start?tenant=east")
	if !strings.HasPrefix(auth.String(), provider+"/authorize?") {
		t.Fatal("unexpected provider")
	}
	cb := east.redirect(auth.String())
	path := "/auth/oidc/callback?" + cb.RawQuery
	// A callback cannot be transferred to a different browser.
	browser(t, base).request("GET", path, 401, nil)
	sso := east.request("GET", path, 200, nil)
	east.request("GET", path, 401, nil)
	if local.UserID != "local-alex" || sso.UserID != "enterprise-alex" || local.TenantID != "west" || sso.TenantID != "east" {
		t.Fatal("wrong same-name identity mapping")
	}
	for _, tc := range []struct {
		c            client
		team, system string
	}{{west, "客服一組", "申請系統"}, {east, "工程一組", "查詢系統"}} {
		for p, name := range map[string]string{"/teams": tc.team, "/systems": tc.system} {
			got := tc.c.request("GET", p, 200, nil)
			if len(got.Items) != 1 || got.Items[0].Name != name {
				t.Fatalf("%s: wrong visibility: %v", p, got.Items)
			}
		}
	}
	west.request("GET", "/members", 403, nil)
	bearer := browser(t, base)
	bearer.token = data.bearer
	if p := bearer.request("GET", "/me", 200, nil).Permissions; !slices.Contains(p, "cases:read") || slices.Contains(p, "members:manage") {
		t.Fatal("bearer must be limited by the current role")
	}
	login["tenant"], login["username"] = "west", "admin"
	manager := admin.request("POST", "/auth/login", 200, login)
	if !slices.Contains(manager.Permissions, "members:manage") || slices.Contains(manager.Permissions, "cases:read") {
		t.Fatal("administration does not grant case access")
	}
	admin.request("GET", "/members/e1", 404, nil)
	admin.request("GET", "/systems", 403, nil)
	report := west.createCase()
	east.request("GET", "/cases/"+report.Record.ID, 404, nil)
	admin.request("GET", "/cases", 403, nil)
	bearer.request("POST", "/cases", 403, map[string]string{"description": "限讀"}, "Idempotency-Key", "readonly")
	page := admin.request("GET", "/members?limit=1", 200, nil)
	if len(page.Items) != 1 || page.NextCursor == "" {
		t.Fatal("missing member page")
	}
	next := admin.request("GET", "/members?limit=1&cursor="+url.QueryEscape(page.NextCursor), 200, nil)
	if len(next.Items) != 1 || page.Items[0].ID == next.Items[0].ID || next.NextCursor != "" {
		t.Fatal("member pagination escaped tenant or repeated a result")
	}
	member := map[string]any{"principalId": "new-user", "teamIds": []string{"desk"}, "roles": []string{"reviewer"}, "active": true}
	admin.request("POST", "/members", 403, member, "Idempotency-Key", "create-reviewer", "X-Charlotte-CSRF", "")
	create := func(want int) response {
		return admin.request("POST", "/members", want, member, "Idempotency-Key", "create-reviewer")
	}
	if id := create(201).ID; id == "" || create(201).ID != id {
		t.Fatal("duplicate membership")
	}
	member["active"] = false
	create(409)
	disable := func(key string, want int) {
		admin.request("PATCH", "/members/w1", want, map[string]bool{"active": false}, "Idempotency-Key", key, "If-Match", `"1"`)
	}
	disable("stop", 200)
	disable("stop", 200)
	disable("stale", 412)
	west.request("GET", "/me", 401, nil)
	bearer.request("GET", "/systems", 401, nil)
	admin.request("PATCH", "/members/w1", 200, map[string]bool{"active": true}, "Idempotency-Key", "allow", "If-Match", `"2"`)
	west.request("GET", "/teams", 401, nil)
	east.request("GET", "/me", 200, nil)
	u, _ := url.Parse(east.api + "/me")
	stale := browser(t, base)
	stale.http.Jar.SetCookies(u, east.http.Jar.Cookies(u))
	east.request("POST", "/auth/logout", 204, nil)
	stale.request("GET", "/me", 401, nil)
	var created, updated int
	must(t, database(t).QueryRow(t.Context(), `SELECT count(*) FILTER (WHERE action='createMember'),
		count(*) FILTER (WHERE action='updateMember' AND resource_id='w1')
		FROM audit_events WHERE tenant_id='west' AND principal_id='supervisor' AND result='success'`).Scan(&created, &updated))
	if created != 1 || updated != 2 {
		t.Fatalf("expected one creation and two changes, got %d and %d", created, updated)
	}
	if os.Getenv("CHARLOTTE_BROWSER") == "1" {
		t.Run("Workbench", func(t *testing.T) { workbench(t, origin, base, data.password, "access.spec.ts") })
	}
}

func TestBatch2Workbench(t *testing.T) {
	if os.Getenv("CHARLOTTE_BROWSER") != "1" {
		t.Skip("requires CHARLOTTE_BROWSER=1")
	}
	base, password := setupCases(t)
	workbench(t, "http://"+address(t), base, password, "cases.spec.ts")
}

func workbench(t *testing.T, origin, api, password, spec string) {
	_, port, err := net.SplitHostPort(strings.TrimPrefix(origin, "http://"))
	must(t, err)
	vite := exec.Command("node", "node_modules/vite/bin/vite.js", "--host", "127.0.0.1", "--port", port, "--strictPort")
	vite.Dir = "../../web"
	vite.Env = append(os.Environ(), "CHARLOTTE_PROXY="+api)
	vite.Stdout, vite.Stderr = os.Stdout, os.Stderr
	must(t, vite.Start())
	defer func() { _ = vite.Process.Kill(); _ = vite.Wait() }()
	eventually(t, func() bool {
		resp, err := http.Get(origin)
		if err != nil {
			return false
		}
		defer resp.Body.Close()
		_, err = io.Copy(io.Discard, resp.Body)
		return err == nil && resp.StatusCode == 200
	})
	check := exec.Command("npm", "run", "e2e", "--", spec)
	check.Dir = vite.Dir
	check.Env = append(os.Environ(), "BASE_URL="+origin, "DEMO_PASSWORD="+password)
	check.Stdout, check.Stderr = os.Stdout, os.Stderr
	must(t, check.Run())
}
