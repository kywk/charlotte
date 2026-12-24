//go:build integration

package service

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"charlotte/internal/investigation"
)

type mcpAgent struct {
	t           *testing.T
	base, token string
}

type mcpReply struct {
	Result struct {
		IsError           bool
		Tools             []struct{ Name string }
		StructuredContent struct {
			Code     string
			Notice   string
			Items    []any
			Record   struct{ ID string }
			Evidence json.RawMessage
			chainRun
		}
	}
	Error *struct{ Code int }
}

func (v mcpReply) evidence(t *testing.T) []investigation.Evidence {
	t.Helper()
	var items []investigation.Evidence
	must(t, json.Unmarshal(v.Result.StructuredContent.Evidence, &items))
	return items
}

func mcpToken(t *testing.T, tenant, member string, scopes ...string) string {
	t.Helper()
	raw := rand.Text()
	digest := sha256.Sum256([]byte(raw))
	_, err := database(t).Exec(t.Context(), `INSERT INTO access_tokens(digest,tenant_id,member_id,version,scopes,expires_at)
 SELECT $1,tenant_id,id,version,$4,now()+interval '1 hour' FROM memberships WHERE tenant_id=$2 AND id=$3`, digest[:], tenant, member, scopes)
	must(t, err)
	return raw
}

