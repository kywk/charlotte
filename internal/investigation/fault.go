package investigation

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"charlotte/internal/phrase"
)

func FaultEnabled(tenant string) bool {
	return tenant != "" && slices.Contains(strings.Split(os.Getenv("CHARLOTTE_FAULT_TENANTS"), ","), tenant)
}

type FaultGraph struct {
	RunID      string     `json:"runId"`
	Revision   int64      `json:"revision"`
	Nodes      []CallNode `json:"nodes"`
	Edges      []CallEdge `json:"edges"`
	Candidates []Fault    `json:"candidates"`
	Gaps       []string   `json:"gaps"`
	Coverage   []Coverage `json:"coverage"`
	// In the order of Gaps.
	GapCodes []phrase.Phrase `json:"gapCodes,omitempty"`
}
type CallNode struct {
	ID          string     `json:"id"`
	Service     string     `json:"service,omitempty"`
	Environment string     `json:"environment,omitempty"`
	Operation   string     `json:"operationId,omitempty"`
	Role        string     `json:"role"`
	Outcome     string     `json:"outcome"`
	Attempt     string     `json:"attempt,omitempty"`
	Status      string     `json:"statusCode,omitempty"`
	Code        string     `json:"errorCode,omitempty"`
	Start       *time.Time `json:"startedAt,omitempty"`
	End         *time.Time `json:"endedAt,omitempty"`
	Version     string     `json:"version,omitempty"`
	Proof       []string   `json:"evidenceIds,omitempty"`
}
type CallEdge struct {
	From  string   `json:"from"`
	To    string   `json:"to"`
	Kind  string   `json:"kind"`
	Basis string   `json:"basis"`
	Proof []string `json:"evidenceIds"`
}
type Fault struct {
	Target     string   `json:"targetAttemptId"`
	Role       string   `json:"role"`
	Confidence string   `json:"confidence"`
	Rule       string   `json:"ruleVersion"`
	Support    []string `json:"support,omitempty"`
	Against    []string `json:"against,omitempty"`
	Gaps       []string `json:"gaps,omitempty"`
	// In the order of Gaps.
	GapCodes []phrase.Phrase `json:"gapCodes,omitempty"`
}

func EmptyFault() FaultGraph {
	return FaultGraph{Nodes: []CallNode{}, Edges: []CallEdge{}, Candidates: []Fault{}, Coverage: []Coverage{}, Gaps: []string{}}
}

var operationPattern = regexp.MustCompile(`^[A-Z]+ /([a-zA-Z._-]+|\{[a-zA-Z_][a-zA-Z0-9_]*\})?(/([a-zA-Z._-]+|\{[a-zA-Z_][a-zA-Z0-9_]*\}))*$`)

func Operation(service, raw string) string {
	if service != "" && strings.HasPrefix(raw, service+":") && operationPattern.MatchString(strings.TrimPrefix(raw, service+":")) {
		return raw
	}
	return ""
}

func (g *FaultGraph) gap(code phrase.Code) {
	if reason := phrase.New(code); !slices.Contains(g.Gaps, reason.Text()) {
		g.Miss(phrase.Of(reason))
	}
}

// Miss adds gaps together with their codes.
func (g *FaultGraph) Miss(more phrase.List) {
	list := phrase.List{Texts: g.Gaps, Codes: g.GapCodes}.Join(more)
	g.Gaps, g.GapCodes = list.Texts, list.Codes
}

func (f *Fault) miss(code phrase.Code) {
	list := phrase.List{Texts: f.Gaps, Codes: f.GapCodes}.Join(phrase.Of(phrase.New(code)))
	f.Gaps, f.GapCodes = list.Texts, list.Codes
}

