//go:build integration

package service

import (
	"encoding/json"
	"net/http"
	"os/exec"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"charlotte/internal/analysis"
	"charlotte/internal/investigation"
)

func threeAgents() []*agentDouble {
	return []*agentDouble{{mode: analysis.ModeLLM}, {mode: analysis.ModeA2A}, {mode: analysis.ModeCorgi}}
}

func TestAnalysisC6(t *testing.T) {
	t.Parallel()
	const email, phone, secret, marker = "demo.user@example.test", "0912-345-678", "synthetic-value-7Qz", "對帳批次中斷"
	sensitive := "使用者 " + email + " 電話 " + phone + " token=" + secret + " 追蹤碼 " + traceA
	portal, _ := failedSubmit()
	portal.docs[0]["message"] = "申請送出失敗，" + sensitive
	ledger := &logDouble{name: "ledger", system: "ledger", entry: true, docs: []map[string]string{
		{"timestamp": at(0), "traceId": traceB, "eventId": "ledger-1", "service": "ledger", "requestId": "req-ledger",
			"errorCode": "E-17", "outcome": "error", "message": marker}}}
	agent := &agentDouble{mode: analysis.ModeLLM}
	lab := newAnalysisLab(t, "all", []*logDouble{portal, ledger}, agent)
	lab.use(agent)

	desk := lab.open(lab.alice, "portal", "送出申請失敗，"+sensitive, map[string]string{"errorCode": "E-17"})
	lab.idle()
	eve := lab.browser("eve")
	if len(agent.received()) != 1 || ledger.calls.Load() != 0 {
		t.Fatalf("%d packets, %d searches outside the desk", len(agent.received()), ledger.calls.Load())
	}
	other := lab.open(eve, "ledger", "對帳結果缺漏", map[string]string{"errorCode": "E-17"})
	lab.idle()
	sent := agent.received()
	if len(sent) != 2 || portal.calls.Load() != 1 {
		t.Fatalf("%d packets, %d portal searches", len(sent), portal.calls.Load())
	}
	for i, want := range []string{"申請送出失敗", marker} {
		if p := sent[i].Packet; len(p.Events) != 1 || !strings.Contains(p.Events[0].Summary, want) {
			t.Fatalf("packet %d: %d events, missing its own summary", i, len(p.Events))
		}
	}
	excludes(t, "desk packet", sent[0].Body, email, phone, secret, traceA, traceB, "req-alpha", "msg-alpha", marker)
	excludes(t, "other packet", sent[1].Body, email, phone, secret, traceA, traceB, "req-ledger", "申請送出失敗")
	engineer, support := lab.read(lab.dev, desk), lab.read(lab.alice, desk)
	engineer.timeline(t, 1)
	engineer.state(t, "completed")
	excludes(t, "engineer view", engineer.raw, email, phone, secret, traceA, marker)
	excludes(t, "support view", support.raw, email, phone, secret, traceA, marker)
	excludes(t, "other view", lab.read(eve, other).raw, "申請送出失敗")
	eve.request("GET", desk.path+"/investigations/"+desk.runID, 404, nil)
	lab.dev.request("GET", other.path+"/investigations/"+other.runID, 404, nil)
}

