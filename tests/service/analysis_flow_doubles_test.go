//go:build integration

package service

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"charlotte/internal/analysis"
)

// logDouble returns the documents whose identifiers a search names exactly.
type logDouble struct {
	name, system string
	entry        bool
	docs         []map[string]string
	timeout      atomic.Bool
	calls        atomic.Int32
	url          string
}

func (s *logDouble) serve(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Size  int
			Query json.RawMessage
		}
		if r.Method != "POST" || r.URL.Path != "/"+s.name+"/_search" || json.NewDecoder(r.Body).Decode(&body) != nil {
			t.Errorf("%s: unexpected log request", s.name)
			w.WriteHeader(400)
			return
		}
		hits := []any{}
		if body.Size != 0 {
			s.calls.Add(1)
			if s.timeout.Load() {
				<-r.Context().Done()
				return
			}
			for i, doc := range s.docs {
				for _, field := range []string{"traceId", "requestId", "messageId", "errorCode"} {
					if doc[field] != "" && bytes.Contains(body.Query, []byte(`"`+doc[field]+`"`)) {
						hits = append(hits, map[string]any{"_index": s.name, "_id": fmt.Sprintf("doc-%s-%d", s.name, i), "_source": doc})
						break
					}
				}
			}
		}
		json.NewEncoder(w).Encode(map[string]any{"timed_out": false, "_shards": map[string]int{"total": 1, "successful": 1, "failed": 0},
			"hits": map[string]any{"total": map[string]any{"value": len(hits), "relation": "eq"}, "hits": hits}})
	}))
	t.Cleanup(server.Close)
	s.url = server.URL
}

// delivery is one packet that reached a destination, exactly as received.
type delivery struct {
	MessageID, Authorization, Body string
	Packet                         analysis.Packet
}

// turn decides one answer. The destination has the message before hold blocks.
type turn struct {
	reply any
	hold  <-chan struct{}
}

type planner func(n int, p analysis.Packet) turn

type agentTaskDouble struct {
	id    string
	reply any
}

// agentDouble speaks one of the three transports and records what it receives.
type agentDouble struct {
	mode      string
	recovery  bool
	timeoutMs int
	provider  analysis.Provider
	key       ed25519.PrivateKey // signs the cards and receipts of Corgi
	server    *httptest.Server
	down      atomic.Bool
	requests  atomic.Int32

	omitInitialArtifacts bool
	gets                 atomic.Int32

	mu      sync.Mutex
	plan    planner
	sent    []delivery
	lookups []string // message IDs asked for through the recovery extension
	tasks   map[string]agentTaskDouble
}

const (
	corgiAgent    = "/gw/v1/projects/p1/agents/triage"
	agentCardPath = "/.well-known/agent-card.json"
	recoveryExt   = "https://corgi.internal/ext/recovery/v1"
	receiptExt    = "https://corgi.internal/ext/receipt/v1"
)

