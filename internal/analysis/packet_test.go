package analysis

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	"charlotte/internal/investigation"
)

func TestC6Packet(t *testing.T) {
	at := time.Unix(200, 0)
	origin := investigation.Origin{SourceID: "main", DocumentID: "private-doc"}
	entry := investigation.Evidence{Kind: "event", ID: "private-1", Service: "demo-web", At: at, Outcome: "error", Origins: []investigation.Origin{origin}, Summary: "demo-web E42"}
	earlier := investigation.Evidence{Kind: "event", ID: "private-2", Service: "demo-core", At: at.Add(-30 * time.Millisecond), Outcome: "timeout", Summary: "demo-core req-DEMO 逾時"}
	later := investigation.Evidence{Kind: "event", ID: "private-3", Service: "demo-core", At: at.Add(3 * time.Second), Outcome: "ok", Summary: "重試成功"}
	r := investigation.Report{SelectedID: "selected", Entries: map[string]investigation.Result{"main": {Events: []investigation.Event{{Origin: origin, TraceID: "traceXYZ", Keys: map[string]string{"requestId": "REQ-demo"}}}}},
		Evidence: []investigation.Evidence{later, entry, {Kind: "link"}, earlier}, Coverage: []investigation.Coverage{{Coverage: "complete"}, {Coverage: "partial"}}, Gaps: []string{"Demo-Core 缺少 TRACEraf@example.org"}}
	loc := investigation.Evidence{ID: "private-l", Kind: "location", RelatedIDs: []string{entry.ID}, At: at, Summary: "private-file.go demo-web private-revision", Basis: "堆疊符號", Location: &investigation.Location{Service: entry.Service, Commit: "private-revision", SnapshotRef: "private-ref", Digest: "private-digest", File: "private-file.go", Line: 3, Symbol: "private-func"}}
	other := loc
	other.RelatedIDs = []string{"not-selected"}
	knowledge := []investigation.Evidence{loc, other, {Kind: "deployment"}}
	p, m := BuildPacket("TRACExyz Demo-Web 前綴 AB12CD 出錯", []string{"ab12cd", ""}, r, knowledge, []string{"demo-web req-demo"}, []string{"service", "invalid"})
	if !m.Partial || len(m.Evidence) != 4 || len(p.Events) != 3 || len(p.Locations) != 1 || len(p.AllowedLookups) != 1 || p.Locations[0].EventID != "E2" || p.Locations[0].VersionAlias != "V1" {
		t.Fatal("scope")
	}
	if p.Events[0].OffsetMs != -30 || p.Events[1].OffsetMs != 0 || p.Events[2].OffsetMs != 3000 || p.Events[2].Outcome != "ok" || p.Events[2].ServiceAlias != "SVC-A" || m.Services["SVC-B"] != entry.Service {
		t.Fatal("timeline")
	}
	if p.Gaps[0] != "SVC-A 缺少 [遮罩]" || p.Gaps[1] != "SVC-B [遮罩]" || p.Events[1].Summary != "SVC-B E42" {
		t.Fatal("masked gaps")
	}
	data, _ := json.Marshal(p)
	for _, term := range []string{"private", "demo", "tracexyz", "ab12cd", "example.org"} {
		if strings.Contains(strings.ToLower(string(data)), term) {
			t.Fatal("packet disclosure")
		}
	}
	if len(m.Evidence["L1"].Digest) != 64 || m.Evidence["E2"].Digest != DigestOf(entry) {
		t.Fatal("digest")
	}
	loc.Location.Line++
	entry.Outcome = "ok"
	if m.Evidence["L1"].Digest == DigestOf(loc) || m.Evidence["E2"].Digest == DigestOf(entry) {
		t.Fatal("evidence changed")
	}
	r.SelectedID = ""
	p, m = BuildPacket("症狀", nil, r, knowledge, nil, nil)
	if len(m.Evidence)+len(p.Events)+len(p.Locations) != 0 {
		t.Fatal("candidate not selected")
	}
}

func TestPacketLimits(t *testing.T) {
	r := investigation.Report{SelectedID: "one", Coverage: []investigation.Coverage{{Coverage: "complete"}}}
	var knowledge []investigation.Evidence
	for i := range 65 {
		id := strconv.Itoa(i)
		r.Evidence = append(r.Evidence, investigation.Evidence{Kind: "event", ID: id, Service: "test-" + id, Summary: "日誌事件"})
		knowledge = append(knowledge, investigation.Evidence{Kind: "location", ID: "loc" + id, RelatedIDs: []string{id}, Location: &investigation.Location{Service: "test-" + id, Commit: id, Digest: id}})
	}
	p, m := BuildPacket("症狀", nil, r, knowledge, nil, nil)
	if m.Partial || len(p.Events) != 64 || len(p.Locations) != 32 || len(p.Gaps) != 2 || len(m.Evidence) != 96 || p.Events[26].ServiceAlias != "SVC-AA" || p.Events[0].Outcome != "unknown" {
		t.Fatal("limits or legacy outcome")
	}
}

func TestDigestIgnoresCodes(t *testing.T) {
	e := investigation.Evidence{ID: "one", Kind: "event", Summary: "日誌事件"}
	before := DigestOf(e)
	e.SummaryCode, e.BasisParams = "evidence_event", map[string]string{"sources": "text"}
	if DigestOf(e) != before {
		t.Fatal("stored conclusions would lose their evidence")
	}
	if raw, _ := json.Marshal(investigation.Evidence{}); strings.Contains(string(raw), "Code") {
		t.Fatal("empty codes change the stored form: " + string(raw))
	}
}
