//go:build integration

package service

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"charlotte/internal/investigation"
)

const chainTime = "2026-01-02T02:15:00Z"

type chainSite struct {
	name, scope, match, id string
	event                  map[string]string
	timeout                atomic.Bool
	truncated              atomic.Bool
	calls                  atomic.Int32
}

func chainEntry(name string) *chainSite {
	return &chainSite{name: name, scope: "edge", match: "ab12cd", event: map[string]string{
		"timestamp": chainTime, "traceId": "ab12cd00112233445566778899aabbcc", "eventId": "e1", "service": "portal", "requestId": "req-a",
	}}
}

func (s *chainSite) serve(t *testing.T, w http.ResponseWriter, r *http.Request) {
	var body struct {
		Size  *int
		Query json.RawMessage
	}
	if r.Method != "POST" || r.URL.Path != "/"+s.name+"/_search" || json.NewDecoder(r.Body).Decode(&body) != nil {
		t.Errorf("unexpected ES request %s %s", r.Method, r.URL)
		w.WriteHeader(400)
		return
	}
	hits := []any{}
	if body.Size == nil || *body.Size != 0 {
		s.calls.Add(1)
		if s.timeout.Load() {
			select {
			case <-r.Context().Done():
			case <-time.After(2 * time.Second):
			}
			return
		}
		// Only return a hit once the search actually carries the required key.
		if bytes.Contains(body.Query, []byte("private-tx")) {
			t.Errorf("unapproved transactionId in query: %s", body.Query)
		}
		if s.event != nil && bytes.Contains(body.Query, []byte(s.match)) {
			hits = append(hits, map[string]any{"_index": s.name, "_id": "doc-" + s.name, "_source": s.event})
		}
	}
	relation := "eq"
	if s.truncated.Load() {
		relation = "gte"
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"timed_out": false, "_shards": map[string]int{"total": 1, "successful": 1, "failed": 0},
		"hits": map[string]any{"total": map[string]any{"value": len(hits), "relation": relation}, "hits": hits}})
}

type chainRef struct {
	ID, CaseID, Progress string
	Revision             int
}
type chainRun struct {
	Run        chainRef
	SelectedID string
	Candidates []investigation.Candidate
	Coverage   []investigation.Coverage
	Evidence   []investigation.Evidence
	Gaps       []string
}
type chainCase struct {
	dev, alice  client
	path, runID string
}

func setupLogAPI(t *testing.T, mode string, sites ...*chainSite) (string, string) {
	t.Helper()
	var allowed []investigation.Site
	for _, s := range sites {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { s.serve(t, w, r) }))
		t.Cleanup(server.Close)
		allowed = append(allowed, investigation.Site{TenantID: t.Name(), Endpoint: server.URL, Environment: "test", Indices: []string{s.name}, AuthMode: "none"})
	}
	config, err := json.Marshal(allowed)
	must(t, err)
	t.Setenv("CHARLOTTE_LOG_SITES", string(config))
	base, password := setupCaseAPI(t, mode)
	admin := caseBrowser(t, base, password, "admin")
	for i, s := range sites {
		a := allowed[i]
		input := investigation.SourceInput{Name: s.name, Endpoint: a.Endpoint, Environment: a.Environment, Indices: a.Indices, AuthMode: a.AuthMode,
			Enabled: true, SystemIDs: []string{"portal"}, Entry: s.scope == "edge", TraceScope: s.scope, TimeZone: "UTC", TimeoutMs: 300, MaxHits: 50,
			CorrelationFields: []string{"requestId", "messageId"}, Fields: map[string]string{}}
		for _, field := range []string{"timestamp", "service", "eventId", "traceId", "requestId", "messageId", "transactionId", "reference", "errorCode", "spanId", "parentSpanId", "outcome", "operation", "failureKind", "causeSpanId"} {
			input.Fields[field] = field
		}
		var source investigation.Source
		admin.caseJSON(admin.caseRequest("/log-sources", "register-"+s.name, "", input), &source, 201)
		if source.ID == "" {
			t.Fatalf("missing source ID for %s", s.name)
		}
		s.id = source.ID
	}
	return base, password
}

