// Package evaluation replays synthetic incidents without contacting a provider.
package evaluation

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	"charlotte/internal/analysis"
	"charlotte/internal/investigation"
	"charlotte/internal/phrase"
	"charlotte/internal/routing"
)

var predictions = flag.String("predictions", "../../fixtures/evaluation/responses.json", "JSON object keyed by scenario ID, each value a final AgentResponse")
var packets = flag.Bool("packets", false, "print the masked inputs for offline inference")

type span struct {
	service, parent, outcome, kind, cause, message string
}

type scenario struct {
	id, symptoms     string
	events           []span
	gap              string
	unclaimedMinutes int
	// Labels are not passed to the graph builder, model or directory.
	wantService, wantTeam, wantMember string
}

var at = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func corpus() []scenario {
	entry := span{"portal", "", "error", "report", "apply", "送出失敗，申請服務回傳錯誤"}
	relay := span{"apply", "portal", "error", "wrapper", "verify", "驗證失敗，向上轉傳"}
	fault := span{"verify", "apply", "error", "exception", "", "驗證規則拋出例外"}
	return []scenario{
		{id: "01", symptoms: "送出後沒有案號", events: []span{entry, relay, fault}, wantService: "verify", wantTeam: "identity", wantMember: "first"},
		{id: "02", symptoms: "等候過久", events: []span{entry, {"apply", "portal", "timeout", "", "", "等待驗證回應逾時"}}},
		{id: "03", symptoms: "送出失敗", events: []span{entry, {"apply", "portal", "error", "exception", "", "寫入申請失敗，拋出例外"}, {"verify", "portal", "ok", "", "", "驗證通過"}}, wantService: "apply", wantTeam: "forms", wantMember: "forms-duty"},
		// Two independent traces reach the same failing dependency under different aliases.
		{id: "04a", symptoms: "無法送件", events: []span{entry, {"apply", "portal", "error", "wrapper", "store", "儲存服務回傳錯誤"}, {"store", "apply", "error", "exception", "", "寫入資料時拋出例外"}}, wantService: "store", wantTeam: "storage", wantMember: "storage-duty"},
		{id: "04b", symptoms: "無法查看歷史資料", events: []span{{"query", "", "error", "report", "store", "讀取失敗，儲存服務回傳錯誤"}, {"store", "query", "error", "exception", "", "讀取資料時拋出例外"}}, wantService: "store", wantTeam: "storage", wantMember: "storage-duty"},
		{id: "05", symptoms: "無法送出表單", events: []span{{"portal", "", "error", "rejection", "", "使用者未填必填欄位，拒絕送出"}}},
		{id: "06", symptoms: "申請沒有成功", events: []span{entry}, gap: "缺少下游紀錄"},
		{id: "07", symptoms: "驗證後失敗", events: []span{entry, relay, fault}, unclaimedMinutes: 5, wantService: "verify", wantTeam: "identity", wantMember: "backup"},
	}
}

func replay(c scenario) (analysis.Packet, analysis.Manifest, investigation.FaultGraph) {
	sources := []investigation.Source{{ID: "demo", SourceInput: investigation.SourceInput{Environment: "test", TraceScope: "shared"}}}
	var events []investigation.Event
	for i, s := range c.events {
		events = append(events, investigation.Event{
			Origin: investigation.Origin{SourceID: "demo", Index: "logs", DocumentID: s.service},
			At:     at.Add(time.Duration(i) * time.Second), TraceID: "trace-" + c.id, Service: s.service,
			SpanID: s.service, ParentSpanID: s.parent, Outcome: s.outcome, Message: s.message,
			Keys: map[string]string{"failureKind": s.kind, "causeSpanId": s.cause, "operation": s.service + ":POST /apply"},
		})
	}
	evidence, gaps := investigation.BuildEvidence(sources, investigation.Group{Events: events[:1]}, events[1:])
	coverage := "complete"
	if c.gap != "" {
		gaps.Append(c.gap, phrase.Phrase{})
		coverage = "partial"
	}
	r := investigation.Report{SelectedID: "selected", Entries: map[string]investigation.Result{"demo": {Events: events}},
		Evidence: evidence, Gaps: gaps.Texts, GapCodes: gaps.Codes, Coverage: []investigation.Coverage{{Coverage: coverage}}}
	p, m := analysis.BuildPacket(c.symptoms, nil, r, nil, nil, nil)
	return p, m, r.BuildFault(sources)
}

