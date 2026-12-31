package investigation

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"charlotte/internal/phrase"
)

type graphScope struct{ Environment, Shared, Private string }

func scopeOf(s Source) graphScope {
	scope := graphScope{Environment: s.Environment, Shared: s.TraceScope}
	if s.TraceScope == "" {
		scope.Private = s.ID
	}
	return scope
}

func graphID(kind string, parts ...any) string {
	// Only strings, graph scopes and normalized event fields are encoded.
	data, err := json.Marshal(parts)
	if err != nil {
		panic(err)
	}
	digest := sha256.Sum256(data)
	return kind + "-" + hex.EncodeToString(digest[:16])
}

func graphSources(sources []Source) map[string]Source {
	byID := make(map[string]Source, len(sources))
	for _, s := range sources {
		byID[s.ID] = s
	}
	return byID
}

func graphContent(e Event) string {
	at := e.At.UTC().Format(time.RFC3339Nano)
	e.Origin = Origin{}
	e.At = time.Time{}
	if len(e.Keys) == 0 {
		e.Keys = nil
	}
	return graphID("content", at, e)
}

func documentID(e Event) string {
	o := e.Origin
	if o.DocumentID == "" {
		return graphID("event", o.SourceID, o.Index, graphContent(e))
	}
	return graphID("event", o.SourceID, o.Index, o.DocumentID)
}

func compareEvents(a, b Event) int {
	if d := a.At.Compare(b.At); d != 0 {
		return d
	}
	return strings.Compare(documentID(a), documentID(b))
}

func distance(at, target time.Time) time.Duration {
	if target.IsZero() {
		return 0
	}
	return at.Sub(target).Abs()
}

func candidateBasis(e Event, c Clues) phrase.List {
	var basis phrase.List
	if c.TraceID != "" && e.TraceID == c.TraceID {
		basis.Add(phrase.New(phrase.BasisTrace))
	} else if c.TracePrefix != "" && strings.HasPrefix(e.TraceID, c.TracePrefix) {
		basis.Add(phrase.New(phrase.BasisPrefix))
	}
	if c.ErrorCode != "" && c.ErrorCode == e.ErrorCode {
		basis.Add(phrase.New(phrase.BasisErrorCode))
	}
	if c.Reference != "" && c.Reference == e.Reference {
		basis.Add(phrase.New(phrase.BasisReference))
	}
	if c.Service != "" && c.Service == e.Service {
		basis.Add(phrase.New(phrase.BasisService))
	}
	if !c.OccurredAt.IsZero() {
		basis.Add(phrase.New(phrase.BasisTime))
	}
	if len(basis.Texts) == 0 {
		basis.Add(phrase.New(phrase.BasisEntry))
	}
	return basis
}

// Candidates groups authorized entry hits. A prefix never identifies a chain.
func Candidates(sources []Source, events []Event, c Clues) []Group {
	byID := graphSources(sources)
	buckets := map[string][]Event{}
	for _, e := range events {
		s, ok := byID[e.Origin.SourceID]
		if !ok {
			continue
		}
		id := graphID("candidate", scopeOf(s), "trace", e.TraceID)
		if e.TraceID == "" {
			id = graphID("candidate", scopeOf(s), "document", documentID(e))
		}
		buckets[id] = append(buckets[id], e)
	}
	groups := make([]Group, 0, len(buckets))
	for id, hits := range buckets {
		slices.SortFunc(hits, compareEvents)
		nearest := hits[0]
		for _, e := range hits[1:] {
			if distance(e.At, c.OccurredAt) < distance(nearest.At, c.OccurredAt) {
				nearest = e
			}
		}
		basis := candidateBasis(nearest, c)
		candidate := Candidate{ID: id, At: nearest.At, Basis: basis.Texts, BasisCodes: basis.Codes}
		if !c.OccurredAt.IsZero() {
			candidate.OffsetSeconds = int64(nearest.At.Sub(c.OccurredAt) / time.Second)
		}
		groups = append(groups, Group{Candidate: candidate, Events: hits})
	}
	slices.SortFunc(groups, func(a, b Group) int {
		da, db := distance(a.Candidate.At, c.OccurredAt), distance(b.Candidate.At, c.OccurredAt)
		if da < db {
			return -1
		}
		if da > db {
			return 1
		}
		return strings.Compare(a.Candidate.ID, b.Candidate.ID)
	})
	return groups
}

type graphNode struct {
	event                Event
	scope                graphScope
	evidence             Evidence
	selected             bool
	mirrorKey, contentID string
}