func singleTraceAPI(t *testing.T, mode string) (string, string) {
	t.Helper()
	site := chainEntry("portal")
	site.match = "0123456789abcdef0123456789abcdef"
	site.event["traceId"] = site.match
	return setupLogAPI(t, mode, site)
}

func chainStart(t *testing.T, sites ...*chainSite) chainCase {
	t.Helper()
	base, password := setupLogAPI(t, "all", sites...)
	alice := caseBrowser(t, base, password, "alice")
	dev := caseBrowser(t, base, password, "dev")
	var d caseDetail
	alice.caseJSON(alice.caseRequest("/cases", "chain-intake", "", map[string]any{
		"description": "送出申請時失敗", "systemId": "portal", "clues": map[string]string{"tracePrefix": "ab12cd", "occurredAt": chainTime},
	}), &d, 201)
	return chainCase{dev, alice, "/cases/" + d.Record.ID, d.Record.RunID}
}

func (c chainCase) wait(t *testing.T, phase, state string) (chainRun, investigation.Coverage) {
	t.Helper()
	var result chainRun
	var coverage investigation.Coverage
	eventually(t, func() bool {
		result = chainRun{}
		c.dev.caseJSON(c.dev.caseRequest(c.path+"/investigations/"+c.runID, "", "", nil), &result, 200)
		for _, v := range result.Coverage {
			if v.Phase == phase && v.Coverage == state && result.Run.ID == c.runID && result.Run.Progress != "searching" {
				coverage = v
				return true
			}
		}
		return false
	})
	return result, coverage
}

func chainStatus(t *testing.T, v investigation.Coverage, s *chainSite, status string, hits int) {
	t.Helper()
	for _, src := range v.Sources {
		if src.SourceID == s.id && src.Status == status && ((hits < 0 && src.Hits == nil) || (src.Hits != nil && *src.Hits == hits)) {
			return
		}
	}
	t.Fatalf("%s: want %s hits=%d, got %+v", s.name, status, hits, v.Sources)
}

func (r chainRun) eventID(t *testing.T, s *chainSite) string {
	t.Helper()
	id := ""
	for _, e := range r.Evidence {
		for _, o := range e.Origins {
			if o.SourceID == s.id && o.Index == s.name && o.DocumentID == "doc-"+s.name && o.OriginalTime != "" {
				if id != "" {
					t.Fatalf("duplicate origin for %s: %+v", s.name, r.Evidence)
				}
				id = e.ID
			}
		}
	}
	if id == "" {
		t.Fatalf("missing origin for %s: %+v", s.name, r.Evidence)
	}
	return id
}

func (r chainRun) link(t *testing.T, from, to, key string) {
	t.Helper()
	for _, e := range r.Evidence {
		if e.Kind == "link" && from != to && slices.Contains(e.RelatedIDs, from) && slices.Contains(e.RelatedIDs, to) && strings.Contains(e.Basis, key) {
			return
		}
	}
	t.Fatalf("missing %s link %s -> %s: %+v", key, from, to, r.Evidence)
}

func (c chainCase) support(t *testing.T, phase string, count int) {
	t.Helper()
	var view chainRun
	c.alice.caseJSON(c.alice.caseRequest(c.path+"/investigations/"+c.runID, "", "", nil), &view, 200)
	found := false
	for _, v := range view.Coverage {
		if v.Sources != nil {
			t.Fatalf("support saw sources: %+v", v)
		}
		if v.Phase == phase && v.Coverage == "partial" && !v.CanAutoSelect {
			found = true
		}
	}
	if !found || view.Evidence != nil || len(view.Candidates) != count {
		t.Fatalf("support view: %+v", view)
	}
}

