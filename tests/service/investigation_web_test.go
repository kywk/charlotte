//go:build integration

package service

import (
	"os"
	"testing"
)

func TestInvestigationWorkbench(t *testing.T) {
	if os.Getenv("CHARLOTTE_BROWSER") != "1" {
		t.Skip("requires CHARLOTTE_BROWSER=1")
	}

	// Two operations share a prefix. Only the first leads to the core event.
	late := chainEntry("edge-b")
	late.event["timestamp"] = "2026-01-02T02:15:20Z"
	late.event["traceId"] = "ab12cdff112233445566778899aabbcc"
	late.event["eventId"] = "e2"
	late.event["requestId"] = "req-b"
	core := &chainSite{name: "core", scope: "core", match: "req-a", event: map[string]string{
		"timestamp": "2026-01-02T02:15:01Z", "traceId": "11111111111111111111111111111111",
		"service": "core", "eventId": "e3", "requestId": "req-a",
	}}
	base, password := setupLogAPI(t, "all", chainEntry("edge-a"), late, core)
	alice := caseBrowser(t, base, password, "alice")
	for _, role := range []string{"alice", "dev"} {
		var detail caseDetail
		alice.caseJSON(alice.caseRequest("/cases", "intake-"+role, "", map[string]any{
			"description": "合成申請送出失敗 " + role, "systemId": "portal",
			"clues": map[string]string{"tracePrefix": "ab12cd", "occurredAt": chainTime},
		}), &detail, 201)
	}
	workbench(t, "http://"+address(t), base, password, "investigation.spec.ts")
}
