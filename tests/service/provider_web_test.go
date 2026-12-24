//go:build integration

package service

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"charlotte/internal/analysis"
)

// The symptoms choose the outcome, so each case reaches its state through the real worker.
func syntheticModel(t *testing.T) string {
	answer, err := json.Marshal(analysis.Analysis{Summary: "SVC-A 送出失敗。",
		Facts: []analysis.Fact{{Statement: "SVC-A 收到申請。", EvidenceIDs: []string{"E1"}}},
		Hypotheses: []analysis.Hypothesis{{Cause: "後續服務可能沒有回應", SuspectedSystem: "SVC-B", Confidence: "中", Basis: "入口已受理",
			Support: []string{"E1"}, Against: []string{"E2"}, Counterpoint: "後續服務已有紀錄。"}},
		Gaps: []string{"合成缺口"}, NextSteps: []string{"核對申請狀態。"}, Questions: []string{"SVC-A 畫面是否顯示案號？"}, SuggestedReply: "我們正在確認申請結果。"})
	must(t, err)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil || r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer synthetic-credential" {
			t.Errorf("unexpected model request %s", r.URL.Path)
		}
		switch {
		case strings.Contains(string(body), "分析遭拒"):
			w.WriteHeader(400)
		case strings.Contains(string(body), "受理不明"):
			w.WriteHeader(502)
		default:
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{
				"finish_reason": "stop", "message": map[string]string{"content": string(answer)}}}})
		}
	}))
	t.Cleanup(server.Close)
	return server.URL + "/v1"
}

func TestProviderWorkbench(t *testing.T) {
	if os.Getenv("CHARLOTTE_BROWSER") != "1" {
		t.Skip("requires CHARLOTTE_BROWSER=1")
	}
	provider := analysis.Provider{Mode: analysis.ModeLLM, Endpoint: syntheticModel(t), Model: "synthetic", CredentialRef: "llm-main", TimeoutMs: 5000}
	corgi := analysis.Site{TenantID: t.Name(), Mode: analysis.ModeCorgi, Endpoint: "https://corgi.example.test", Project: "synthetic", Alias: "triage",
		CredentialRef: "corgi-main", Credential: "synthetic-corgi-credential"}
	sites, err := json.Marshal([]analysis.Site{{TenantID: t.Name(), Mode: provider.Mode, Endpoint: provider.Endpoint, Model: provider.Model,
		CredentialRef: provider.CredentialRef, Credential: "synthetic-credential"}, corgi})
	must(t, err)
	t.Setenv("CHARLOTTE_ANALYSIS_SITES", string(sites))
	t.Setenv("PROVIDER_ENDPOINT", provider.Endpoint)

	core := &chainSite{name: "core", scope: "core", match: "req-a", event: map[string]string{
		"timestamp": "2026-01-02T02:15:01Z", "traceId": "11111111111111111111111111111111", "service": "core", "eventId": "e3", "requestId": "req-a"}}
	base, password := setupLogAPI(t, "all", chainEntry("edge"), core)
	caseBrowser(t, base, password, "admin").patchSettings("enable", `"0"`, map[string]any{"provider": provider}, 200)
	alice := caseBrowser(t, base, password, "alice")
	for _, item := range []struct{ key, description, state string }{
		{"completed", "合成申請分析完成", "completed"},
		{"failed", "合成申請分析遭拒", "failed"},
		{"unknown", "合成申請受理不明", "unknown"},
		{"cancelled", "合成申請分析取消", "completed"},
	} {
		var d caseDetail
		alice.caseJSON(alice.caseRequest("/cases", "intake-"+item.key, "", map[string]any{
			"description": item.description, "systemId": "portal", "clues": map[string]string{"tracePrefix": "ab12cd", "occurredAt": chainTime},
		}), &d, 201)
		eventually(t, func() bool {
			var view struct {
				ProviderState string
				Run           chainRef
			}
			alice.caseJSON(alice.caseRequest("/cases/"+d.Record.ID+"/investigations/"+d.Record.RunID, "", "", nil), &view, 200)
			return view.ProviderState == item.state && view.Run.Progress == "completed"
		})
		if item.key == "cancelled" {
			// A chat completion cannot be cancelled remotely, so only this state is set directly.
			_, err := database(t).Exec(t.Context(), `UPDATE analyses SET state='cancelled',result=NULL WHERE tenant_id=$1 AND run_id=$2`, t.Name(), d.Record.RunID)
			must(t, err)
		}
	}
	workbench(t, "http://"+address(t), base, password, "provider.spec.ts")
}