func TestChainC21C23C24C25(t *testing.T) {
	a, b, late := chainEntry("edge-a"), chainEntry("edge-b"), chainEntry("edge-c")
	b.event["timestamp"] = "2026-01-02T10:15:00+08:00"
	late.event["traceId"] = "ab12cdff112233445566778899aabbcc"
	late.event["timestamp"] = "2026-01-02T02:15:20Z"
	late.event["requestId"] = "req-b"
	late.event["eventId"] = "e2"
	late.timeout.Store(true)
	core := &chainSite{name: "core", scope: "core", match: "req-a", event: map[string]string{
		"timestamp": "2026-01-02T02:15:01Z", "traceId": "11111111111111111111111111111111", "service": "core", "eventId": "e3", "requestId": "req-a", "messageId": "msg-a"}}
	batch := &chainSite{name: "batch", scope: "batch", match: "msg-a", event: map[string]string{
		"timestamp": "2026-01-02T02:15:02Z", "traceId": "22222222222222222222222222222222", "service": "batch", "eventId": "e4", "messageId": "msg-a"}}
	missing := &chainSite{name: "archive", scope: "archive"}
	missing.timeout.Store(true)
	c := chainStart(t, a, b, late, core, batch, missing)
	first, v := c.wait(t, "candidate_search", "partial")
	chainStatus(t, v, a, "complete", 1)
	chainStatus(t, v, b, "complete", 1)
	chainStatus(t, v, late, "timeout", -1)
	if v.CanAutoSelect || v.CandidateCount != 1 || len(first.Candidates) != 1 || first.SelectedID != "" || first.eventID(t, a) != first.eventID(t, b) || len(first.Gaps) == 0 {
		t.Fatalf("partial mirror: %+v", first)
	}
	c.support(t, "candidate_search", 1)
	beforeA, beforeB, beforeLate := a.calls.Load(), b.calls.Load(), late.calls.Load()
	late.timeout.Store(false)
	runs := c.path + "/investigations"
	c.dev.caseJSON(c.dev.caseRequest(runs+"/"+c.runID+"/retry", "retry-complete", c.dev.readCase(c.path).tag(), map[string]any{
		"reason": "不能重查成功入口", "sourceIds": []string{a.id},
	}), nil, 422)
	var retry chainRef
	c.dev.caseJSON(c.dev.caseRequest(runs+"/"+c.runID+"/retry", "chain-retry", c.dev.readCase(c.path).tag(), map[string]any{
		"reason": "補查逾時入口", "sourceIds": []string{late.id},
	}), &retry, 202)
	if retry.ID != c.runID || retry.Revision != first.Run.Revision || retry.CaseID != first.Run.CaseID {
		t.Fatalf("retry changed run: %+v", retry)
	}
	merged, v := c.wait(t, "candidate_search", "complete")
	for _, s := range []*chainSite{a, b, late} {
		chainStatus(t, v, s, "complete", 1)
	}
	if beforeA == 0 || beforeB == 0 || beforeLate == 0 || a.calls.Load() != beforeA || b.calls.Load() != beforeB || late.calls.Load() != beforeLate+1 || core.calls.Load()+batch.calls.Load()+missing.calls.Load() != 0 {
		t.Fatalf("unexpected searches: A=%d B=%d C=%d downstream=%d", a.calls.Load(), b.calls.Load(), late.calls.Load(), core.calls.Load()+batch.calls.Load()+missing.calls.Load())
	}
	if v.CanAutoSelect || v.CandidateCount != 2 || len(merged.Candidates) != 2 || merged.SelectedID != "" || merged.eventID(t, a) != merged.eventID(t, b) || merged.eventID(t, a) == merged.eventID(t, late) {
		t.Fatalf("merged candidates: %+v", merged)
	}
	var chosen string
	for _, candidate := range merged.Candidates {
		if candidate.At.Equal(first.Candidates[0].At) {
			chosen = candidate.ID
		}
	}
	if chosen == "" || merged.Candidates[0].ID == merged.Candidates[1].ID {
		t.Fatalf("candidate identity: %+v", merged.Candidates)
	}
	var selected chainRef
	c.alice.caseJSON(c.alice.caseRequest(runs, "chain-select", c.alice.readCase(c.path).tag(), map[string]string{
		"reason": "確認第一筆操作時間", "previousRunId": c.runID, "candidateId": chosen,
	}), &selected, 202)
	if selected.ID == "" || selected.ID == c.runID || selected.Revision != retry.Revision+1 {
		t.Fatalf("selection revision: %+v", selected)
	}
	c.runID = selected.ID
	result, v := c.wait(t, "downstream", "partial")
	chainStatus(t, v, missing, "timeout", -1)
	if result.SelectedID != chosen || len(result.Gaps) == 0 {
		t.Fatalf("missing selection or gap: %+v", result)
	}
	entryID := result.eventID(t, a)
	coreID := result.eventID(t, core)
	result.link(t, entryID, coreID, "requestId")
	result.link(t, coreID, result.eventID(t, batch), "messageId")
	c.support(t, "downstream", len(result.Candidates))
}

