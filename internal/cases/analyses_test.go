package cases

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"charlotte/internal/analysis"
	"charlotte/internal/investigation"
)

func sampleRound() (round, []investigation.Evidence) {
	at := time.Date(2026, 1, 2, 2, 15, 0, 0, time.UTC)
	event := investigation.Evidence{ID: "event-1", Kind: "event", At: at, Service: "portal", Outcome: "error", Summary: "入口回報失敗"}
	location := investigation.Evidence{ID: "location-1", Kind: "location", At: at, Service: "portal", RelatedIDs: []string{"event-1"}, Summary: "程式位置",
		Location: &investigation.Location{Service: "portal", File: "src/submit.go", Line: 7, Symbol: "Submit"}}
	cite := func(e investigation.Evidence) analysis.Citation {
		return analysis.Citation{EvidenceID: e.ID, Kind: e.Kind, Outcome: e.Outcome, Digest: analysis.DigestOf(e)}
	}
	return round{
		state: analysis.Completed,
		manifest: analysis.Manifest{Evidence: map[string]analysis.Citation{"E1": cite(event), "L1": cite(location)},
			Services: map[string]string{"SVC-A": "portal"}},
		result: &analysis.Checked{Analysis: analysis.Analysis{
			Summary: "依 E1、L1 判斷 SVC-A 送出失敗。",
			Facts:   []analysis.Fact{{Statement: "SVC-A 回報失敗。", EvidenceIDs: []string{"E1"}}},
			Hypotheses: []analysis.Hypothesis{
				{Cause: "受限分支拋錯", SuspectedSystem: "SVC-A", Confidence: "中", Basis: "位置相符", Support: []string{"E1", "L1"}, Against: []string{}},
				{Cause: "暫時失敗", SuspectedSystem: "SVC-A", Confidence: "低", Basis: "入口錯誤", Support: []string{"E1"}, Against: []string{}},
			},
			Gaps: []string{"下游日誌待查"}, NextSteps: []string{"核對 E1 的結果。"}, Questions: []string{"E1 之後 SVC-A 是否顯示案號？"}, SuggestedReply: "我們正在確認申請結果。",
		}},
	}, []investigation.Evidence{event, location}
}

func TestSupportAssessmentHidesReferences(t *testing.T) {
	r, evidence := sampleRound()
	data := map[string]any{}
	r.apply(data, evidence, false)
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, hidden := range []string{"E1", "L1", "SVC-A", "event-1", "location-1", "submit.go", "evidence", "gaps", `"analysis"`, "下游日誌待查", "受限分支"} {
		if strings.Contains(string(raw), hidden) {
			t.Errorf("support saw %q: %s", hidden, raw)
		}
	}
	view := data["assessment"].(map[string]any)
	if view["aiAssisted"] != true || view["summary"] != "初步研判，仍待查證。依 調查紀錄 判斷 portal 送出失敗。" || view["possibleSystem"] != "portal" || view["preliminary"] != true ||
		!slices.Equal(view["questions"].([]string), []string{"調查紀錄 之後 portal 是否顯示案號？"}) {
		t.Fatalf("assessment: %+v", view)
	}
}

func TestWithdrawnEvidence(t *testing.T) {
	for name, change := range map[string]func([]investigation.Evidence) []investigation.Evidence{
		"revoked": func(e []investigation.Evidence) []investigation.Evidence { return e[:1] },
		"changed": func(e []investigation.Evidence) []investigation.Evidence {
			moved := *e[1].Location
			moved.Line++
			e[1].Location = &moved
			return e
		},
	} {
		r, evidence := sampleRound()
		evidence = change(evidence)
		support, engineer := map[string]any{"assessment": "保守文案"}, map[string]any{}
		r.apply(support, evidence, false)
		if support["assessment"] != "保守文案" || len(support) != 1 {
			t.Errorf("%s: support view %+v", name, support)
		}
		r.apply(engineer, evidence, true)
		a := engineer["analysis"].(analysis.Checked)
		raw, _ := json.Marshal(engineer)
		if len(a.Facts) != 1 || len(a.Hypotheses) != 1 || a.Facts[0].EvidenceIDs[0] != "event-1" ||
			strings.Contains(string(raw), "location-1") || strings.Contains(string(raw), "受限分支") || engineer["assessment"] != nil {
			t.Errorf("%s: engineer view %s", name, raw)
		}
	}
}

func TestInsufficientHypothesisNamesNoSystem(t *testing.T) {
	r, evidence := sampleRound()
	r.result.Hypotheses = r.result.Hypotheses[1:]
	r.result.Hypotheses[0].Confidence = "證據不足"
	data := map[string]any{}
	r.apply(data, evidence, false)
	if view := data["assessment"].(map[string]any); view["possibleSystem"] != nil {
		t.Fatalf("named a system without evidence: %+v", view)
	}
}

func TestAwaitingAnalysisResponse(t *testing.T) {
	r := round{state: analysis.Unknown}
	data := map[string]any{}
	r.describe(data, "analyzing")
	if data["providerState"] != analysis.Unknown || !strings.Contains(data["nextStep"].(string), "等待 AI 回應") {
		t.Fatal(data)
	}
	r.describe(data, "completed")
	if !strings.Contains(data["nextStep"].(string), "不會自動重送") {
		t.Fatal(data)
	}
}