func TestAnalysisC14(t *testing.T) {
	t.Parallel()
	portal, gateway := failedSubmit()
	agents := threeAgents()
	lab := newAnalysisLab(t, "all", []*logDouble{portal, gateway}, agents...)
	var first, support analysisRun
	var packet analysis.Packet
	for i, a := range agents {
		lab.use(a)
		c := lab.openFailed()
		lab.idle()
		r, view := lab.read(lab.dev, c), lab.read(lab.alice, c)
		r.timeline(t, 3)
		r.state(t, "completed")
		sent := a.received()
		if len(sent) != 1 || credentialOf(sent[0]) != a.credential("main") || r.Analysis == nil {
			t.Fatalf("%s: %d deliveries, analysis %v", a.mode, len(sent), r.Analysis != nil)
		}
		if i == 0 {
			first, support, packet = r, view, sent[0].Packet
			if len(r.causes()) != 3 || len(packet.Events) != 3 {
				t.Fatalf("%s: causes %q, %d events", a.mode, r.causes(), len(packet.Events))
			}
			continue
		}
		if !reflect.DeepEqual(sent[0].Packet, packet) {
			t.Errorf("%s received a different packet", a.mode)
		}
		if !reflect.DeepEqual(r.Analysis, first.Analysis) || view.Assessment != support.Assessment {
			t.Errorf("%s changed the result:\n%+v\n%+v", a.mode, r.Analysis, first.Analysis)
		}
	}
	for _, failed := range agents {
		before := map[*agentDouble]int32{}
		for _, a := range agents {
			before[a] = a.requests.Load()
		}
		failed.down.Store(true)
		lab.use(failed)
		c := lab.openFailed()
		lab.idle()
		r := lab.read(lab.dev, c)
		r.timeline(t, 3)
		r.state(t, "failed")
		if r.Analysis != nil || failed.requests.Load() == before[failed] {
			t.Errorf("%s: failure was not observed", failed.mode)
		}
		for _, a := range agents {
			if a != failed && a.requests.Load() != before[a] {
				t.Errorf("%s was forwarded to %s", failed.mode, a.mode)
			}
		}
		failed.down.Store(false)
	}
}

func TestAnalysisC26(t *testing.T) {
	t.Parallel()
	const invented = "另一個系統的資料庫故障"
	portal, gateway := failedSubmit()
	agents := threeAgents()
	lab := newAnalysisLab(t, "all", []*logDouble{portal, gateway}, agents...)
	var first *analysis.Analysis
	for i, a := range agents {
		a.answer(func(_ int, p analysis.Packet) turn {
			v := verdict(p)
			unknown := v.Hypotheses[0]
			unknown.Cause, unknown.Support = invented, []string{"E99"}
			v.Hypotheses = append(v.Hypotheses, unknown)
			v.Facts = append(v.Facts, analysis.Fact{Statement: invented, EvidenceIDs: []string{p.Events[0].ID, "E99"}})
			v.Hypotheses = slices.Concat(v.Hypotheses[i+1:], v.Hypotheses[:i+1])
			return turn{reply: v}
		})
		lab.use(a)
		c := lab.openFailed()
		lab.idle()
		r := lab.read(lab.dev, c)
		r.timeline(t, 3)
		r.state(t, "completed")
		if want := []string{causeEntry, causeRetry, causeCore}; !slices.Equal(r.causes(), want) {
			t.Fatalf("%s ranked %q, want %q", a.mode, r.causes(), want)
		}
		for n, want := range []string{"高", "中", "低"} {
			if got := r.Analysis.Hypotheses[n].Confidence; got != want {
				t.Errorf("%s: %s is %s, want %s", a.mode, r.Analysis.Hypotheses[n].Cause, got, want)
			}
		}
		if len(r.Analysis.Facts) != 1 {
			t.Errorf("%s kept %d facts", a.mode, len(r.Analysis.Facts))
		}
		for role, raw := range map[string]string{"engineer": r.raw, "support": lab.read(lab.alice, c).raw} {
			excludes(t, a.mode+" "+role+" view", raw, invented)
			// Case matters: generated IDs are lowercase hex that may contain e99.
			if strings.Contains(raw, "E99") {
				t.Errorf("%s %s view contains the unknown reference", a.mode, role)
			}
		}
		if first == nil {
			first = r.Analysis
		} else if !reflect.DeepEqual(r.Analysis, first) {
			t.Errorf("%s: order of the answer changed the result", a.mode)
		}
	}
}

