package analysis

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const cardPath = "/.well-known/agent-card.json"

const workingReply = `{"task":{"id":"job","contextId":"ctx","status":{"state":"TASK_STATE_WORKING"}}}`

func openSite(t *testing.T, site Site) Client {
	t.Helper()
	c, err := site.open()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func testAgent(t *testing.T, binding string, handler http.HandlerFunc) Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer synthetic" || r.Header.Get("A2A-Version") != "1.0" {
			t.Error("missing agent headers")
		}
		if r.URL.Path == "/agent"+cardPath {
			fmt.Fprintf(w, `{"supportedInterfaces":[{"url":"http://%s/agent","protocolBinding":%q,"protocolVersion":"1.0"}]}`, r.Host, binding)
			return
		}
		handler(w, r)
	}))
	t.Cleanup(srv.Close)
	return openSite(t, Site{Mode: ModeA2A, Endpoint: srv.URL + "/agent/", Credential: "synthetic"})
}

func checkAgentSend(t *testing.T, dec *json.Decoder) {
	t.Helper()
	var req struct {
		Message struct {
			MessageID, Role string
			Parts           []struct{ Data struct{ Packet Packet } }
		}
		Configuration struct{ ReturnImmediately bool }
	}
	m := &req.Message
	if dec.Decode(&req) != nil || m.MessageID != "mm-1" || m.Role != "ROLE_USER" || len(m.Parts) != 1 || m.Parts[0].Data.Packet.Symptoms != "test" || !req.Configuration.ReturnImmediately {
		t.Error("invalid send envelope")
	}
}

func agentRequest() Request { return Request{MessageID: "mm-1", Packet: Packet{Symptoms: "test"}} }

func TestA2ALostReply(t *testing.T) {
	var requests atomic.Int32
	c := testAgent(t, "HTTP+JSON", func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		checkAgentSend(t, json.NewDecoder(r.Body))
		panic(http.ErrAbortHandler)
	})
	if r, err := c.Send(t.Context(), agentRequest()); err != nil || r.State != Unknown {
		t.Fatal("lost reply must stay unknown")
	}
	// A direct agent cannot be asked for a message ID.
	if r, err := c.Resume(t.Context(), "mm-1", ""); err != nil || r.State != Unknown || requests.Load() != 1 {
		t.Fatal("unsafe lookup or second dispatch")
	}
}

func TestA2ACardURL(t *testing.T) {
	var sends atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case cardPath:
			fmt.Fprintf(w, `{"supportedInterfaces":[{"url":"http://%s/api/v1","protocolBinding":"HTTP+JSON","protocolVersion":"1.0"}]}`, r.Host)
		case "/api/v1/message:send":
			sends.Add(1)
			fmt.Fprint(w, workingReply)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	c := openSite(t, Site{Mode: ModeA2A, Endpoint: srv.URL + "/api/v1", CardURL: srv.URL + cardPath})
	if r, err := c.Send(t.Context(), agentRequest()); err != nil || r.State != Running || sends.Load() != 1 {
		t.Fatalf("%+v %v", r, err)
	}
	if _, err := (Site{Mode: ModeA2A, Endpoint: "https://agent.example.test/api", CardURL: "https://other.example.test" + cardPath}).open(); err == nil {
		t.Fatal("card on another host accepted")
	}
}

