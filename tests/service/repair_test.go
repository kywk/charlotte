//go:build integration

package service

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"charlotte/internal/analysis"
)

func repairLab(t *testing.T) (*analysisLab, analysisCase, *agentDouble) {
	t.Helper()
	portal, _ := failedSubmit()
	portal.docs = append(portal.docs, map[string]string{"timestamp": at(time.Minute), "traceId": traceB, "eventId": "retest", "service": "portal", "outcome": "ok", "message": "已入件"})
	agent := &agentDouble{mode: analysis.ModeLLM}
	lab := newAnalysisLab(t, "all", []*logDouble{portal}, agent)
	agent.answer(func(n int, p analysis.Packet) turn {
		if n == 1 {
			return turn{reply: verdict(p)}
		}
		ok, _ := alias(p, "ok")
		return turn{reply: analysis.Analysis{Summary: "本次操作已入件。", Facts: []analysis.Fact{{Statement: "重測成功。", EvidenceIDs: []string{ok}}}, Hypotheses: []analysis.Hypothesis{}, Gaps: []string{"仍須確認實際結果。"}, NextSteps: []string{"請核對受理結果。"}, SuggestedReply: "請協助確認操作結果。"}}
	})
	lab.use(agent)
	c := lab.openFailed()
	lab.idle()
	dev := lab.dev
	tag := func() string { return dev.readCase(c.path).tag() }
	dev.caseJSON(dev.caseRequest(c.path+"/actions", "start", tag(), map[string]string{"action": "start"}), nil, 200)
	return lab, c, agent
}

func TestRepairWorkbench(t *testing.T) {
	if os.Getenv("CHARLOTTE_BROWSER") != "1" {
		t.Skip("requires CHARLOTTE_BROWSER=1")
	}
	lab, _, _ := repairLab(t)
	workbench(t, "http://"+address(t), lab.base, lab.password, "repair.spec.ts")
}

func TestRepairCheck(t *testing.T) {
	lab, c, agent := repairLab(t)
	dev := lab.dev
	tag := func() string { return dev.readCase(c.path).tag() }
	post := func(user client, key, version string, body any, want int) chainRef {
		var ref chainRef
		user.caseJSON(user.caseRequest(c.path+"/repair-checks", key, version, body), &ref, want)
		return ref
	}
	input := map[string]string{"traceId": traceA, "occurredAt": at(time.Minute)}
	post(lab.alice, "disallowed", tag(), input, 403)
	post(dev, "reuse", tag(), input, 422)
	input["traceId"] = traceB
	post(dev, "stale", `"0"`, input, 412)
	_, err := lab.db.Exec(t.Context(), "INSERT INTO member_roles VALUES ($1,'eve','engineer')", t.Name())
	must(t, err)
	post(lab.browser("eve"), "other-team", tag(), input, 404)
	before := tag()
	next := post(dev, "new", before, input, 202)
	if next.ID == "" || next.ID == c.runID || post(dev, "new", before, input, 202).ID != next.ID {
		t.Fatal("expected one new revision")
	}
	lab.idle()
	if sent := agent.received(); len(sent) != 2 || !strings.Contains(sent[1].Packet.Symptoms, "修復後重測") {
		t.Fatal("missing dedicated recheck prompt")
	}
	check := analysisCase{c.path, next.ID}
	read := func() map[string]any {
		var r struct{ Repair map[string]any }
		must(t, json.Unmarshal([]byte(lab.read(dev, check).raw), &r))
		return r.Repair
	}
	lab.read(dev, check).state(t, "completed")
	r := read()
	if r["status"] != "observed_ok" || r["predictedSystem"] != "portal" || r["baselineRunId"] != c.runID {
		t.Fatalf("repair: %+v", r)
	}
	feedback := map[string]any{"baselineRunId": c.runID, "baselineRound": 99, "system": "portal", "cause": "驗證規則缺漏", "verdict": "different"}
	dev.caseJSON(dev.caseRequest(c.path+"/analysis-feedback", "stale-round", tag(), feedback), nil, 409)
	feedback["baselineRound"] = r["baselineRound"]
	for _, tc := range []struct {
		user client
		want int
	}{{lab.alice, 403}, {dev, 200}} {
		tc.user.caseJSON(tc.user.caseRequest(c.path+"/analysis-feedback", "review", tag(), feedback), nil, tc.want)
	}
	r = read()
	if r["systemMatch"] != true || r["feedback"].(map[string]any)["verdict"] != "different" {
		t.Fatal(r)
	}
	excludes(t, "support", lab.read(lab.alice, check).raw, "驗證規則缺漏", "predictedSystem", traceB)
	if dev.readCase(c.path).Record.Status != "working" {
		t.Fatal("recheck changed workflow")
	}
	feedback["baselineRunId"] = next.ID
	dev.caseJSON(dev.caseRequest(c.path+"/analysis-feedback", "wrong-run", tag(), feedback), nil, 409)
	input["traceId"] = "1234567890abcdef1234567890abcdef"
	empty := post(dev, "no-hits", tag(), input, 202)
	lab.idle()
	check.runID = empty.ID
	if view := read(); view["status"] != "inconclusive" || view["baselineRunId"] != c.runID {
		t.Fatalf("empty trace %+v", view)
	}
	var detail json.RawMessage
	dev.caseJSON(dev.caseRequest(c.path, "", "", nil), &detail, 200)
	excludes(t, "intake", string(detail), traceB, input["traceId"], "驗證規則缺漏")
	if !strings.Contains(string(detail), traceA) {
		t.Fatal("original trace missing")
	}

}