func (a *agentDouble) serve(t *testing.T) {
	a.tasks = map[string]agentTaskDouble{}
	mux := http.NewServeMux()
	path, root, api := "", "", ""
	switch a.mode {
	case analysis.ModeLLM:
		path = "/v1"
		mux.HandleFunc("POST /v1/chat/completions", func(w http.ResponseWriter, r *http.Request) { a.chat(t, w, r) })
	case analysis.ModeA2A:
		path, root, api = "/agent", "/agent", "/agent"
	case analysis.ModeCorgi:
		path, root, api = "/gw", corgiAgent, corgiAgent+"/http/v1"
	}
	if root != "" {
		pub, priv, err := ed25519.GenerateKey(rand.Reader)
		must(t, err)
		a.key = priv
		mux.HandleFunc("GET "+corgiAgent, func(w http.ResponseWriter, r *http.Request) {
			json.NewEncoder(w).Encode(map[string]string{"alias": "triage", "kind": "managed", "status": "available", "cardUrl": "http://" + r.Host + corgiAgent + agentCardPath})
		})
		mux.HandleFunc("GET /gw/v1/.well-known/jwks.json", func(w http.ResponseWriter, r *http.Request) {
			json.NewEncoder(w).Encode(map[string]any{"keys": []any{map[string]string{"kid": "test", "kty": "OKP", "crv": "Ed25519",
				"alg": "EdDSA", "use": "sig", "x": base64.RawURLEncoding.EncodeToString(pub)}}})
		})
		mux.HandleFunc("GET "+root+agentCardPath, func(w http.ResponseWriter, r *http.Request) {
			card := map[string]any{"name": "triage", "supportedInterfaces": []any{map[string]string{
				"url": "http://" + r.Host + api, "protocolBinding": "HTTP+JSON", "protocolVersion": "1.0"}}}
			if a.mode == analysis.ModeCorgi {
				extensions := []any{map[string]any{"uri": receiptExt}}
				if a.recovery {
					extensions = append(extensions, map[string]any{"uri": recoveryExt,
						"params": map[string]any{"lookupByMessageId": true, "retention": "taskLifetime"}})
				}
				card["capabilities"] = map[string]any{"extensions": extensions}
				// Sorted ASCII keys without escapes are already canonical JSON.
				payload, _ := json.Marshal(card)
				encode := base64.RawURLEncoding.EncodeToString
				protected := encode([]byte(`{"alg":"EdDSA","kid":"test","typ":"JOSE"}`))
				signature := ed25519.Sign(priv, []byte(protected+"."+encode(payload)))
				card["signatures"] = []any{map[string]string{"protected": protected, "signature": encode(signature)}}
			}
			json.NewEncoder(w).Encode(card)
		})
		mux.HandleFunc("POST "+api+"/message:send", func(w http.ResponseWriter, r *http.Request) { a.message(t, w, r) })
		mux.HandleFunc("GET "+api+"/tasks", a.recover)
		mux.HandleFunc("GET "+api+"/tasks/{id}", a.task)
	}
	a.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.requests.Add(1)
		if a.down.Load() {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(a.server.Close)
	a.provider = analysis.Provider{Mode: a.mode, Endpoint: a.server.URL + path, CredentialRef: "main", TimeoutMs: a.timeoutMs}
	if a.timeoutMs == 0 {
		a.provider.TimeoutMs = 60_000
	}
	switch a.mode {
	case analysis.ModeLLM:
		a.provider.Model = "synthetic"
	case analysis.ModeCorgi:
		a.provider.Project, a.provider.Alias = "p1", "triage"
	}
}

func (a *agentDouble) credential(process string) string { return "synthetic-" + a.mode + "-" + process }

func (a *agentDouble) answer(plan planner) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.plan = plan
}

func (a *agentDouble) received() []delivery {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.sent)
}

func (a *agentDouble) recovered() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.lookups)
}

// deliver returns false if the sender disappeared before the answer was ready.
func (a *agentDouble) deliver(r *http.Request, d delivery) (agentTaskDouble, bool) {
	a.mu.Lock()
	d.Authorization = r.Header.Get("Authorization")
	n := len(a.sent) + 1
	next := turn{reply: verdict(d.Packet)}
	if a.plan != nil {
		next = a.plan(n, d.Packet)
	}
	task := agentTaskDouble{fmt.Sprintf("task-%d", n), next.reply}
	if d.MessageID != "" {
		a.tasks[d.MessageID] = task
	}
	a.sent = append(a.sent, d)
	a.mu.Unlock()
	if next.hold != nil {
		select {
		case <-next.hold:
		case <-r.Context().Done():
			return task, false
		}
	}
	return task, true
}

