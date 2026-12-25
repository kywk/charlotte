package cases

import (
	"slices"
	"testing"

	"charlotte/internal/investigation"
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