func TestChainC22EventConflict(t *testing.T) {
	a, b := chainEntry("east"), chainEntry("west")
	b.event["service"] = "gateway"
	c := chainStart(t, a, b)
	r, _ := c.wait(t, "candidate_search", "complete")
	if r.eventID(t, a) == r.eventID(t, b) || len(r.Gaps) == 0 {
		t.Fatalf("collapsed conflicting e1 events: %+v", r.Evidence)
	}
}

func TestRetryAfterManualSelection(t *testing.T) {
	a, b := chainEntry("east"), chainEntry("west")
	b.truncated.Store(true)
	c := chainStart(t, a, b)
	first, v := c.wait(t, "candidate_search", "partial")
	chainStatus(t, v, b, "truncated", 1)
	if v.CanAutoSelect || first.SelectedID != "" || len(first.Candidates) != 1 {
		t.Fatalf("truncated search: %+v", first)
	}
	id := first.Candidates[0].ID
	runs := c.path + "/investigations"
	var selected chainRef
	c.alice.caseJSON(c.alice.caseRequest(runs, "manual", c.alice.readCase(c.path).tag(), map[string]string{
		"previousRunId": c.runID, "candidateId": id, "reason": "已人工核對操作",
	}), &selected, 202)
	c.runID = selected.ID
	c.wait(t, "candidate_search", "partial")
	b.truncated.Store(false)
	c.dev.caseJSON(c.dev.caseRequest(runs+"/"+c.runID+"/retry", "retry-truncated", c.dev.readCase(c.path).tag(), map[string]string{
		"reason": "補查被截斷的結果",
	}), nil, 202)
	final, _ := c.wait(t, "candidate_search", "complete")
	if final.SelectedID != id || a.calls.Load() != 1 || b.calls.Load() != 2 {
		t.Fatalf("lost selection or repeated successful source: %+v", final)
	}
}

func TestChainC3NoHits(t *testing.T) {
	empty := chainEntry("empty")
	empty.event = nil
	c := chainStart(t, empty)
	r, v := c.wait(t, "candidate_search", "complete")
	chainStatus(t, v, empty, "complete", 0)
	if empty.calls.Load() == 0 || len(r.Candidates) != 0 || v.CandidateCount != 0 || v.CanAutoSelect || r.SelectedID != "" {
		t.Fatalf("empty search: %+v", r)
	}
}

func TestChainC3BrokenTrace(t *testing.T) {
	entry := chainEntry("entry")
	entry.event["transactionId"] = "private-tx"
	other := &chainSite{name: "other", scope: "other", match: "req-a", event: map[string]string{
		"timestamp": chainTime, "traceId": "33333333333333333333333333333333", "eventId": "e9", "service": "other", "transactionId": "private-tx"}}
	c := chainStart(t, entry, other)
	r, _ := c.wait(t, "downstream", "complete")
	r.eventID(t, entry)
	if other.calls.Load() == 0 || r.SelectedID == "" || len(r.Gaps) == 0 {
		t.Fatalf("broken trace: %+v", r)
	}
	for _, e := range r.Evidence {
		if e.Kind == "link" {
			t.Fatalf("linked by time or unapproved transaction: %+v", e)
		}
	}
}

func TestChainC3TimeoutWithoutHits(t *testing.T) {
	empty, slow := chainEntry("empty"), chainEntry("slow")
	empty.event = nil
	slow.timeout.Store(true)
	c := chainStart(t, empty, slow)
	r, v := c.wait(t, "candidate_search", "partial")
	chainStatus(t, v, empty, "complete", 0)
	chainStatus(t, v, slow, "timeout", -1)
	if empty.calls.Load() != 1 || slow.calls.Load() != 1 || len(r.Candidates) != 0 || v.CandidateCount != 0 || v.CanAutoSelect || r.SelectedID != "" || len(r.Gaps) == 0 {
		t.Fatalf("incomplete zero hits must not expand the search: %+v", r)
	}
}

