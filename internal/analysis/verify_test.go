package analysis

import (
	"charlotte/internal/phrase"
	"slices"
	"testing"
)

func TestC13C26FilterRank(t *testing.T) {
	m := Manifest{Evidence: map[string]Citation{
		"E1": {EvidenceID: "failure", Kind: "event", Outcome: "error"},
		"E2": {EvidenceID: "timeout", Kind: "event", Outcome: "timeout"},
		"E3": {EvidenceID: "retry", Kind: "event", Outcome: "ok"},
		"L1": {EvidenceID: "static", Kind: "location"},
	}}
	a := Analysis{Summary: "restricted", SuggestedReply: "restricted", Gaps: []string{"restricted"}, NextSteps: []string{"restricted"}, Questions: []string{"restricted"},
		Facts:  []Fact{{EvidenceIDs: []string{"E1", "L1"}}, {EvidenceIDs: []string{"L1"}}, {EvidenceIDs: []string{"E1", "other"}}},
		Impact: &Fact{EvidenceIDs: []string{"E1", "E3"}},
		Hypotheses: []Hypothesis{
			{Cause: "未知引用", Support: []string{"other"}, Confidence: "高"},
			{Cause: "靜態線索", Support: []string{"L1"}, Confidence: "高"},
			{Cause: "持續中斷", Support: []string{"E2", "L1"}, Against: []string{"E3"}, Confidence: "高"},
			{Cause: "入口失敗", Support: []string{"E1"}, Confidence: "高"},
			{Cause: "有反證", Support: []string{"E1"}, Against: []string{"E3"}, Confidence: "高"},
		}}
	for range 2 {
		slices.Reverse(a.Hypotheses)
		filtered, removed := Filter(Checked{Analysis: a}, m, func(Citation) bool { return true })
		ranked := Rank(filtered.Analysis, m)
		if !removed || len(filtered.Facts) != 1 || len(ranked.Hypotheses) != 4 || ranked.Impact == nil {
			t.Fatal("unknown citations")
		}
		for i, want := range []string{"高", "中", "低", "證據不足"} {
			if ranked.Hypotheses[i].Confidence != want {
				t.Fatal("rank")
			}
		}
		visible, removed := Filter(Checked{Analysis: ranked}, m, func(c Citation) bool { return c.EvidenceID != "retry" })
		if !removed || visible.Impact != nil || len(visible.Hypotheses) != 2 || visible.Hypotheses[0].Cause != "入口失敗" || visible.Hypotheses[1].Cause != "靜態線索" {
			t.Fatal("counterevidence withdrawn")
		}
		if filtered.Summary == "restricted" || filtered.SuggestedReply == "restricted" || filtered.Gaps[0] == "restricted" || filtered.NextSteps[0] == "restricted" || filtered.Questions != nil {
			t.Fatal("restricted prose")
		}
		if filtered.Summary != "部分證據無法核對，研判待確認。" || filtered.SummaryCode != phrase.WithdrawnSummary || filtered.SuggestedReplyCode != phrase.WithdrawnReply ||
			filtered.GapCodes[0].Code != phrase.WithdrawnGap || filtered.NextStepCodes[0].Code != phrase.WithdrawnStep {
			t.Fatal("system sentences without a code")
		}
	}
	m.Partial = true
	a.Hypotheses = []Hypothesis{{Cause: "低", Confidence: "低", Support: []string{"E1"}}, {Cause: "甲", Confidence: "高", Support: []string{"E1"}}, {Cause: "乙", Confidence: "中", Support: []string{"E3"}}}
	got := Rank(a, m).Hypotheses
	if got[0].Confidence != "中" || got[0].Cause != "甲" || got[1].Cause != "乙" || got[2].Confidence != "低" || a.Hypotheses[1].Confidence != "高" {
		t.Fatal("partial or unstable rank")
	}
}

func TestReveal(t *testing.T) {
	m := Manifest{Services: map[string]string{"SVC-A": "入口", "SVC-AA": "後台"}, Evidence: map[string]Citation{"E1": {Kind: "event", EvidenceID: "event-1"}, "L1": {Kind: "location", EvidenceID: "location-1"}}}
	f := Fact{Statement: "SVC-AA", EvidenceIDs: []string{"E1"}}
	a := Analysis{Summary: "由SVC-A呼叫SVC-AA、SVC-AAA xSVC-A SVC-A1", SuggestedReply: "SVC-A", Gaps: []string{"SVC-A"}, NextSteps: []string{"SVC-AA"}, Facts: []Fact{f}, Impact: &f, Hypotheses: []Hypothesis{{Cause: "SVC-AA", SuspectedSystem: "SVC-A", Basis: "SVC-A", Counterpoint: "SVC-AA", Support: []string{"E1"}, Against: []string{"L1"}}}}
	valid, removed := Filter(Checked{Analysis: a}, m, func(Citation) bool { return true })
	b := Reveal(valid.Analysis, m)
	h := b.Hypotheses[0]
	if removed || b.Summary != "由入口呼叫後台、SVC-AAA xSVC-A SVC-A1" || b.SuggestedReply != "入口" || b.Gaps[0] != "入口" || b.NextSteps[0] != "後台" || b.Facts[0].Statement != "後台" || b.Impact.EvidenceIDs[0] != "event-1" || h.Cause != "後台" || h.SuspectedSystem != "入口" || h.Basis != "入口" || h.Counterpoint != "後台" || h.Support[0] != "event-1" || h.Against[0] != "location-1" || a.Impact.EvidenceIDs[0] != "E1" || a.Hypotheses[0].Support[0] != "E1" {
		t.Fatal("alias replacement or input mutation")
	}
}
