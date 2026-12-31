package cases

import (
	"cmp"
	"strconv"
	"strings"

	"charlotte/internal/phrase"

	"github.com/jackc/pgx/v5"
)

type runRef struct {
	ID       string `json:"id"`
	CaseID   string `json:"caseId"`
	Revision int64  `json:"revision"`
	Progress string `json:"progress"`
}

func describeRun(data map[string]any, progress string) {
	switch progress {
	case "waiting_clues":
		phrase.Put(data, "nextStep", phrase.New(phrase.CaseWaitingClues))
	case "searching":
		phrase.Put(data, "nextStep", phrase.New(phrase.CaseSearching))
	case "awaiting_candidate":
		phrase.Put(data, "nextStep", phrase.New(phrase.CaseAwaitingCandidate))
	case "verifying":
		phrase.Put(data, "nextStep", phrase.New(phrase.CaseVerifying))
	case "analyzing":
		phrase.Put(data, "nextStep", phrase.New(phrase.CaseAnalyzing))
	case "insufficient":
		phrase.Put(data, "nextStep", phrase.New(phrase.CaseInsufficient))
	case "failed":
		phrase.Put(data, "nextStep", phrase.New(phrase.CaseFailed))
	case "completed":
		phrase.Put(data, "nextStep", phrase.New(phrase.CaseCompleted))
	}
}

func supplement(q *request) (result, error) {
	var input struct {
		Clues     Clues  `json:"clues"`
		Previous  string `json:"previousRunId"`
		Candidate string `json:"candidateId"`
		Reason    string `json:"reason"`
	}
	if err := q.decode(&input); err != nil {
		return result{}, err
	}
	f, err := q.load(q.r.PathValue("id"), true)
	if err != nil {
		return result{}, err
	}
	if err = q.match(f.Version); err != nil {
		return result{}, err
	}
	if f.Status == "resolved" || f.Status == "closed" {
		return result{}, fail(409, "invalid_transition")
	}
	if strings.TrimSpace(input.Reason) == "" || input.Clues == (Clues{}) && input.Previous == "" {
		return result{}, fail(400, "invalid_supplement")
	}
	if input.Candidate != "" {
		if input.Clues != (Clues{}) {
			return result{}, fail(422, "mixed_selection")
		}
		return q.confirm(&f, input.Previous, input.Candidate, input.Reason)
	}
	c := f.Intake.Clues
	if input.Previous != "" {
		err = q.tx.QueryRow(q.ctx, `SELECT CASE WHEN purged_at IS NULL THEN clues ELSE $4 END FROM investigations WHERE tenant_id=$1 AND case_id=$2 AND id=$3`,
			q.actor.TenantID, f.ID, input.Previous, c).Scan(&c)
		if err != nil {
			return result{}, err
		}
	}
	add := input.Clues
	if add.OccurredAt != "" {
		c.OriginalTime, c.TimeZone = add.OriginalTime, add.TimeZone
	}
	f.Intake.Clues = Clues{TraceID: cmp.Or(add.TraceID, c.TraceID), TracePrefix: cmp.Or(add.TracePrefix, c.TracePrefix),
		ErrorCode: cmp.Or(add.ErrorCode, c.ErrorCode), CallerAnswer: cmp.Or(add.CallerAnswer, c.CallerAnswer), Message: cmp.Or(add.Message, c.Message), OccurredAt: cmp.Or(add.OccurredAt, c.OccurredAt),
		OriginalTime: cmp.Or(add.OriginalTime, c.OriginalTime), TimeZone: cmp.Or(add.TimeZone, c.TimeZone),
		Screen: cmp.Or(add.Screen, c.Screen), Reference: cmp.Or(add.Reference, c.Reference), Service: cmp.Or(add.Service, c.Service)}
	if err = validateIntake(f.Intake, true); err != nil {
		return result{}, err
	}
	if err = q.newRun(&f); err != nil {
		return result{}, err
	}
	from := f.Status
	if from == "waiting" && f.Progress == "searching" {
		f.Status = "working"
	}
	if err = q.save(&f, from, "supplement", input.Reason, ""); err != nil {
		return result{}, err
	}
	return result{202, runRef{f.RunID, f.ID, f.Revision, f.Progress}, f.Version}, nil
}

func investigations(q *request) (result, error) {
	id := q.r.PathValue("id")
	if err := q.visibleCase(id); err != nil {
		return result{}, err
	}
	const query = `SELECT id,case_id,revision,progress FROM investigations WHERE tenant_id=$1 AND case_id=$2`
	if runID := q.r.PathValue("runId"); runID != "" {
		return q.projectRun(id, runID)
	}
	after, limit, err := q.page()
	if err != nil {
		return result{}, err
	}
	rev, _ := strconv.ParseInt(after, 10, 64)
	rows, err := q.tx.Query(q.ctx, query+" AND revision>$3 ORDER BY revision LIMIT $4", q.actor.TenantID, id, rev, limit+1)
	if err != nil {
		return result{}, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[runRef])
	if err != nil {
		return result{}, err
	}
	page := map[string]any{}
	if len(items) > limit {
		page["nextCursor"] = q.cursor(strconv.FormatInt(items[limit-1].Revision, 10))
		items = items[:limit]
	}
	page["items"] = items
	return result{status: 200, data: page}, nil
}
