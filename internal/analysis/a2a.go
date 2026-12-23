package analysis

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strings"
	"sync/atomic"
	"unicode/utf8"

	"charlotte/internal/investigation"
)

const (
	cardPath    = "/.well-known/agent-card.json"
	recoveryURI = "https://corgi.internal/ext/recovery/v1"
)

type a2aClient struct {
	site    Site
	gateway bool
}

func newA2A(site Site) Client { return &a2aClient{site: site} }

type agentInterface struct {
	URL, ProtocolBinding, ProtocolVersion string
}

type agentCard struct {
	SupportedInterfaces []agentInterface
	Capabilities        struct {
		Extensions []struct {
			URI    string
			Params map[string]any
		}
	}
}

func (c *a2aClient) discover(ctx context.Context, recovery bool) (agentInterface, bool) {
	base := strings.TrimSuffix(c.site.Endpoint, "/")
	var raw []byte
	if c.gateway {
		base, raw = c.gatewayCard(ctx, base)
	} else {
		raw = c.request(ctx, base+cardPath, nil, nil).body
	}
	var card agentCard
	if json.Unmarshal(raw, &card) != nil {
		return agentInterface{}, false
	}
	if recovery {
		supported := false
		for _, ext := range card.Capabilities.Extensions {
			if ext.URI == recoveryURI && ext.Params["lookupByMessageId"] == true && ext.Params["retention"] == "taskLifetime" {
				supported = true
			}
		}
		if !supported {
			return agentInterface{}, false
		}
	}
	for _, api := range card.SupportedInterfaces {
		if api.ProtocolVersion != "1.0" || (api.ProtocolBinding != "HTTP+JSON" && (recovery || api.ProtocolBinding != "JSONRPC")) {
			continue
		}
		if !investigation.ValidEndpoint(api.URL) || api.URL != base && !strings.HasPrefix(api.URL, base+"/") {
			return agentInterface{}, false
		}
		api.URL = strings.TrimSuffix(api.URL, "/")
		return api, true
	}
	return agentInterface{}, false
}

type agentReply struct {
	status int
	header http.Header
	body   []byte
	wrote  bool
}

func (c *a2aClient) request(ctx context.Context, target string, payload any, headers http.Header) agentReply {
	method := "GET"
	var body io.Reader
	if payload != nil {
		method = "POST"
		data, err := json.Marshal(payload)
		if err != nil {
			return agentReply{}
		}
		body = bytes.NewReader(data)
	}
	var wrote atomic.Bool
	trace := &httptrace.ClientTrace{
		WroteHeaders: func() { wrote.Store(true) },
		WroteRequest: func(info httptrace.WroteRequestInfo) {
			if info.Err == nil {
				wrote.Store(true)
			}
		},
	}
	req, err := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, trace), method, target, body)
	if err != nil {
		return agentReply{}
	}
	if headers != nil {
		req.Header = headers
	}
	req.Header.Set("A2A-Version", "1.0")
	if c.site.Credential != "" {
		req.Header.Set("Authorization", "Bearer "+c.site.Credential)
	}
	// A send must not be replayed by the transport.
	req.GetBody = nil
	resp, err := httpClient().Do(req)
	if err != nil {
		return agentReply{wrote: wrote.Load()}
	}
	defer resp.Body.Close()
	reply := agentReply{status: resp.StatusCode, header: resp.Header, wrote: true}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		const limit = 1 << 20
		data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
		if err == nil && len(data) <= limit {
			reply.body = data
		}
	}
	return reply
}

func (c *a2aClient) call(ctx context.Context, api agentInterface, method, path string, params any) agentReply {
	if api.ProtocolBinding == "HTTP+JSON" {
		if method == "GetTask" {
			params = nil
		}
		return c.request(ctx, api.URL+path, params, http.Header{"Content-Type": {"application/a2a+json"}})
	}
	envelope := map[string]any{"jsonrpc": "2.0", "id": "1", "method": method, "params": params}
	reply := c.request(ctx, api.URL, envelope, http.Header{"Content-Type": {"application/json"}})
	var rpc struct {
		JSONRPC, ID string
		Result      json.RawMessage
		Error       *struct{ Code int }
	}
	if json.Unmarshal(reply.body, &rpc) != nil || rpc.JSONRPC != "2.0" || rpc.ID != "1" {
		reply.body = nil
	} else if rpc.Error != nil {
		reply.body = nil
		if method == "GetTask" && rpc.Error.Code == -32001 {
			reply.status = http.StatusNotFound
		}
	} else {
		reply.body = rpc.Result
	}
	return reply
}

func a2aData(packet Packet) map[string]any {
	return map[string]any{"instructions": Instructions, "packet": packet}
}