func graphNodes(sources map[string]Source, entry, downstream []Event) []*graphNode {
	roots := map[string]bool{}
	for _, e := range entry {
		roots[documentID(e)] = true
	}
	events := slices.Concat(entry, downstream)
	slices.SortFunc(events, compareEvents)
	var nodes []*graphNode
	seen := map[string]bool{}
	mirrors := map[string]*graphNode{}
	for _, e := range events {
		s, ok := sources[e.Origin.SourceID]
		doc := documentID(e)
		if !ok || seen[doc] {
			continue
		}
		seen[doc] = true
		scope := scopeOf(s)
		id, key, content := doc, "", ""
		if scope.Shared != "" && e.EventID != "" {
			key = graphID("mirror", scope, e.EventID)
			content = graphContent(e)
			id = graphID("event", key, content)
			if prior := mirrors[id]; prior != nil {
				if !slices.Contains(prior.evidence.SourceIDs, s.ID) {
					prior.evidence.SourceIDs = append(prior.evidence.SourceIDs, s.ID)
					prior.evidence.Origins = append(prior.evidence.Origins, e.Origin)
					prior.selected = prior.selected || roots[doc]
					continue
				}
				// Separate documents in the same source may be repeated deliveries.
				id = doc
			}
		}
		summary, codes := e.Message, Codes{}
		if summary == "" {
			codes.SummaryCode = phrase.EvidenceEvent
			summary = phrase.New(phrase.EvidenceEvent).Text()
		}
		n := &graphNode{event: e, scope: scope, selected: roots[doc], mirrorKey: key,
			evidence: Evidence{ID: id, Kind: "event", At: e.At.UTC(), Service: e.Service, Summary: summary, Codes: codes, Outcome: e.Outcome, SourceIDs: []string{s.ID}, Origins: []Origin{e.Origin}}}
		if key != "" {
			n.contentID = content
			mirrors[id] = n
		}
		nodes = append(nodes, n)
	}
	return nodes
}

type graphMatch struct {
	scope        graphScope
	field, value string
	trace        bool
}

func (n *graphNode) matches(sources map[string]Source) []graphMatch {
	var matches []graphMatch
	if n.event.TraceID != "" {
		matches = append(matches, graphMatch{scope: n.scope, trace: true, field: "traceId", value: n.event.TraceID})
	}
	for _, id := range n.evidence.SourceIDs {
		for _, field := range sources[id].CorrelationFields {
			if v := n.event.Keys[field]; field != "" && v != "" {
				matches = append(matches, graphMatch{scope: graphScope{Environment: n.scope.Environment}, field: field, value: v})
			}
		}
	}
	return matches
}

// BuildEvidence traverses only the selected component. Expand each identifier
// once so a long trace needs a spanning tree instead of all pairs of links.
func BuildEvidence(sources []Source, selected Group, downstream []Event) (evidence []Evidence, gaps phrase.List) {
	byID := graphSources(sources)
	nodes := graphNodes(byID, selected.Events, downstream)
	index := map[graphMatch][]*graphNode{}
	var queue []*graphNode
	for _, n := range nodes {
		if n.selected {
			queue = append(queue, n)
		}
		for _, m := range n.matches(byID) {
			// Multiple mirror origins can approve the same field.
			peers := index[m]
			if len(peers) == 0 || peers[len(peers)-1] != n {
				index[m] = append(peers, n)
			}
		}
	}
	var links []Evidence
	link := func(a, b *graphNode, basis string) {
		ids := []string{a.evidence.ID, b.evidence.ID}
		links = append(links, Evidence{ID: graphID("link", ids, basis), Kind: "link", At: b.event.At.UTC(), RelatedIDs: ids, Basis: basis,
			Summary: phrase.New(phrase.EvidenceLink).Text(), Codes: Codes{SummaryCode: phrase.EvidenceLink}})
	}
	for i := 0; i < len(queue); i++ {
		n := queue[i]
		for _, m := range n.matches(byID) {
			peers := index[m]
			delete(index, m)
			for _, p := range peers {
				if p == n {
					continue
				}
				if !p.selected {
					p.selected = true
					queue = append(queue, p)
				}
				link(n, p, m.field)
			}
		}
	}
	type spanKey struct {
		scope       graphScope
		trace, span string
	}
	parents := map[spanKey][]*graphNode{}
	contents := map[string]string{}
	conflict := false
	for _, n := range nodes {
		if !n.selected {
			continue
		}
		evidence = append(evidence, n.evidence)
		e := n.event
		if e.TraceID != "" && e.SpanID != "" {
			k := spanKey{n.scope, e.TraceID, e.SpanID}
			parents[k] = append(parents[k], n)
		}
		if k := n.mirrorKey; k != "" {
			if old, ok := contents[k]; ok && old != n.contentID {
				conflict = true
			}
			contents[k] = n.contentID
		}
	}
	if conflict {
		gaps.Add(phrase.New(phrase.GapEventConflict))
	}
	for _, n := range queue {
		e := n.event
		if e.ParentSpanID == "" || e.ParentSpanID == e.SpanID {
			continue
		}
		for _, parent := range parents[spanKey{n.scope, e.TraceID, e.ParentSpanID}] {
			link(parent, n, "spanId → parentSpanId")
		}
	}
	return append(evidence, links...), gaps
}
