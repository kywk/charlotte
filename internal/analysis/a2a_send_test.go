package analysis

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestA2AInstructionsAndAmbiguousTimeout(t *testing.T) {
	status, sends := http.StatusOK, 0
	server := httptest.NewUnstartedServer(nil)
	server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == cardPath {
			fmt.Fprintf(w, `{"supportedInterfaces":[{"url":%q,"protocolBinding":"HTTP+JSON","protocolVersion":"1.0"}]}`, server.URL)
			return
		}
		sends++
		var body struct {
			Message struct {
				Parts []struct {
					Data struct{ Instructions string }
				}
			}
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil || len(body.Message.Parts) != 1 || body.Message.Parts[0].Data.Instructions != Instructions {
			t.Error("missing shared instructions")
		}
		w.WriteHeader(status)
		fmt.Fprint(w, "{\"message\":{\"parts\":[{\"text\":\"```json\\n{}\\n```\"}]}}")
	})
	server.Start()
	defer server.Close()
	client := newA2A(Site{Endpoint: server.URL})
	got, err := client.Send(t.Context(), Request{MessageID: "first"})
	if err != nil || got.State != Completed || string(got.Raw) != "{}" {
		t.Fatalf("fenced reply: %+v %v", got.State, err)
	}
	status = http.StatusRequestTimeout
	if got, err = client.Send(t.Context(), Request{MessageID: "second"}); err != nil || got.State != Unknown || sends != 2 {
		t.Fatalf("408 leaves acceptance unknown: %+v %v sends=%d", got.State, err, sends)
	}
}
