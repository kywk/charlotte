package mcp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"charlotte/internal/identity"
)

type harness struct {
	*server
	records []string
	reads   int
	fail    error
}

func setup(grants ...string) *harness {
	h := &harness{}
	mux := http.NewServeMux()
	h.server = &server{mux: mux, origin: "https://desk.example",
		authn: func(w http.ResponseWriter, r *http.Request) (identity.Actor, bool) {
			if r.Header.Get("Authorization") != "Bearer good" {
				identity.Problem(w, 401, "unauthenticated")
				return identity.Actor{}, false
			}
			return identity.Actor{Session: identity.Session{Permissions: grants}}, true
		},
		audit: func(_ context.Context, _ identity.Actor, action, result, resource string) error {
			h.records = append(h.records, action+" "+result+" "+resource)
			return h.fail
		}}
	read := func(body string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			h.reads++
			if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "Bearer good" {
				w.WriteHeader(401)
				return
			}
			fmt.Fprint(w, body)
		}
	}
	mux.HandleFunc("POST /mcp", h.serve)
	mux.HandleFunc("GET /api/v1/cases/c1", read(`{"record":{"id":"c1"},"intake":{"contact":"private-contact"},"events":[],"allowedActions":["assign"]}`))
	mux.HandleFunc("GET /api/v1/cases/c1/investigations/r1", read(`{"run":{"id":"r1"},"candidates":[],"assessment":{"summary":"guess"},
 "evidence":[{"id":"late","at":"2026-01-02T02:15:01.5Z"},{"id":"early","at":"2026-01-02T10:15:01+08:00"}]}`))
	mux.HandleFunc("GET /api/v1/knowledge", func(w http.ResponseWriter, r *http.Request) {
		body := `{"items":[]}`
		if v := r.URL.Query(); v.Get("status") == "approved" && v.Get("q") == "a&b=c" {
			body = `{"items":[{"id":"k1","title":"合成案例","symptoms":"s","confirmedCause":"c","solution":"d","caseId":"private-case","reviewReason":"private-reason"}]}`
		}
		read(body)(w, r)
	})
	mux.HandleFunc("GET /api/v1/cases/down", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(503) })
	mux.HandleFunc("GET /api/v1/cases/revoked", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(401) })
	return h
}

func (h *harness) post(body string, headers ...string) (*httptest.ResponseRecorder, map[string]any) {
	r := httptest.NewRequest("POST", "/mcp", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer good")
	r.Header.Set("MCP-Protocol-Version", "2025-11-25")
	for i := 0; i < len(headers); i += 2 {
		if r.Header.Del(headers[i]); headers[i+1] != "" {
			r.Header.Set(headers[i], headers[i+1])
		}
	}
	w := httptest.NewRecorder()
	h.mux.ServeHTTP(w, r)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w, out
}

func toolCall(name, args string) string {
	return fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, name, args)
}

func errorCode(out map[string]any) float64 {
	e, _ := out["error"].(map[string]any)
	code, _ := e["code"].(float64)
	return code
}

var all = []string{"mcp:read", "cases:read", "evidence:read"}

const list = `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`

func TestTransportGuards(t *testing.T) {
	for name, c := range map[string]struct {
		body    string
		headers []string
		status  int
		code    float64
	}{
		"allowed origin":   {list, []string{"Origin", "https://desk.example"}, 200, 0},
		"foreign origin":   {list, []string{"Origin", "https://evil.example"}, 403, 0},
		"null origin":      {list, []string{"Origin", "null"}, 403, 0},
		"cookie only":      {list, []string{"Authorization", "", "Cookie", "charlotte_session=good"}, 401, 0},
		"bad token":        {list, []string{"Authorization", "Bearer bad"}, 401, 0},
		"content type":     {list, []string{"Content-Type", "text/plain"}, 415, 0},
		"oversized":        {`{"a":"` + strings.Repeat("x", maxBody) + `"}`, nil, 413, 0},
		"not JSON":         {`{`, nil, 400, -32700},
		"batch":            {`[` + list + `]`, nil, 400, -32600},
		"null ID":          {`{"jsonrpc":"2.0","id":null,"method":"tools/list"}`, nil, 400, -32600},
		"folded field":     {`{"jsonrpc":"2.0","id":1,"Method":"tools/list"}`, nil, 400, -32600},
		"response":         {`{"jsonrpc":"2.0","id":1,"result":{}}`, nil, 400, -32600},
		"silent call":      {`{"jsonrpc":"2.0","method":"tools/call","params":{"name":"case_summary"}}`, nil, 400, -32600},
		"notification":     {`{"jsonrpc":"2.0","method":"notifications/initialized"}`, nil, 202, 0},
		"missing version":  {list, []string{"MCP-Protocol-Version", ""}, 400, -32020},
		"unknown version":  {list, []string{"MCP-Protocol-Version", "1900-01-01"}, 400, -32022},
		"missing metadata": {list, []string{"MCP-Protocol-Version", current}, 400, -32602},
		"unknown method":   {`{"jsonrpc":"2.0","id":1,"method":"resources/list"}`, nil, 404, -32601},
		"unknown cursor":   {`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"cursor":"x"}}`, nil, 400, -32602},
	} {
		t.Run(name, func(t *testing.T) {
			h := setup(all...)
			w, out := h.post(c.body, c.headers...)
			if w.Code != c.status || errorCode(out) != c.code {
				t.Fatalf("got %d %s", w.Code, w.Body)
			}
			if (w.Header().Get("WWW-Authenticate") != "") != (c.status == 401) {
				t.Fatalf("unexpected challenge %q", w.Header().Get("WWW-Authenticate"))
			}
			if h.reads != 0 {
				t.Fatal("a rejected message reached case data")
			}
		})
	}
	w := httptest.NewRecorder()
	setup().mux.ServeHTTP(w, httptest.NewRequest("GET", "/mcp", nil))
	if w.Code != 405 {
		t.Fatalf("GET returned %d", w.Code)
	}
}