func TestChainC2Reference(t *testing.T) {
	a, b := chainEntry("east"), chainEntry("west")
	a.match, b.match = "E-17", "E-17"
	a.event["errorCode"], b.event["errorCode"] = a.match, b.match
	a.event["reference"], b.event["reference"] = "R1", "R2"
	b.event["traceId"] = "bbbbcdff112233445566778899aabbcc"
	base, password := setupLogAPI(t, "all", a, b)
	admin := caseBrowser(t, base, password, "admin")
	for key, windows := range map[string][]int{"descending": {10, 5}, "duplicate": {5, 5}} {
		req := admin.caseRequest("/settings", key, `"0"`, map[string]any{"windowsMinutes": windows})
		req.Method = http.MethodPatch
		admin.caseJSON(req, nil, 400)
	}
	limit := admin.caseRequest("/settings", "budget", `"0"`, map[string]any{"maxCalls": 4, "windowsMinutes": []int{5, 10}})
	limit.Method = http.MethodPatch
	admin.caseJSON(limit, nil, 200)
	alice := caseBrowser(t, base, password, "alice")
	var d caseDetail
	alice.caseJSON(alice.caseRequest("/cases", "error-code", "", map[string]any{
		"description": "同時兩筆操作失敗", "systemId": "portal", "clues": map[string]string{"errorCode": "E-17", "occurredAt": chainTime},
	}), &d, 201)
	c := chainCase{caseBrowser(t, base, password, "dev"), alice, "/cases/" + d.Record.ID, d.Record.RunID}
	first, v := c.wait(t, "candidate_search", "complete")
	if len(first.Candidates) != 2 || first.SelectedID != "" || v.CanAutoSelect {
		t.Fatalf("ambiguous error code: %+v", first)
	}
	runs := c.path + "/investigations"
	var next chainRef
	alice.caseJSON(alice.caseRequest(runs, "narrow", d.tag(), map[string]any{
		"reason": "確認畫面編號", "previousRunId": c.runID, "clues": map[string]string{"reference": "R2"},
	}), &next, 202)
	c.runID = next.ID
	result, v := c.wait(t, "candidate_search", "complete")
	if !v.CanAutoSelect || len(result.Candidates) != 1 || result.SelectedID != result.Candidates[0].ID || !slices.Contains(result.Candidates[0].Basis, "畫面參照相符") {
		t.Fatalf("reference selection: %+v", result)
	}
	result.eventID(t, b)
	alice.caseJSON(alice.caseRequest(runs, "over-budget", alice.readCase(c.path).tag(), map[string]string{
		"reason": "嘗試再查", "previousRunId": c.runID,
	}), nil, 429)
	disable := admin.caseRequest("/log-sources/"+b.id, "disable", `"1"`, map[string]bool{"enabled": false})
	disable.Method = http.MethodPatch
	admin.caseJSON(disable, nil, 200)
	var after chainRun
	c.dev.caseJSON(c.dev.caseRequest(runs+"/"+c.runID, "", "", nil), &after, 200)
	if len(after.Candidates)+len(after.Coverage)+len(after.Evidence) > 0 || after.SelectedID != "" {
		t.Fatal("disabled source still visible")
	}
}

