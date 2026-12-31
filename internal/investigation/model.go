// Package investigation handles tenant-scoped, read-only log searches.
package investigation

import (
	"time"

	"charlotte/internal/phrase"
)

type SourceInput struct {
	Name              string            `json:"name"`
	Endpoint          string            `json:"endpoint"`
	AuthMode          string            `json:"authMode"`
	CredentialRef     string            `json:"credentialRef,omitempty"`
	Enabled           bool              `json:"enabled"`
	Indices           []string          `json:"indices"`
	SystemIDs         []string          `json:"systemIds"`
	Services          []string          `json:"services,omitempty"`
	Environment       string            `json:"environment"`
	Entry             bool              `json:"entry"`
	Fields            map[string]string `json:"fields"`
	TimeZone          string            `json:"timeZone"`
	TimeoutMs         int               `json:"timeoutMs"`
	MaxHits           int               `json:"maxHits"`
	TraceScope        string            `json:"traceScope,omitempty"`
	CorrelationFields []string          `json:"correlationFields,omitempty"`
}
type Source struct {
	ID      string `json:"id"`
	Version int64  `json:"version"`
	SourceInput
}

// A site is supplied by deployment configuration, never accepted from REST.
type Site struct {
	TenantID      string   `json:"tenantId"`
	Endpoint      string   `json:"endpoint"`
	Environment   string   `json:"environment"`
	Indices       []string `json:"indices"`
	AuthMode      string   `json:"authMode"`
	CredentialRef string   `json:"credentialRef"`
	Credential    string   `json:"credential"`
}

type Clues struct {
	TraceID     string    `json:"traceId"`
	TracePrefix string    `json:"tracePrefix"`
	ErrorCode   string    `json:"errorCode"`
	OccurredAt  time.Time `json:"occurredAt"`
	Reference   string    `json:"reference"`
	Service     string    `json:"service"`
}

// Entry searches use Clues. A downstream search instead matches any of
// the approved identifiers in Match, including traceId within a shared scope.
type Query struct {
	From, To time.Time
	Clues    Clues
	Match    map[string][]string
}

type Origin struct {
	SourceID     string `json:"sourceId"`
	Index        string `json:"index"`
	DocumentID   string `json:"documentId"`
	OriginalTime string `json:"originalTime"`
}

type Event struct {
	At                                              time.Time
	Origin                                          Origin
	TraceID, Service, EventID, Reference, ErrorCode string
	Outcome                                         string `json:",omitempty"`
	Message                                         string `json:",omitempty"`
	SpanID, ParentSpanID                            string
	Keys                                            map[string]string
}

type SourceStatus struct {
	SourceID  string    `json:"sourceId"`
	Status    string    `json:"status"`
	Hits      *int      `json:"hits"`
	ElapsedMs int64     `json:"elapsedMs"`
	Truncated bool      `json:"truncated,omitempty"`
	From      time.Time `json:"from"`
	To        time.Time `json:"to"`
}

type Result struct {
	SourceStatus
	Events []Event
}

type Candidate struct {
	ID            string    `json:"id"`
	At            time.Time `json:"at"`
	OffsetSeconds int64     `json:"offsetSeconds"`
	Basis         []string  `json:"basis"`
	// In the order of Basis.
	BasisCodes []phrase.Phrase `json:"basisCodes,omitempty"`
}

type Evidence struct {
	ID         string      `json:"id"`
	Kind       string      `json:"kind"`
	Outcome    string      `json:"outcome,omitempty"`
	Summary    string      `json:"summary"`
	At         time.Time   `json:"at"`
	Service    string      `json:"service,omitempty"`
	SourceIDs  []string    `json:"sourceIds,omitempty"`
	Origins    []Origin    `json:"origins,omitempty"`
	RelatedIDs []string    `json:"relatedIds,omitempty"`
	Basis      string      `json:"basis,omitempty"`
	Deployment *Deployment `json:"deployment,omitempty"`
	Location   *Location   `json:"location,omitempty"`
	// Set where the service wrote the sentence. DigestOf ignores them.
	Codes
}

type Codes struct {
	SummaryCode   phrase.Code   `json:"summaryCode,omitempty"`
	SummaryParams phrase.Params `json:"summaryParams,omitempty"`
	BasisCode     phrase.Code   `json:"basisCode,omitempty"`
	BasisParams   phrase.Params `json:"basisParams,omitempty"`
}

type Coverage struct {
	Phase          string         `json:"phase"`
	Coverage       string         `json:"coverage"`
	CandidateCount int            `json:"candidateCount"`
	CanAutoSelect  bool           `json:"canAutoSelect"`
	Sources        []SourceStatus `json:"sources,omitempty"`
}

type Group struct {
	Candidate Candidate
	Events    []Event
}
