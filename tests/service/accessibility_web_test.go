//go:build integration

package service

import (
	"os"
	"strconv"
	"testing"
	"time"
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
	seedRoles(t, database(t))
	// A proposal from a resolved case, so that the article screen has something to show.
	var solved caseDetail
	alice.caseJSON(alice.caseRequest("/cases", "solved", "", map[string]any{"description": "合成已解決案件", "systemId": "portal"}), &solved, 201)
	for i, step := range []struct {
		path string
		body map[string]any
	}{
		{"/actions", map[string]any{"action": "claim"}},
		{"/replies", map[string]any{"channel": "phone", "body": "已說明", "confirmed": true, "contactedAt": time.Now().UTC().Format(time.RFC3339Nano)}},
		{"/actions", map[string]any{"action": "resolve", "reason": "合成"}},
	} {
		var next caseDetail
		alice.caseJSON(alice.caseRequest("/cases/"+solved.Record.ID+step.path, "solve-"+strconv.Itoa(i), solved.tag(), step.body), &next, 200, 201)
		solved = next
	}
	var article struct{ ID string }
	alice.caseJSON(alice.caseRequest("/knowledge", "propose", "", map[string]any{"caseId": solved.Record.ID, "title": "合成案例",
		"symptoms": "送出逾時", "confirmedCause": "合成原因", "solution": "合成解法", "audiences": []string{"desk"}}), &article, 201)
	t.Setenv("ARTICLE_ID", article.ID)
	workbench(t, "http://"+address(t), base, password, "accessibility.spec.ts")
}