func TestAnalysisC13(t *testing.T) {
	t.Parallel()
	portal, gateway := failedSubmit()
	agent := &agentDouble{mode: analysis.ModeLLM}
	lab := newAnalysisLab(t, "all", []*logDouble{portal, gateway}, agent)
	lab.use(agent)
	c := lab.openFailed()
	lab.idle()

	r := lab.read(lab.dev, c)
	r.timeline(t, 3)
	r.state(t, "completed")
	events := map[string]investigation.Evidence{}
	for _, e := range r.Evidence {
		events[e.ID] = e
	}
	i := slices.Index(r.causes(), causeCore)
	if i < 0 {
		t.Fatalf("engineer sees %q", r.causes())
	}
	h := r.Analysis.Hypotheses[i]
	if len(h.Support) != 1 || events[h.Support[0]].Outcome != "timeout" || len(h.Against) != 1 || events[h.Against[0]].Outcome != "ok" ||
		h.Counterpoint == "" || h.SuspectedSystem != "gateway" {
		t.Errorf("support and contrary evidence do not resolve: %+v", h)
	}
	if h.Confidence != "低" && h.Confidence != "證據不足" {
		t.Errorf("a timeout alone supports confidence %s", h.Confidence)
	}

	view := lab.read(lab.alice, c)
	if a := view.Assessment; !a.Preliminary || a.Summary == "" || a.SuggestedReply != r.Analysis.SuggestedReply {
		t.Errorf("support assessment: %+v", a)
	}
	var fields map[string]json.RawMessage
	must(t, json.Unmarshal([]byte(view.raw), &fields))
	for _, name := range []string{"analysis", "evidence", "gaps"} {
		if fields[name] != nil {
			t.Errorf("support received %s", name)
		}
	}
	hidden := []string{"SVC-", "evidenceIds", "confidence", "hypotheses", "sourceId", traceA, "req-alpha", agent.provider.Endpoint, agent.credential("main")}
	for id := range events {
		hidden = append(hidden, id)
	}
	excludes(t, "support view", view.raw, hidden...)
	// The draft stays a draft: nothing was recorded as a reply to the caller.
	var replies int
	must(t, lab.db.QueryRow(t.Context(), "SELECT count(*) FROM case_replies").Scan(&replies))
	if replies != 0 {
		t.Errorf("%d replies recorded without confirmation", replies)
	}
}

func TestAnalysisC5(t *testing.T) {
	t.Parallel()
	portal, gateway := failedSubmit()
	gateway.timeout.Store(true)
	second := map[string]string{}
	for k, v := range portal.docs[0] {
		second[k] = v
	}
	second["timestamp"], second["eventId"] = at(time.Millisecond), "entry-2"
	portal.docs = append(portal.docs, second, map[string]string{"timestamp": at(0), "traceId": traceB, "eventId": "entry-3",
		"service": "portal", "requestId": "req-bravo", "messageId": "msg-bravo", "outcome": "error", "message": "查詢失敗"})
	agent := &agentDouble{mode: analysis.ModeLLM}
	lab := newAnalysisLab(t, "all", []*logDouble{portal, gateway}, agent)
	lab.use(agent)

	// An allowed lookup reaches the logs, so a refusal below is not a dead path.
	var before atomic.Int32
	agent.answer(func(n int, p analysis.Packet) turn {
		if n == 1 {
			before.Store(int32(lab.searches()))
			return turn{reply: ask("request", "E1")}
		}
		return turn{reply: verdict(p)}
	})
	first := lab.openFailed()
	lab.idle()
	if lab.searches() != int(before.Load())+1 {
		t.Fatalf("control lookup: %d searches, want %d", lab.searches(), before.Load()+1)
	}
	r := lab.read(lab.dev, first)
	r.timeline(t, 2)
	foreign := ""
	for _, e := range r.Evidence {
		if e.Kind == "event" {
			foreign = e.ID
		}
	}

	seen := len(agent.received())
	agent.answer(func(n int, p analysis.Packet) turn {
		if n == seen+1 {
			if len(p.Events) != 1 || !slices.Contains(p.AllowedLookups, "request") {
				t.Errorf("unexpected second case: %d events, lookups %q", len(p.Events), p.AllowedLookups)
			}
			before.Store(int32(lab.searches()))
			return turn{reply: ask("request", foreign, "E2")}
		}
		return turn{reply: verdict(p)}
	})
	c := lab.open(lab.alice, "portal", "查詢時失敗", map[string]string{"traceId": traceB})
	lab.idle()
	if len(agent.received()) <= seen || lab.searches() != int(before.Load()) {
		t.Fatalf("a lookup across cases reached the logs: %d searches, want %d", lab.searches(), before.Load())
	}
	lab.read(lab.dev, c).timeline(t, 1)

	agent.server.Close()
	c = lab.openFailed()
	lab.idle()
	r = lab.read(lab.dev, c)
	r.timeline(t, 2)
	r.state(t, "failed")
	if r.Analysis != nil || lab.read(lab.alice, c).Assessment.Summary == "" {
		t.Error("an unavailable model must leave a conservative assessment")
	}
}