// Only the already selected component contributes events. Span identity includes
// the authorized trace scope. Neither timestamps nor service names pair calls.
func (r Report) BuildFault(sources []Source) FaultGraph {
	g := EmptyFault()
	g.Miss(r.Missed())
	events := map[Origin]Event{}
	for _, phase := range []map[string]Result{r.Entries, r.Downstream} {
		for _, result := range phase {
			for _, e := range result.Events {
				events[e.Origin] = e
			}
		}
	}
	src := graphSources(sources)
	byEvent, bySpan := map[string]int{}, map[string]int{}
	var meta []Event
	for _, proof := range r.Evidence {
		if proof.Kind != "event" || len(proof.Origins) == 0 {
			continue
		}
		e, ok := events[proof.Origins[0]]
		if !ok {
			continue
		}
		source := src[e.Origin.SourceID]
		key := proof.ID
		if e.TraceID != "" && e.SpanID != "" {
			key = graphID("call", scopeOf(source), e.TraceID, e.SpanID, e.Service, e.Keys["attempt"])
		}
		if i, ok := bySpan[key]; ok {
			n := &g.Nodes[i]
			n.Proof = append(n.Proof, proof.ID)
			byEvent[proof.ID] = i
			if e.At.Before(*n.Start) {
				n.Start = &e.At
			}
			if n.End == nil || e.At.After(*n.End) {
				n.End = &e.At
			}
			if e.Outcome != "unknown" && n.Outcome != "unknown" && n.Outcome != e.Outcome {
				g.gap(phrase.GapOutcomeConflict)
				n.Outcome = "conflict"
			} else if n.Outcome == "unknown" {
				n.Outcome = e.Outcome
				meta[i] = e
				n.Code = e.ErrorCode
			}
			continue
		}
		if len(g.Nodes) >= 128 {
			g.gap(phrase.GapCallLimit)
			continue
		}
		byEvent[proof.ID] = len(g.Nodes)
		bySpan[key] = len(g.Nodes)
		meta = append(meta, e)
		g.Nodes = append(g.Nodes, CallNode{ID: key, Service: e.Service, Environment: source.Environment,
			Operation: Operation(e.Service, e.Keys["operation"]), Role: "unknown", Outcome: e.Outcome, Attempt: e.Keys["attempt"],
			Status: e.Keys["statusCode"], Code: e.ErrorCode, Start: &e.At, Version: "unknown", Proof: []string{proof.ID}})
	}
	parents := map[int][]int{}
	for _, link := range r.Evidence {
		if link.Kind != "link" || len(link.RelatedIDs) != 2 {
			continue
		}
		a, ok := byEvent[link.RelatedIDs[0]]
		b, ok2 := byEvent[link.RelatedIDs[1]]
		if !ok || !ok2 || a == b {
			continue
		}
		if len(g.Edges) >= 512 {
			g.gap(phrase.GapLinkLimit)
			break
		}
		kind := "association"
		switch link.Basis {
		case "spanId → parentSpanId":
			kind = "call"
			if !slices.Contains(parents[b], a) {
				parents[b] = append(parents[b], a)
			}
		case "messageId":
			if meta[a].Keys["messageRole"] == "receive" {
				a, b = b, a
			}
			if meta[a].Keys["messageRole"] == "send" && meta[b].Keys["messageRole"] == "receive" {
				kind = "async"
			}
		}
		g.Edges = append(g.Edges, CallEdge{g.Nodes[a].ID, g.Nodes[b].ID, kind, link.Basis, []string{link.ID}})
	}
	for start := range parents {
		seen := map[int]bool{}
		for at := start; len(parents[at]) == 1; at = parents[at][0] {
			if seen[at] || len(seen) >= 16 {
				g.gap(phrase.GapCallLoop)
				break
			}
			seen[at] = true
		}
		if len(parents[start]) > 1 {
			g.gap(phrase.GapManyCallers)
		}
	}
	g.rank(meta, parents)
	return g
}