func TestA2ARPC(t *testing.T) {
	var sends, gets atomic.Int32
	c := testAgent(t, "JSONRPC", func(w http.ResponseWriter, r *http.Request) {
		var rpc struct {
			JSONRPC, ID, Method string
			Params              json.RawMessage
		}
		if r.Method != "POST" || r.URL.Path != "/agent" || r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(r.Body).Decode(&rpc) != nil || rpc.JSONRPC != "2.0" || rpc.ID == "" {
			t.Error("invalid RPC")
			return
		}
		fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%q,`, rpc.ID)
		switch rpc.Method {
		case "SendMessage":
			sends.Add(1)
			checkAgentSend(t, json.NewDecoder(strings.NewReader(string(rpc.Params))))
			fmt.Fprint(w, `"result":`+workingReply+`}`)
		case "GetTask":
			if !strings.Contains(string(rpc.Params), `"id":"job"`) {
				t.Error("invalid task id")
			}
			if gets.Add(1) == 1 {
				fmt.Fprint(w, `"result":{"id":"job","status":{"state":"TASK_STATE_COMPLETED"},"artifacts":[{"parts":[{"text":"{}"}]}]}}`)
			} else {
				fmt.Fprint(w, `"error":{"code":-32001,"message":"missing"}}`)
			}
		default:
			t.Error("unknown operation")
		}
	})
	r, err := c.Send(t.Context(), agentRequest())
	if err != nil || r.State != Running || r.TaskID != "job" || r.ContextID != "ctx" {
		t.Fatal("missing task")
	}
	for _, want := range []State{Completed, Failed} {
		got, err := c.Resume(t.Context(), "mm-1", r.TaskID)
		if err != nil || got.State != want || got.TaskID != "job" || want == Completed && string(got.Raw) != "{}" {
			t.Fatalf("expected %s", want)
		}
	}
	if sends.Load() != 1 || gets.Load() != 2 {
		t.Fatal("unexpected RPC counts")
	}
}

func TestA2ASendOutcome(t *testing.T) {
	for _, tc := range []struct {
		name  string
		code  int
		body  string
		state State
		err   error
	}{
		{"rejected", 403, "", "", ErrNotAccepted},
		{"redirect", 307, "", Unknown, nil},
		{"gateway", 502, workingReply, Unknown, nil},
		{"malformed", 200, "{", Unknown, nil},
		{"truncated", 200, workingReply, Unknown, nil},
		{"large", 200, workingReply + strings.Repeat(" ", 1<<20), Unknown, nil},
		{"message", 200, `{"message":{"role":"ROLE_AGENT","parts":[{"text":"{}"}]}}`, Completed, nil},
		{"wrong role", 200, `{"message":{"role":"ROLE_USER","parts":[{"text":"{}"}]}}`, Unknown, nil},
		{"status text only", 200, `{"task":{"id":"job","status":{"state":"TASK_STATE_COMPLETED","message":{"role":"ROLE_AGENT","parts":[{"text":"{}"}]}}}}`, Failed, nil},
		{"fenced", 200, "{\"message\":{\"role\":\"ROLE_AGENT\",\"parts\":[{\"text\":\"```json\\n{}\\n```\"}]}}", Completed, nil},
		{"request timeout", 408, "", Unknown, nil},
		{"ambiguous", 200, `{"message":{"role":"ROLE_AGENT","parts":[{"data":{}},{"text":"{}"}]}}`, Failed, nil},
		{"invalid", 200, `{"message":{"role":"ROLE_AGENT","parts":[{"text":"{} {}"}]}}`, Failed, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var sends atomic.Int32
			c := testAgent(t, "HTTP+JSON", func(w http.ResponseWriter, r *http.Request) {
				sends.Add(1)
				if tc.code == 307 {
					w.Header().Set("Location", "/elsewhere")
				}
				if tc.name == "truncated" {
					w.Header().Set("Content-Length", "500")
				}
				w.WriteHeader(tc.code)
				fmt.Fprint(w, tc.body)
			})
			r, err := c.Send(t.Context(), agentRequest())
			if err != tc.err || r.State != tc.state || sends.Load() != 1 || tc.state == Completed && string(r.Raw) != "{}" {
				t.Fatal("unexpected send outcome")
			}
		})
	}
}

func TestA2AResumeState(t *testing.T) {
	for state, want := range map[string]State{"SUBMITTED": Running, "WORKING": Running, "FAILED": Failed, "REJECTED": Failed, "AUTH_REQUIRED": Failed, "INPUT_REQUIRED": Failed, "CANCELED": Cancelled, "404": Failed, "503": Running} {
		t.Run(state, func(t *testing.T) {
			var gets atomic.Int32
			c := testAgent(t, "HTTP+JSON", func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.URL.Path != "/agent/tasks/job" {
					t.Error("unexpected send or list")
				}
				gets.Add(1)
				switch state {
				case "404":
					w.WriteHeader(404)
				case "503":
					w.WriteHeader(503)
				default:
					fmt.Fprintf(w, `{"id":"job","status":{"state":"TASK_STATE_%s"}}`, state)
				}
			})
			if r, err := c.Resume(t.Context(), "mm-1", "job"); err != nil || r.State != want || r.TaskID != "job" || gets.Load() != 1 && state != "503" {
				t.Fatalf("expected %s", want)
			}
		})
	}
}

func TestA2ARejectsUntrustedCard(t *testing.T) {
	var calls atomic.Int32
	foreign := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls.Add(1) }))
	defer foreign.Close()
	for _, target := range []string{foreign.URL, "/agent/below", "/agent2", "/agent/../escape", "/agent/%2e%2e/escape", "redirect", "oversize", "unavailable"} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "GET" || r.URL.Path != "/agent"+cardPath {
				calls.Add(1)
				return
			}
			switch target {
			case "redirect":
				http.Redirect(w, r, foreign.URL, 302)
				return
			case "unavailable":
				w.WriteHeader(503)
				return
			case "oversize":
				fmt.Fprint(w, strings.Repeat(" ", 1<<20))
			}
			u := target
			if target == "oversize" {
				u = "http://" + r.Host + "/agent"
			} else if target != foreign.URL {
				u = "http://" + r.Host + target
			}
			fmt.Fprintf(w, `{"supportedInterfaces":[{"protocolBinding":"HTTP+JSON","protocolVersion":"1.0","url":%q}]}`, u)
		}))
		c := openSite(t, Site{Mode: ModeA2A, Endpoint: srv.URL + "/agent", Credential: "synthetic"})
		_, err := c.Send(t.Context(), agentRequest())
		srv.Close()
		if err != ErrNotAccepted || calls.Load() != 0 {
			t.Fatal("untrusted card caused a request")
		}
	}
}

func TestA2ACancelAfterWrite(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var sends atomic.Int32
	c := testAgent(t, "HTTP+JSON", func(w http.ResponseWriter, r *http.Request) {
		sends.Add(1)
		checkAgentSend(t, json.NewDecoder(r.Body))
		cancel()
		<-r.Context().Done()
	})
	if r, err := c.Send(ctx, agentRequest()); err != nil || r.State != Unknown || sends.Load() != 1 {
		t.Fatal("cancelled send must stay unknown")
	}
}

func TestA2ARefusedBeforeWrite(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("unexpected request") }))
	srv.Close()
	c := openSite(t, Site{Mode: ModeA2A, Endpoint: srv.URL})
	if _, err := c.Send(t.Context(), agentRequest()); err != ErrNotAccepted {
		t.Fatal("refused connection reported as sent")
	}
}

// A replacement worker only has the saved IDs and the deployment grant.
// Temporary discovery failure must not lose the task or send another message.
func TestA2AFreshClientRecovery(t *testing.T) {
	var sends, gets atomic.Int32
	var offline atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/agent"+cardPath:
			if offline.Load() {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			fmt.Fprintf(w, `{"supportedInterfaces":[{"url":"http://%s/agent","protocolBinding":"HTTP+JSON","protocolVersion":"1.0"}]}`, r.Host)
		case r.Method == http.MethodPost:
			sends.Add(1)
			fmt.Fprint(w, workingReply)
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/tasks/job"):
			gets.Add(1)
			fmt.Fprint(w, `{"id":"job","status":{"state":"TASK_STATE_COMPLETED"},"artifacts":[{"parts":[{"text":"{}"}]}]}`)
		default:
			t.Error("unexpected operation")
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer srv.Close()
	site := Site{Mode: ModeA2A, Endpoint: srv.URL + "/agent"}
	first, err := openSite(t, site).Send(t.Context(), agentRequest())
	if err != nil || first.State != Running || first.TaskID != "job" {
		t.Fatal(first, err)
	}
	offline.Store(true)
	wait, err := openSite(t, site).Resume(t.Context(), "mm-1", first.TaskID)
	if err != nil || wait.State != Running || wait.TaskID != first.TaskID || gets.Load() != 0 {
		t.Fatal(wait, err)
	}
	offline.Store(false)
	done, err := openSite(t, site).Resume(t.Context(), "mm-1", wait.TaskID)
	if err != nil || done.State != Completed || string(done.Raw) != "{}" || sends.Load() != 1 || gets.Load() != 1 {
		t.Fatal(done, err, sends.Load(), gets.Load())
	}
}

func TestDirectResultLookup(t *testing.T) {
	const complete = `{"id":"job","status":{"state":"TASK_STATE_COMPLETED"}`
	const valid = complete + `,"artifacts":[{"parts":[{"data":{"ok":true}}]}]}`
	const empty = complete + `}`
	for _, tc := range []struct {
		name, initial, next string
		want                State
		gets                int32
	}{
		{"missing", empty, valid, Completed, 1},
		{"null", complete + `,"artifacts":null}`, valid, Completed, 1},
		{"empty", complete + `,"artifacts":[ ]}`, valid, Completed, 1},
		{"still empty", empty, empty, Failed, 1},
		{"unavailable", empty, "", Failed, 1},
		{"working", empty, `{"id":"job","status":{"state":"TASK_STATE_WORKING"}}`, Failed, 1},
		{"other task", empty, strings.Replace(valid, "job", "other", 1), Failed, 1},
		{"invalid", empty, complete + `,"artifacts":[{"parts":[{"text":"oops"}]}]}`, Failed, 1},
		{"expired", empty, valid, Failed, 0},
		{"revoked", empty, valid, Failed, 0},
		{"no id", `{"status":{"state":"TASK_STATE_COMPLETED"}}`, valid, Unknown, 0},
		{"already present", valid, "", Completed, 0},
		{"invalid present", complete + `,"artifacts":[{"parts":[{"text":"oops"}]}]}`, valid, Failed, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var sends, gets atomic.Int32
			c := testAgent(t, "HTTP+JSON", func(w http.ResponseWriter, r *http.Request) {
				switch r.Method + " " + r.URL.Path {
				case "POST /agent/message:send":
					sends.Add(1)
					fmt.Fprintf(w, `{"task":%s}`, tc.initial)
				case "GET /agent/tasks/job":
					gets.Add(1)
					if tc.next == "" {
						w.WriteHeader(503)
						return
					}
					fmt.Fprint(w, tc.next)
				default:
					t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
				}
			})
			timeout := 5 * time.Second
			if tc.name == "expired" {
				timeout = 500 * time.Millisecond
			}
			ctx, cancel := context.WithTimeout(t.Context(), timeout)
			defer cancel()
			req := agentRequest()
			req.AllowResultLookup = func(check context.Context) bool {
				if check != ctx {
					t.Error("lookup changed the send context")
				}
				if tc.name == "expired" {
					<-check.Done()
				}
				return tc.name != "revoked"
			}
			r, err := c.Send(ctx, req)
			if err != nil || r.State != tc.want || sends.Load() != 1 || gets.Load() != tc.gets || r.State == Completed && string(r.Raw) != `{"ok":true}` {
				t.Fatalf("state %s, err %v, raw %s, sends %d, gets %d", r.State, err, r.Raw, sends.Load(), gets.Load())
			}
		})
	}
}