func TestAnalysisC7(t *testing.T) {
	t.Parallel()
	portal, gateway := failedSubmit()
	// The direct agent offers no lookup, so its short deadline settles the round.
	corgi, llm, direct := &agentDouble{mode: analysis.ModeCorgi, recovery: true}, &agentDouble{mode: analysis.ModeLLM},
		&agentDouble{mode: analysis.ModeA2A, timeoutMs: 2000}
	agents := []*agentDouble{corgi, llm, direct}
	lab := newAnalysisLab(t, "api", []*logDouble{portal, gateway}, agents...)
	_, worker := lab.start("worker", "first")
	var cases []analysisCase
	for _, a := range agents {
		// Every destination takes the message, and no answer survives the restart.
		a.answer(func(_ int, p analysis.Packet) turn { return turn{reply: verdict(p), hold: t.Context().Done()} })
		lab.use(a)
		c := lab.openFailed()
		lab.delivered(a, 1)
		r := lab.read(lab.dev, c)
		r.state(t, "unknown", "running")
		if len(r.Evidence) == 0 || r.Analysis != nil {
			t.Fatalf("%s: timeline is not readable during analysis", a.mode)
		}
		cases = append(cases, c)
	}
	lab.kill(worker)
	lab.start("worker", "second")
	lab.idle()
	for i, a := range agents {
		r := lab.read(lab.dev, cases[i])
		r.timeline(t, 3)
		sent := a.received()
		if len(sent) != 1 {
			t.Fatalf("%s received %d deliveries", a.mode, len(sent))
		}
		if a != corgi {
			r.state(t, "unknown")
			if r.Analysis != nil || r.NextStep == "" {
				t.Errorf("%s: unconfirmed delivery produced a result", a.mode)
			}
			continue
		}
		r.state(t, "completed")
		if ids := a.recovered(); len(r.causes()) != 3 || len(ids) == 0 || slices.ContainsFunc(ids, func(id string) bool { return id != sent[0].MessageID }) {
			t.Errorf("recovery did not use the original message: %d lookups, causes %q", len(ids), r.causes())
		}
	}
}

// lateReply holds an answer until its revision is no longer eligible.
func lateReply(t *testing.T, late func(analysis.Packet) any, invalidate func(*analysisLab, analysisCase)) (*analysisLab, analysisCase, int) {
	t.Helper()
	portal, gateway := failedSubmit()
	gateway.timeout.Store(true)
	portal.docs = append(portal.docs, map[string]string{"timestamp": at(0), "traceId": traceB, "eventId": "entry-2",
		"service": "portal", "requestId": "req-bravo", "messageId": "msg-bravo", "outcome": "error", "message": "另一筆申請失敗"})
	agent := &agentDouble{mode: analysis.ModeLLM}
	lab := newAnalysisLab(t, "all", []*logDouble{portal, gateway}, agent)
	release := make(chan struct{})
	agent.answer(func(n int, p analysis.Packet) turn {
		if n == 1 {
			return turn{reply: late(p), hold: release}
		}
		return turn{reply: verdict(p)}
	})
	lab.use(agent)
	old := lab.openFailed()
	lab.delivered(agent, 1)
	invalidate(lab, old)
	searches := lab.searches()
	close(release)
	lab.idle()
	r := lab.read(lab.dev, old)
	r.timeline(t, 1)
	r.state(t, "completed", "cancelled")
	if r.Analysis != nil {
		t.Error("a late reply was applied to the old revision")
	}
	if lab.searches() != searches {
		t.Errorf("a late reply caused %d log searches", lab.searches()-searches)
	}
	return lab, old, len(agent.received())
}

const lateText = "遲到的研判內容"

func lateVerdict(p analysis.Packet) any {
	v := verdict(p)
	v.Summary, v.SuggestedReply, v.Hypotheses[0].Cause = lateText, lateText, lateText
	return v
}

// replaceCandidate corrects the operation and waits for the new revision to settle.
func replaceCandidate(t *testing.T, next *analysisRun, target *analysisCase) func(*analysisLab, analysisCase) {
	return func(lab *analysisLab, old analysisCase) {
		t.Helper()
		*target = lab.revise(old, map[string]string{"traceId": traceB})
		eventually(t, func() bool {
			*next = lab.read(lab.dev, *target)
			return next.Run.Progress == "completed" && next.ProviderState == "completed"
		})
	}
}

