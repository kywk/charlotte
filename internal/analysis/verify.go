package analysis

import (
	"regexp"
	"slices"

	"charlotte/internal/phrase"
)

// Checked is an answer whose citations were compared with the evidence. The codes
// belong to the sentences that replace the agent's own. They are no part of
// the contract with the agent.
type Checked struct {
	Analysis
	SummaryCode        phrase.Code     `json:"summaryCode,omitempty"`
	SuggestedReplyCode phrase.Code     `json:"suggestedReplyCode,omitempty"`
	GapCodes           []phrase.Phrase `json:"gapCodes,omitempty"`
	NextStepCodes      []phrase.Phrase `json:"nextStepCodes,omitempty"`
}

func Filter(a Checked, m Manifest, visible func(Citation) bool) (Checked, bool) {
	valid := func(ids []string, requireEvent bool) bool {
		event := false
		for _, id := range ids {
			c, ok := m.Evidence[id]
			if !ok || !visible(c) {
				return false
			}
			event = event || c.Kind == "event"
		}
		return !requireEvent || event
	}
	facts := make([]Fact, 0, len(a.Facts))
	for _, f := range a.Facts {
		if valid(f.EvidenceIDs, true) {
			facts = append(facts, f)
		}
	}
	hypotheses := make([]Hypothesis, 0, len(a.Hypotheses))
	for _, h := range a.Hypotheses {
		if len(h.Support) > 0 && valid(h.Support, false) && valid(h.Against, false) {
			hypotheses = append(hypotheses, h)
		}
	}
	removed := len(facts) != len(a.Facts) || len(hypotheses) != len(a.Hypotheses)
	a.Facts, a.Hypotheses = facts, hypotheses
	if a.Impact != nil && !valid(a.Impact.EvidenceIDs, true) {
		a.Impact = nil
		removed = true
	}
	if removed {
		a.SummaryCode, a.Summary = phrase.WithdrawnSummary, phrase.New(phrase.WithdrawnSummary).Text()
		a.SuggestedReplyCode, a.SuggestedReply = phrase.WithdrawnReply, phrase.New(phrase.WithdrawnReply).Text()
		gaps, steps := phrase.Of(phrase.New(phrase.WithdrawnGap)), phrase.Of(phrase.New(phrase.WithdrawnStep))
		a.Gaps, a.GapCodes = gaps.Texts, gaps.Codes
		a.NextSteps, a.NextStepCodes = steps.Texts, steps.Codes
		a.Questions = nil
	}
	return a, removed
}

func Rank(a Analysis, m Manifest) Analysis {
	levels := []string{"證據不足", "低", "中", "高"}
	a.Hypotheses = slices.Clone(a.Hypotheses)
	for i := range a.Hypotheses {
		h := &a.Hypotheses[i]
		limit := 0
		for _, id := range h.Support {
			c := m.Evidence[id]
			if c.Kind != "event" {
				continue
			}
			limit = 1
			if c.Outcome != "timeout" {
				limit = 3
				break
			}
		}
		if m.Partial || len(h.Against) > 0 {
			limit = min(limit, 2)
		}
		h.Confidence = levels[max(0, min(limit, slices.Index(levels, h.Confidence)))]
	}
	slices.SortStableFunc(a.Hypotheses, func(x, y Hypothesis) int {
		return slices.Index(levels, y.Confidence) - slices.Index(levels, x.Confidence)
	})
	return a
}

var serviceToken = regexp.MustCompile(`\bSVC-[A-Z]+\b`)

func Reveal(a Analysis, m Manifest) Analysis {
	reveal := func(s string) string {
		return serviceToken.ReplaceAllStringFunc(s, func(alias string) string {
			if name := m.Services[alias]; name != "" {
				return name
			}
			return alias
		})
	}
	transform := func(items []string, f func(string) string) []string {
		out := slices.Clone(items)
		for i, v := range out {
			out[i] = f(v)
		}
		return out
	}
	resolve := func(id string) string { return m.Evidence[id].EvidenceID }
	fact := func(f Fact) Fact {
		return Fact{Statement: reveal(f.Statement), EvidenceIDs: transform(f.EvidenceIDs, resolve)}
	}
	a.Summary = reveal(a.Summary)
	a.SuggestedReply = reveal(a.SuggestedReply)
	a.Gaps = transform(a.Gaps, reveal)
	a.NextSteps = transform(a.NextSteps, reveal)
	a.Questions = transform(a.Questions, reveal)
	a.Facts = slices.Clone(a.Facts)
	for i, f := range a.Facts {
		a.Facts[i] = fact(f)
	}
	if a.Impact != nil {
		impact := fact(*a.Impact)
		a.Impact = &impact
	}
	a.Hypotheses = slices.Clone(a.Hypotheses)
	for i := range a.Hypotheses {
		h := &a.Hypotheses[i]
		h.Support = transform(h.Support, resolve)
		h.Against = transform(h.Against, resolve)
		h.Cause = reveal(h.Cause)
		h.SuspectedSystem = reveal(h.SuspectedSystem)
		h.Basis = reveal(h.Basis)
		h.Counterpoint = reveal(h.Counterpoint)
	}
	return a
}
