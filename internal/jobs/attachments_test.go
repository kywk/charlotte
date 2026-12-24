package jobs

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"charlotte/internal/sites"
)

func TestDescribe(t *testing.T) {
	const good = `{"choices":[{"finish_reason":"stop","message":{"content":"E-17"}}]}`
	for _, tc := range []struct {
		name, media         string
		status              int
		body                string
		text, state, reason string
	}{
		{"image", "image/png", 200, good, "E-17", "completed", ""},
		{"document", "application/pdf", 200, good, "E-17", "completed", ""},
		{"rejected", "image/png", 400, "", "", "failed", "rejected"},
		{"request timeout", "image/png", 408, "", "", "unknown", "provider_error"},
		{"gateway", "image/png", 503, "", "", "unknown", "provider_error"},
		{"redirect", "image/png", 307, "", "", "unknown", "provider_error"},
		{"disconnect", "image/png", 200, "", "", "unknown", "connection_lost"},
		{"malformed", "image/png", 200, "{", "", "failed", "invalid_response"},
		{"oversize", "image/png", 200, good + strings.Repeat(" ", maxRecognition), "", "failed", "invalid_response"},
		{"truncated", "image/png", 200, strings.Replace(good, "stop", "length", 1), "", "failed", "invalid_response"},
		{"refusal", "image/png", 200, `{"choices":[{"finish_reason":"stop","message":{"refusal":"no"}}]}`, "", "failed", "invalid_response"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				raw, _ := io.ReadAll(r.Body)
				var body struct {
					Model    string
					Messages []struct {
						Role    string
						Content json.RawMessage
					}
				}
				if json.Unmarshal(raw, &body) != nil || r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer synthetic" ||
					r.Header.Get("X-Charlotte-Request-ID") != "request-1" || body.Model != "vision" || len(body.Messages) != 2 ||
					body.Messages[0].Role != "system" || !strings.Contains(string(body.Messages[0].Content), "逐字抄錄") ||
					!strings.Contains(string(body.Messages[1].Content), "data:"+tc.media+";base64,Zml4dHVyZQ==") {
					t.Errorf("unexpected request: %s", raw)
				}
				switch tc.name {
				case "disconnect":
					panic(http.ErrAbortHandler)
				case "redirect":
					w.Header().Set("Location", "/other")
				}
				w.WriteHeader(tc.status)
				io.WriteString(w, tc.body)
			}))
			defer srv.Close()
			site := sites.Site{Kind: sites.Multimodal, Endpoint: srv.URL + "/v1/", Model: "vision", Credential: "synthetic"}
			text, state, reason := transcript(t.Context(), site, recognition{id: "request-1", mediaType: tc.media}, []byte("fixture"))
			if text != tc.text || state != tc.state || reason != tc.reason || calls.Load() != 1 {
				t.Errorf("got %q %s %s after %d calls", text, state, reason, calls.Load())
			}
		})
	}
	site := sites.Site{Kind: sites.Multimodal, Endpoint: "http://127.0.0.1:1", Model: "vision"}
	if _, state, reason := transcript(t.Context(), site, recognition{mediaType: "image/png"}, []byte("fixture")); state != "failed" || reason != "unreachable" {
		t.Errorf("refused connection: %s %s", state, reason)
	}
}