func TestCurrentRevision(t *testing.T) {
	meta := `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}`
	discover := `{"jsonrpc":"2.0","id":"d","method":"server/discover","params":{` + meta + `}}`
	call := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"case_summary","arguments":{"caseId":"c1"},` + meta + `}}`
	encoded := "=?base64?" + base64.StdEncoding.EncodeToString([]byte("case_summary")) + "?="
	for name, c := range map[string]struct {
		body, version, method, tool string
		status                      int
		code                        float64
	}{
		"discover":         {discover, current, "server/discover", "", 200, 0},
		"call":             {call, current, "tools/call", "case_summary", 200, 0},
		"encoded name":     {call, current, "tools/call", encoded, 200, 0},
		"version mismatch": {call, "2025-11-25", "tools/call", "case_summary", 400, -32020},
		"method mismatch":  {call, current, "tools/list", "case_summary", 400, -32020},
		"name mismatch":    {call, current, "tools/call", "case_timeline", 400, -32020},
		"missing name":     {call, current, "tools/call", "", 400, -32020},
	} {
		t.Run(name, func(t *testing.T) {
			w, out := setup(all...).post(c.body, "MCP-Protocol-Version", c.version, "Mcp-Method", c.method, "Mcp-Name", c.tool)
			if w.Code != c.status || errorCode(out) != c.code {
				t.Fatalf("got %d %s", w.Code, w.Body)
			}
			if result, ok := out["result"].(map[string]any); c.status == 200 && (!ok || result["resultType"] != "complete") {
				t.Fatalf("incomplete result %s", w.Body)
			}
		})
	}
}

func TestInitializeNegotiatesHandshakeRevision(t *testing.T) {
	for asked, want := range map[string]string{"2025-06-18": "2025-06-18", "2024-11-05": "2025-11-25", current: "2025-11-25"} {
		_, out := setup(all...).post(`{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"`+asked+`","capabilities":{}}}`, "MCP-Protocol-Version", "")
		result, _ := out["result"].(map[string]any)
		if result["protocolVersion"] != want || out["id"] != float64(0) {
			t.Errorf("%s: %v", asked, out)
		}
	}
}

func TestToolsFollowGrants(t *testing.T) {
	for _, c := range []struct{ grants, want []string }{
		{all, []string{"case_summary", "case_candidates", "case_timeline", "source_evidence", "search_cases_knowledge"}},
		{[]string{"mcp:read", "cases:read"}, []string{"case_summary", "case_candidates", "search_cases_knowledge"}},
		{[]string{"mcp:read", "evidence:read"}, []string{}},
	} {
		_, out := setup(c.grants...).post(list)
		got := []string{}
		for _, v := range out["result"].(map[string]any)["tools"].([]any) {
			tool := v.(map[string]any)
			got = append(got, tool["name"].(string))
			if tool["annotations"].(map[string]any)["readOnlyHint"] != true || tool["inputSchema"].(map[string]any)["additionalProperties"] != false {
				t.Errorf("unsafe declaration %v", tool)
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%v: got %v", c.grants, got)
		}
	}
	// Existing and unknown cases are refused alike, before any read.
	for _, grants := range [][]string{{"members:manage", "sources:manage"}, {"cases:read", "evidence:read"}, {"mcp:read", "cases:read"}} {
		h := setup(grants...)
		known, _ := h.post(toolCall("case_timeline", `{"caseId":"c1","runId":"r1"}`))
		unknown, _ := h.post(toolCall("case_timeline", `{"caseId":"c9","runId":"r9"}`))
		if known.Code != 403 || unknown.Code != 403 || known.Header().Get("WWW-Authenticate") != unknown.Header().Get("WWW-Authenticate") || h.reads != 0 {
			t.Errorf("%v: %d %d, reads %d", grants, known.Code, unknown.Code, h.reads)
		}
		if !slices.Equal(h.records, []string{"mcp:case_timeline denied ", "mcp:case_timeline denied "}) {
			t.Errorf("%v: audit %v", grants, h.records)
		}
	}
}

func TestToolResultsAndAudit(t *testing.T) {
	for name, c := range map[string]struct {
		tool, args, audit string
		has, lacks        []string
	}{
		"summary":    {"case_summary", `{"caseId":"c1"}`, "mcp:case_summary success c1", []string{`"record"`}, []string{"private-contact", "allowedActions"}},
		"candidates": {"case_candidates", `{"caseId":"c1","runId":"r1"}`, "mcp:case_candidates success c1/r1", []string{`"candidates"`}, []string{"evidence", "guess"}},
		"evidence":   {"source_evidence", `{"caseId":"c1","runId":"r1","evidenceId":"late"}`, "mcp:source_evidence success c1/r1/late", []string{"late"}, []string{"early"}},
		"no history": {"search_cases_knowledge", `{"query":"private-words"}`, "mcp:search_cases_knowledge success ", []string{`"items":[]`, "查無"}, []string{"private-words"}},
		"history": {"search_cases_knowledge", `{"query":"a&b=c"}`, "mcp:search_cases_knowledge success ",
			[]string{"合成案例", `"confirmedCause":"c"`, "歷史案例只供查證方向，不代表本案原因相同。"}, []string{"private-case", "private-reason"}},

		"unknown evidence": {"source_evidence", `{"caseId":"c1","runId":"r1","evidenceId":"x"}`, "mcp:source_evidence not_found ", []string{"not_found"}, nil},
		"unknown case":     {"case_summary", `{"caseId":"c9"}`, "mcp:case_summary not_found ", []string{"not_found"}, nil},
		"dot segment":      {"case_summary", `{"caseId":".."}`, "mcp:case_summary not_found ", []string{"not_found"}, nil},
		"unavailable":      {"case_summary", `{"caseId":"down"}`, "mcp:case_summary unavailable ", []string{"unavailable"}, nil},
		"extra field":      {"case_summary", `{"caseId":"c1","tenantId":"east"}`, "mcp:case_summary invalid_arguments ", []string{"invalid_arguments"}, nil},
		"folded field":     {"case_summary", `{"caseid":"c1"}`, "mcp:case_summary invalid_arguments ", []string{"invalid_arguments"}, nil},
		"path in ID":       {"case_summary", `{"caseId":"c1/investigations/r1"}`, "mcp:case_summary invalid_arguments ", []string{"invalid_arguments"}, nil},
		"blank query":      {"search_cases_knowledge", `{"query":" "}`, "mcp:search_cases_knowledge invalid_arguments ", []string{"invalid_arguments"}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			h := setup(all...)
			w, out := h.post(toolCall(c.tool, c.args), "Cookie", "charlotte_session=other")
			result, ok := out["result"].(map[string]any)
			if w.Code != 200 || !ok || result["isError"] != !strings.Contains(c.audit, "success") {
				t.Fatalf("got %d %s", w.Code, w.Body)
			}
			text := result["content"].([]any)[0].(map[string]any)["text"].(string)
			for _, want := range c.has {
				if !strings.Contains(text, want) {
					t.Errorf("missing %s in %s", want, text)
				}
			}
			for _, secret := range c.lacks {
				if strings.Contains(text, secret) {
					t.Errorf("leaked %s in %s", secret, text)
				}
			}
			if !slices.Equal(h.records, []string{c.audit}) {
				t.Errorf("audit %q", h.records)
			}
		})
	}
}

func TestTimelineIsChronological(t *testing.T) {
	w, _ := setup(all...).post(toolCall("case_timeline", `{"caseId":"c1","runId":"r1"}`))
	body := w.Body.String()
	if early, late := strings.Index(body, "early"), strings.Index(body, "late"); early < 0 || late < early || strings.Contains(body, "guess") {
		t.Fatalf("unexpected timeline %s", body)
	}
}

func TestCallFailsClosed(t *testing.T) {
	h := setup(all...)
	h.fail = errors.New("audit offline")
	if w, _ := h.post(toolCall("case_summary", `{"caseId":"c1"}`)); w.Code != 503 || strings.Contains(w.Body.String(), "record") {
		t.Fatalf("returned data without an audit entry: %d %s", w.Code, w.Body)
	}
	h = setup(all...)
	if w, _ := h.post(toolCall("case_summary", `{"caseId":"revoked"}`)); w.Code != 401 || w.Header().Get("WWW-Authenticate") == "" {
		t.Fatalf("revocation during a call returned %d", w.Code)
	}
	h = setup(all...)
	_, out := h.post(toolCall("private-name", `{}`))
	if errorCode(out) != -32602 || !slices.Equal(h.records, []string{"mcp:unknown unknown_tool "}) {
		t.Fatalf("unknown tool: %v %v", out, h.records)
	}
}
