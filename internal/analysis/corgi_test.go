package analysis

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestCorgiGateway(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	encode := base64.RawURLEncoding.EncodeToString
	protected := encode([]byte(`{"alg":"EdDSA","kid":"test","typ":"JOSE"}`))
	const root = "/gw/v1/projects/p1/agents/analyze"
	for _, name := range []string{"valid", "tampered", "wrong kid", "unsigned", "foreign card", "wrong alias", "other project interface", "discovery unavailable", "keys unavailable"} {
		t.Run(name, func(t *testing.T) {
			var sends, gets, cards atomic.Int32
			foreign := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("foreign request") }))
			defer foreign.Close()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer synthetic" {
					t.Error("missing bearer")
				}
				origin := "http://" + r.Host
				if r.Method == "POST" {
					sends.Add(1)
				}
				switch r.Method + " " + r.URL.Path {
				case "GET /gw/v1/projects/slug/agents/analyze":
					if name == "discovery unavailable" {
						w.WriteHeader(503)
						return
					}
					u := origin + root + cardPath
					if name == "foreign card" {
						u = foreign.URL + root + cardPath
					}
					if name == "wrong alias" {
						u = strings.ReplaceAll(u, "analyze", "other")
					}
					fmt.Fprintf(w, `{"alias":"analyze","cardUrl":%q}`, u)
				case "GET " + root + cardPath:
					cards.Add(1)
					api := origin + root + "/http/v1"
					if name == "other project interface" {
						api = strings.ReplaceAll(api, "/p1/", "/p2/")
					}
					payload := fmt.Sprintf(`{"name":"<合成>&","supportedInterfaces":[{"protocolBinding":"HTTP+JSON","protocolVersion":"1.0","url":%q}]}`, api)
					signature := encode(ed25519.Sign(priv, []byte(protected+"."+encode([]byte(payload)))))
					if name == "tampered" {
						payload = strings.ReplaceAll(payload, "合成", "修改")
					}
					if name == "unsigned" {
						fmt.Fprint(w, payload)
						return
					}
					fmt.Fprintf(w, `{"signatures":[{"protected":%q,"signature":%q}], %s`, protected, signature, strings.ReplaceAll(payload[1:], "<", `\u003c`))
				case "GET /gw/v1/.well-known/jwks.json":
					if name == "keys unavailable" {
						w.WriteHeader(503)
						return
					}
					kid := "test"
					if name == "wrong kid" {
						kid = "other"
					}
					fmt.Fprintf(w, `{"keys":[{"alg":"EdDSA","use":"sig","kid":%q,"kty":"OKP","crv":"Ed25519","x":%q}]}`, kid, encode(pub))
				case "POST " + root + "/http/v1/message:send":
					checkAgentSend(t, json.NewDecoder(r.Body))
					fmt.Fprint(w, workingReply)
				case "GET " + root + "/http/v1/tasks/job":
					gets.Add(1)
					fmt.Fprint(w, `{"id":"job","status":{"state":"TASK_STATE_CANCELED"}}`)
				default:
					t.Error("unexpected gateway operation")
				}
			}))
			defer srv.Close()
			c := newCorgi(Site{Endpoint: srv.URL + "/gw", Project: "slug", Alias: "analyze", Credential: "synthetic"})
			r, err := c.Send(t.Context(), agentRequest())
			if name != "valid" {
				if err != ErrNotAccepted || sends.Load() != 0 {
					t.Fatal("unsafe dispatch")
				}
				if (name == "foreign card" || name == "wrong alias") && cards.Load() != 0 {
					t.Fatal("unexpected card read")
				}
				return
			}
			if err != nil || r.State != Running || r.TaskID != "job" {
				t.Fatal("signed card was not accepted")
			}
			r, err = c.Resume(t.Context(), "mm-1", r.TaskID)
			if err != nil || r.State != Cancelled || sends.Load() != 1 || gets.Load() != 1 || cards.Load() != 2 {
				t.Fatal("unexpected gateway resume")
			}
		})
	}
}