func (a mcpAgent) post(method string, params any, want int, prepare ...func(*http.Request)) (v mcpReply, body string) {
	a.t.Helper()
	raw, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	must(a.t, err)
	req, err := http.NewRequestWithContext(a.t.Context(), "POST", a.base+"/mcp", bytes.NewReader(raw))
	must(a.t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("MCP-Protocol-Version", "2025-11-25")
	if a.token != "" {
		req.Header.Set("Authorization", "Bearer "+a.token)
	}
	for _, f := range prepare {
		f(req)
	}
	client := http.Client{Timeout: 12 * time.Second}
	res, err := client.Do(req)
	must(a.t, err)
	defer res.Body.Close()
	var buf bytes.Buffer
	_, err = buf.ReadFrom(res.Body)
	must(a.t, err)
	if res.StatusCode != want {
		a.t.Fatalf("%s: status %d, want %d", method, res.StatusCode, want)
	}
	if want == 200 {
		must(a.t, json.Unmarshal(buf.Bytes(), &v))
	}
	return v, buf.String()
}

func (a mcpAgent) call(name string, want int, pairs ...string) (mcpReply, string) {
	a.t.Helper()
	args := map[string]string{}
	for i := 0; i < len(pairs); i += 2 {
		args[pairs[i]] = pairs[i+1]
	}
	return a.post("tools/call", map[string]any{"name": name, "arguments": args}, want)
}

// Stands in for the version lookup. Removing the binding withdraws the location.
const mcpAdapter = `#!/bin/sh
[ -f "$1" ] || exit 1
echo x >> "$1.calls"
event=$(sed -n 's/.*"events":\[{"id":"\([^"]*\)".*/\1/p')
commit=1111111111111111111111111111111111111111
printf '{"references":[
{"event":"%s","summary":"合成部署","basis":"deployment","deployment":{"status":"complete","commit":"%s","startedAt":"2026-01-01T00:00:00Z"}},
{"event":"%s","summary":"合成位置","basis":"raises","location":{"service":"portal","commit":"%s","snapshotRef":"dogstack:portal:%s","digest":"sha256:%s","file":"src/Synthetic.java","line":7,"symbol":"submit"}}],"gaps":[]}' \
 "$event" "$commit" "$event" "$commit" "$commit" "$(printf '0%.0s' $(seq 64))"
`

func TestMCPC9C19C28(t *testing.T) {
	dir := t.TempDir()
	adapter, binding := filepath.Join(dir, "adapter.sh"), filepath.Join(dir, "binding.json")
	must(t, os.WriteFile(adapter, []byte(mcpAdapter), 0o700))
	must(t, os.WriteFile(binding, []byte("[]"), 0o600))
	t.Setenv("CHARLOTTE_KNOWLEDGE_ADAPTER", adapter)
	t.Setenv("CHARLOTTE_KNOWLEDGE_CONFIG", binding)
	// No analysis destination exists, so everything below works without AI.
	t.Setenv("CHARLOTTE_ANALYSIS_SITES", "")
	core := &chainSite{name: "core", scope: "core", match: "req-a", event: map[string]string{
		"timestamp": "2026-01-02T02:15:01Z", "traceId": "11111111111111111111111111111111", "service": "core", "eventId": "e3", "requestId": "req-a"}}
	base, password := setupLogAPI(t, "all", chainEntry("portal"), core)
	alice, dev := caseBrowser(t, base, password, "alice"), caseBrowser(t, base, password, "dev")
	var detail caseDetail
	alice.caseJSON(alice.caseRequest("/cases", "mcp-intake", "", map[string]any{"description": "合成送出失敗", "systemId": "portal",
		"clues": map[string]string{"tracePrefix": "ab12cd", "occurredAt": chainTime}}), &detail, 201)
	id, run := detail.Record.ID, detail.Record.RunID
	chainCase{dev, alice, "/cases/" + id, run}.wait(t, "downstream", "complete")

	db, tenant := database(t), t.Name()
	agent := func(member string, scopes ...string) mcpAgent {
		return mcpAgent{t, base, mcpToken(t, tenant, member, scopes...)}
	}
	reader := agent("dev", "mcp:read", "cases:read", "evidence:read")
	timeline, _ := reader.call("case_timeline", 200, "caseId", id, "runId", run)
	var location, event string
	for _, item := range timeline.evidence(t) {
		if item.Kind == "location" {
			location = item.ID
		} else if item.Kind == "event" {
			event = item.ID
		}
	}
	if location == "" || event == "" {
		t.Fatalf("incomplete timeline: %s", timeline.Result.StructuredContent.Evidence)
	}
	summary, _ := reader.call("case_summary", 200, "caseId", id)
	lookups := func() int {
		raw, err := os.ReadFile(binding + ".calls")
		must(t, err)
		return len(raw)
	}
	before := lookups()
	candidates, _ := reader.call("case_candidates", 200, "caseId", id, "runId", run)
	if n := lookups(); n != before {
		t.Fatal("reading candidates looked up versions, which can take seconds")
	}
	if summary.Result.StructuredContent.Record.ID != id || len(candidates.Result.StructuredContent.Candidates) != 1 {
		t.Fatal("missing case summary or candidate")
	}
	proof, _ := reader.call("source_evidence", 200, "caseId", id, "runId", run, "evidenceId", location)
	if !bytes.Contains(proof.Result.StructuredContent.Evidence, []byte("Synthetic.java")) {
		t.Fatalf("missing location: %s", proof.Result.StructuredContent.Evidence)
	}
	history, _ := reader.call("search_cases_knowledge", 200, "query", "合成送出失敗")
	if got := history.Result.StructuredContent; got.Items == nil || len(got.Items) != 0 || got.Notice == "" {
		t.Fatal("unreviewed history returned")
	}

	// C28: administration, delegation and a plain REST token carry no MCP right.
	for name, a := range map[string]mcpAgent{
		"admin":     agent("admin", "mcp:read", "cases:read", "evidence:read", "members:manage", "sources:manage"),
		"delegate":  agent("dev", "analysis:delegate"),
		"rest":      agent("dev", "cases:read", "evidence:read"),
		"no reader": agent("dev", "mcp:read"),
	} {
		_, real := a.call("case_summary", 403, "caseId", id)
		_, fake := a.call("case_summary", 403, "caseId", "no-such-case")
		var one, two struct{ Code string }
		must(t, json.Unmarshal([]byte(real), &one))
		must(t, json.Unmarshal([]byte(fake), &two))
		if one != two || one.Code != "insufficient_scope" {
			t.Fatalf("%s: refusal depends on the case: %v %v", name, one, two)
		}
	}
	support := agent("bob", "mcp:read", "cases:read", "evidence:read")
	support.call("case_timeline", 403, "caseId", id, "runId", run)
	support.call("source_evidence", 403, "caseId", id, "runId", run, "evidenceId", location)
	if _, body := support.call("case_candidates", 200, "caseId", id, "runId", run); strings.Contains(body, "sourceId") || strings.Contains(body, "Synthetic.java") {
		t.Fatal("technical evidence exposed to support")
	}
	for _, tool := range []string{"case_update", "query_logs", "read_credential"} {
		if v, _ := reader.call(tool, 200, "caseId", id); v.Error == nil || v.Error.Code != -32602 {
			t.Fatalf("%s must not exist", tool)
		}
	}

	// The session of the same engineer is not accepted, even with the CSRF header.
	mcpAgent{t: t, base: base}.post("tools/list", nil, 401, func(r *http.Request) {
		for _, c := range dev.http.Jar.Cookies(r.URL) {
			r.AddCookie(&http.Cookie{Name: c.Name, Value: c.Value})
		}
		r.Header.Set("X-Charlotte-CSRF", "1")
	})

	// C9: another tenant and another team see the same answer as for an unknown case.
	other := tenant + "-east"
	_, err := db.Exec(t.Context(), `WITH a AS (INSERT INTO tenants(id) VALUES ($1)),
 b AS (INSERT INTO principals(id,display_name) VALUES ($1,'agent')) SELECT`, other)
	must(t, err)
	for _, q := range []string{
		`INSERT INTO teams VALUES ($1,'desk','工程組')`, `INSERT INTO systems VALUES ($1,'portal','系統')`,
		`INSERT INTO team_systems VALUES ($1,'desk','portal')`, `INSERT INTO directory(tenant_id,principal_id) VALUES ($1,$1)`,
		`INSERT INTO memberships(tenant_id,id,principal_id,active) VALUES ($1,'dev',$1,true)`,
		`INSERT INTO member_roles VALUES ($1,'dev','engineer')`, `INSERT INTO member_teams VALUES ($1,'dev','desk')`,
	} {
		_, err := db.Exec(t.Context(), q, other)
		must(t, err)
	}
	foreign := mcpAgent{t, base, mcpToken(t, other, "dev", "mcp:read", "cases:read", "evidence:read")}
	for _, a := range []mcpAgent{foreign, agent("eve", "mcp:read", "cases:read")} {
		_, real := a.call("case_candidates", 200, "caseId", id, "runId", run)
		_, fake := a.call("case_candidates", 200, "caseId", "no-such-case", "runId", run)
		if real != fake || !strings.Contains(real, "not_found") {
			t.Fatalf("case existence exposed: %s", real)
		}
	}
	if v, _ := foreign.call("source_evidence", 200, "caseId", id, "runId", run, "evidenceId", location); !v.Result.IsError {
		t.Fatal("cross-tenant evidence returned")
	}

	// C19: a withdrawn grant hides the location at once and leaves the event readable.
	must(t, os.Remove(binding))
	if v, _ := reader.call("source_evidence", 200, "caseId", id, "runId", run, "evidenceId", location); v.Result.StructuredContent.Code != "not_found" {
		t.Fatal("withdrawn location returned")
	}
	timeline, _ = reader.call("case_timeline", 200, "caseId", id, "runId", run)
	if slices.ContainsFunc(timeline.evidence(t), func(e investigation.Evidence) bool { return e.Location != nil }) || len(timeline.evidence(t)) == 0 {
		t.Fatal("timeline must keep events without the withdrawn location")
	}
	reader.call("source_evidence", 200, "caseId", id, "runId", run, "evidenceId", event)
	expired := agent("dev", "mcp:read", "cases:read")
	digest := sha256.Sum256([]byte(expired.token))
	_, err = db.Exec(t.Context(), "UPDATE access_tokens SET expires_at=now() WHERE digest=$1", digest[:])
	must(t, err)
	expired.call("case_summary", 401, "caseId", id)
	_, err = db.Exec(t.Context(), "UPDATE memberships SET active=false,version=version+1 WHERE tenant_id=$1 AND id='dev'", tenant)
	must(t, err)
	reader.call("case_timeline", 401, "caseId", id, "runId", run)

	// The trail names the tool, outcome and resolved resource, never caller input.
	rows, err := db.Query(t.Context(), `SELECT action||' '||result||' '||coalesce(resource_id,'-') FROM audit_events
 WHERE tenant_id=ANY($1) AND action LIKE 'mcp:%'`, []string{tenant, other})
	must(t, err)
	defer rows.Close()
	var trail []string
	for rows.Next() {
		var line string
		must(t, rows.Scan(&line))
		trail = append(trail, line)
	}
	must(t, rows.Err())
	for _, want := range []string{"mcp:case_summary success " + id, "mcp:source_evidence success " + id + "/" + run + "/" + location,
		"mcp:search_cases_knowledge success -", "mcp:case_summary denied -", "mcp:source_evidence not_found -", "mcp:unknown unknown_tool -"} {
		if !slices.Contains(trail, want) {
			t.Errorf("missing audit entry %q", want)
		}
	}
	if joined := strings.Join(trail, "\n"); strings.Contains(joined, "no-such-case") || strings.Contains(joined, "合成") || strings.Contains(joined, "query_logs") {
		t.Error("audit trail kept caller input")
	}
}
