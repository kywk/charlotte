package investigation

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"charlotte/internal/telemetry"
)

type elasticHit struct {
	Index  string         `json:"_index"`
	ID     string         `json:"_id"`
	Source map[string]any `json:"_source"`
}

type elasticResponse struct {
	TimedOut   bool `json:"timed_out"`
	Terminated bool `json:"terminated_early"`
	Shards     struct {
		Failed int `json:"failed"`
	} `json:"_shards"`
	Hits struct {
		Total json.RawMessage `json:"total"`
		Rows  []elasticHit    `json:"hits"`
	} `json:"hits"`
}

func Probe(ctx context.Context, tenant string, s Source) bool {
	_, status := elasticRequest(ctx, tenant, s, elasticJSON{"size": 0, "_source": false})
	return status == "complete"
}

func Search(ctx context.Context, tenant string, s Source, q Query) (result Result) {
	start := time.Now()
	ctx, span := telemetry.SourceSearch(ctx)
	defer func() {
		result.ElapsedMs = time.Since(start).Milliseconds()
		span.End(result.Status)
	}()
	result.SourceStatus = SourceStatus{SourceID: s.ID, From: q.From, To: q.To, Status: "unavailable"}
	if !s.Enabled || s.MaxHits < 1 {
		return
	}
	loc, err := time.LoadLocation(s.TimeZone)
	body, accept := elasticQuery(s, q)
	if err != nil || body == nil {
		result.Status = "unsupported"
		return
	}
	response, status := elasticRequest(ctx, tenant, s, body)
	result.Status = status
	if response == nil {
		return
	}
	rows := response.Hits.Rows
	result.Truncated = response.Terminated || elasticTruncated(response.Hits.Total, len(rows), s.MaxHits)
	if result.Truncated && result.Status == "complete" {
		result.Status = "truncated"
	}
	for _, row := range rows[:min(len(rows), s.MaxHits)] {
		event, ok := elasticEvent(s, row, loc)
		if !ok {
			if result.Status == "complete" {
				result.Status = "partial"
			}
			continue
		}
		if !event.At.Before(q.From) && !event.At.After(q.To) && accept(event) {
			result.Events = append(result.Events, event)
		}
	}
	if n := len(result.Events); n > 0 || result.Status == "complete" || result.Status == "truncated" {
		result.Hits = &n
	}
	return
}

func elasticRequest(ctx context.Context, tenant string, s Source, body elasticJSON) (*elasticResponse, string) {
	site, err := Authorize(tenant, s.SourceInput)
	if err != nil || s.TimeoutMs < 1 || len(s.Indices) == 0 {
		return nil, "unavailable"
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(s.TimeoutMs)*time.Millisecond)
	defer cancel()
	data, err := json.Marshal(body)
	if err != nil {
		return nil, "unsupported"
	}
	endpoint := strings.TrimRight(site.Endpoint, "/") + "/" + strings.Join(s.Indices, ",") + "/_search"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return nil, "unavailable"
	}
	req.Header.Set("Content-Type", "application/json")
	if site.AuthMode != "none" && site.Credential == "" {
		return nil, "unavailable"
	}
	switch site.AuthMode {
	case "none":
	case "basic":
		if user, password, ok := strings.Cut(site.Credential, ":"); ok {
			req.SetBasicAuth(user, password)
		} else {
			req.Header.Set("Authorization", "Basic "+site.Credential)
		}
	case "bearer":
		req.Header.Set("Authorization", "Bearer "+site.Credential)
	case "apiKey":
		req.Header.Set("Authorization", "ApiKey "+site.Credential)
	default:
		return nil, "unavailable"
	}
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return nil, elasticFailure(ctx)
	}
	defer res.Body.Close()
	if res.StatusCode == 408 || res.StatusCode == 504 {
		return nil, "timeout"
	}
	if res.StatusCode != http.StatusOK {
		return nil, "unavailable"
	}
	const maxBytes = 16 << 20
	reader := &io.LimitedReader{R: res.Body, N: maxBytes + 1}
	decoder := json.NewDecoder(reader)
	decoder.UseNumber()
	var response elasticResponse
	if decoder.Decode(&response) != nil || decoder.Decode(new(json.RawMessage)) != io.EOF || reader.N == 0 || response.Hits.Rows == nil {
		return nil, elasticFailure(ctx)
	}
	if response.TimedOut {
		return &response, "timeout"
	}
	if response.Shards.Failed > 0 {
		return &response, "partial"
	}
	return &response, "complete"
}

func elasticFailure(ctx context.Context) string {
	if ctx.Err() == context.DeadlineExceeded {
		return "timeout"
	}
	return "unavailable"
}

// Legacy clusters return an integer. Without a reliable count, a full
// page cannot establish that all matching documents were returned.
func elasticTruncated(total json.RawMessage, returned, limit int) bool {
	if returned > limit {
		return true
	}
	if len(total) == 0 || string(total) == "null" {
		return returned >= limit
	}
	var count int64
	if json.Unmarshal(total, &count) == nil {
		return count != int64(returned)
	}
	var details struct {
		Value    *int64
		Relation string
	}
	if json.Unmarshal(total, &details) != nil || details.Value == nil {
		return true
	}
	return *details.Value != int64(returned) || (details.Relation != "" && details.Relation != "eq")
}