func TestFaultGraphC44(t *testing.T) { faultFlow(t, false) }
func TestFaultPagesC54C56(t *testing.T) {
	t.Setenv("CHARLOTTE_RETENTION", `[{"tenantId":"`+t.Name()+`","category":"case","minDays":1,"maxDays":365}]`)
	faultFlow(t, true)
}
func faultFlow(t *testing.T, checkAPI bool) {
	other := t.Name() + "-other"
	t.Setenv("CHARLOTTE_FAULT_TENANTS", t.Name()+","+other)
	labels := `{"c":"驗證"}`
	if !checkAPI {
		labels = `{"a":"受理","b":"申請","c":"驗證"}`
	}
	t.Setenv("CHARLOTTE_FAULT_LABELS", `{"`+t.Name()+`":`+labels+`}`)
	sites := sharedFaultSites()
	base, password := setupLogAPI(t, "all", sites...)
	alice, dev := caseBrowser(t, base, password, "alice"), caseBrowser(t, base, password, "dev")
	var d caseDetail
	alice.caseJSON(alice.caseRequest("/cases", "fault-intake", "", map[string]any{"description": "合成故障定位", "systemId": "portal", "clues": map[string]string{"tracePrefix": "ab12cd", "occurredAt": chainTime}}), &d, 201)
	c := chainCase{dev, alice, "/cases/" + d.Record.ID, d.Record.RunID}
	c.wait(t, "candidate_search", "complete")
	var graph investigation.FaultGraph
	c.dev.caseJSON(c.dev.caseRequest(c.path+"/fault-graph", "", "", nil), &graph, 200)
	if len(graph.Nodes) != 4 || len(graph.Candidates) != 1 || graph.Candidates[0].Confidence != "high" {
		t.Fatalf("%+v", graph)
	}
	var safe struct {
		investigation.FaultGraph
		SupportPath []string `json:"supportPath"`
	}
	c.alice.caseJSON(c.alice.caseRequest(c.path+"/fault-graph", "", "", nil), &safe, 200)
	if checkAPI && (len(safe.Nodes) != 1 || safe.Nodes[0].Service != "驗證" || safe.SupportPath != nil) ||
		!checkAPI && !slices.Equal(safe.SupportPath, []string{"受理", "申請", "驗證"}) ||
		len(safe.Edges) > 0 || slices.ContainsFunc(safe.Nodes, func(n investigation.CallNode) bool { return n.Operation != "" }) {
		t.Fatal(safe)
	}
	if !checkAPI {
		// Both tenants enable fault routing and use the same member and team IDs.
		foreign := browser(t, base)
		foreign.request("POST", "/auth/login", 200, map[string]string{
			"tenant": other, "username": "alice", "password": seedTenantCases(t, database(t), other),
		})
		eve := caseBrowser(t, base, password, "eve")
		for _, suffix := range []string{"/fault-graph", "/routing"} {
			eve.request("GET", c.path+suffix, 404, nil)
			foreign.request("GET", c.path+suffix, 404, nil)
		}
	}
	admin := caseBrowser(t, base, password, "admin")
	setupDuty(t, admin)
	var p struct {
		Token, Team, Target string
		Manual              bool
	}
	alice.caseJSON(alice.caseRequest(c.path+"/routing", "", "", nil), &p, 200)
	if p.Manual || p.Token == "" || p.Team != "desk" || p.Target != graph.Candidates[0].Target {
		t.Fatal(p)
	}
	if !checkAPI && os.Getenv("CHARLOTTE_BROWSER") == "1" {
		workbench(t, "http://"+address(t), base, password, "fault.spec.ts")
	}
	if checkAPI {
		verifyPage(t, c, admin, p.Token)
		return
	}
	disable := admin.caseRequest("/log-sources/"+sites[2].id, "disable-c", `"1"`, map[string]bool{"enabled": false})
	disable.Method = http.MethodPatch
	admin.caseJSON(disable, nil, 200)
	dev.caseJSON(dev.caseRequest(c.path+"/fault-graph", "", "", nil), nil, 404)
	alice.caseJSON(alice.caseRequest(c.path+"/fault-graph", "", "", nil), nil, 404)
}

func sharedFaultSites() []*chainSite {
	var sites []*chainSite
	for i, name := range []string{"a", "b", "c", "d"} {
		site := chainEntry(name)
		for k, v := range map[string]string{"service": name, "eventId": name, "spanId": name, "parentSpanId": []string{"", "a", "b", "a"}[i], "failureKind": []string{"report", "wrapper", "exception", ""}[i], "causeSpanId": []string{"b", "c", "", ""}[i], "operation": name + ":POST /apply", "outcome": []string{"error", "error", "error", "ok"}[i]} {
			site.event[k] = v
		}
		sites = append(sites, site)
	}
	return sites
}
