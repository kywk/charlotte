package investigation

import (
	"context"
	"maps"
	"slices"
	"time"

	"charlotte/internal/phrase"
)

// Followup asks to extend one event already present in the report.
type Followup struct {
	Kind       string // trace, correlation, request, transaction, message or service
	EvidenceID string
}

// PlannedQuery is reserved by its source, version and hash before dispatch.
type PlannedQuery struct {
	Request int // index of the followup that needs it
	Source  Source
	Query   Query
	Hash    [32]byte
}

// PlanFollowup resolves followups against the sources approved for this case.
// It performs no I/O and returns the indexes that need no new query or are denied.
func (p SearchPlan) PlanFollowup(report Report, requests []Followup) (queries []PlannedQuery, rejected []int) {
	selected, excluded := p.followupGroup(report)
	var events map[string][]Event
	if len(selected.Events) > 0 && report.Window > 0 {
		events = p.followupEvents(report, selected, p.relatedEvents(report, excluded))
	}
	byID := graphSources(p.Sources)
	delta := time.Duration(report.Window) * time.Minute
	at := selected.Candidate.At
	type reservation struct {
		source string
		hash   [32]byte
	}
	seen := map[reservation]bool{}
	for i, req := range requests {
		before := len(queries)
		for _, src := range p.Sources {
			prior := report.Downstream[src.ID]
			if !src.Entry {
				switch prior.Status {
				case "timeout", "partial", "unavailable", "truncated":
				default:
					if !prior.Truncated {
						continue
					}
				}
			}
			keys := matchKeys(src, events[req.EvidenceID], byID)
			for field := range keys {
				if !followupField(req.Kind, field) {
					delete(keys, field)
				}
			}
			if len(keys) == 0 {
				continue
			}
			q := Query{From: at.Add(-delta), To: at.Add(delta), Match: keys}
			key := reservation{src.ID, queryHash(q)}
			if !seen[key] {
				seen[key] = true
				queries = append(queries, PlannedQuery{Request: i, Source: src, Query: q, Hash: key.hash})
			}
		}
		if len(queries) == before {
			rejected = append(rejected, i)
		}
	}
	return queries, rejected
}

// Only resolve origins present in both the report and the selected component.
func (p SearchPlan) followupEvents(r Report, selected Group, related []Event) map[string][]Event {
	visible := map[Origin]string{}
	for _, e := range r.Evidence {
		if e.Kind == "event" {
			for _, origin := range e.Origins {
				visible[origin] = e.ID
			}
		}
	}
	raw := map[Origin]Event{}
	for _, events := range [][]Event{selected.Events, related} {
		for _, e := range events {
			if visible[e.Origin] != "" {
				raw[e.Origin] = e
			}
		}
	}
	component, _ := BuildEvidence(p.Sources, selected, related)
	events := map[string][]Event{}
	for _, e := range component {
		if e.Kind == "event" {
			for _, origin := range e.Origins {
				if visible[origin] == e.ID {
					events[e.ID] = append(events[e.ID], raw[origin])
				}
			}
		}
	}
	return events
}

func followupField(kind, field string) bool {
	if kind == "service" {
		return true
	}
	switch field {
	case "traceId", "requestId", "messageId", "transactionId":
		return field == kind+"Id"
	default:
		return kind == "correlation"
	}
}

// A correlation lookup against an entry index can also return another candidate.
func (p SearchPlan) followupGroup(r Report) (Group, map[string]bool) {
	var entries []Event
	for _, src := range p.Sources {
		if src.Entry {
			entries = append(entries, r.Entries[src.ID].Events...)
		}
	}
	var selected Group
	excluded := map[string]bool{}
	for _, group := range Candidates(p.Sources, entries, p.Clues) {
		if group.Candidate.ID == r.SelectedID {
			for _, c := range r.Candidates {
				if c.ID == r.SelectedID {
					selected = Group{Candidate: c, Events: group.Events}
					break
				}
			}
			continue
		}
		for _, e := range group.Events {
			excluded[documentID(e)] = true
		}
	}
	return selected, excluded
}

