package investigation

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"time"

	"charlotte/internal/phrase"
)

const (
	entryPhase      = "candidate_search"
	downstreamPhase = "downstream"
)

type Attempt struct {
	Phase         string
	SourceVersion int64
	Hash          [32]byte
	Status        SourceStatus
}

type SearchPlan struct {
	Tenant     string
	Sources    []Source
	Clues      Clues
	Received   time.Time
	Limits     Limits
	Retry      []string
	SelectedID string
	// Recheck the requesting identity, source scope, lease and revision at dispatch.
	Allowed func(context.Context) bool
}

type session struct {
	SearchPlan
	Report
	ctx      context.Context
	attempts []Attempt
}
type task struct {
	source Source
	query  Query
}

func (p SearchPlan) Run(ctx context.Context, previous Report) (Report, []Attempt, string) {
	start := time.Now()
	ctx, cancel := context.WithTimeout(ctx, time.Duration(p.Limits.TotalSeconds)*time.Second-time.Duration(previous.ElapsedMs)*time.Millisecond)
	defer cancel()
	s := session{SearchPlan: p, Report: previous, ctx: ctx}
	if s.Entries == nil {
		s.Entries = map[string]Result{}
	}
	if s.Downstream == nil {
		s.Downstream = map[string]Result{}
	}
	s.Report.Evidence = nil
	s.Report.Gaps, s.Report.GapCodes = nil, nil
	s.Report.SelectedID = ""
	groups := s.entries()
	progress := "insufficient"
	if len(groups) > 0 {
		progress = "awaiting_candidate"
		for _, g := range groups {
			evidence, gaps := BuildEvidence(s.Sources, g, nil)
			s.Evidence = append(s.Evidence, evidence...)
			s.miss(gaps)
		}
	}
	chosen := p.SelectedID
	if chosen == "" && s.Coverage[0].CanAutoSelect {
		chosen = groups[0].Candidate.ID
	}
	for _, group := range groups {
		if group.Candidate.ID != chosen {
			continue
		}
		s.Report.SelectedID = chosen
		s.follow(group)
		progress = "completed"
		break
	}
	if s.Coverage[0].Coverage == "partial" {
		s.miss(phrase.Of(phrase.New(phrase.GapEntryIncomplete)))
	}
	if FaultEnabled(p.Tenant) && s.Report.SelectedID != "" {
		s.Faults = append(s.Faults, s.Report.BuildFault(s.Sources))
	}
	s.ElapsedMs += time.Since(start).Milliseconds()
	return s.Report, s.attempts, progress
}

func (s *session) batch(phase string, tasks []task) []Result {
	// Allocate slots in stable source order before launching bounded I/O.
	results := make([]Result, len(tasks))
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for i, t := range tasks {
		results[i].SourceStatus = SourceStatus{SourceID: t.source.ID, Status: "partial", From: t.query.From, To: t.query.To}
		if s.Calls >= s.Limits.MaxCalls || s.ctx.Err() != nil {
			continue
		}
		s.Calls++
		sem <- struct{}{}
		wg.Go(func() {
			defer func() { <-sem }()
			if s.ctx.Err() != nil || !s.Allowed(s.ctx) {
				return
			}
			r := Search(s.ctx, s.Tenant, t.source, t.query)
			r.From, r.To = t.query.From, t.query.To
			results[i] = r
		})
	}
	wg.Wait()
	for i, t := range tasks {
		s.attempts = append(s.attempts, Attempt{phase, t.source.Version, queryHash(t.query), results[i].SourceStatus})
	}
	return results
}

func queryHash(q Query) [32]byte {
	encoded, _ := json.Marshal(q)
	return sha256.Sum256(encoded)
}

func coverage(phase string, results map[string]Result, count int) Coverage {
	c := Coverage{Phase: phase, Coverage: "complete", CandidateCount: count}
	if len(results) == 0 {
		c.Coverage = "unknown"
	}
	for _, r := range results {
		c.Sources = append(c.Sources, r.SourceStatus)
		if r.Status != "complete" || r.Truncated {
			c.Coverage = "partial"
		}
	}
	slices.SortFunc(c.Sources, func(a, b SourceStatus) int { return strings.Compare(a.SourceID, b.SourceID) })
	c.CanAutoSelect = phase == entryPhase && count == 1 && c.Coverage == "complete"
	return c
}

func (s *session) entries() []Group {
	center := s.Clues.OccurredAt
	windows := s.Limits.Windows
	if center.IsZero() {
		center = s.Received
		windows = windows[len(windows)-1:]
	}
	if s.Window != 0 {
		windows = []int{s.Window}
	}
	for _, minutes := range windows {
		s.Window = minutes
		delta := time.Duration(minutes) * time.Minute
		query := Query{From: center.Add(-delta), To: center.Add(delta), Clues: s.Clues}
		var tasks []task
		for _, source := range s.Sources {
			if !source.Entry || s.SearchPlan.SelectedID != "" && len(s.Retry) == 0 {
				continue
			}
			if len(s.Retry) > 0 && !slices.Contains(s.Retry, source.ID) {
				continue
			}
			tasks = append(tasks, task{source, query})
		}
		for _, r := range s.batch(entryPhase, tasks) {
			s.Entries[r.SourceID] = r
		}
		var events []Event
		for _, source := range s.Sources {
			events = append(events, s.Entries[source.ID].Events...)
		}
		groups := Candidates(s.Sources, events, s.Clues)
		status := coverage(entryPhase, s.Entries, len(groups))
		s.Coverage = []Coverage{status}
		s.Report.Candidates = []Candidate{}
		for _, g := range groups {
			s.Report.Candidates = append(s.Report.Candidates, g.Candidate)
		}
		if len(events) > 0 || status.Coverage != "complete" || minutes == windows[len(windows)-1] {
			return groups
		}
	}
	return nil
}

