package investigation

import (
	"strings"
	"testing"
	"time"
)

func TestLocationRequiresMatchingDeployment(t *testing.T) {
	at := time.Date(2026, 1, 2, 6, 3, 0, 0, time.UTC)
	q := Lookup{Events: []eventHint{{ID: "e", Service: "portal", At: at, Instance: "blue"}}}
	sha := strings.Repeat("1", 40)
	loc := &Location{Service: "portal", Commit: sha, SnapshotRef: "dogstack:portal:" + sha, Digest: "sha256:" + strings.Repeat("a", 64), File: "Portal.java", Line: 2, Symbol: "Portal#submit"}
	for _, tc := range []struct {
		name, state, commit, instance string
		until                         time.Time
		valid                         bool
	}{
		{"start included", "complete", sha, "blue", at.Add(time.Minute), true},
		{"end excluded", "complete", sha, "blue", at, false},
		{"other commit", "complete", strings.Repeat("2", 40), "blue", at.Add(time.Minute), false},
		{"other instance", "complete", sha, "green", at.Add(time.Minute), false},
		{"unresolved", "ambiguous_version", sha, "blue", at.Add(time.Minute), false},
	} {
		dep := &Deployment{Status: tc.state, Commit: tc.commit, Instance: tc.instance,
			StartedAt: at.Format(time.RFC3339), EndedAt: tc.until.Format(time.RFC3339)}
		_, ok := q.project([]codedReference{{reference: reference{Event: "e", Summary: "position", Location: loc}}, {reference: reference{Event: "e", Summary: "release", Deployment: dep}}})
		if ok != tc.valid {
			t.Errorf("%s: accepted=%v", tc.name, ok)
		}
	}
}