func (p SearchPlan) relatedEvents(r Report, excluded map[string]bool) []Event {
	var events []Event
	for _, src := range p.Sources {
		for _, e := range r.Downstream[src.ID].Events {
			if !excluded[documentID(e)] {
				events = append(events, e)
			}
		}
	}
	return events
}

// RunFollowup dispatches queries already reserved in report.Calls and merges the
// results into a rebuilt report. Attempts keep the order of queries.
func (p SearchPlan) RunFollowup(ctx context.Context, report Report, queries []PlannedQuery) (Report, []Attempt) {
	start := time.Now()
	ctx, cancel := context.WithTimeout(ctx, time.Duration(p.Limits.TotalSeconds)*time.Second-time.Duration(report.ElapsedMs)*time.Millisecond)
	defer cancel()
	selected, excluded := p.followupGroup(report)
	if len(selected.Events) == 0 || len(queries) == 0 {
		return report, nil
	}

	// Use a private batch counter for the already reserved calls.
	s := session{SearchPlan: p, ctx: ctx}
	s.Limits.MaxCalls = len(queries)
	tasks := make([]task, len(queries))
	for i, q := range queries {
		tasks[i] = task{q.Source, q.Query}
	}
	results := s.batch("followup", tasks)
	s.Report = report
	s.Downstream = maps.Clone(report.Downstream)
	if s.Downstream == nil {
		s.Downstream = map[string]Result{}
	}
	failed := map[string]bool{}
	seen := maps.Clone(excluded)
	for _, r := range results {
		id := r.SourceID
		prior := s.Downstream[id]
		// Retries and overlapping identifier queries may return the same document.
		for _, e := range prior.Events {
			seen[documentID(e)] = true
		}
		r.Events = slices.DeleteFunc(r.Events, func(e Event) bool { return seen[documentID(e)] })
		r.Events = slices.Concat(prior.Events, r.Events)
		r.ElapsedMs += prior.ElapsedMs
		if r.Hits != nil || prior.Hits != nil {
			n := len(r.Events)
			r.Hits = &n
		}
		// A successful sibling query cannot close a gap in this batch.
		if failed[id] {
			r.Status = "partial"
			r.Truncated = r.Truncated || prior.Truncated
		}
		failed[id] = r.Status != "complete" || r.Truncated
		s.Downstream[id] = r
	}
	related := p.relatedEvents(s.Report, excluded)
	s.keepUnsearched(queries, slices.Concat(selected.Events, related))
	s.Coverage = []Coverage{coverage(entryPhase, report.Entries, len(report.Candidates))}
	s.rebuildEvidence(selected, related, len(s.Downstream) > 0)
	if s.Coverage[0].Coverage == "partial" {
		s.miss(phrase.Of(phrase.New(phrase.GapEntryIncomplete)))
	}
	s.ElapsedMs += time.Since(start).Milliseconds()
	if FaultEnabled(s.Tenant) {
		s.Faults = append(s.Faults, s.Report.BuildFault(s.Sources))
	}
	return s.Report, s.attempts
}

// A narrow lookup answers only for the identifiers it carried. The source stays
// partial while any other approved identifier has not been searched there.
func (s *session) keepUnsearched(queries []PlannedQuery, known []Event) {
	byID := graphSources(s.Sources)
	for _, src := range s.Sources {
		result, ok := s.Downstream[src.ID]
		if !ok || result.Status != "complete" {
			continue
		}
		searched := map[string][]string{}
		for _, q := range queries {
			if q.Source.ID == src.ID {
				for field, values := range q.Query.Match {
					searched[field] = append(searched[field], values...)
				}
			}
		}
		if len(searched) == 0 {
			continue
		}
		for field, values := range matchKeys(src, known, byID) {
			if slices.ContainsFunc(values, func(v string) bool { return !slices.Contains(searched[field], v) }) {
				result.Status = "partial"
			}
		}
		s.Downstream[src.ID] = result
	}
}
