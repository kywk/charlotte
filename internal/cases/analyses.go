package cases

import (
	"errors"
	"regexp"

	"charlotte/internal/analysis"
	"charlotte/internal/investigation"

	"github.com/jackc/pgx/v5"
)

// round is the newest delivery of one revision. Its result still holds aliases.
type round struct {
	number   int
	state    analysis.State
	manifest analysis.Manifest
	result   *analysis.Analysis
	expired  bool
}

func (q *request) latestRound(run string) (round, error) {
	var r round
	err := q.tx.QueryRow(q.ctx, `SELECT round,state,coalesce(manifest,'{}'::jsonb),result,purged_at IS NOT NULL FROM analyses
 WHERE tenant_id=$1 AND run_id=$2 ORDER BY round DESC LIMIT 1`, q.actor.TenantID, run).Scan(&r.number, &r.state, &r.manifest, &r.result, &r.expired)
	if errors.Is(err, pgx.ErrNoRows) {
		return round{}, nil
	}
	return r, err
}

func (r round) describe(data map[string]any, progress string) {
	if r.state == "" {
		return
	}
	data["providerState"] = r.state
	switch r.state {
	case analysis.Unknown:
		// A send is durably marked unknown before the provider responds.
		if progress == "analyzing" && !r.expired {
			data["nextStep"] = "正在等待 AI 回應，尚未取得分析結果。"
			return
		}
		data["nextStep"] = "無法確認分析服務是否已受理，系統不會自動重送。可先依現有時間線處理。"
	case analysis.Failed:
		data["nextStep"] = "分析未能完成，可沿用現有時間線與缺口交接。"
	case analysis.Cancelled:
		data["nextStep"] = "分析已取消，現有時間線不受影響。如仍需分析，請補充線索重新調查。"
	}
	if r.expired {
		data["nextStep"] = "分析內容已過保存期限，現有時間線不受影響。"
	}
}

func (r round) usable() bool { return r.state == analysis.Completed && r.result != nil }

func (r round) cites(kind string) bool {
	for _, c := range r.manifest.Evidence {
		if c.Kind == kind {
			return true
		}
	}
	return false
}

// apply shows only conclusions whose evidence is still readable and unchanged.
// Once anything is withdrawn, the reader keeps the conservative assessment.
func (r round) apply(data map[string]any, evidence []investigation.Evidence, engineering bool) {
	current := make(map[string]investigation.Evidence, len(evidence))
	for _, e := range evidence {
		current[e.ID] = e
	}
	a, removed := analysis.Filter(*r.result, r.manifest, func(c analysis.Citation) bool {
		e, ok := current[c.EvidenceID]
		return ok && e.Kind == c.Kind && analysis.DigestOf(e) == c.Digest
	})
	a = analysis.Reveal(analysis.Rank(a, r.manifest), r.manifest)
	if engineering {
		data["analysis"] = a
	}
	if !removed {
		data["assessment"] = r.assessment(a)
	}
}

var citedAliases = regexp.MustCompile(`\b[EL][0-9]+\b(?:\s*(?:[、,，/及和與]|至)\s*[EL][0-9]+\b)*`)
var citedAlias = regexp.MustCompile(`[EL][0-9]+`)

// Models may repeat an alias in prose, where it means nothing to the reader.
func (r round) plain(text string) string {
	return citedAliases.ReplaceAllStringFunc(text, func(match string) string {
		for _, id := range citedAlias.FindAllString(match, -1) {
			if _, ok := r.manifest.Evidence[id]; !ok {
				return match
			}
		}
		return "調查紀錄"
	})
}

func (r round) assessment(a analysis.Analysis) map[string]any {
	steps := make([]string, 0, len(a.NextSteps))
	for _, step := range a.NextSteps {
		steps = append(steps, r.plain(step))
	}
	view := map[string]any{"preliminary": true, "aiAssisted": true, "summary": "初步研判，仍待查證。" + r.plain(a.Summary),
		"nextSteps": steps, "suggestedReply": r.plain(a.SuggestedReply)}
	if len(a.Questions) > 0 {
		questions := make([]string, 0, len(a.Questions))
		for _, question := range a.Questions {
			questions = append(questions, r.plain(question))
		}
		view["questions"] = questions
	}
	if len(a.Hypotheses) > 0 && a.Hypotheses[0].Confidence != "證據不足" {
		view["possibleSystem"] = r.plain(a.Hypotheses[0].SuspectedSystem)
	}
	return view
}
