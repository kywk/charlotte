package cases

import (
	"slices"
	"testing"

	"charlotte/internal/analysis"
	"charlotte/internal/investigation"
	"charlotte/internal/phrase"
)

func TestSupportPath(t *testing.T) {
	t.Setenv("CHARLOTTE_FAULT_LABELS", `{"demo":{"a":"入口","b":"申請","c":"驗證"},"limited":{"a":"入口","c":"驗證"}}`)
	graph := func() investigation.FaultGraph {
		return investigation.FaultGraph{
			Nodes: []investigation.CallNode{
				{ID: "3", Service: "c", Role: "suspect", Outcome: "error", Operation: "private"},
				{ID: "1", Service: "a", Role: "report", Outcome: "error"},
				{ID: "2", Service: "b", Role: "relay", Outcome: "error"},
			},
			Edges: []investigation.CallEdge{
				{From: "1", To: "2", Kind: "call"}, {From: "2", To: "3", Kind: "call"},
				{From: "3", To: "2", Kind: "propagation"}, {From: "2", To: "1", Kind: "propagation"},
			},
			Candidates: []investigation.Fault{{Target: "3", Role: "suspect", Confidence: "high"}},
		}
	}
	out := supportGraph(graph(), "demo")
	if !slices.Equal(out.SupportPath, []string{"入口", "申請", "驗證"}) || len(out.Edges) != 0 || out.Nodes[0].Operation != "" {
		t.Fatal(out)
	}
	if path := supportGraph(graph(), "limited").SupportPath; path != nil {
		t.Fatal(path)
	}
	for name, modify := range map[string]func(*investigation.FaultGraph){
		"missing relay": func(g *investigation.FaultGraph) { g.Nodes = g.Nodes[:2] },
		"same trace":    func(g *investigation.FaultGraph) { g.Edges[1].Kind = "association" },
		"missing cause": func(g *investigation.FaultGraph) { g.Edges = g.Edges[:3] },
		"ambiguous": func(g *investigation.FaultGraph) {
			g.Edges = append(g.Edges, investigation.CallEdge{From: "1", To: "3", Kind: "call"})
		},
		"timeout": func(g *investigation.FaultGraph) { g.Nodes[0].Outcome = "timeout"; g.Candidates[0].Role = "segment" },
		"tie": func(g *investigation.FaultGraph) {
			g.Candidates = append(g.Candidates, investigation.Fault{Target: "hidden", Confidence: "high"})
		},
		"recovered": func(g *investigation.FaultGraph) { g.Nodes[2].Role = "excluded" },
		"cycle":     func(g *investigation.FaultGraph) { g.Edges[0].From = "3"; g.Edges[3].To = "3" },
	} {
		t.Run(name, func(t *testing.T) {
			g := graph()
			modify(&g)
			if path := supportGraph(g, "demo").SupportPath; path != nil {
				t.Fatal(path)
			}
		})
	}
}

func TestSystemSentencesKeepTextAndCode(t *testing.T) {
	data := map[string]any{}
	describeRun(data, "searching")
	if data["nextStep"] != "正在查詢獲准的日誌來源。" || data["nextStepCode"] != phrase.CaseSearching {
		t.Fatalf("next step: %+v", data)
	}
	round{state: analysis.Failed}.describe(data, "completed")
	if data["nextStep"] != "分析未能完成，可沿用現有時間線與缺口交接。" || data["nextStepCode"] != phrase.AnalysisFailed {
		t.Fatalf("replaced next step: %+v", data)
	}
	view := assess(phrase.AssessInsufficient, phrase.AssessInsufficientStep)
	if view["summary"] != "目前資料不足以判定異常原因。" || view["summaryCode"] != phrase.AssessInsufficient ||
		view["nextSteps"].([]string)[0] != "補充線索或請工程人員查證缺漏來源。" || view["nextStepCodes"].([]phrase.Phrase)[0].Code != phrase.AssessInsufficientStep {
		t.Fatalf("assessment: %+v", view)
	}
	support := supportGraph(investigation.FaultGraph{Gaps: []string{"內部缺口"}}, "demo")
	if !slices.Equal(support.Gaps, []string{"資料不足，請由工程人員協調查證"}) || len(support.GapCodes) != 1 || support.GapCodes[0].Code != phrase.GapSupport {
		t.Fatalf("support gaps: %+v", support)
	}
	var p preview
	p.as(phrase.RoleSubstitute)
	if p.Role != "代班工程師" || p.RoleCode != phrase.RoleSubstitute {
		t.Fatalf("role: %+v", p)
	}
}

func TestStoredWithdrawalKeepsItsCodes(t *testing.T) {
	r, evidence := sampleRound()
	// The job already replaced the agent's text when it stored this round.
	r.result.Facts = append(r.result.Facts, analysis.Fact{Statement: "無引用", EvidenceIDs: []string{"E9"}})
	stored, _ := analysis.Filter(*r.result, r.manifest, func(analysis.Citation) bool { return true })
	r.result = &stored
	data := map[string]any{}
	r.apply(data, evidence, true)
	view := data["assessment"].(map[string]any)
	if view["summary"] != "初步研判，仍待查證。部分證據無法核對，研判待確認。" || view["summaryCode"] != phrase.AssessAIWithdrawn ||
		view["suggestedReplyCode"] != phrase.WithdrawnReply || view["summaryParams"] != nil {
		t.Fatalf("%+v", view)
	}

	fresh, evidence := sampleRound()
	data = map[string]any{}
	fresh.apply(data, evidence, false)
	view = data["assessment"].(map[string]any)
	if text := (phrase.Phrase{Code: view["summaryCode"].(phrase.Code), Params: view["summaryParams"].(phrase.Params)}).Text(); view["summaryCode"] != phrase.AssessAI ||
		text != view["summary"] || view["suggestedReplyCode"] != nil || view["nextStepCodes"] != nil {
		t.Fatalf("the agent's own words got a code: %+v", view)
	}
}
