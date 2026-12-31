package investigation

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestC6MaskText(t *testing.T) {
	mask := NewMasker([]string{"Trace.Z+abc", "req-abcd", "E42", "abc", "REQ-ABCD-extra", "trace-123456789-tail"})
	for i, value := range []string{
		"demo+tag@example.org", "0912-345-678", "+886 912 345 678", "(02) 2345-6789", "A123456789",
		"4111 1111 1111 1111", "1234567890123456789", "192.0.2.8", "2001:db8::1", "::1", "::ffff:192.0.2.1", "TRACE-123456789-tail", "fe80::1234:5678:abcd:12",
		"https://example.org/demo?key=abc", "Bearer abc.def", "eyJhbGciOiJub25lIn0.e30.demo",
		"password=sample", "access_token=sample", `"apiKey": "test value"`, `"password":"demo\"value"`,
		`"Authorization": "Bearer foo"`, "12345678-1234-1234-1234-123456789abc", "abcdef1234567890",
		"tRacE.z+AbC", "REQ-ABCD", "req-abcd-extra",
	} {
		if mask("前 "+value+" 後") != "前 [遮罩] 後" {
			t.Errorf("sensitive case %d", i)
		}
	}
	for i, value := range []string{"錯誤碼 E42、PAY-1234，重試成功", "HTTP 504 逾時 3000ms，等候 1.5 秒", "abc 12:34:56", "共花費 120000 毫秒", "traceXzabc", "請於 2026-12-23 再試"} {
		if mask(value) != value {
			t.Errorf("overmasked case %d", i)
		}
	}
}

func TestMessageAndOutcome(t *testing.T) {
	s := graphSource("entry", "test", "shared")
	s.Name = "demo"
	s.Endpoint = "https://example.org"
	s.Indices = []string{"logs"}
	s.SystemIDs = []string{"test"}
	s.MaxHits = 10
	s.TimeoutMs = 500
	s.TimeZone = "UTC"
	s.Fields = map[string]string{"traceId": "trace", "timestamp": "at", "errorCode": "code", "outcome": "status", "message": "text", "requestId": "request"}
	if !validSource(s.SourceInput) {
		t.Fatal("mapping rejected")
	}
	now := time.Now()
	for _, key := range []string{"outcome", "message"} {
		s.CorrelationFields = []string{key}
		body, _ := elasticQuery(s, Query{From: now, To: now, Match: map[string][]string{key: {"abc"}}})
		if validSource(s.SourceInput) || body != nil {
			t.Fatal("display field searchable")
		}
	}
	s.CorrelationFields = nil
	s.Fields["requestId"] = "text"
	if validSource(s.SourceInput) {
		t.Fatal("message copied to identifier")
	}
	s.Fields["requestId"] = "request"
	row := elasticHit{Index: "logs", ID: "doc1", Source: map[string]any{"at": "2026-12-23T00:00:00Z", "trace": "traceXYZ", "request": "REQ-test", "code": "E42", "text": "traceXYZ req-TEST demo@example.org 密碼=sample E42 " + strings.Repeat("字", 350)}}
	for value, want := range map[any]string{json.Number("408"): "timeout", "504": "timeout", " TIMEOUT ": "timeout", "Success": "ok", "201": "ok", "FAILURE": "error", "503": "error", "other": "unknown"} {
		row.Source["status"] = value
		e, ok := elasticEvent(s, row, time.UTC)
		if !ok || e.Outcome != want || e.Keys["outcome"] != "" || e.Keys["message"] != "" || utf8.RuneCountInString(e.Message) != 300 || !strings.HasPrefix(e.Message, "[遮罩] [遮罩] [遮罩] [遮罩] E42") {
			t.Fatal("event mapping")
		}
		items, _ := BuildEvidence([]Source{s}, Group{Events: []Event{e}}, nil)
		if len(items) != 1 || items[0].Outcome != want || items[0].Summary != e.Message {
			t.Fatal("event evidence")
		}
		data, _ := json.Marshal(Report{Entries: map[string]Result{"entry": {Events: []Event{e}}}, Evidence: items})
		if strings.Contains(string(data), "example.org") || strings.Contains(string(data), "sample") {
			t.Fatal("unmasked report")
		}
	}
	delete(s.Fields, "outcome")
	e, _ := elasticEvent(s, row, time.UTC)
	if e.Outcome != "error" {
		t.Fatal("missing error fallback")
	}
	delete(row.Source, "code")
	e, _ = elasticEvent(s, row, time.UTC)
	if e.Outcome != "unknown" {
		t.Fatal("missing unknown fallback")
	}
}

func TestMirrorMessageAndOutcome(t *testing.T) {
	sources := []Source{graphSource("a", "test", "scope"), graphSource("b", "test", "scope")}
	one := graphEvent("a", "one", "trace", 1)
	one.EventID = "same"
	one.Message = "逾時"
	one.Outcome = "timeout"
	two := one
	two.Origin.SourceID = "b"
	for i := range 3 {
		other := two
		if i == 1 {
			other.Message = "成功"
		}
		if i == 2 {
			other.Outcome = "ok"
		}
		events, gaps := BuildEvidence(sources, Group{Events: []Event{one, other}}, nil)
		if (len(events) == 1) != (i == 0) || (len(gaps.Texts) == 0) != (i == 0) {
			t.Fatal("mirror comparison")
		}
	}
}
