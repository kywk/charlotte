package investigation

import (
	"strconv"
	"testing"
)

func TestFaultRouting(t *testing.T) {
	sources := []Source{graphSource("a", "test", "one", "messageId"), graphSource("b", "test", "one", "messageId")}
	event := func(service, parent, kind, cause string) Event {
		e := graphEvent("a", service, "trace", 10)
		e.Service = service
		e.SpanID = service
		e.ParentSpanID = parent
		e.Outcome = "error"
		e.Keys = map[string]string{"failureKind": kind, "causeSpanId": cause, "operation": service + ":POST /apply"}
		return e
	}
	build := func(es ...Event) FaultGraph {
		ev, gaps := BuildEvidence(sources, Group{Events: es[:1]}, es[1:])
		return Report{Evidence: ev, Gaps: gaps.Texts, GapCodes: gaps.Codes, Entries: map[string]Result{"a": {Events: es}}}.BuildFault(sources)
	}
	a, b, c, d := event("a", "", "report", "b"), event("b", "a", "wrapper", "c"), event("c", "b", "exception", ""), event("d", "a", "", "")
	d.Outcome = "ok"
	g := build(a, b, c, d)
	counts := map[string]int{}
	for _, edge := range g.Edges {
		counts[edge.Kind]++
	}
	if counts["call"] != 3 || counts["propagation"] != 2 || len(g.Candidates) != 1 || g.Candidates[0].Confidence != "high" || len(g.Candidates[0].Support) != 3 {
		t.Fatal(g)
	}
	for _, kind := range []string{"invalid_input", "parse"} {
		bad := event("b", "a", kind, "")
		reply := event("c", "b", "rejection", "")
		if kind == "parse" {
			reply.Outcome = "ok"
		}
		g = build(a, bad, reply)
		if len(g.Candidates) != 1 {
			t.Fatal(g)
		}
		for _, n := range g.Nodes {
			if n.ID == g.Candidates[0].Target && n.Service != "b" {
				t.Fatal(g)
			}
		}
	}
	b.Outcome = "timeout"
	if f := build(a, b).Candidates[0]; f.Role != "segment" || f.Confidence == "high" {
		t.Fatal(f)
	}
	c.Keys["impact"] = "recovered"
	c.At = c.At.Add(-10000000000)
	other := event("e", "a", "exception", "")
	a.Keys["causeSpanId"] = "e"
	g = build(a, c, other)
	if len(g.Candidates) != 1 || len(g.Candidates[0].Against) != 1 {
		t.Fatal(g)
	}
	x, y := event("x", "", "exception", ""), event("y", "", "exception", "")
	g = build(x, y)
	if len(g.Candidates) != 2 || len(g.Edges) != 1 || g.Edges[0].Kind != "association" {
		t.Fatal(g)
	}
	x.Keys["messageId"] = "m"
	y.Keys["messageId"] = "m"
	y.TraceID = "changed"
	x.Keys["messageRole"] = "send"
	y.Keys["messageRole"] = "receive"
	x.EventID = "mirror"
	mirror := x
	mirror.Origin.SourceID = "b"
	g = build(x, y, mirror)
	if len(g.Nodes) != 2 || len(g.Edges) != 1 || g.Edges[0].Kind != "async" {
		t.Fatal(g)
	}
	loop := build(event("a", "b", "report", "b"), event("b", "a", "exception", ""))
	if len(loop.Gaps) == 0 || loop.Candidates[0].Confidence == "high" {
		t.Fatal(loop)
	}
	many := []Event{a}
	for i := range 130 {
		many = append(many, event(strconv.Itoa(i), "a", "", ""))
	}
	if g = build(many...); len(g.Nodes) != 128 || len(g.Gaps) == 0 {
		t.Fatal("truncation")
	}
}
