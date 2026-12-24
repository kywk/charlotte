//go:build integration && faultrelease

package service

import (
	"charlotte/internal/analysis"
	"charlotte/internal/routing"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"
)

// Run inside fixtures.raggle.release while all four published bundles and
// the restricted reader still exist. The web rollout has already rolled back.
func TestFaultReleaseC60(t *testing.T) {
	var commits map[string]string
	must(t, json.Unmarshal([]byte(os.Getenv("CHARLOTTE_TEST_COMMITS")), &commits))
	t.Setenv("CHARLOTTE_FAULT_TENANTS", t.Name())
	t.Setenv("CHARLOTTE_FAULT_LABELS", `{"TestFaultReleaseC60":{"alpha":"受理","beta":"申請","gamma":"驗證"}}`)
	agent := &agentDouble{mode: analysis.ModeLLM}
	agent.serve(t)
	p := agent.provider
	sitesJSON, err := json.Marshal([]analysis.Site{{TenantID: t.Name(), Mode: p.Mode, Model: p.Model, Endpoint: p.Endpoint, CredentialRef: p.CredentialRef, Credential: agent.credential("main")}})
	must(t, err)
	t.Setenv("CHARLOTTE_ANALYSIS_SITES", string(sitesJSON))
	var sites []*chainSite
	for i, name := range []string{"web", "alpha", "beta", "gamma"} {
		site := chainEntry(name)
		for k, v := range map[string]string{"service": name, "eventId": name, "spanId": name, "parentSpanId": []string{"", "web", "alpha", "beta"}[i], "failureKind": []string{"report", "wrapper", "wrapper", "exception"}[i], "causeSpanId": []string{"alpha", "beta", "gamma", ""}[i], "operation": name + ":POST /demo/widgets/search", "outcome": "error"} {
			site.event[k] = v
		}
		if name == "gamma" {
			site.event["errorCode"] = "E-17"
		}
		if name == "web" {
			site.event["operation"] = "web:feature/claims%2Findex"
		}
		sites = append(sites, site)
	}
	base, password := setupLogAPI(t, "all", sites...)
	alice, dev, admin := caseBrowser(t, base, password, "alice"), caseBrowser(t, base, password, "dev"), caseBrowser(t, base, password, "admin")
	dev.http.Timeout = 15 * time.Second
	interval := routing.Interval{Start: time.Now().UTC().Add(-time.Hour), End: time.Now().UTC().Add(time.Hour)}
	rule := routing.Rule{Interval: interval, Environment: "test", Kind: "operation", Key: "gamma:POST /demo/widgets/search", Team: "desk"}
	putRoute(admin, "directory", "dir", 0, map[string]any{"rules": []routing.Rule{rule}}, 200)
	putRoute(admin, "rotations", "shift", 1, map[string]any{"shifts": []routing.Shift{{Interval: interval, Zone: "UTC", Team: "desk", Member: "dev"}}}, 200)
	for i, key := range []string{"offline", "online"} {
		if i == 1 {
			admin.patchSettings("provider", `"0"`, map[string]any{"provider": p}, 200)
		}
		start := time.Now()
		var d caseDetail
		alice.caseJSON(alice.caseRequest("/cases", key, "", map[string]any{"description": "合成取證", "systemId": "portal", "clues": map[string]string{"tracePrefix": "ab12cd", "occurredAt": chainTime}}), &d, 201)
		path := "/cases/" + d.Record.ID
		eventually(t, func() bool {
			var detail caseDetail
			alice.caseJSON(alice.caseRequest(path, "", "", nil), &detail, 200)
			return detail.Record.Progress == "completed"
		})
		var run analysisRun
		dev.caseJSON(dev.caseRequest(path+"/investigations/"+d.Record.RunID, "", "", nil), &run, 200)
		if len(agent.received()) != i || i == 1 && run.ProviderState != "completed" {
			t.Fatal(run.ProviderState)
		}
		seen := map[string]bool{}
		raised := false
		for _, e := range run.Evidence {
			if e.Deployment != nil && e.Deployment.Commit == commits[e.Service] {
				seen[e.Service] = true
			}
			if e.Service == "gamma" && e.Location != nil && e.Location.Commit == commits["gamma"] && e.Basis == "raises · 同版 CodeGraph" {
				raised = true
			}
		}
		if len(seen) != 4 || !raised {
			t.Fatal(seen, run.Gaps)
		}
		var preview struct {
			Token, Team string
			Manual      bool
			CaseVersion int
		}
		alice.caseJSON(alice.caseRequest(path+"/routing", "", "", nil), &preview, 200)
		if preview.Manual || preview.Team != "desk" {
			t.Fatal(preview)
		}
		located := time.Now()
		alice.caseJSON(alice.caseRequest(path+"/pages", "confirm-"+key, fmt.Sprintf(`"%d"`, preview.CaseVersion), map[string]string{"reason": "已核對", "token": preview.Token}), nil, 200)
		var pages []struct {
			ID      string
			Version int
			Sent    bool
		}
		eventually(t, func() bool {
			dev.caseJSON(dev.caseRequest(path+"/pages", "", "", nil), &pages, 200)
			return len(pages) == 1 && pages[0].Sent
		})
		sent := time.Now()
		dev.caseJSON(dev.caseRequest(path+"/pages/"+pages[0].ID+"/claim", "claim-"+key, fmt.Sprintf(`"%d"`, pages[0].Version), map[string]string{}), nil, 200)
		var count int
		must(t, database(t).QueryRow(t.Context(), `SELECT count(*) FROM notifications WHERE tenant_id=$1 AND case_id=$2 AND kind='fault_page'`, t.Name(), d.Record.ID).Scan(&count))
		if count != 1 {
			t.Fatal(count)
		}
		t.Logf("%s locate=%s notify=%s claim=%s", key, located.Sub(start), sent.Sub(located), time.Since(sent))
	}
}
