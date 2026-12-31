package cases

import (
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"charlotte/internal/analysis"
	"charlotte/internal/investigation"
	"charlotte/internal/phrase"

	"github.com/jackc/pgx/v5"
)

// Store the link and the engineer's decision in the versioned event. Never copy
// the model response or the trace into the case's public history.
type repairFeedback struct {
	Round    int    `json:"baselineRound"`
	Baseline string `json:"baselineRunId"`
	System   string `json:"system"`
	Cause    string `json:"cause"`
	Verdict  string `json:"verdict"`
}
type repairView struct {
	Round      int             `json:"baselineRound,omitempty"`
	CanRetest  bool            `json:"canRetest,omitempty"`
	Baseline   string          `json:"baselineRunId,omitempty"`
	Status     string          `json:"status"`
	Predicted  string          `json:"predictedSystem,omitempty"`
	Hypothesis string          `json:"hypothesis,omitempty"`
	Feedback   *repairFeedback `json:"feedback,omitempty"`
	Match      *bool           `json:"systemMatch,omitempty"`
}

func (q *request) repairFile() (file, error) {
	if !slices.Contains(q.actor.Permissions, "evidence:read") {
		return file{}, fail(403, "forbidden")
	}
	f, err := q.load(q.r.PathValue("id"), true)
	if err != nil {
		return file{}, err
	}
	if err = q.match(f.Version); err != nil {
		return file{}, err
	}
	if f.Status != "working" && f.Status != "pending_reply" {
		return file{}, fail(409, "invalid_transition")
	}
	if f.OwnerID != "" && f.OwnerID != q.actor.UserID && !slices.Contains(q.actor.Roles, "engineering_lead") {
		return file{}, fail(403, "forbidden")
	}
	if f.Status == "working" {
		if err = f.State.check(q.actor, "submit_result"); err != nil {
			return file{}, err
		}
	} else if err = f.State.check(q.actor, "note"); err != nil {
		return file{}, err
	}
	return f, nil
}

// Further checks compare to the original failure. A fresh supplement or
// reopening starts a different investigation, as opposed to a source retry.
func (q *request) baseline(f file) (string, error) {
	var id string
	err := q.tx.QueryRow(q.ctx, `SELECT coalesce(details->>'repairBaseline','') FROM case_events
 WHERE tenant_id=$1 AND case_id=$2 AND action IN ('repair_check','supplement','received','reopen')
 ORDER BY version DESC LIMIT 1`, q.actor.TenantID, f.ID).Scan(&id)
	return id, err
}

func (q *request) baselineReport(f file, id string) (investigation.Report, error) {
	var scope investigation.Scope
	var old investigation.Report
	err := q.tx.QueryRow(q.ctx, `SELECT scope,report FROM investigations WHERE tenant_id=$1 AND case_id=$2
 AND id=$3 AND progress='completed' AND purged_at IS NULL AND report IS NOT NULL`, q.actor.TenantID, f.ID, id).Scan(&scope, &old)
	if err != nil {
		return old, err
	}
	current, err := q.runScope(f)
	if err != nil {
		return old, err
	}
	if !scope.Same(current) || old.SelectedID == "" {
		return investigation.Report{}, pgx.ErrNoRows
	}
	return old, nil
}