func (g *FaultGraph) rank(events []Event, parents map[int][]int) {
	var recovered []string
	for i, e := range events {
		n := &g.Nodes[i]
		if n.Outcome == "ok" {
			n.Role = "success"
		}
		if e.Keys["impact"] == "recovered" || e.Keys["impact"] == "optional" {
			n.Role = "excluded"
			recovered = append(recovered, n.Proof...)
		}
	}
	for i, e := range events {
		n := &g.Nodes[i]
		if n.Role == "excluded" || (n.Outcome != "error" && n.Outcome != "timeout") {
			continue
		}
		cause := e.Keys["failureKind"]
		if n.Outcome == "timeout" {
			cause = "timeout"
		}
		switch cause {
		case "wrapper":
			n.Role = "relay"
			continue
		case "report":
			n.Role = "report"
			continue
		case "rejection":
			n.Role = "rejected"
			continue
		}
		f := Fault{Target: n.ID, Role: "suspect", Confidence: "medium", Rule: "propagation-v1", Support: slices.Clone(n.Proof), Against: slices.Clone(recovered)}
		local := cause == "exception" || cause == "parse"
		if cause == "invalid_input" || cause == "parse" {
			for child, ps := range parents {
				if len(ps) == 1 && ps[0] == i && (events[child].Keys["failureKind"] == "rejection" || events[child].Outcome == "ok") {
					f.Support = append(f.Support, g.Nodes[child].Proof...)
				}
			}
			if cause == "invalid_input" {
				f.miss(phrase.GapCheckParameters)
			}
		}
		if n.Outcome == "timeout" {
			f.Role = "segment"
			f.Gaps, f.GapCodes = nil, nil
			f.miss(phrase.GapTimeoutSide)
			local = false
		}
		n.Role = f.Role
		seen := map[int]bool{i: true}
		at := i
		for len(parents[at]) == 1 {
			p := parents[at][0]
			if seen[p] || len(seen) >= 16 {
				g.gap(phrase.GapSpreadLoop)
				break
			}
			parent, child := events[p], events[at]
			if parent.Outcome != "error" || g.Nodes[p].Role == "excluded" {
				break
			}
			kind := parent.Keys["failureKind"]
			if (kind != "wrapper" && kind != "report") || child.SpanID == "" || parent.Keys["causeSpanId"] != child.SpanID {
				break
			}
			seen[p] = true
			f.Support = append(f.Support, g.Nodes[p].Proof...)
			g.Edges = append(g.Edges, CallEdge{g.Nodes[at].ID, g.Nodes[p].ID, "propagation", "causeSpanId", slices.Concat(g.Nodes[at].Proof, g.Nodes[p].Proof)})
			if kind == "report" {
				if local && n.Operation != "" {
					f.Confidence = "high"
				}
				break
			}
			at = p
		}
		if f.Confidence != "high" {
			f.miss(phrase.GapCheckChain)
		}
		g.Candidates = append(g.Candidates, f)
	}
	for i := range g.Candidates {
		if len(g.Gaps) > 0 {
			g.Candidates[i].Confidence = "medium"
		}
	}
	slices.SortFunc(g.Candidates, func(a, b Fault) int {
		if a.Confidence != b.Confidence {
			return strings.Compare(a.Confidence, b.Confidence)
		}
		return strings.Compare(a.Target, b.Target)
	})
	if len(g.Candidates) == 0 {
		g.gap(phrase.GapNoFailure)
	}
}

// Enrich only this read, after the second permission check.
func (g *FaultGraph) Versions(extra []Evidence, gaps phrase.List) {
	g.Miss(gaps)
	for i := range g.Nodes {
		n := &g.Nodes[i]
		for _, ref := range extra {
			if len(ref.RelatedIDs) == 0 || !slices.Contains(n.Proof, ref.RelatedIDs[0]) {
				continue
			}
			if ref.Deployment != nil {
				n.Version = ref.Deployment.Status
			}
			n.Proof = append(n.Proof, ref.ID)
		}
	}
}