func (a *agentDouble) chat(t *testing.T, w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	var body struct {
		Model    string
		Messages []struct{ Role, Content string }
	}
	d := delivery{Body: string(raw)}
	if json.Unmarshal(raw, &body) != nil || body.Model != "synthetic" || len(body.Messages) != 2 ||
		json.Unmarshal([]byte(body.Messages[1].Content), &d.Packet) != nil {
		t.Error("invalid chat request")
		w.WriteHeader(400)
		return
	}
	task, ok := a.deliver(r, d)
	if !ok {
		return
	}
	content, _ := json.Marshal(task.reply)
	json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{
		"finish_reason": "stop", "message": map[string]string{"role": "assistant", "content": string(content)}}}})
}

func (a *agentDouble) message(t *testing.T, w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	var body struct {
		Message struct {
			MessageID string
			Parts     []struct {
				Data struct{ Packet analysis.Packet }
			}
		}
	}
	if json.Unmarshal(raw, &body) != nil || body.Message.MessageID == "" || len(body.Message.Parts) != 1 || r.Header.Get("A2A-Version") != "1.0" {
		t.Error("invalid agent message")
		w.WriteHeader(400)
		return
	}
	task, ok := a.deliver(r, delivery{MessageID: body.Message.MessageID, Body: string(raw), Packet: body.Message.Parts[0].Data.Packet})
	if !ok {
		return
	}
	// The gateway accepts first and reports the result through its task.
	reply := task.json("TASK_STATE_WORKING")
	if a.mode == analysis.ModeA2A {
		reply = task.json("TASK_STATE_COMPLETED")
		if a.omitInitialArtifacts {
			delete(reply, "artifacts")
		}
	}
	json.NewEncoder(w).Encode(map[string]any{"task": reply})
}

func (task agentTaskDouble) json(state string) map[string]any {
	v := map[string]any{"id": task.id, "contextId": "ctx", "status": map[string]string{"state": state}}
	if state == "TASK_STATE_COMPLETED" {
		v["artifacts"] = []any{map[string]any{"parts": []any{map[string]any{"data": canonical(task.reply)}}}}
	}
	return v
}

func (a *agentDouble) recover(w http.ResponseWriter, r *http.Request) {
	id, _ := base64.RawURLEncoding.DecodeString(r.Header.Get("Corgi-Message-Id"))
	a.mu.Lock()
	a.lookups = append(a.lookups, string(id))
	task, ok := a.tasks[string(id)]
	a.mu.Unlock()
	w.Header().Set("A2A-Extensions", recoveryExt)
	if !a.recovery || !ok {
		w.Header().Set("Corgi-Lookup", "unknown")
		io.WriteString(w, `{"tasks":[]}`)
		return
	}
	w.Header().Set("Corgi-Lookup", "found")
	json.NewEncoder(w).Encode(map[string]any{"tasks": []any{map[string]string{"id": task.id}}})
}

func (a *agentDouble) task(w http.ResponseWriter, r *http.Request) {
	a.gets.Add(1)
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, task := range a.tasks {
		if task.id == r.PathValue("id") {
			reply := task.json("TASK_STATE_COMPLETED")
			if a.mode == analysis.ModeCorgi {
				w.Header().Set("A2A-Extensions", receiptExt)
				reply["metadata"] = map[string]any{receiptExt: a.receipt(task)}
			}
			json.NewEncoder(w).Encode(reply)
			return
		}
	}
	w.WriteHeader(404)
}

// canonical is the result as Corgi publishes and signs it, with sorted keys.
func canonical(reply any) json.RawMessage {
	raw, _ := json.Marshal(reply)
	var value any
	_ = json.Unmarshal(raw, &value)
	raw, _ = json.Marshal(value)
	return raw
}

func (a *agentDouble) receipt(task agentTaskDouble) map[string]string {
	claims := map[string]string{"receiptId": "receipt-" + task.id, "taskId": task.id, "attemptId": "attempt-1", "agentId": "agent-1",
		"issuedAt": analysisTime, "outputSha256": fmt.Sprintf("%x", sha256.Sum256(canonical(task.reply)))}
	payload, _ := json.Marshal(claims)
	encode := base64.RawURLEncoding.EncodeToString
	signed := encode([]byte(`{"alg":"EdDSA","kid":"test"}`)) + "." + encode(payload)
	claims["jws"] = signed + "." + encode(ed25519.Sign(a.key, []byte(signed)))
	return claims
}