func repairCheck(q *request) (result, error) {
	f, err := q.repairFile()
	if err != nil {
		return result{}, err
	}
	var in struct {
		TraceID string    `json:"traceId"`
		At      time.Time `json:"occurredAt"`
	}
	if err = q.decode(&in); err != nil {
		return result{}, err
	}
	if !intakeID.MatchString(in.TraceID) || in.At.IsZero() || in.At.After(q.now) {
		return result{}, fail(422, "invalid_retest")
	}
	if !slices.Contains([]string{"completed", "failed", "insufficient", "awaiting_candidate"}, f.Progress) {
		return result{}, fail(409, "invalid_transition")
	}
	id, err := q.baseline(f)
	if err != nil {
		return result{}, err
	}
	if id == "" {
		id = f.RunID
	}
	old, err := q.baselineReport(f, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return result{}, fail(409, "missing_baseline")
	}
	if err != nil {
		return result{}, err
	}
	var failed bool
	for _, e := range old.Evidence {
		if e.Kind != "event" {
			continue
		}
		if !in.At.After(e.At) {
			return result{}, fail(422, "invalid_retest")
		}
		if e.Outcome == "error" || e.Outcome == "timeout" {
			failed = true
		}
	}
	if !failed {
		return result{}, fail(409, "missing_baseline")
	}
	for _, entries := range []map[string]investigation.Result{old.Entries, old.Downstream} {
		for _, entry := range entries {
			for _, e := range entry.Events {
				if e.TraceID == in.TraceID {
					return result{}, fail(422, "invalid_retest")
				}
			}
		}
	}
	var used bool
	err = q.tx.QueryRow(q.ctx, `SELECT EXISTS(SELECT FROM investigations WHERE tenant_id=$1 AND case_id=$2 AND clues->>'traceId'=$3)`, q.actor.TenantID, f.ID, in.TraceID).Scan(&used)
	if err != nil {
		return result{}, err
	}
	if used {
		return result{}, fail(422, "invalid_retest")
	}
	original := f.Intake.Clues
	f.Intake.Clues = Clues{TraceID: in.TraceID, OccurredAt: in.At.UTC().Format(time.RFC3339Nano)}
	if err = q.newRun(&f); err != nil {
		return result{}, err
	}
	f.Intake.Clues = original
	f.repairBaseline = id
	f.reasonCode = phrase.ReasonRepairCheck
	if err = q.save(&f, f.Status, "repair_check", phrase.New(f.reasonCode).Text(), ""); err != nil {
		return result{}, err
	}
	return result{202, runRef{f.RunID, f.ID, f.Revision, f.Progress}, f.Version}, nil
}

// An observed success is scoped to the new operation. It never closes a case.
func retestStatus(old, now investigation.Report, trace string, until time.Time) string {
	if now.SelectedID == "" || trace == "" || now.SelectedID == old.SelectedID {
		return "inconclusive"
	}
	needed := map[string]bool{}
	var last time.Time
	for _, e := range old.Evidence {
		if e.Kind != "event" {
			continue
		}
		if e.At.After(last) {
			last = e.At
		}
		if e.Outcome == "error" || e.Outcome == "timeout" {
			needed[e.Service] = true
		}
	}
	// If the baseline identifies a concrete operation, an unrelated success
	// on the same service cannot stand in for it.
	operations := map[string]bool{}
	if len(old.Faults) > 0 {
		for _, n := range old.Faults[len(old.Faults)-1].Nodes {
			if n.Operation != "" && (n.Outcome == "error" || n.Outcome == "timeout") {
				operations[n.Operation] = true
			}
		}
	}
	if len(now.Faults) > 0 {
		for _, n := range now.Faults[len(now.Faults)-1].Nodes {
			if n.Outcome == "ok" {
				delete(operations, n.Operation)
			}
		}
	}
	if len(needed) == 0 || needed[""] || last.IsZero() {
		return "inconclusive"
	}
	entry := false
	for _, src := range now.Entries {
		for _, e := range src.Events {
			if e.TraceID == trace && e.At.After(last) && !e.At.After(until) {
				entry = true
			}
		}
	}
	if !entry {
		return "inconclusive"
	}
	partial := len(now.Gaps) > 0 || len(now.Coverage) == 0 || len(now.Missing()) > 0
	for _, c := range now.Coverage {
		if c.Coverage != "complete" {
			partial = true
		}
	}
	for _, e := range now.Evidence {
		if e.Kind != "event" {
			continue
		}
		if !e.At.After(last) || e.At.After(until) {
			partial = true
			continue
		}
		switch e.Outcome {
		case "error", "timeout":
			return "observed_error"
		case "ok":
			delete(needed, e.Service)
		default:
			partial = true
		}
	}
	if partial || len(needed) > 0 || len(operations) > 0 {
		return "inconclusive"
	}
	return "observed_ok"
}

