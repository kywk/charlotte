//go:build integration && knowledge

package service

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestVersionEvidence(t *testing.T) {
	adapter, err := filepath.Abs("../../adapters/knowledge.py")
	must(t, err)
	if container := os.Getenv("CHARLOTTE_TEST_ADAPTER"); container != "" {
		adapter = container
	}
	config := os.Getenv("CHARLOTTE_TEST_BINDING")
	if !filepath.IsAbs(config) {
		t.Fatal("run with fixtures.dogstack.versions")
	}
	t.Setenv("CHARLOTTE_KNOWLEDGE_ADAPTER", adapter)
	t.Setenv("CHARLOTTE_KNOWLEDGE_CONFIG", config)
	const occurred = "2026-01-02T14:03:00+08:00"
	portal := chainEntry("portal")
	portal.match = "E-17"
	portal.event["errorCode"], portal.event["timestamp"] = portal.match, occurred
	core := &chainSite{name: "core", scope: "core", match: "req-a", event: map[string]string{
		"timestamp": "2026-01-02T06:03:01Z", "traceId": "11111111111111111111111111111111",
		"service": "core", "eventId": "c1", "requestId": "req-a", "errorCode": portal.match}}
	base, password := setupLogAPI(t, "all", portal, core)
	alice, dev := caseBrowser(t, base, password, "alice"), caseBrowser(t, base, password, "dev")
	dev.http.Timeout = 12 * time.Second
	var detail caseDetail
	alice.caseJSON(alice.caseRequest("/cases", "versions", "", map[string]any{
		"description": "事發版本驗收", "systemId": "portal",
		"clues": map[string]string{"errorCode": portal.match, "occurredAt": occurred},
	}), &detail, 201)
	c := chainCase{dev, alice, "/cases/" + detail.Record.ID, detail.Record.RunID}
	run, _ := c.wait(t, "downstream", "complete")
	entry, target := run.eventID(t, portal), run.eventID(t, core)
	run.link(t, entry, target, "requestId")
	for id, sha := range map[string]string{entry: strings.Repeat("1", 40), target: strings.Repeat("3", 40)} {
		var deployed, raised, converted, sent bool
		for _, proof := range run.Evidence {
			if proof.ID == entry && (proof.Origins[0].OriginalTime != occurred || proof.At.UTC().Format(time.RFC3339) != "2026-01-02T06:03:00Z") {
				t.Fatal("entry timestamp or original offset was lost")
			}
			if !slices.Contains(proof.RelatedIDs, id) {
				continue
			}
			if d := proof.Deployment; d != nil {
				deployed = d.Commit == sha && d.Status == "complete"
			}
			if l := proof.Location; l != nil {
				if l.Commit != sha || !strings.HasSuffix(l.File, "WidgetController.java") || l.Line < 1 {
					t.Fatalf("wrong release or location: %+v", l)
				}
				raised = raised || strings.Contains(proof.Basis, "raises")
				converted = converted || strings.Contains(proof.Summary, "IllegalArgumentException")
				sent = sent || strings.Contains(proof.Summary, "demo.items")
			}
		}
		if !deployed || !raised || !converted || !sent || !strings.Contains(strings.Join(run.Gaps, " "), "動態目標") {
			t.Fatalf("missing version proof for %s, deployment=%v raises=%v conversion=%v send=%v gaps=%v", id, deployed, raised, converted, sent, run.Gaps)
		}
	}
	path := c.path + "/investigations/" + c.runID
	var support chainRun
	alice.caseJSON(alice.caseRequest(path, "", "", nil), &support, 200)
	if len(support.Evidence)+len(support.Gaps) != 0 {
		t.Fatal("technical evidence exposed to support")
	}
	if os.Getenv("CHARLOTTE_BROWSER") == "1" {
		workbench(t, "http://"+address(t), base, password, "versions.spec.ts")
	}
	// Removing the private binding must also take effect on an already completed run.
	must(t, os.Rename(config, config+".offline"))
	defer func() { must(t, os.Rename(config+".offline", config)) }()
	var reread chainRun
	dev.caseJSON(dev.caseRequest(path, "", "", nil), &reread, 200)
	reread.eventID(t, portal)
	for _, proof := range reread.Evidence {
		if proof.Location != nil || proof.Deployment != nil {
			t.Fatal("stale version evidence returned")
		}
	}
}