// alias finds this round's name for the first event with an outcome.
func alias(p analysis.Packet, outcome string) (id, service string) {
	for _, e := range p.Events {
		if e.Outcome == outcome {
			return e.ID, e.ServiceAlias
		}
	}
	return "", ""
}

const (
	causeEntry = "入口服務處理送件時失敗"
	causeRetry = "核心平台短暫延遲後恢復"
	causeCore  = "核心平台回應逾時"
)

// verdict overstates what a timeout proves, so the product has to correct it.
func verdict(p analysis.Packet) analysis.Analysis {
	failed, portal := alias(p, "error")
	late, core := alias(p, "timeout")
	ok, _ := alias(p, "ok")
	a := analysis.Analysis{Summary: "使用者送出申請時看到錯誤。", Facts: []analysis.Fact{{Statement: "入口回報送出失敗。", EvidenceIDs: []string{failed}}},
		Hypotheses: []analysis.Hypothesis{{Cause: causeEntry, SuspectedSystem: portal, Confidence: "高", Basis: "入口事件直接回報失敗。",
			Support: []string{failed}, Against: []string{}}},
		Gaps: []string{"核心平台的實際處理結果待查。"}, NextSteps: []string{"核對申請是否已建立。"},
		SuggestedReply: "已查到您送出申請時發生異常，我們正在確認申請結果。"}
	if late != "" && ok != "" {
		a.Hypotheses = append(a.Hypotheses,
			analysis.Hypothesis{Cause: causeRetry, SuspectedSystem: core, Confidence: "中", Basis: "同一操作逾時後重試成功。",
				Support: []string{failed, late}, Against: []string{ok}, Counterpoint: "重試成功，缺少持續中斷的證據。"},
			analysis.Hypothesis{Cause: causeCore, SuspectedSystem: core, Confidence: "高", Basis: "呼叫端等候逾時。",
				Support: []string{late}, Against: []string{ok}, Counterpoint: "稍後的呼叫成功。"})
	}
	return a
}

func ask(kind string, ids ...string) any {
	var lookups []analysis.Lookup
	for _, id := range ids {
		lookups = append(lookups, analysis.Lookup{Kind: kind, EvidenceID: id, Question: "下游是否收到這次操作？"})
	}
	return map[string]any{"lookups": lookups}
}

const analysisTime = "2026-01-02T02:15:00Z"

func at(offset time.Duration) string {
	base, _ := time.Parse(time.RFC3339, analysisTime)
	return base.Add(offset).Format(time.RFC3339Nano)
}

// The entry reports a failure, its call to the core timed out, and a retry succeeded.
func failedSubmit() (portal, gateway *logDouble) {
	portal = &logDouble{name: "portal", system: "portal", entry: true, docs: []map[string]string{
		{"timestamp": at(0), "traceId": traceA, "eventId": "entry-1", "service": "portal", "requestId": "req-alpha", "messageId": "msg-alpha",
			"errorCode": "E-17", "outcome": "error", "message": "申請送出失敗"}}}
	gateway = &logDouble{name: "gateway", system: "portal", docs: []map[string]string{
		{"timestamp": at(-30 * time.Millisecond), "eventId": "call-1", "service": "gateway", "requestId": "req-alpha", "messageId": "msg-alpha",
			"outcome": "timeout", "message": "呼叫核心平台等候逾時"},
		{"timestamp": at(3 * time.Second), "eventId": "call-2", "service": "gateway", "requestId": "req-alpha", "messageId": "msg-alpha",
			"outcome": "ok", "message": "重試呼叫核心平台成功"}}}
	return portal, gateway
}

func credentialOf(d delivery) string { return strings.TrimPrefix(d.Authorization, "Bearer ") }