// Project only the original leading hypothesis, and only if it can still be
// verified from authorized event evidence without a second external lookup.
func (q *request) prediction(id string, old investigation.Report) (string, string, int, error) {
	r, err := q.latestRound(id)
	if err != nil || !r.usable() || r.expired {
		return "", "", 0, err
	}
	data := map[string]any{}
	r.apply(data, old.Evidence, true)
	a, ok := data["analysis"].(analysis.Checked)
	if !ok || data["assessment"] == nil || len(a.Hypotheses) == 0 || a.Hypotheses[0].Confidence == "證據不足" ||
		len(a.Hypotheses) > 1 && a.Hypotheses[1].Confidence == a.Hypotheses[0].Confidence {
		return "", "", 0, nil
	}
	h := a.Hypotheses[0]
	return h.SuspectedSystem, h.Cause, r.number, nil
}

func (q *request) repairProjection(f file, now investigation.Report, engineering bool, includeAnalysis bool) (*repairView, error) {
	id, err := q.baseline(f)
	if err != nil {
		return nil, err
	}
	view := &repairView{Status: "not_started"}
	old := now
	if id != "" {
		old, err = q.baselineReport(f, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		view.Status = "inconclusive"
		switch f.Progress {
		case "searching", "verifying", "analyzing":
			view.Status = "checking"
		case "completed":
			var trace string
			err = q.tx.QueryRow(q.ctx, `SELECT coalesce(clues->>'traceId','') FROM investigations WHERE tenant_id=$1 AND case_id=$2 AND id=$3`, q.actor.TenantID, f.ID, f.RunID).Scan(&trace)
			if err != nil {
				return nil, err
			}
			view.Status = retestStatus(old, now, trace, q.now)
		}
	} else {
		if !engineering || f.Progress != "completed" || now.SelectedID == "" {
			return nil, nil
		}
		id = f.RunID
	}
	if !engineering {
		return view, nil
	}
	view.Baseline = id
	view.CanRetest = slices.ContainsFunc(old.Evidence, func(e investigation.Evidence) bool {
		return e.Kind == "event" && (e.Outcome == "error" || e.Outcome == "timeout")
	})
	if !includeAnalysis {
		return view, nil
	}
	view.Predicted, view.Hypothesis, view.Round, err = q.prediction(id, old)
	if err != nil {
		return nil, err
	}
	var feedback repairFeedback
	err = q.tx.QueryRow(q.ctx, `SELECT details->'feedback' FROM case_events WHERE tenant_id=$1 AND case_id=$2 AND action='analysis_feedback'
 AND details->'feedback'->>'baselineRunId'=$3 ORDER BY version DESC LIMIT 1`, q.actor.TenantID, f.ID, id).Scan(&feedback)
	if err == nil && view.Predicted != "" && view.Round == feedback.Round {
		view.Feedback = &feedback
		match := view.Predicted == feedback.System
		view.Match = &match
	} else if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	return view, nil
}

func analysisFeedback(q *request) (result, error) {
	f, err := q.repairFile()
	if err != nil {
		return result{}, err
	}
	var in repairFeedback
	if err = q.decode(&in); err != nil {
		return result{}, err
	}
	in.System = strings.TrimSpace(in.System)
	in.Cause = strings.TrimSpace(in.Cause)
	if in.System == "" || in.Cause == "" || utf8.RuneCountInString(in.System) > 128 || utf8.RuneCountInString(in.Cause) > 500 ||
		!slices.Contains([]string{"matched", "different", "uncertain"}, in.Verdict) {
		return result{}, fail(422, "invalid_feedback")
	}
	id, err := q.baseline(f)
	if err != nil {
		return result{}, err
	}
	if id == "" {
		id = f.RunID
	}
	if id != in.Baseline {
		return result{}, fail(409, "missing_baseline")
	}
	old, err := q.baselineReport(f, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return result{}, fail(409, "missing_baseline")
	}
	if err != nil {
		return result{}, err
	}
	predicted, _, roundNumber, err := q.prediction(id, old)
	if err != nil {
		return result{}, err
	}
	if predicted == "" || in.Round != roundNumber {
		return result{}, fail(409, "missing_prediction")
	}
	f.feedback = &in
	f.reasonCode = phrase.ReasonFeedback
	if err = q.save(&f, f.Status, "analysis_feedback", phrase.New(f.reasonCode).Text(), ""); err != nil {
		return result{}, err
	}
	return result{200, runRef{f.RunID, f.ID, f.Revision, f.Progress}, f.Version}, nil
}
