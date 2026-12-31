//go:build integration

package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"charlotte/internal/investigation"
	"charlotte/internal/phrase"
)

const (
	sourceSecret = "synthetic-bearer-secret"
	sourceMarker = "synthetic-private-log"
	traceA       = "ab12cd340123456789abcdef01234567"
	traceB       = "ab12cd560123456789abcdef01234567"
)

var sourceTime = time.Date(2026, 1, 2, 6, 3, 0, 0, time.UTC)

// Find a clause without depending on bool.filter vs bool.must or clause order.
func sourceClause(node any, op, field string) any {
	switch v := node.(type) {
	case map[string]any:
		if fields, ok := v[op].(map[string]any); ok && fields[field] != nil {
			return fields[field]
		}
		for _, child := range v {
			if found := sourceClause(child, op, field); found != nil {
				return found
			}
		}
	case []any:
		for _, child := range v {
			if found := sourceClause(child, op, field); found != nil {
				return found
			}
		}
	}
	return nil
}

type sourceES struct {
	index, stamp, trace, zone string
	calls                     atomic.Int32
}

func (es *sourceES) serve(t *testing.T) string {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := es.calls.Add(1)
		var body struct {
			Size  *int
			Query any
		}
		if r.Method != "POST" || r.URL.Path != "/"+es.index+"/_search" || r.Header.Get("Authorization") != "Bearer "+sourceSecret ||
			json.NewDecoder(r.Body).Decode(&body) != nil || body.Size == nil {
			t.Errorf("%s request %d: invalid search, authorization or size", es.index, n)
			http.Error(w, "invalid search", 400)
			return
		}
		hits := []any{}
		if n == 1 {
			if *body.Size != 0 {
				t.Errorf("%s connection check size %d", es.index, *body.Size)
			}
		} else {
			// Each case runs to completion before the next intake.
			op, field, value, minutes := "prefix", "trace", "ab12cd", 5
			at := sourceTime
			switch n {
			case 2:
			case 3:
				value = "ab12cd34"
			case 4:
				op, value = "term", traceB
			case 5, 6:
				op, field, value = "term", "code", "E-17"
				at = at.Add(-8 * time.Minute)
				if n == 6 {
					minutes = 15
				}
			default:
				t.Errorf("%s unexpected request %d", es.index, n)
			}
			got := sourceClause(body.Query, op, field)
			if obj, ok := got.(map[string]any); ok {
				got = obj["value"]
			}
			bounds, _ := sourceClause(body.Query, "range", es.stamp).(map[string]any)
			from, _ := time.Parse(time.RFC3339, fmt.Sprint(bounds["gte"]))
			to, _ := time.Parse(time.RFC3339, fmt.Sprint(bounds["lte"]))
			window := time.Duration(minutes) * time.Minute
			if *body.Size <= 0 || got != value || !from.Equal(sourceTime.Add(-window)) || !to.Equal(sourceTime.Add(window)) {
				t.Errorf("%s request %d: want %s %s=%s and %s ±%dm, got %v [%v,%v]", es.index, n, op, field, value, es.stamp, minutes, got, from, to)
			}
			code := "E-17"
			if es.trace == traceB {
				code = "E-18"
			}
			match := code == value
			if field == "trace" {
				match = es.trace == value || op == "prefix" && strings.HasPrefix(es.trace, value)
			}
			if !at.Before(from) && !at.After(to) && match {
				stamp := at.Format(time.RFC3339)
				if es.zone == "Asia/Taipei" {
					stamp = at.In(time.FixedZone("UTC+8", 8*3600)).Format("2006-01-02T15:04:05")
				}
				hits = append(hits, map[string]any{"_index": es.index, "_id": "doc-" + es.index, "_source": map[string]string{
					es.stamp: stamp, "trace": es.trace, "code": code, "service": "portal", "message": sourceMarker,
				}})
			}
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]any{
			"took": 1, "timed_out": false, "_shards": map[string]int{"total": 1, "successful": 1, "failed": 0},
			"hits":    map[string]any{"total": map[string]any{"value": len(hits), "relation": "eq"}, "hits": hits},
			"private": sourceMarker,
		}); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func TestC40C10C16LogSources(t *testing.T) {
	a := &sourceES{index: "east", stamp: "created_at", trace: traceA, zone: "Asia/Taipei"}
	b := &sourceES{index: "west", stamp: "logged_at", trace: traceB, zone: "UTC"}
	foreign := &sourceES{index: "east"}
	site := func(es *sourceES, tenant string) investigation.Site {
		return investigation.Site{TenantID: tenant, Endpoint: es.serve(t), Environment: "test", Indices: []string{es.index, "extra"}, AuthMode: "bearer", CredentialRef: "log-reader", Credential: sourceSecret}
	}
	sites := []investigation.Site{site(a, t.Name()), site(b, t.Name()), site(foreign, "other-tenant")}
	config, err := json.Marshal(sites)
	must(t, err)
	t.Setenv("CHARLOTTE_LOG_SITES", string(config))
	base, password := setupCases(t)
	admin := caseBrowser(t, base, password, "admin")
	alice := caseBrowser(t, base, password, "alice")
	dev := caseBrowser(t, base, password, "dev")
	counts := func(want int32) {
		t.Helper()
		if x, y, z := a.calls.Load(), b.calls.Load(), foreign.calls.Load(); x != want || y != want || z != 0 {
			t.Fatalf("ES calls east/west/foreign = %d/%d/%d, want %d/%d/0", x, y, z, want, want)
		}
	}
	input := func(es *sourceES, s investigation.Site) investigation.SourceInput {
		return investigation.SourceInput{Name: es.index, Endpoint: s.Endpoint, Environment: s.Environment, AuthMode: s.AuthMode, CredentialRef: s.CredentialRef,
			Enabled: true, Entry: true, Indices: []string{es.index}, SystemIDs: []string{"portal"}, TimeZone: es.zone, TimeoutMs: 2000, MaxHits: 20,
			Fields: map[string]string{"timestamp": es.stamp, "traceId": "trace", "errorCode": "code", "service": "service"}}
	}
	for name, change := range map[string]func(*investigation.SourceInput){
		"tenant":      func(in *investigation.SourceInput) { in.Endpoint = sites[2].Endpoint },
		"environment": func(in *investigation.SourceInput) { in.Environment = "other" },
		"indices":     func(in *investigation.SourceInput) { in.Indices = append(in.Indices, "unlisted") },
		"auth":        func(in *investigation.SourceInput) { in.AuthMode = "apiKey" },
		"credential":  func(in *investigation.SourceInput) { in.CredentialRef = "another" },
		"timestamp":   func(in *investigation.SourceInput) { delete(in.Fields, "timestamp") },
		"clue":        func(in *investigation.SourceInput) { delete(in.Fields, "traceId"); delete(in.Fields, "errorCode") },
	} {
		in := input(a, sites[0])
		in.Name = name
		change(&in)
		admin.caseJSON(admin.caseRequest("/log-sources", "invalid-"+name, "", in), nil, 400, 422)
	}
	counts(0)
	var ids []string
	for i, es := range []*sourceES{a, b} {
		var saved investigation.Source
		admin.caseJSON(admin.caseRequest("/log-sources", "save-"+es.index, "", input(es, sites[i])), &saved, 201)
		if saved.ID == "" {
			t.Fatal("missing source id")
		}
		ids = append(ids, saved.ID)
		req := admin.caseRequest("/log-sources/"+saved.ID+"/test", "check-"+es.index, "", nil)
		req.Method = http.MethodPost
		var raw json.RawMessage
		admin.caseJSON(req, &raw, 200)
		var check struct {
			OK        bool
			Message   string
			Code      phrase.Code `json:"messageCode"`
			ElapsedMs int
		}
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		must(t, dec.Decode(&check))
		if !check.OK || check.Message != "連線成功。" || check.Code != phrase.ProbeOK || bytes.Contains(raw, []byte(sourceSecret)) || bytes.Contains(raw, []byte(sourceMarker)) || bytes.Contains(raw, []byte(saved.CredentialRef)) {
			t.Fatal("invalid or sensitive connection check response")
		}
	}
	counts(1)
	for _, tc := range []struct {
		key, field, value, progress string
		calls                       int32
		east, west                  int
	}{
		{"six", "tracePrefix", "ab12cd", "awaiting_candidate", 2, 1, 1},
		{"eight", "tracePrefix", "ab12cd34", "completed", 3, 1, 0},
		{"exact", "traceId", traceB, "completed", 4, 0, 1},
		{"expand", "errorCode", "E-17", "completed", 6, 1, 0},
	} {
		clues := map[string]string{tc.field: tc.value}
		if tc.key == "expand" {
			var parsed map[string]string
			alice.caseJSON(alice.caseRequest("/intake/parse", "parse-time", "", map[string]string{"text": "14:01 E-17 送出失敗"}), &parsed, 200)
			if parsed["originalTime"] != "14:01" || parsed["errorCode"] != tc.value {
				t.Fatalf("unexpected parsed clues: %v", parsed)
			}
			clues = parsed
		}
		clues["occurredAt"] = "2026-01-02T14:03:00+08:00"
		var d caseDetail
		alice.caseJSON(alice.caseRequest("/cases", tc.key, "", map[string]any{
			"description": "送出失敗", "systemId": "portal", "clues": clues,
		}), &d, 201)
		path := "/cases/" + d.Record.ID + "/investigations/" + d.Record.RunID
		var raw json.RawMessage
		eventually(t, func() bool {
			alice.caseJSON(alice.caseRequest(path, "", "", nil), &raw, 200)
			var view struct{ Run struct{ Progress string } }
			must(t, json.Unmarshal(raw, &view))
			return view.Run.Progress == tc.progress
		})
		counts(tc.calls)
		if bytes.Contains(raw, []byte(`"evidence"`)) || bytes.Contains(raw, []byte(`"sources"`)) {
			t.Fatalf("%s: support received engineering details", tc.key)
		}
		var result struct {
			Candidates []investigation.Candidate
			Coverage   []investigation.Coverage
			Evidence   []investigation.Evidence
		}
		dev.caseJSON(dev.caseRequest(path, "", "", nil), &result, 200)
		if tc.key == "six" && (len(result.Candidates) != 2 || result.Candidates[0].ID == "" || result.Candidates[0].ID == result.Candidates[1].ID || !result.Candidates[0].At.Equal(sourceTime) || !result.Candidates[1].At.Equal(sourceTime)) {
			t.Fatalf("expected two distinct simultaneous candidates: %+v", result.Candidates)
		}
		if tc.progress == "completed" && len(result.Evidence) == 0 {
			t.Fatalf("%s: missing evidence", tc.key)
		}
		var entry investigation.Coverage
		for _, c := range result.Coverage {
			if c.Phase == "candidate_search" {
				entry = c
			}
		}
		if entry.Coverage != "complete" || entry.CandidateCount != tc.east+tc.west || entry.CanAutoSelect != (tc.progress == "completed") || len(entry.Sources) != 2 {
			t.Fatalf("%s: unexpected coverage %+v", tc.key, entry)
		}
		want := map[string]int{ids[0]: tc.east, ids[1]: tc.west}
		for _, s := range entry.Sources {
			hits, ok := want[s.SourceID]
			if !ok || s.Status != "complete" || s.Hits == nil || *s.Hits != hits {
				t.Fatalf("%s: unexpected source status %+v", tc.key, s)
			}
			delete(want, s.SourceID)
		}
	}
	counts(6)
}