func TestAnalysisC8Candidate(t *testing.T) {
	t.Parallel()
	var current analysisRun
	var target analysisCase
	lab, old, sent := lateReply(t, lateVerdict, replaceCandidate(t, &current, &target))
	after := lab.read(lab.dev, target)
	if sent != 2 || after.raw != current.raw || len(after.causes()) == 0 || after.SelectedID == lab.read(lab.dev, old).SelectedID {
		t.Errorf("the late reply changed the current revision: %d deliveries", sent)
	}
	for _, c := range []analysisCase{old, target} {
		excludes(t, "engineer view", lab.read(lab.dev, c).raw, lateText)
		excludes(t, "support view", lab.read(lab.alice, c).raw, lateText)
	}
}

func TestAnalysisC8Revoked(t *testing.T) {
	t.Parallel()
	lab, old, sent := lateReply(t, lateVerdict, func(lab *analysisLab, _ analysisCase) {
		req := lab.admin.caseRequest("/members/alice", "revoke", `"1"`, map[string]bool{"active": false})
		req.Method = http.MethodPatch
		lab.admin.caseJSON(req, nil, 200)
	})
	if sent != 1 {
		t.Errorf("%d deliveries after revocation", sent)
	}
	excludes(t, "engineer view", lab.read(lab.dev, old).raw, lateText)
	excludes(t, "support view", lab.read(lab.browser("bob"), old).raw, lateText)
}

func TestAnalysisC39LateLookup(t *testing.T) {
	t.Parallel()
	var current analysisRun
	var target analysisCase
	lab, _, _ := lateReply(t, func(p analysis.Packet) any {
		// The gateway timed out, so this lookup would run in a current revision.
		if !slices.Contains(p.AllowedLookups, "request") {
			t.Errorf("allowed lookups: %q", p.AllowedLookups)
		}
		return ask("request", p.Events[0].ID)
	}, replaceCandidate(t, &current, &target))
	if after := lab.read(lab.dev, target); after.raw != current.raw {
		t.Error("the late lookup changed the current revision")
	}
}

func TestAnalysisC39Budget(t *testing.T) {
	t.Parallel()
	portal, gateway := failedSubmit()
	gateway.timeout.Store(true)
	first, second := &agentDouble{mode: analysis.ModeA2A}, &agentDouble{mode: analysis.ModeLLM}
	lab := newAnalysisLab(t, "all", []*logDouble{portal, gateway}, first, second)
	var before atomic.Int32
	lookup := func(kind string, asks int) planner {
		return func(n int, p analysis.Packet) turn {
			if n > asks {
				return turn{reply: verdict(p)}
			}
			before.Store(int32(lab.searches()))
			return turn{reply: ask(kind, p.Events[0].ID)}
		}
	}
	unchanged := func(name string, c analysisCase) {
		t.Helper()
		if n := lab.searches(); n != int(before.Load()) {
			t.Fatalf("%s: %d searches, want %d", name, n, before.Load())
		}
		lab.read(lab.dev, c).timeline(t, 1)
	}

	first.answer(lookup("request", 2))
	lab.use(first)
	original := lab.openFailed()
	lab.idle()
	// Entry, gateway and the first lookup. The repeated one adds nothing.
	if len(first.received()) < 2 || before.Load() != 3 {
		t.Fatalf("control lookup: %d rounds, %d searches", len(first.received()), before.Load())
	}
	unchanged("same lookup in a later round", original)

	second.answer(lookup("request", 1))
	lab.use(second)
	repeated := lab.revise(original, nil)
	lab.idle()
	if len(second.received()) == 0 || before.Load() != 5 {
		t.Fatalf("second provider: %d rounds, %d searches", len(second.received()), before.Load())
	}
	unchanged("same lookup through another provider", repeated)

	// The next revision spends the rest of the case budget on its own searches.
	lab.settings(map[string]any{"maxCalls": lab.searches() + 2})
	asked := len(second.received())
	second.answer(lookup("message", asked+1))
	over := lab.revise(repeated, nil)
	lab.idle()
	if len(second.received()) == asked || before.Load() != 7 {
		t.Fatalf("over budget: %d rounds, %d searches", len(second.received())-asked, before.Load())
	}
	unchanged("lookup over budget", over)
	for _, c := range []analysisCase{original, repeated} {
		lab.read(lab.dev, c).timeline(t, 1)
	}
}

