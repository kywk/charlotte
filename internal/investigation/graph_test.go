package investigation

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"charlotte/internal/phrase"
)

func graphSource(id, env, scope string, fields ...string) Source {
	return Source{ID: id, SourceInput: SourceInput{Environment: env, TraceScope: scope, CorrelationFields: fields}}
}
func graphEvent(source, doc, trace string, seconds int64) Event {
	return Event{At: time.Unix(seconds, 0).UTC(), Origin: Origin{SourceID: source, Index: "demo", DocumentID: doc}, TraceID: trace}
}

func TestGraphCandidates(t *testing.T) {
	sources := []Source{graphSource("a", "test", "shared"), graphSource("b", "test", "shared"), graphSource("c", "other", "shared"), graphSource("d", "test", ""), graphSource("e", "test", "")}
	events := []Event{graphEvent("a", "1", "secret-1", 80), graphEvent("b", "2", "secret-1", 99), graphEvent("a", "3", "secret-2", 110), graphEvent("a", "4", "", 110), graphEvent("a", "5", "", 110), graphEvent("c", "6", "secret-1", 110), graphEvent("d", "7", "secret-1", 110), graphEvent("e", "8", "secret-1", 110)}
	c := Clues{OccurredAt: time.Unix(100, 0), TracePrefix: "secret"}
	groups := Candidates(sources, events, c)
	if len(groups) != 7 || len(groups[0].Events) != 2 || groups[0].Candidate.OffsetSeconds != -1 {
		t.Fatalf("unexpected groups %v", groups)
	}
	for _, g := range groups {
		data, _ := json.Marshal(g.Candidate)
		if strings.Contains(string(data), "secret") {
			t.Fatal("candidate leaked trace")
		}
	}
	slices.Reverse(events)
	if !reflect.DeepEqual(groups, Candidates(sources, events, c)) {
		t.Fatal("input order changed candidates")
	}
}

func TestGraphReachability(t *testing.T) {
	sources := []Source{graphSource("a", "test", "one", "requestId"), graphSource("b", "test", "two", "requestId", "messageId"), graphSource("c", "test", "three", "messageId"), graphSource("d", "other", "two", "requestId")}
	root := graphEvent("a", "1", "private-entry", 100)
	root.Keys = map[string]string{"requestId": "private-request", "messageId": "private-denied"}
	hop := graphEvent("b", "2", "private-core", 101)
	hop.Keys = map[string]string{"requestId": "private-request"}
	hop.SpanID = "private-span"
	send := graphEvent("b", "3", "private-core", 102)
	send.ParentSpanID = hop.SpanID
	send.Keys = map[string]string{"messageId": "private-message"}
	end := graphEvent("c", "4", "private-batch", 103)
	end.Keys = send.Keys
	denied := graphEvent("c", "5", root.TraceID, 101)
	denied.Keys = map[string]string{"messageId": "private-denied", "requestId": "private-request"}
	denied.ParentSpanID = hop.SpanID
	other := graphEvent("d", "6", hop.TraceID, 101)
	other.Keys = hop.Keys
	downstream := []Event{end, denied, other, send, hop}
	selected := Group{Events: []Event{root}}
	ev, gaps := BuildEvidence(sources, selected, downstream)
	if len(gaps.Texts) != 0 {
		t.Fatal(gaps)
	}
	ids := map[string]string{}
	links := map[string]string{}
	for _, e := range ev {
		if e.Kind == "event" {
			ids[e.ID] = e.Origins[0].DocumentID
			continue
		}
		if e.Kind != "link" || len(e.RelatedIDs) != 2 {
			t.Fatal(e)
		}
		links[e.Basis] = ids[e.RelatedIDs[0]] + ids[e.RelatedIDs[1]]
	}
	if len(ids) != 4 || links["requestId"] != "12" || links["traceId"] != "23" || links["spanId → parentSpanId"] != "23" || links["messageId"] != "34" {
		t.Fatalf("unexpected graph %v %v", ids, links)
	}
	data, _ := json.Marshal(ev)
	if strings.Contains(string(data), "private-") {
		t.Fatal("leaked identifier")
	}
	slices.Reverse(downstream)
	again, _ := BuildEvidence(sources, selected, downstream)
	if !reflect.DeepEqual(ev, again) {
		t.Fatal("unstable evidence")
	}
}

func TestGapsAndBasisCarryCodes(t *testing.T) {
	basis := candidateBasis(Event{ErrorCode: "E-17"}, Clues{ErrorCode: "E-17"})
	if len(basis.Texts) != 1 || basis.Texts[0] != "錯誤碼相符" || basis.Codes[0].Code != phrase.BasisErrorCode {
		t.Fatalf("%+v", basis)
	}
	// A report stored before the codes still builds a graph with its words.
	old := Report{Gaps: []string{"舊版缺口"}}
	g := old.BuildFault(nil)
	if len(g.Gaps) != 2 || g.Gaps[0] != "舊版缺口" || g.GapCodes[0].Code != "" ||
		g.Gaps[1] != "缺乏可確認的失敗證據" || g.GapCodes[1].Code != phrase.GapNoFailure {
		t.Fatalf("%+v", g)
	}
	g.Versions(nil, phrase.Of(phrase.New(phrase.VersionLimited)))
	if len(g.GapCodes) != 3 || g.GapCodes[2].Code != phrase.VersionLimited {
		t.Fatalf("%+v", g)
	}
	ref := codedReference{reference: reference{Summary: "尚待確認的部署", Basis: "外部說明"}, Codes: Codes{SummaryCode: "deployment_unconfirmed", BasisCode: "basis_raises"}}
	if c := ref.known(); c.SummaryCode != "deployment_unconfirmed" || c.BasisCode != "" {
		t.Fatalf("%+v", c)
	}
}