// Validate the provider's original answer before any rendering fallback hides a bad citation.
func assess(raw json.RawMessage, p analysis.Packet, m analysis.Manifest, want string) error {
	response, err := analysis.ParseResponse(raw)
	if err != nil || response.Analysis == nil {
		return fmt.Errorf("未取得合約要求的最終研判")
	}
	a, removed := analysis.Filter(analysis.Checked{Analysis: *response.Analysis}, m, func(analysis.Citation) bool { return true })
	if removed {
		return fmt.Errorf("引用不屬於本輪")
	}
	if len(a.NextSteps) == 0 {
		return fmt.Errorf("沒有建議核對事項")
	}
	if want == "" {
		if len(a.Hypotheses) != 0 {
			return fmt.Errorf("不應指認故障系統")
		}
		if len(a.Gaps) == 0 && len(a.Facts) == 0 {
			return fmt.Errorf("未交代事實或證據缺口")
		}
		if (m.Partial || slices.ContainsFunc(p.Events, func(e analysis.PacketEvent) bool { return e.Outcome == "timeout" })) && len(a.Gaps) == 0 {
			return fmt.Errorf("未揭露證據不足")
		}
		return nil
	}
	ranked := analysis.Rank(a.Analysis, m)
	if len(ranked.Hypotheses) == 0 {
		return fmt.Errorf("漏判故障系統")
	}
	h := ranked.Hypotheses[0]
	if m.Services[h.SuspectedSystem] != want || h.Confidence == "證據不足" {
		return fmt.Errorf("首選系統不符")
	}
	for _, e := range p.Events {
		if e.ServiceAlias == h.SuspectedSystem && e.Outcome == "error" && slices.Contains(h.Support, e.ID) && !slices.Contains(h.Against, e.ID) {
			return nil
		}
	}
	return fmt.Errorf("未引用首選系統本身的失敗事件")
}

// Check the directory and scheduled duty independently of the model. The
// PostgreSQL service tests cover actual dispatch, eligibility and receipts.
func route(t *testing.T, g investigation.FaultGraph, elapsed int) (string, string, string) {
	t.Helper()
	if len(g.Candidates) == 0 || g.Candidates[0].Role == "segment" || len(g.Candidates) > 1 && g.Candidates[0].Confidence == g.Candidates[1].Confidence {
		return "", "", ""
	}
	period := routing.Interval{Start: at, End: at.Add(time.Hour)}
	d := routing.Directory{Schedules: map[string][]int{"P1": {0, 5}}}
	for _, pair := range []struct{ service, team, member string }{{"verify", "identity", "first"}, {"apply", "forms", "forms-duty"}, {"store", "storage", "storage-duty"}} {
		d.Rules = append(d.Rules, routing.Rule{Interval: period, Environment: "test", Kind: "service", Key: pair.service, Team: pair.team})
		d.Shifts = append(d.Shifts, routing.Shift{Interval: period, Team: pair.team, Member: pair.member, Zone: "UTC"})
	}
	d.Shifts = append(d.Shifts, routing.Shift{Interval: period, Team: "identity", Member: "backup", Level: 1, Zone: "UTC"})
	if !d.Valid() {
		t.Fatal("invalid test directory")
	}
	for _, node := range g.Nodes {
		if g.Candidates[0].Target != node.ID {
			continue
		}
		r, ok := d.Match(node.Environment, node.Operation, node.Service, "", at)
		if !ok {
			return node.Service, "", ""
		}
		level := 0
		for i, minute := range d.Minutes("P1") {
			if minute <= elapsed {
				level = i
			}
		}
		shift, _ := d.Duty(r.Team, level, at.Add(time.Duration(elapsed)*time.Minute))
		return node.Service, r.Team, shift.Member
	}
	t.Fatal("candidate has no node")
	return "", "", ""
}

func load(t *testing.T, path string) map[string]json.RawMessage {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var rows map[string]json.RawMessage
	if err = json.Unmarshal(b, &rows); err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestEvaluation(t *testing.T) {
	cases := corpus()
	rows := load(t, *predictions)
	if len(rows) != len(cases) {
		t.Errorf("answers=%d, expected %d", len(rows), len(cases))
	}
	var model, duty int
	for _, c := range cases {
		p, m, g := replay(c)
		if *packets {
			b, err := json.Marshal(map[string]any{"id": c.id, "instructions": analysis.Instructions, "packet": p})
			if err != nil {
				t.Fatal(err)
			}
			fmt.Println(string(b))
		}
		if err := assess(rows[c.id], p, m, c.wantService); err != nil {
			t.Errorf("%s model: %v", c.id, err)
		} else {
			model++
		}
		service, team, member := route(t, g, c.unclaimedMinutes)
		if service != c.wantService || team != c.wantTeam || member != c.wantMember {
			t.Errorf("%s routing: got %q/%q/%q, want %q/%q/%q", c.id, service, team, member, c.wantService, c.wantTeam, c.wantMember)
		} else {
			duty++
		}
	}
	t.Logf("synthetic model decisions %d/%d, graph and directory %d/%d", model, len(cases), duty, len(cases))
}

func TestWrongPredictionsFail(t *testing.T) {
	rows := load(t, "../../fixtures/evaluation/responses.json")
	for _, bad := range []struct{ name, service, proof string }{
		{"blame relay", "SVC-B", "E2"},
		{"nonexistent citation", "SVC-C", "E99"},
		{"claim using upstream report", "SVC-C", "E1"},
		{"unmasked service", "verify", "E3"},
	} {
		c := corpus()[0]
		p, m, _ := replay(c)
		var a analysis.Analysis
		if err := json.Unmarshal(rows[c.id], &a); err != nil {
			t.Fatal(err)
		}
		a.Hypotheses[0].SuspectedSystem = bad.service
		a.Hypotheses[0].Support = []string{bad.proof}
		b, err := json.Marshal(a)
		if err != nil {
			t.Fatal(err)
		}
		if assess(b, p, m, c.wantService) == nil {
			t.Errorf("accepted %s", bad.name)
		}
	}
	timeout := corpus()[1]
	p, m, _ := replay(timeout)
	if assess(rows["04b"], p, m, timeout.wantService) == nil {
		t.Error("accepted a culprit based on a timeout")
	}
}
