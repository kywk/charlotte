//go:build integration

package service

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"charlotte/internal/analysis"
	"charlotte/internal/investigation"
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

// The adapter stands in for dogstack. It returns one location per event unless
// the viewer is listed in the revoked file next to its config.
const locationAdapter = `#!/usr/bin/env python3
import json, sys
from pathlib import Path
request = json.load(sys.stdin)
revoked = Path(sys.argv[1]).read_text().split()
references = []
if request["viewer"] not in revoked:
    commit = "a" * 40
    for event in request["events"]:
        references.append({"event": event["id"], "summary": "合成版本", "basis": "部署時段",
            "deployment": {"status": "complete", "commit": commit, "startedAt": "2026-01-01T00:00:00Z"}})
        references.append({"event": event["id"], "summary": "合成位置", "basis": "堆疊符號",
            "location": {"service": event["service"], "commit": commit, "digest": "sha256:" + "b" * 64,
                "snapshotRef": "dogstack:" + event["service"] + ":" + commit, "file": "src/secret.go", "line": 7, "symbol": "Submit"}})
print(json.dumps({"references": references, "gaps": []}))
`

func TestAnalysisProjection(t *testing.T) {
	dir := t.TempDir()
	adapter, revoked := filepath.Join(dir, "adapter.py"), filepath.Join(dir, "revoked")
	must(t, os.WriteFile(adapter, []byte(locationAdapter), 0o700))
	must(t, os.WriteFile(revoked, nil, 0o600))
	t.Setenv("CHARLOTTE_KNOWLEDGE_ADAPTER", adapter)
	t.Setenv("CHARLOTTE_KNOWLEDGE_CONFIG", revoked)

	entry := chainEntry("edge")
	core := &chainSite{name: "core", scope: "core", match: "req-a", event: map[string]string{
		"timestamp": "2026-01-02T02:15:01Z", "traceId": "11111111111111111111111111111111", "service": "core", "eventId": "e3", "requestId": "req-a"}}
	base, password := setupLogAPI(t, "all", entry, core)
	c := chainCase{dev: caseBrowser(t, base, password, "dev"), alice: caseBrowser(t, base, password, "alice")}
	var d caseDetail
	c.alice.caseJSON(c.alice.caseRequest("/cases", "intake", "", map[string]any{
		"description": "送出申請時失敗", "systemId": "portal", "clues": map[string]string{"tracePrefix": "ab12cd", "occurredAt": chainTime},
	}), &d, 201)
	c.path, c.runID = "/cases/"+d.Record.ID, d.Record.RunID
	run, _ := c.wait(t, "downstream", "complete")
	var citedEvent, citedLocation investigation.Evidence
	for _, e := range run.Evidence {
		if e.Service != "portal" {
			continue
		}
		switch e.Kind {
		case "event":
			citedEvent = e
		case "location":
			citedLocation = e
		}
	}
	if citedEvent.ID == "" || citedLocation.ID == "" {
		t.Fatalf("missing evidence: %+v", run.Evidence)
	}
	cite := func(e investigation.Evidence) analysis.Citation {
		return analysis.Citation{EvidenceID: e.ID, Kind: e.Kind, Outcome: e.Outcome, Digest: analysis.DigestOf(e)}
	}
	manifest := analysis.Manifest{Evidence: map[string]analysis.Citation{"E1": cite(citedEvent), "L1": cite(citedLocation)},
		Services: map[string]string{"SVC-A": "portal"}}
	answer := analysis.Analysis{Summary: "SVC-A 送出失敗。", Facts: []analysis.Fact{{Statement: "SVC-A 收到申請。", EvidenceIDs: []string{"E1"}}},
		Hypotheses: []analysis.Hypothesis{{Cause: "受限分支拋錯", SuspectedSystem: "SVC-A", Confidence: "中", Basis: "位置相符",
			Support: []string{"E1", "L1"}, Against: []string{}}},
		Gaps: []string{"合成缺口"}, NextSteps: []string{"核對申請狀態。"}, SuggestedReply: "我們正在確認申請結果。"}

	db := database(t)
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := db.Exec(t.Context(), query, append([]any{t.Name(), c.runID}, args...)...)
		must(t, err)
	}
	// Stand in for the worker, which owns these rows.
	exec(`INSERT INTO analyses(tenant_id,run_id,case_id,round,job_id,actor_id,actor_version,provider,state,packet,manifest,sent_at,deadline)
 SELECT tenant_id,id,case_id,1,job_id,actor_id,actor_version,'{}','unknown','{}',$3,now(),now() FROM investigations WHERE tenant_id=$1 AND id=$2`, manifest)
	path := c.path + "/investigations/" + c.runID
	read := func(who client) (string, map[string]any) {
		t.Helper()
		var view map[string]any
		who.caseJSON(who.caseRequest(path, "", "", nil), &view, 200)
		raw, err := json.Marshal(view)
		must(t, err)
		return string(raw), view
	}

	for _, state := range []struct{ value, progress, next string }{
		{"unknown", "completed", "不會自動重送"}, {"failed", "completed", "時間線"},
		{"cancelled", "completed", "重新調查"},
		{"running", "analyzing", "正在分析"}, {"pending", "verifying", "正在核對"},
	} {
		// A stored result must stay hidden until its round has completed.
		exec(`UPDATE analyses SET state=$3,result=$4 WHERE tenant_id=$1 AND run_id=$2`, state.value, answer)
		exec(`UPDATE investigations SET progress=$3 WHERE tenant_id=$1 AND id=$2`, state.progress)
		raw, view := read(c.dev)
		if view["providerState"] != state.value || !strings.Contains(view["nextStep"].(string), state.next) || view["analysis"] != nil {
			t.Fatalf("%s: %s", state.value, raw)
		}
		if !strings.Contains(raw, "secret.go") || len(view["candidates"].([]any)) != 1 || len(view["coverage"].([]any)) != 2 {
			t.Fatalf("%s hides the investigation: %s", state.value, raw)
		}
		if raw, view = read(c.alice); view["providerState"] != state.value || strings.Contains(raw, "SVC-A") || strings.Contains(raw, "portal 送出失敗") {
			t.Fatalf("%s for support: %s", state.value, raw)
		}
	}

	exec(`UPDATE investigations SET progress='completed' WHERE tenant_id=$1 AND id=$2`)
	exec(`UPDATE analyses SET state='completed' WHERE tenant_id=$1 AND run_id=$2`)
	raw, view := read(c.dev)
	if view["analysis"] == nil || !strings.Contains(raw, "受限分支拋錯") || strings.Contains(raw, `"L1"`) || strings.Contains(raw, "SVC-A") {
		t.Fatalf("engineer: %s", raw)
	}
	support := func(applied bool) {
		t.Helper()
		raw, view := read(c.alice)
		for _, field := range []string{"analysis", "evidence", "gaps"} {
			if view[field] != nil {
				t.Fatalf("support saw %s: %s", field, raw)
			}
		}
		for _, hidden := range []string{"secret.go", citedEvent.ID, citedLocation.ID, `"E1"`, "SVC-A", "受限分支", "合成缺口", "sources"} {
			if strings.Contains(raw, hidden) {
				t.Fatalf("support saw %q: %s", hidden, raw)
			}
		}
		if strings.Contains(raw, "portal 送出失敗") != applied || view["assessment"].(map[string]any)["preliminary"] != true {
			t.Fatalf("support applied=%v: %s", applied, raw)
		}
	}
	support(true)
	if os.Getenv("CHARLOTTE_BROWSER") == "1" {
		workbench(t, "http://"+address(t), base, password, "analysis.spec.ts")
	}

	// Revoking the engineer hides the location but not what the investigator verified.
	must(t, os.WriteFile(revoked, []byte(t.Name()+"-dev"), 0o600))
	raw, view = read(c.dev)
	if strings.Contains(raw, "secret.go") || strings.Contains(raw, citedLocation.ID) || strings.Contains(raw, "受限分支") ||
		strings.Contains(raw, "portal 送出失敗") || !strings.Contains(raw, "portal 收到申請") || view["analysis"] == nil {
		t.Fatalf("revoked engineer: %s", raw)
	}
	support(true)
	must(t, os.WriteFile(revoked, []byte(t.Name()+"-alice"), 0o600))
	support(false)
	must(t, os.WriteFile(revoked, nil, 0o600))

	stale := manifest.Evidence["E1"]
	stale.Digest = "changed"
	exec(`UPDATE analyses SET manifest=jsonb_set(manifest,'{evidence,E1}',$3) WHERE tenant_id=$1 AND run_id=$2`, stale)
	if raw, _ = read(c.dev); strings.Contains(raw, "portal 收到申請") || strings.Contains(raw, "受限分支") {
		t.Fatalf("changed evidence still supports conclusions: %s", raw)
	}
	support(false)
	exec(`UPDATE analyses SET manifest=$3 WHERE tenant_id=$1 AND run_id=$2`, manifest)

	// A later revision keeps the round's state but no longer applies its result.
	c.alice.caseJSON(c.alice.caseRequest(c.path+"/investigations", "supplement", c.alice.readCase(c.path).tag(), map[string]any{
		"reason": "補充線索", "previousRunId": c.runID, "clues": map[string]string{"screen": "申請頁"},
	}), nil, 202)
	if raw, view = read(c.dev); view["providerState"] != "completed" || view["analysis"] != nil {
		t.Fatalf("superseded revision: %s", raw)
	}
}
