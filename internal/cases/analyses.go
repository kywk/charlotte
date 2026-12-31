package cases

import (
	"errors"
	"regexp"

	"charlotte/internal/analysis"
	"charlotte/internal/investigation"
	"charlotte/internal/phrase"

	"github.com/jackc/pgx/v5"
)

// round is the newest delivery of one revision. Its result still holds aliases.
type round struct {
	number   int
	state    analysis.State
	manifest analysis.Manifest
	result   *analysis.Checked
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
			phrase.Put(data, "nextStep", phrase.New(phrase.AnalysisWaiting))
			return
		}
		phrase.Put(data, "nextStep", phrase.New(phrase.AnalysisUnknown))
	case analysis.Failed:
		phrase.Put(data, "nextStep", phrase.New(phrase.AnalysisFailed))
	case analysis.Cancelled:
		phrase.Put(data, "nextStep", phrase.New(phrase.AnalysisCancelled))
	}
	if r.expired {
		phrase.Put(data, "nextStep", phrase.New(phrase.AnalysisExpired))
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
	a.Analysis = analysis.Reveal(analysis.Rank(a.Analysis, r.manifest), r.manifest)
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

func (r round) assessment(a analysis.Checked) map[string]any {
	steps := make([]string, 0, len(a.NextSteps))
	for _, step := range a.NextSteps {
		steps = append(steps, r.plain(step))
	}
	view := map[string]any{"preliminary": true, "aiAssisted": true, "nextSteps": steps, "suggestedReply": r.plain(a.SuggestedReply)}
	phrase.Put(view, "summary", phrase.New(phrase.AssessAI, "summary", r.plain(a.Summary)))
	// Nothing of the agent's text was left when the round was stored.
	if a.SummaryCode == phrase.WithdrawnSummary {
		phrase.Put(view, "summary", phrase.New(phrase.AssessAIWithdrawn))
		phrase.Put(view, "suggestedReply", phrase.New(a.SuggestedReplyCode))
		view["nextStepCodes"] = a.NextStepCodes
	}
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