func TestAnalysisC27(t *testing.T) {
	t.Parallel()
	const total = 3
	portal, gateway := failedSubmit()
	agent := &agentDouble{mode: analysis.ModeCorgi, recovery: true}
	lab := newAnalysisLab(t, "api", []*logDouble{portal, gateway}, agent)
	release := make(chan struct{})
	agent.answer(func(_ int, p analysis.Packet) turn { return turn{reply: verdict(p), hold: release} })
	lab.use(agent)
	workers := map[string]*exec.Cmd{}
	for _, name := range []string{"one", "two"} {
		_, workers[agent.credential(name)] = lab.start("worker", name)
	}
	var cases []analysisCase
	for range total {
		cases = append(cases, lab.openFailed())
	}
	lab.delivered(agent, total)
	victim := credentialOf(agent.received()[0])
	if workers[victim] == nil {
		t.Fatal("delivery without a known worker credential")
	}
	var lost []string
	for _, d := range agent.received() {
		if credentialOf(d) == victim {
			lost = append(lost, d.MessageID)
		}
	}
	lab.kill(workers[victim], lost...)
	for _, c := range cases {
		if r := lab.read(lab.dev, c); len(r.Evidence) == 0 {
			t.Fatal("an accepted case is not readable after a worker died")
		}
	}
	eventually(t, func() bool { return len(agent.recovered()) >= len(lost) })
	close(release)
	lab.idle()
	ids := map[string]bool{}
	for _, d := range agent.received() {
		ids[d.MessageID] = true
	}
	if len(agent.received()) != total || len(ids) != total {
		t.Errorf("%d deliveries of %d messages, want %d", len(agent.received()), len(ids), total)
	}
	for _, id := range agent.recovered() {
		if !slices.Contains(lost, id) {
			t.Error("a delivery with a live worker was taken over")
		}
	}
	for _, c := range cases {
		r := lab.read(lab.dev, c)
		r.timeline(t, 3)
		r.state(t, "completed")
		if len(r.causes()) != 3 {
			t.Errorf("recovered analysis: %q", r.causes())
		}
	}
	var rounds int
	must(t, lab.db.QueryRow(t.Context(), "SELECT count(*) FROM analyses").Scan(&rounds))
	if rounds != total {
		t.Errorf("%d analysis rounds, want %d", rounds, total)
	}
}

func TestDirectResultLookup(t *testing.T) {
	portal, gateway := failedSubmit()
	a := &agentDouble{mode: analysis.ModeA2A, omitInitialArtifacts: true}
	lab := newAnalysisLab(t, "all", []*logDouble{portal, gateway}, a)
	lab.use(a)
	c := lab.openFailed()
	lab.idle()
	r := lab.read(lab.dev, c)
	if len(a.received()) != 1 || a.gets.Load() != 1 || r.Analysis == nil {
		t.Fatalf("sends %d, gets %d, analysis %v", len(a.received()), a.gets.Load(), r.Analysis != nil)
	}
	r.state(t, "completed")
}

func TestDirectResultRevoked(t *testing.T) {
	portal, gateway := failedSubmit()
	a := &agentDouble{mode: analysis.ModeA2A, omitInitialArtifacts: true}
	lab := newAnalysisLab(t, "all", []*logDouble{portal, gateway}, a)
	release := make(chan struct{})
	a.answer(func(_ int, p analysis.Packet) turn { return turn{reply: verdict(p), hold: release} })
	lab.use(a)
	c := lab.openFailed()
	func() {
		defer close(release)
		lab.delivered(a, 1)
		lab.settings(map[string]any{"provider": nil})
	}()
	lab.idle()
	r := lab.read(lab.dev, c)
	if len(a.received()) != 1 || a.gets.Load() != 0 || r.Analysis != nil {
		t.Fatalf("sends %d, gets %d, analysis %v", len(a.received()), a.gets.Load(), r.Analysis != nil)
	}
}
