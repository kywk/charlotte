package analysis

import (
	"encoding/json"
	"testing"

	"github.com/kywk/rudy/rudytest"
)

func testCorgi(t *testing.T) (*rudytest.Corgi, Site) {
	t.Helper()
	gateway := rudytest.NewCorgi(t)
	s := gateway.Source()
	credential, err := s.Runtime.Credentials.Resolve(t.Context(), s.CredentialRef)
	if err != nil {
		t.Fatal(err)
	}
	return gateway, Site{Mode: ModeCorgi, Endpoint: s.Endpoint, Project: s.Corgi.ProjectID, Alias: s.Corgi.Alias, Credential: credential}
}

func working(data string, receipt rudytest.ReceiptState) rudytest.CorgiReply {
	return rudytest.CorgiReply{TaskReply: rudytest.TaskReply{Working: 1, Data: json.RawMessage(data)}, Receipt: receipt}
}

func TestCorgiReceipt(t *testing.T) {
	for _, tc := range []struct {
		name    string
		receipt rudytest.ReceiptState
		data    string
		state   State
	}{
		{"valid", rudytest.ReceiptValid, `{"value":1234567890123456789}`, Completed},
		{"missing", rudytest.ReceiptMissing, `{}`, Failed},
		{"tampered", rudytest.ReceiptTampered, `{}`, Failed},
		{"not an object", rudytest.ReceiptValid, `[]`, Failed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gateway, site := testCorgi(t)
			gateway.Reply(working(tc.data, tc.receipt))
			c := openSite(t, site)
			r, err := c.Send(t.Context(), agentRequest())
			if err != nil || r.State != Running || r.TaskID == "" {
				t.Fatalf("send: %+v %v", r, err)
			}
			task := r.TaskID
			for range 3 {
				if r.State == Running {
					r, err = c.Resume(t.Context(), "mm-1", task)
				}
			}
			if err != nil || r.State != tc.state || r.TaskID != task || tc.state == Completed && string(r.Raw) != tc.data || tc.state != Completed && r.Raw != nil {
				t.Fatalf("result: %s %s %v", r.State, r.Raw, err)
			}
			if gateway.Count(rudytest.Send) != 1 {
				t.Fatal("sent more than once")
			}
		})
	}
}

func TestCorgiKeysUnavailable(t *testing.T) {
	gateway, site := testCorgi(t)
	c := openSite(t, site)
	gateway.Reply(rudytest.CorgiReply{TaskReply: rudytest.TaskReply{Working: 1, Data: json.RawMessage(`{}`)}})
	r, _ := c.Send(t.Context(), agentRequest())
	r, _ = c.Resume(t.Context(), "mm-1", r.TaskID)
	gateway.Fail(rudytest.Keys, rudytest.Forbidden())
	if r, _ = c.Resume(t.Context(), "mm-1", r.TaskID); r.State != Running {
		t.Fatalf("unverified result: %s", r.State)
	}
	if r, _ = c.Resume(t.Context(), "mm-1", r.TaskID); r.State != Completed || gateway.Count(rudytest.Send) != 1 {
		t.Fatalf("later lookup: %s", r.State)
	}
}

func TestCorgiLostReply(t *testing.T) {
	gateway, site := testCorgi(t)
	c := openSite(t, site)
	if r, err := c.Resume(t.Context(), "mm-1", ""); err != nil || r.State != Unknown {
		t.Fatalf("message never received: %+v %v", r, err)
	}
	gateway.Reply(rudytest.CorgiReply{TaskReply: rudytest.TaskReply{Data: json.RawMessage(`{}`)}})
	gateway.Fail(rudytest.Send, rudytest.LoseResponse())
	if r, err := c.Send(t.Context(), agentRequest()); err != nil || r.State != Unknown {
		t.Fatalf("lost reply: %+v %v", r, err)
	}
	// Existing work stays readable while the alias takes no new work.
	gateway.Pause()
	c = openSite(t, site) // Simulate recovery after a worker restart.
	r, err := c.Resume(t.Context(), "mm-1", "")
	if err != nil || r.State != Completed || r.TaskID != gateway.TaskIDs()[0] || gateway.Count(rudytest.Send) != 1 {
		t.Fatalf("recovery: %+v %v", r, err)
	}
	if r, err = c.Resume(t.Context(), "mm-1", "missing"); err != nil || r.State != Failed {
		t.Fatalf("unknown task: %+v %v", r, err)
	}
}

func TestCorgiRefusesBeforeSending(t *testing.T) {
	for name, change := range map[string]func(*rudytest.Corgi, *Site){
		"slug":          func(_ *rudytest.Corgi, s *Site) { s.Project = "demo" },
		"alias":         func(_ *rudytest.Corgi, s *Site) { s.Alias = "other" },
		"credential":    func(g *rudytest.Corgi, _ *Site) { g.Revoke() },
		"paused":        func(g *rudytest.Corgi, _ *Site) { g.Pause() },
		"unsigned card": func(g *rudytest.Corgi, _ *Site) { g.SetCard(rudytest.CardUnsigned) },
		"tampered card": func(g *rudytest.Corgi, _ *Site) { g.SetCard(rudytest.CardTampered) },
		"contract":      func(g *rudytest.Corgi, _ *Site) { g.SetInputContract(json.RawMessage(`{"required":["other"]}`)) },
	} {
		t.Run(name, func(t *testing.T) {
			gateway, site := testCorgi(t)
			change(gateway, &site)
			if _, err := openSite(t, site).Send(t.Context(), agentRequest()); err != ErrNotAccepted || gateway.Count(rudytest.Send) != 0 {
				t.Fatalf("%v after %d sends", err, gateway.Count(rudytest.Send))
			}
		})
	}
	_, site := testCorgi(t)
	site.Credential = ""
	if _, err := site.open(); err == nil {
		t.Fatal("Corgi without a credential accepted")
	}
}

func TestAuthorizeRefusesUnusableGrant(t *testing.T) {
	for endpoint, ok := range map[string]bool{"https://agent.example.test/a2a": true, "https://agent_one.example.test": false, "https://100.64.0.1": false} {
		p := Provider{Mode: ModeA2A, Endpoint: endpoint, TimeoutMs: 1000}
		grant, _ := json.Marshal([]Site{{TenantID: "a", Mode: p.Mode, Endpoint: p.Endpoint}})
		t.Setenv("CHARLOTTE_ANALYSIS_SITES", string(grant))
		if _, err := Authorize("a", p); (err == nil) != ok {
			t.Errorf("%s: %v", endpoint, err)
		}
	}
}
