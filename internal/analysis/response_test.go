package analysis

import (
	"strings"
	"testing"
)

const (
	sampleAnalysis = `{"summary":"摘要","facts":[{"statement":"事實","evidenceIds":["E1"]}],"hypotheses":[{"cause":"原因","suspectedSystem":"SVC-A","confidence":"低","basis":"依據","support":["E1"],"against":[],"counterpoint":"說明"}],"impact":{"statement":"影響","evidenceIds":["L1"]},"gaps":[],"nextSteps":["查證"],"questions":["是否看到案號？"],"suggestedReply":"草稿"}`
	sampleFollowup = `{"lookups":[{"kind":"trace","evidenceId":"E-1.a_b","question":"查證"}]}`
)

func TestParseResponse(t *testing.T) {
	for _, raw := range []string{sampleAnalysis, "```json\n" + sampleAnalysis + "\n```", " ```\r\n" + sampleAnalysis + "\r\n```\n"} {
		got, err := ParseResponse([]byte(raw))
		if err != nil || got.Lookups != nil || got.Analysis == nil || got.Analysis.Impact.Statement != "影響" || got.Analysis.Hypotheses[0].Against == nil {
			t.Fatal("invalid analysis result")
		}
	}
	minimal := `{"summary":"摘要","facts":[],"hypotheses":[],"gaps":["待查"],"nextSteps":[],"suggestedReply":"草稿"}`
	if _, err := ParseResponse([]byte(minimal + strings.Repeat(" ", (256<<10)-len(minimal)))); err != nil {
		t.Error("empty arrays at size limit")
	}
	for _, kind := range strings.Fields("trace correlation request transaction message service symbol call") {
		got, err := ParseResponse([]byte(strings.Replace(sampleFollowup, "trace", kind, 1)))
		if err != nil || got.Analysis != nil || len(got.Lookups) != 1 || got.Lookups[0].Kind != kind {
			t.Error("invalid followup result")
		}
	}
}

func TestRejectAgentResponse(t *testing.T) {
	replace := func(old, new string) string { return strings.Replace(sampleAnalysis, old, new, 1) }
	for name, raw := range map[string]string{
		"missing":          `{}`,
		"null":             `null`,
		"empty lookups":    `{"lookups":[]}`,
		"wrong kind":       strings.Replace(sampleFollowup, "trace", "other", 1),
		"bad lookup id":    strings.Replace(sampleFollowup, "E-1.a_b", "E 1", 1),
		"missing question": strings.Replace(sampleFollowup, `,"question":"查證"`, "", 1),
		"mixed":            sampleAnalysis[:len(sampleAnalysis)-1] + "," + sampleFollowup[1:],
		"extra field":      replace("counterpoint", "unknown"),
		"misplaced field":  replace("counterpoint", "summary"),
		"case":             replace("summary", "Summary"),
		"duplicate":        replace(`"摘要"`, `"摘要","summary":"二"`),
		"missing gaps":     replace(`"gaps":[],`, ""),
		"null gaps":        replace(`"gaps":[]`, `"gaps":null`),
		"missing against":  replace(`"against":[],`, ""),
		"missing facts":    replace(`"facts":[{"statement":"事實","evidenceIds":["E1"]}],`, ""),
		"null impact":      replace(`{"statement":"影響","evidenceIds":["L1"]}`, "null"),
		"bad impact":       replace("L1", "L/1"),
		"bad fact":         replace(`["E1"]`, "[]"),
		"empty support":    replace(`"support":["E1"]`, `"support":[]`),
		"bad against":      replace(`"against":[]`, `"against":["?"]`),
		"long alias":       replace("E1", strings.Repeat("x", 129)),
		"confidence":       replace("低", "high"),
		"empty optional":   replace("說明", ""),
		"blank":            replace("查證", " "),
		"long string":      replace("摘要", strings.Repeat("字", maxResponseChars+1)),
		"long array":       replace(`"查證"`, strings.Repeat(`"查證",`, maxResponseItems)+`"查證"`),
		"oversize":         sampleAnalysis + strings.Repeat(" ", 256<<10),
		"trailing":         sampleAnalysis + "{}",
		"prefix":           "說明\n```json\n" + sampleAnalysis + "\n```",
		"suffix":           "```json\n" + sampleAnalysis + "\n```\n說明",
		"multiple":         "```json\n" + sampleAnalysis + "\n```\n```\n" + sampleFollowup + "\n```",
	} {
		t.Run(name, func(t *testing.T) {
			got, err := ParseResponse([]byte(raw))
			if err != errResponse || got.Analysis != nil || got.Lookups != nil {
				t.Error("expected invalid response")
			}
		})
	}
}
