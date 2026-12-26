package cases

import (
	"testing"
	"time"

	"charlotte/internal/investigation"
)

func TestRetestRequiresFreshPositiveEvidence(t *testing.T) {
	initial := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	later := initial.Add(time.Minute)
	old := investigation.Report{SelectedID: "old", Evidence: []investigation.Evidence{
		{Kind: "event", Service: "front", Outcome: "error", At: initial},
		{Kind: "event", Service: "core", Outcome: "timeout", At: initial},
	}, Faults: []investigation.FaultGraph{{Nodes: []investigation.CallNode{{Service: "core", Operation: "core:POST /apply", Outcome: "timeout"}}}}}
	for _, tc := range []struct {
		name, status string
		change       func(*investigation.Report)
	}{
		{"success", "observed_ok", func(*investigation.Report) {}},
		{"timeout", "observed_error", func(r *investigation.Report) { r.Evidence[0].Outcome = "timeout" }},
		{"error", "observed_error", func(r *investigation.Report) { r.Evidence[1].Outcome = "error" }},
		{"missing downstream", "inconclusive", func(r *investigation.Report) { r.Evidence = r.Evidence[:1] }},
		{"no hits", "inconclusive", func(r *investigation.Report) { r.Evidence = nil }},
		{"same trace", "inconclusive", func(r *investigation.Report) { r.SelectedID = old.SelectedID }},
		{"wrong trace", "inconclusive", func(r *investigation.Report) { r.Entries = nil }},
		{"stale", "inconclusive", func(r *investigation.Report) { r.Evidence[0].At = initial }},
		{"future", "inconclusive", func(r *investigation.Report) { r.Evidence[1].At = later.Add(time.Hour) }},
		{"partial", "inconclusive", func(r *investigation.Report) { r.Coverage[0].Coverage = "partial" }},
		{"unknown", "inconclusive", func(r *investigation.Report) { r.Evidence[1].Outcome = "unknown" }},
		{"gap", "inconclusive", func(r *investigation.Report) { r.Gaps = []string{"missing"} }},
		{"different operation", "inconclusive", func(r *investigation.Report) { r.Faults[0].Nodes[0].Operation = "core:GET /health" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := investigation.Report{SelectedID: "new", Entries: map[string]investigation.Result{"entry": {Events: []investigation.Event{{TraceID: "retry", At: later}}}},
				Coverage: []investigation.Coverage{{Coverage: "complete"}},
				Faults:   []investigation.FaultGraph{{Nodes: []investigation.CallNode{{Service: "core", Operation: "core:POST /apply", Outcome: "ok"}}}},
				Evidence: []investigation.Evidence{{Kind: "event", Service: "front", Outcome: "ok", At: later}, {Kind: "event", Service: "core", Outcome: "ok", At: later}}}
			tc.change(&r)
			if got := retestStatus(old, r, "retry", later); got != tc.status {
				t.Fatalf("got %q, want %q", got, tc.status)
			}
		})
	}
}