// Only send values present in a selected event and approved at both endpoints.
func matchKeys(src Source, events []Event, byID map[string]Source) map[string][]string {
	keys := map[string][]string{}
	for _, e := range events {
		origin := byID[e.Origin.SourceID]
		if origin.Environment != src.Environment || src.ID == origin.ID {
			continue
		}
		if src.TraceScope != "" && origin.TraceScope == src.TraceScope && e.TraceID != "" && src.Fields["traceId"] != "" {
			keys["traceId"] = append(keys["traceId"], e.TraceID)
		}
		for _, field := range src.CorrelationFields {
			if v := e.Keys[field]; v != "" && slices.Contains(origin.CorrelationFields, field) {
				keys[field] = append(keys[field], v)
			}
		}
	}
	for k, v := range keys {
		slices.Sort(v)
		keys[k] = slices.Compact(v)
	}
	return keys
}

func (s *session) follow(selected Group) {
	byID := map[string]Source{}
	for _, src := range s.Sources {
		byID[src.ID] = src
	}
	env := byID[selected.Events[0].Origin.SourceID].Environment
	delta := time.Duration(s.Window) * time.Minute
	timepoint := selected.Candidate.At
	from, to := timepoint.Add(-delta), timepoint.Add(delta)
	var targets []Source
	for _, src := range s.Sources {
		if src.Entry || src.Environment != env {
			continue
		}
		targets = append(targets, src)
	}
	known := slices.Clone(selected.Events)
	if len(s.Retry) > 0 {
		for _, src := range targets {
			if slices.Contains(s.Retry, src.ID) {
				delete(s.Downstream, src.ID)
			} else {
				known = append(known, s.Downstream[src.ID].Events...)
			}
		}
	}
	seen := map[string]map[string][]string{}
	for round := 0; round <= s.Limits.MaxRounds; round++ {
		var tasks []task
		for _, src := range targets {
			if len(s.Retry) > 0 && !slices.Contains(s.Retry, src.ID) && s.Downstream[src.ID].Status != "" {
				continue
			}
			prior, ok := s.Downstream[src.ID]
			if ok && prior.Status != "complete" {
				continue
			}
			keys := matchKeys(src, known, byID)
			if seen[src.ID] == nil {
				seen[src.ID] = map[string][]string{}
			}
			for k, vs := range keys {
				fresh := slices.DeleteFunc(vs, func(v string) bool { return slices.Contains(seen[src.ID][k], v) })
				if len(fresh) == 0 {
					delete(keys, k)
					continue
				}
				seen[src.ID][k] = append(seen[src.ID][k], fresh...)
				keys[k] = fresh
			}
			if len(keys) == 0 {
				continue
			}
			if round == s.Limits.MaxRounds {
				prior.SourceStatus = SourceStatus{SourceID: src.ID, From: from, To: to, Status: "partial"}
				s.Downstream[src.ID] = prior
				continue
			}
			tasks = append(tasks, task{src, Query{From: from, To: to, Match: keys}})
		}
		if len(tasks) == 0 {
			break
		}
		for _, r := range s.batch(downstreamPhase, tasks) {
			previous := s.Downstream[r.SourceID]
			known = append(known, r.Events...)
			r.Events = append(previous.Events, r.Events...)
			r.ElapsedMs += previous.ElapsedMs
			if r.Hits != nil && previous.Hits != nil {
				*r.Hits += *previous.Hits
			}
			s.Downstream[r.SourceID] = r
		}
	}
	var events []Event
	for _, src := range targets {
		if _, ok := s.Downstream[src.ID]; !ok {
			s.Downstream[src.ID] = Result{SourceStatus: SourceStatus{SourceID: src.ID, From: from, To: to, Status: "unsupported"}}
		}
		events = append(events, s.Downstream[src.ID].Events...)
	}
	s.rebuildEvidence(selected, events, len(targets) > 0)
}

func (s *session) rebuildEvidence(selected Group, events []Event, hasTargets bool) {
	evidence, gaps := BuildEvidence(s.Sources, selected, events)
	s.Evidence, s.Gaps, s.GapCodes = evidence, gaps.Texts, gaps.Codes
	if hasTargets {
		status := coverage(downstreamPhase, s.Downstream, len(s.Report.Candidates))
		s.Coverage = append(s.Coverage, status)
		if status.Coverage == "complete" && len(events) == 0 {
			s.miss(phrase.Of(phrase.New(phrase.GapNoDownstream)))
		}
		if status.Coverage != "complete" {
			s.miss(phrase.Of(phrase.New(phrase.GapDownstreamIncomplete)))
		}
	}
}
