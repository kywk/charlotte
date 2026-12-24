//go:build integration

package service

import (
	"os"
	"testing"
)

func TestAccessibilityWorkbench(t *testing.T) {
	if os.Getenv("CHARLOTTE_BROWSER") != "1" {
		t.Skip("requires CHARLOTTE_BROWSER=1")
	}
	core := &chainSite{name: "core", scope: "core", match: "req-a", event: map[string]string{
		"timestamp": "2026-01-02T02:15:01Z", "traceId": "11111111111111111111111111111111",
		"service": "core", "eventId": "e3", "requestId": "req-a",
	}}
	base, password := setupLogAPI(t, "all", chainEntry("edge-a"), core)
	alice, dev := caseBrowser(t, base, password, "alice"), caseBrowser(t, base, password, "dev")
	var detail caseDetail
	alice.caseJSON(alice.caseRequest("/cases", "intake", "", map[string]any{
		"description": "合成無障礙案件", "systemId": "portal",
		"clues": map[string]string{"tracePrefix": "ab12cd", "occurredAt": chainTime},
	}), &detail, 201)
	var incident struct{ ID string }
	dev.caseJSON(dev.caseRequest("/incidents", "incident", "", map[string]any{"title": "合成異常"}), &incident, 201)
	dev.caseJSON(dev.caseRequest("/incidents/"+incident.ID+"/cases", "link", `"1"`,
		map[string]any{"caseIds": []string{detail.Record.ID}, "reason": "同一錯誤"}), nil, 200)
	workbench(t, "http://"+address(t), base, password, "accessibility.spec.ts")
}
