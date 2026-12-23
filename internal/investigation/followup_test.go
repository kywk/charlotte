package investigation

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

func followupFixture(t *testing.T) (SearchPlan, Report, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		io.WriteString(w, `{"hits":{"hits":[
			{"_index":"logs","_id":"new","_source":{"at":"2026-01-01T00:00:01Z","trace":"one","request":"shared"}},
			{"_index":"logs","_id":"other","_source":{"at":"2026-01-01T00:00:02Z","trace":"two","request":"shared"}}
		]}}`)
	}))
	t.Cleanup(server.Close)
	sites, _ := json.Marshal([]Site{{TenantID: "tenant", Endpoint: server.URL, Environment: "test", Indices: []string{"logs"}, AuthMode: "none"}})
	t.Setenv("CHARLOTTE_LOG_SITES", string(sites))
	input := SourceInput{Name: "logs", Endpoint: server.URL, Environment: "test", AuthMode: "none", Enabled: true,
		Indices: []string{"logs"}, SystemIDs: []string{"system"}, TimeoutMs: 2000, MaxHits: 10, TimeZone: "UTC", TraceScope: "scope",
		Fields:            map[string]string{"timestamp": "at", "traceId": "trace", "requestId": "request", "messageId": "message", "transactionId": "transaction", "reference": "ref", "correlationId": "corr"},
		CorrelationFields: []string{"requestId", "messageId", "transactionId", "reference", "correlationId"}}
	p := SearchPlan{Tenant: "tenant", Limits: Defaults(), Allowed: func(context.Context) bool { return true },
		Sources: []Source{{"entry", 1, input}, {"child", 2, input}}}
	p.Sources[0].Entry = true
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	p.Clues.OccurredAt = at
	root := Event{At: at, Origin: Origin{SourceID: "entry", Index: "logs", DocumentID: "root"}, TraceID: "one",
		Keys: map[string]string{"requestId": "shared", "messageId": "m", "transactionId": "tx", "reference": "ref", "correlationId": "c"}}
	other := Event{At: at.Add(2 * time.Second), Origin: Origin{SourceID: "entry", Index: "logs", DocumentID: "other"}, TraceID: "two", Keys: map[string]string{"requestId": "shared"}}
	entries := []Event{root, other}
	groups := Candidates(p.Sources, entries, p.Clues)
	evidence, _ := BuildEvidence(p.Sources, groups[0], nil)
	report := Report{SelectedID: groups[0].Candidate.ID, Candidates: []Candidate{groups[0].Candidate, groups[1].Candidate},
		Window: 5, Calls: p.Limits.MaxCalls, ElapsedMs: 50, Evidence: evidence,
		Entries:    map[string]Result{"entry": {SourceStatus: SourceStatus{SourceID: "entry", Status: "complete"}, Events: entries}},
		Downstream: map[string]Result{"child": {SourceStatus: SourceStatus{SourceID: "child", Status: "timeout"}}}}
	return p, report, &calls
}

func TestFollowupKinds(t *testing.T) {
	p, r, _ := followupFixture(t)
	var requests []Followup
	for _, kind := range []string{"trace", "request", "message", "transaction", "correlation", "service", "trace", "unknown"} {
		requests = append(requests, Followup{kind, r.Evidence[0].ID})
	}
	queries, rejected := p.PlanFollowup(r, requests)
	want := []map[string][]string{
		{"traceId": {"one"}}, {"requestId": {"shared"}}, {"messageId": {"m"}}, {"transactionId": {"tx"}},
		{"reference": {"ref"}, "correlationId": {"c"}},
		{"traceId": {"one"}, "requestId": {"shared"}, "messageId": {"m"}, "transactionId": {"tx"}, "reference": {"ref"}, "correlationId": {"c"}},
	}
	if len(queries) != len(want) || !slices.Equal(rejected, []int{6, 7}) {
		t.Fatal("unexpected query count or rejected indexes")
	}
	for i, q := range queries {
		raw, _ := json.Marshal(q.Query)
		at := r.Candidates[0].At
		if q.Request != i || q.Hash != sha256.Sum256(raw) || !reflect.DeepEqual(q.Query.Match, want[i]) ||
			!q.Query.From.Equal(at.Add(-5*time.Minute)) || !q.Query.To.Equal(at.Add(5*time.Minute)) {
			t.Fatalf("unexpected plan at %d", i)
		}
	}
}

func TestFollowupDenied(t *testing.T) {
	p, r, calls := followupFixture(t)
	id := r.Evidence[0].ID
	groups := Candidates(p.Sources, r.Entries["entry"].Events, p.Clues)
	other, _ := BuildEvidence(p.Sources, groups[1], nil)
	r.Evidence = append(r.Evidence, other[0], Evidence{ID: "link", Kind: "link", Origins: r.Evidence[0].Origins})
	deny := func(req Followup) {
		t.Helper()
		queries, rejected := p.PlanFollowup(r, []Followup{req})
		p.RunFollowup(t.Context(), r, queries)
		if len(queries) != 0 || !slices.Equal(rejected, []int{0}) || calls.Load() != 0 {
			t.Fatalf("expected denial for %s", req.Kind)
		}
	}
	deny(Followup{"service", "foreign"})
	deny(Followup{"service", "link"})
	deny(Followup{"service", other[0].ID})
	p.Sources[1].Environment = "different"
	deny(Followup{"service", id})
	p.Sources[1].Environment = "test"
	p.Sources[1].TraceScope = "different"
	deny(Followup{"trace", id})
	p.Sources[1].CorrelationFields = []string{"requestId"}
	deny(Followup{"message", id})
	p.Sources[0].CorrelationFields = nil
	deny(Followup{"request", id})
	r.SelectedID = ""
	deny(Followup{"service", id})
}

