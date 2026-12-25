package analysis

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/kywk/rudy"
	"github.com/kywk/rudy/agent"
	"github.com/kywk/rudy/corgi"
)

// tasks are the operations shared by direct and managed agents.
type tasks interface {
	Send(context.Context, rudy.Request) (rudy.Result, error)
	Recover(context.Context, rudy.TaskRecord) (rudy.Result, error)
}

type a2aClient struct {
	source rudy.Source
	tasks  tasks
	direct *agent.Client // nil for Corgi
}

func newA2A(source rudy.Source) (Client, error) {
	c, err := agent.New(source)
	if err != nil {
		return nil, errProvider
	}
	return &a2aClient{source, c, c}, nil
}

func newCorgi(source rudy.Source) (Client, error) {
	c, err := corgi.New(source)
	if err != nil {
		return nil, errProvider
	}
	return &a2aClient{source, c, nil}, nil
}

func a2aData(packet Packet) map[string]any {
	return map[string]any{"instructions": Instructions, "packet": packet}
}

func (c *a2aClient) Send(ctx context.Context, req Request) (Receipt, error) {
	data, err := json.Marshal(a2aData(req.Packet))
	if err != nil {
		return Receipt{}, ErrNotAccepted
	}
	result, err := c.tasks.Send(ctx, rudy.Request{MessageID: req.MessageID, Input: rudy.Input{JSON: data}})
	if result.Status == rudy.StatusNotSent || result.Status == rudy.StatusRejected && result.TaskID == "" {
		return Receipt{}, ErrNotAccepted
	}
	// An immediate completion can precede publication of its artifacts.
	// Never turn a failed lookup back into a running (pollable) task.
	if err == nil && c.direct != nil && omittedArtifacts(result) &&
		req.AllowResultLookup != nil && ctx.Err() == nil && req.AllowResultLookup(ctx) && ctx.Err() == nil {
		// Disable Rudy's read retries only for this lookup, not discovery or Resume.
		source := c.source
		source.MaxReadRetries = new(int)
		once, openErr := agent.New(source)
		if openErr != nil {
			return c.receipt(result, err), nil
		}
		latest, lookupErr := once.Get(ctx, *result.Task)
		if lookupErr == nil && ctx.Err() == nil && latest.TaskID == result.TaskID && latest.Status == rudy.StatusCompleted {
			return c.receipt(latest, nil), nil
		}
	}
	return c.receipt(result, err), nil
}

func omittedArtifacts(result rudy.Result) bool {
	if result.Status != rudy.StatusCompleted || result.TaskID == "" || result.Task == nil || result.Task.TaskID != result.TaskID {
		return false
	}
	// Rudy preserves the JSON array and normalizes null to absent.
	raw := bytes.TrimSpace(result.RawOutput)
	return len(raw) == 0 || raw[0] == '[' && bytes.Equal(bytes.TrimSpace(raw[1:]), []byte("]"))
}

// Resume rebuilds the original target. Authorize has already matched the
// destination of the round against the deployment grant.
func (c *a2aClient) Resume(ctx context.Context, messageID, taskID string) (Receipt, error) {
	record := rudy.TaskRecord{SourceID: c.source.ID, SourceVersion: c.source.Version, MessageID: messageID, TaskID: taskID,
		Status: rudy.StatusAccepted, Target: rudy.Target{Kind: c.source.Kind, Protocol: rudy.A2AHTTPJSON, Endpoint: c.source.Endpoint}}
	if taskID == "" {
		record.Status = rudy.StatusUnknown
	}
	if c.direct == nil {
		p := c.source.Corgi
		record.Target.Gateway, record.Target.ProjectID, record.Target.Alias = c.source.Endpoint, p.ProjectID, p.Alias
		record.Target.Endpoint += "/v1/projects/" + p.ProjectID + "/agents/" + p.Alias + "/http/v1"
	} else {
		if taskID == "" {
			// A2A 1.0 has no lookup by message ID.
			return Receipt{State: Unknown}, nil
		}
		card, err := c.direct.Discover(ctx)
		if err != nil {
			return Receipt{State: Running, TaskID: taskID}, nil
		}
		record.Target.Protocol, record.Target.Tenant = card.Protocol, card.Tenant
	}
	return c.receipt(c.tasks.Recover(ctx, record)), nil
}

func (c *a2aClient) receipt(result rudy.Result, err error) Receipt {
	r := Receipt{State: Unknown, TaskID: result.TaskID}
	_ = json.Unmarshal(result.Metadata["a2a.contextId"], &r.ContextID)
	var state string
	_ = json.Unmarshal(result.Metadata["a2a.state"], &state)
	switch result.Status {
	case rudy.StatusAccepted:
		r.State = Running
		if state == "TASK_STATE_INPUT_REQUIRED" || state == "TASK_STATE_AUTH_REQUIRED" || missing(err) {
			r.State = Failed
		}
	case rudy.StatusCancelled:
		r.State = Cancelled
	case rudy.StatusFailed, rudy.StatusRejected:
		r.State = Failed
	case rudy.StatusCompleted:
		if c.direct == nil && (err != nil || result.Verification.Reason == rudy.ReasonKeysUnavailable) {
			// Finished, but the result could not be read or verified yet. Look again.
			r.State = Running
			return r
		}
		r.State = Failed
		if err != nil || c.direct == nil && result.Verification.Status != rudy.Verified {
			return r
		}
		if raw := output(result); raw != nil {
			r.State, r.Raw = Completed, raw
		}
	}
	return r
}

// missing reports that the destination no longer knows the task.
func missing(err error) bool {
	var detail *rudy.Error
	return errors.As(err, &detail) && (detail.HTTPStatus == http.StatusNotFound || detail.SourceCode == "TASK_NOT_FOUND")
}

// output returns the only JSON object of a result, or nil. RawOutput is empty
// when there is nothing but a status message.
func output(result rudy.Result) json.RawMessage {
	if len(result.RawOutput) == 0 || len(result.Data) != 0 && strings.TrimSpace(result.Text) != "" {
		return nil
	}
	raw := json.RawMessage(cmp.Or(string(result.Data), string(unfence([]byte(result.Text)))))
	if len(raw) == 0 || raw[0] != '{' || !json.Valid(raw) {
		return nil
	}
	return raw
}
