// Package analysis sends masked case evidence to one approved destination and
// accepts only conclusions that cite the evidence supplied in the same round.
package analysis

import (
	"context"
	"encoding/json"
	"errors"
)

const (
	ModeLLM   = "llm"
	ModeA2A   = "a2a"
	ModeCorgi = "corgi"
)

// Provider is the tenant's choice. It never carries a credential.
type Provider struct {
	Mode          string `json:"mode"`
	Endpoint      string `json:"endpoint"`
	Model         string `json:"model,omitempty"`
	Project       string `json:"project,omitempty"`
	Alias         string `json:"alias,omitempty"`
	CredentialRef string `json:"credentialRef,omitempty"`
	TimeoutMs     int    `json:"timeoutMs"`
}

// Site is a deployment grant from CHARLOTTE_ANALYSIS_SITES. It must match the
// provider exactly, apart from TimeoutMs. CardURL locates the card of a direct
// agent when it is not below the endpoint. Never persist or log it.
type Site struct {
	TenantID      string `json:"tenantId"`
	Mode          string `json:"mode"`
	Endpoint      string `json:"endpoint"`
	Model         string `json:"model"`
	Project       string `json:"project"`
	Alias         string `json:"alias"`
	CredentialRef string `json:"credentialRef"`
	Credential    string `json:"credential"`
	CardURL       string `json:"cardUrl,omitempty"`
}

// Packet is everything the destination may see. All IDs are aliases that are
// valid for this round only.
type Packet struct {
	Symptoms        string           `json:"symptoms"`
	Events          []PacketEvent    `json:"events"`
	Locations       []PacketLocation `json:"locations"`
	HistoricalHints []string         `json:"historicalHints,omitempty"`
	Gaps            []string         `json:"gaps"`
	AllowedLookups  []string         `json:"allowedLookups"`
}

type PacketEvent struct {
	ID           string `json:"id"`
	ServiceAlias string `json:"serviceAlias"`
	OffsetMs     int64  `json:"offsetMs"`
	Outcome      string `json:"outcome"` // ok, error, timeout or unknown
	Summary      string `json:"summary"`
}

type PacketLocation struct {
	ID           string `json:"id"`
	EventID      string `json:"eventId"`
	VersionAlias string `json:"versionAlias"`
	Summary      string `json:"summary"`
}

// Manifest stays on the server. It is stored with the round before dispatch and
// resolves the aliases in a response back to evidence of the same revision.
type Manifest struct {
	Evidence map[string]Citation `json:"evidence"` // E1, L1 -> evidence
	Services map[string]string   `json:"services"` // SVC-A -> service name
	Partial  bool                `json:"partial"`  // some sources were not fully read
}

type Citation struct {
	EvidenceID string `json:"evidenceId"`
	Kind       string `json:"kind"` // event or location
	Outcome    string `json:"outcome,omitempty"`
	// Digest covers the evidence content. A changed or withdrawn item no longer matches.
	Digest string `json:"digest"`
}

type Fact struct {
	Statement   string   `json:"statement"`
	EvidenceIDs []string `json:"evidenceIds"`
}

type Hypothesis struct {
	Cause           string   `json:"cause"`
	SuspectedSystem string   `json:"suspectedSystem"`
	Confidence      string   `json:"confidence"` // 高, 中, 低 or 證據不足
	Basis           string   `json:"basis"`
	Support         []string `json:"support"`
	Against         []string `json:"against"`
	Counterpoint    string   `json:"counterpoint,omitempty"`
}

type Analysis struct {
	Summary        string       `json:"summary"`
	Facts          []Fact       `json:"facts"`
	Hypotheses     []Hypothesis `json:"hypotheses"`
	Impact         *Fact        `json:"impact,omitempty"`
	Gaps           []string     `json:"gaps"`
	NextSteps      []string     `json:"nextSteps"`
	Questions      []string     `json:"questions,omitempty"` // for the caller, asked by support
	SuggestedReply string       `json:"suggestedReply"`
}

type Lookup struct {
	Kind       string `json:"kind"`
	EvidenceID string `json:"evidenceId"`
	Question   string `json:"question"`
}

// Response holds exactly one of its fields.
type Response struct {
	Analysis *Analysis
	Lookups  []Lookup
}

type State string

const (
	Pending   State = "pending"   // stored, not dispatched
	Unknown   State = "unknown"   // dispatched, acceptance cannot be confirmed
	Running   State = "running"   // accepted, not finished
	Completed State = "completed" // Raw holds the agent's JSON
	Failed    State = "failed"
	Cancelled State = "cancelled"
)

// Request keeps the same MessageID for the lifetime of a round.
type Request struct {
	MessageID string
	Packet    Packet

	// Recheck the round before reading omitted direct-agent artifacts. Nil denies lookup.
	AllowResultLookup func(context.Context) bool `json:"-"`
}

type Receipt struct {
	State     State
	TaskID    string
	ContextID string
	Raw       json.RawMessage
}

// ErrNotAccepted means the destination certainly did not take the message, for
// example a refused connection or a 4xx rejection. The round becomes Failed.
var ErrNotAccepted = errors.New("analysis: message not accepted")

// Client talks to one destination and never falls back to another.
//
// Send is called at most once per MessageID, after the caller has durably
// recorded Unknown. A lost or ambiguous reply returns Unknown with a nil error.
// Resume only looks up an earlier message and must never dispatch it again.
// Without a way to look it up, Resume returns Unknown.
// Errors must not contain credentials, packet contents or response bodies.
type Client interface {
	Send(context.Context, Request) (Receipt, error)
	Resume(ctx context.Context, messageID, taskID string) (Receipt, error)
}