func TestFollowupRetryAndEntry(t *testing.T) {
	p, r, calls := followupFixture(t)
	old := Event{At: r.Candidates[0].At, Origin: Origin{SourceID: "child", Index: "logs", DocumentID: "old"}, TraceID: "one"}
	child := r.Downstream["child"]
	child.Events = make([]Event, 1, 2)
	child.Events[0] = old
	r.Downstream["child"] = child
	before, _ := json.Marshal(r)
	req := []Followup{{"trace", r.Evidence[0].ID}}
	queries, _ := p.PlanFollowup(r, req)
	got, attempts := p.RunFollowup(t.Context(), r, queries)
	after, _ := json.Marshal(r)
	if string(before) != string(after) || child.Events[:2][1].Origin.SourceID != "" {
		t.Fatal("mutated input")
	}
	if calls.Load() != 1 || len(attempts) != 1 || attempts[0].Hash != queries[0].Hash || attempts[0].Status.Status != "complete" ||
		got.Calls != r.Calls || got.ElapsedMs < r.ElapsedMs || len(got.Downstream["child"].Events) != 2 ||
		len(got.Gaps) == 0 || len(got.Coverage) != 2 || got.Coverage[1].Coverage != "partial" {
		t.Fatal("a single identifier must not close the source gap")
	}
	req[0].Kind = "service"
	queries, _ = p.PlanFollowup(got, req)
	got, _ = p.RunFollowup(t.Context(), got, queries)
	if calls.Load() != 2 || len(got.Downstream["child"].Events) != 3 || len(got.Gaps) != 0 || got.Coverage[1].Coverage != "complete" {
		t.Fatal("retry did not restore coverage")
	}
	if again, rejected := p.PlanFollowup(got, req); len(again) != 0 || !slices.Equal(rejected, []int{0}) {
		t.Fatal("replanned complete source")
	}
	var id string
	for _, e := range got.Evidence {
		if e.Kind == "event" && e.Origins[0].DocumentID == "new" {
			id = e.ID
		}
	}
	queries, _ = p.PlanFollowup(got, []Followup{{"request", id}})
	merged, _ := p.RunFollowup(t.Context(), got, queries)
	events := merged.Downstream["entry"].Events
	if calls.Load() != 3 || len(events) != 1 || events[0].Origin.DocumentID != "new" ||
		!reflect.DeepEqual(merged.Candidates, r.Candidates) || merged.SelectedID != r.SelectedID || !reflect.DeepEqual(merged.Entries, r.Entries) {
		t.Fatal("entry lookup crossed candidate boundary")
	}
}

func TestFollowupDispatchGuards(t *testing.T) {
	p, r, calls := followupFixture(t)
	child := r.Downstream["child"]
	child.Events = []Event{{Origin: Origin{SourceID: "child", DocumentID: "old"}, TraceID: "one"}}
	r.Downstream["child"] = child
	queries, _ := p.PlanFollowup(r, []Followup{{"trace", r.Evidence[0].ID}, {"request", r.Evidence[0].ID}})
	var checks atomic.Int32
	p.Allowed = func(context.Context) bool { checks.Add(1); return false }
	for _, elapsed := range []int64{0, int64(p.Limits.TotalSeconds) * 1000} {
		r.ElapsedMs = elapsed
		got, attempts := p.RunFollowup(t.Context(), r, queries)
		if len(attempts) != 2 || calls.Load() != 0 || checks.Load() != 2 || got.Calls != r.Calls ||
			got.Downstream["child"].Status != "partial" || !reflect.DeepEqual(got.Downstream["child"].Events, child.Events) {
			t.Fatal("dispatch guard failed")
		}
		for i, a := range attempts {
			if a.Status.Status != "partial" || a.Hash != queries[i].Hash {
				t.Fatal("incorrect attempt order or status")
			}
		}
	}
}

func TestFollowupOverlappingQueries(t *testing.T) {
	p, r, calls := followupFixture(t)
	id := r.Evidence[0].ID
	queries, _ := p.PlanFollowup(r, []Followup{{"trace", id}, {"request", id}})
	got, attempts := p.RunFollowup(t.Context(), r, queries)
	child := got.Downstream["child"]
	if len(attempts) != 2 || calls.Load() != 2 || len(child.Events) != 2 || child.Hits == nil || *child.Hits != 2 {
		t.Fatal("overlapping queries should retain each document once")
	}
}
