//go:build integration

package service

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"charlotte/internal/analysis"
)

func (c client) patchSettings(key, tag string, body map[string]any, want int) string {
	c.t.Helper()
	req := c.caseRequest("/settings", key, tag, body)
	req.Method = http.MethodPatch
	res, err := c.http.Do(req)
	must(c.t, err)
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	must(c.t, err)
	if res.StatusCode != want {
		c.t.Fatalf("PATCH /settings %s: %d %s, want %d", key, res.StatusCode, raw, want)
	}
	return string(raw)
}

func TestProviderSettings(t *testing.T) {
	provider := analysis.Provider{Mode: analysis.ModeLLM, Endpoint: "https://llm.example.test/v1", Model: "synthetic", CredentialRef: "llm-main", TimeoutMs: 1000}
	sites, err := json.Marshal([]analysis.Site{{TenantID: t.Name(), Mode: provider.Mode, Endpoint: provider.Endpoint, Model: provider.Model,
		CredentialRef: provider.CredentialRef, Credential: "synthetic-credential"}})
	must(t, err)
	t.Setenv("CHARLOTTE_ANALYSIS_SITES", string(sites))
	base, password := setupCaseAPI(t, "api")
	admin, alice, bob := caseBrowser(t, base, password, "admin"), caseBrowser(t, base, password, "alice"), caseBrowser(t, base, password, "bob")

	denied := provider
	denied.Model = "other"
	if body := admin.patchSettings("denied", `"0"`, map[string]any{"provider": denied}, 422); !strings.Contains(body, "provider_not_authorized") {
		t.Fatalf("unapproved provider: %s", body)
	}
	admin.patchSettings("credential", `"0"`, map[string]any{"provider": map[string]any{"mode": "llm", "credential": "x"}}, 400)
	alice.patchSettings("lead", `"0"`, map[string]any{"provider": provider}, 403)
	alice.patchSettings("lead-off", `"0"`, map[string]any{"provider": nil}, 403)
	bob.patchSettings("support", `"0"`, map[string]any{"provider": provider}, 403)

	body := admin.patchSettings("enable", `"0"`, map[string]any{"provider": provider}, 200)
	if !strings.Contains(body, provider.Endpoint) || strings.Contains(body, "synthetic-credential") {
		t.Fatalf("enabled provider: %s", body)
	}
	// A lead's own change keeps the provider without revealing it.
	if body = alice.patchSettings("lead-limit", `"1"`, map[string]any{"maxCalls": 8}, 200); strings.Contains(body, "provider") {
		t.Fatalf("lead saw the provider: %s", body)
	}
	for _, reader := range []struct {
		client
		visible bool
	}{{admin, true}, {alice, false}} {
		var view struct{ Settings map[string]any }
		reader.caseJSON(reader.caseRequest("/settings", "", "", nil), &view, 200)
		if _, ok := view.Settings["provider"]; ok != reader.visible {
			t.Fatalf("provider visible=%v, want %v", ok, reader.visible)
		}
	}
	if body = admin.patchSettings("disable", `"2"`, map[string]any{"provider": nil}, 200); strings.Contains(body, "provider") {
		t.Fatalf("disabled provider: %s", body)
	}
}
