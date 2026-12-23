package investigation

import "context"

// Followup asks to extend one event already present in the report.
type Followup struct {
	Kind       string // trace, correlation, request, transaction, message or service
	EvidenceID string
}

// PlannedQuery is reserved by its source, version and hash before dispatch.
type PlannedQuery struct {
	Request int // index of the followup that needs it
	Source  Source
	Query   Query
	Hash    [32]byte
}

// PlanFollowup resolves followups against the sources approved for this case.
// It performs no I/O and returns the indexes that need no new query or are denied.
func (p SearchPlan) PlanFollowup(report Report, requests []Followup) (queries []PlannedQuery, rejected []int) {
	return nil, nil
}

// RunFollowup dispatches queries already reserved in report.Calls and merges the
// results into a rebuilt report. Attempts keep the order of queries.
func (p SearchPlan) RunFollowup(ctx context.Context, report Report, queries []PlannedQuery) (Report, []Attempt) {
	return report, nil
}