func (c *a2aClient) Send(ctx context.Context, req Request) (Receipt, error) {
	api, ok := c.discover(ctx, false)
	if !ok || strings.TrimSpace(req.MessageID) == "" || !utf8.ValidString(req.MessageID) {
		return Receipt{}, ErrNotAccepted
	}
	params := map[string]any{
		"message":       map[string]any{"messageId": req.MessageID, "role": "ROLE_USER", "parts": []any{map[string]any{"data": a2aData(req.Packet)}}},
		"configuration": map[string]bool{"returnImmediately": true},
	}
	reply := c.call(ctx, api, "SendMessage", "/message:send", params)
	if !reply.wrote || reply.status >= 400 && reply.status < 500 && reply.status != http.StatusRequestTimeout {
		return Receipt{}, ErrNotAccepted
	}
	var result struct {
		Task    *agentTask
		Message *struct {
			TaskID, ContextID string
			Parts             []agentPart
		}
	}
	if json.Unmarshal(reply.body, &result) == nil {
		if result.Task != nil && result.Message == nil && result.Task.ID != "" {
			return result.Task.receipt(), nil
		}
		if m := result.Message; m != nil && result.Task == nil {
			return finishAgent(Receipt{TaskID: m.TaskID, ContextID: m.ContextID}, m.Parts), nil
		}
	}
	return Receipt{State: Unknown}, nil
}

func validSegment(id string) bool {
	return strings.TrimSpace(id) != "" && id != "." && id != ".." && !strings.ContainsAny(id, "/\\%\x00") && utf8.ValidString(id)
}

func (c *a2aClient) recoverID(ctx context.Context, api agentInterface, messageID string) string {
	if messageID == "" || !utf8.ValidString(messageID) {
		return ""
	}
	h := make(http.Header)
	h.Set("A2A-Extensions", recoveryURI)
	h.Set("Corgi-Message-Id", base64.RawURLEncoding.EncodeToString([]byte(messageID)))
	reply := c.request(ctx, api.URL+"/tasks?pageSize=1", nil, h)
	var page struct{ Tasks []struct{ ID string } }
	if strings.Join(reply.header.Values("Corgi-Lookup"), ",") != "found" || json.Unmarshal(reply.body, &page) != nil || len(page.Tasks) != 1 {
		return ""
	}
	for _, uri := range strings.Split(strings.Join(reply.header.Values("A2A-Extensions"), ","), ",") {
		if strings.TrimSpace(uri) == recoveryURI && validSegment(page.Tasks[0].ID) {
			return page.Tasks[0].ID
		}
	}
	return ""
}

func (c *a2aClient) Resume(ctx context.Context, messageID, taskID string) (Receipt, error) {
	api, ok := c.discover(ctx, taskID == "")
	if taskID == "" && ok {
		taskID = c.recoverID(ctx, api, messageID)
	}
	if taskID == "" {
		return Receipt{State: Unknown}, nil
	}
	pending := Receipt{State: Running, TaskID: taskID}
	if !validSegment(taskID) {
		pending.State = Failed
		return pending, nil
	}
	if !ok {
		return pending, nil
	}
	reply := c.call(ctx, api, "GetTask", "/tasks/"+url.PathEscape(taskID), map[string]string{"id": taskID})
	if reply.status == http.StatusNotFound {
		pending.State = Failed
		return pending, nil
	}
	var task agentTask
	if json.Unmarshal(reply.body, &task) != nil || task.ID != taskID {
		return pending, nil
	}
	return task.receipt(), nil
}

type agentPart struct {
	Data json.RawMessage
	Text *string
}

type agentTask struct {
	ID, ContextID string
	Status        struct{ State string }
	Artifacts     json.RawMessage
}

func (task agentTask) receipt() Receipt {
	r := Receipt{State: Running, TaskID: task.ID, ContextID: task.ContextID}
	switch task.Status.State {
	case "TASK_STATE_CANCELED":
		r.State = Cancelled
	case "TASK_STATE_REJECTED", "TASK_STATE_FAILED", "TASK_STATE_INPUT_REQUIRED", "TASK_STATE_AUTH_REQUIRED":
		r.State = Failed
	case "TASK_STATE_COMPLETED":
		var artifacts []struct{ Parts []agentPart }
		if json.Unmarshal(task.Artifacts, &artifacts) != nil {
			r.State = Failed
			return r
		}
		var parts []agentPart
		for _, a := range artifacts {
			parts = append(parts, a.Parts...)
		}
		return finishAgent(r, parts)
	}
	return r
}

func finishAgent(r Receipt, parts []agentPart) Receipt {
	r.State = Failed
	var result json.RawMessage
	for _, part := range parts {
		raw := part.Data
		if part.Text != nil {
			if raw != nil {
				return r
			}
			raw = bytes.TrimSpace(unfence([]byte(*part.Text)))
		}
		if raw == nil {
			continue
		}
		if result != nil || len(raw) == 0 || raw[0] != '{' || !json.Valid(raw) {
			return r
		}
		result = raw
	}
	if result != nil {
		r.State = Completed
		r.Raw = result
	}
	return r
}
