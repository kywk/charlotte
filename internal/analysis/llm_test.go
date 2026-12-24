package analysis

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestLLMChat(t *testing.T) {
	packet := Packet{Symptoms: "合成症狀", Events: []PacketEvent{{ID: "E1", ServiceAlias: "SVC-A", Outcome: "timeout"}}, AllowedLookups: []string{"trace"}}
	data, _ := json.Marshal(packet)
	want := map[string]any{
		"model":           "synthetic",
		"messages":        []any{map[string]any{"role": "system", "content": Instructions}, map[string]any{"role": "user", "content": string(data)}},
		"response_format": map[string]any{"type": "json_object"},
	}
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != "POST" || r.URL.RequestURI() != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer synthetic" || r.Header.Get("Content-Type") != "application/json" {
			t.Error("unexpected request metadata")
		}
		var got map[string]any
		if json.NewDecoder(r.Body).Decode(&got) != nil || !reflect.DeepEqual(got, want) {
			t.Error("unexpected chat fields")
		}
		io.WriteString(w, `{"choices":[{"finish_reason":"stop","message":{"content":"{\"ok\":true}"}},{"finish_reason":"length"}]}`)
	}))
	defer server.Close()
	client := openSite(t, Site{Mode: ModeLLM, Endpoint: server.URL + "/v1/", Credential: "synthetic", Model: "synthetic"})
	got, err := client.Send(t.Context(), Request{MessageID: "round", Packet: packet})
	if err != nil || got.State != Completed || string(got.Raw) != `{"ok":true}` {
		t.Fatal("unexpected completion")
	}
	got, err = client.Resume(t.Context(), "round", "task")
	if err != nil || got.State != Unknown || calls.Load() != 1 {
		t.Error("unexpected resume or dispatch count")
	}
}

func TestLLMOutcomes(t *testing.T) {
	const stop = `{"choices":[{"finish_reason":"stop","message":{"content":"{}"}}]}`
	for _, tc := range []struct {
		name   string
		status int
		body   string
		state  State
		err    error
	}{
		{"rejected", 401, "", "", ErrNotAccepted},
		{"rate limited", 429, "", "", ErrNotAccepted},
		{"request timeout", 408, "", Unknown, nil},
		{"gateway", 502, "", Unknown, nil},
		{"redirect", 307, "", Unknown, nil},
		{"oversize", 200, stop + strings.Repeat(" ", 1<<20), Unknown, nil},
		{"limit", 200, stop + strings.Repeat(" ", (1<<20)-len(stop)), Completed, nil},
		{"short read", 200, stop, Unknown, nil},
		{"disconnect", 200, "", Unknown, nil},
		{"deadline", 200, "", Unknown, nil},
		{"invalid envelope", 200, "{", Failed, nil},
		{"no choices", 200, `{"choices":[]}`, Failed, nil},
		{"truncated", 200, strings.Replace(stop, "stop", "length", 1), Failed, nil},
		{"non json", 200, strings.Replace(stop, "{}", "bad", 1), Failed, nil},
		{"no finish reason", 200, `{"choices":[{"message":{"content":"{}"}}]}`, Failed, nil},
		{"tool call", 200, strings.Replace(stop, "stop", "tool_calls", 1), Failed, nil},
		{"fenced", 200, strings.Replace(stop, "{}", "```json\\n{}\\n```", 1), Completed, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if calls.Add(1) != 1 {
					w.WriteHeader(500)
					return
				}
				if r.URL.Path != "/chat/completions" || r.Header.Get("Authorization") != "" {
					t.Error("unexpected path or authorization")
				}
				io.Copy(io.Discard, r.Body)
				switch tc.name {
				case "deadline":
					<-r.Context().Done()
					return
				case "disconnect":
					panic(http.ErrAbortHandler)
				case "short read":
					w.Header().Set("Content-Length", "9999")
				case "redirect":
					w.Header().Set("Location", "/other")
				}
				w.WriteHeader(tc.status)
				io.WriteString(w, tc.body)
			}))
			defer srv.Close()
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			got, err := openSite(t, Site{Mode: ModeLLM, Endpoint: srv.URL, Model: "synthetic"}).Send(ctx, Request{})
			if err != tc.err || got.State != tc.state || calls.Load() != 1 || (got.State != Completed && got.Raw != nil) {
				t.Errorf("state %q, calls %d, error matches %t", got.State, calls.Load(), err == tc.err)
			}
		})
	}
}

func TestLLMBeforeWrite(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls.Add(1) }))
	defer srv.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	check := func(ctx context.Context, url string) {
		t.Helper()
		_, err := openSite(t, Site{Mode: ModeLLM, Endpoint: url, Model: "synthetic"}).Send(ctx, Request{})
		if err != ErrNotAccepted || calls.Load() != 0 {
			t.Error("expected rejection before dispatch")
		}
	}
	check(ctx, srv.URL)
	check(t.Context(), strings.Replace(srv.URL, "http:", "https:", 1))
	srv.Close()
	check(t.Context(), srv.URL)
}
