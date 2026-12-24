package cases

import (
	"charlotte/internal/investigation"
	"encoding/json"
	"os"
	"slices"
)

func (q *request) fault(f file) (investigation.FaultGraph, investigation.Report, investigation.Scope, error) {
	var scope investigation.Scope
	var report investigation.Report
	g := investigation.EmptyFault()
	g.RunID = f.RunID
	g.Gaps = []string{"尚無可核對的呼叫紀錄"}
	if !investigation.FaultEnabled(q.actor.TenantID) {
		return g, report, scope, fail(404, "not_found")
	}
	if f.RunID == "" || f.Progress != "completed" {
		return g, report, scope, nil
	}
	policy, err := q.policy()
	if err != nil || f.expired(policy.Settings, "evidence", q.now) {
		return g, report, scope, err
	}
	err = q.tx.QueryRow(q.ctx, `SELECT coalesce(scope,'{}'),coalesce(report,'{}') FROM investigations
 WHERE tenant_id=$1 AND case_id=$2 AND id=$3 AND purged_at IS NULL`, q.actor.TenantID, f.ID, f.RunID).Scan(&scope, &report)
	if err != nil {
		return g, report, scope, err
	}
	if report.SelectedID == "" || len(report.Faults) == 0 {
		return g, report, scope, nil
	}
	current, err := q.runScope(f)
	if err != nil {
		return g, report, scope, err
	}
	if !scope.Same(current) {
		return g, report, scope, fail(404, "not_found")
	}
	g = report.Faults[len(report.Faults)-1]
	g.RunID = f.RunID
	g.Revision = int64(len(report.Faults))
	g.Coverage = report.Coverage
	return g, report, current, nil
}

func supportGraph(g investigation.FaultGraph, tenant string) investigation.FaultGraph {
	var aliases map[string]map[string]string
	if json.Unmarshal([]byte(os.Getenv("CHARLOTTE_FAULT_LABELS")), &aliases) != nil {
		aliases = nil
	}
	out := investigation.EmptyFault()
	out.RunID = g.RunID
	out.Revision = g.Revision
	visible := map[string]bool{}
	for _, n := range g.Nodes {
		label := aliases[tenant][n.Service]
		if label == "" || !slices.Contains([]string{"report", "relay", "suspect", "segment"}, n.Role) {
			continue
		}
		out.Nodes = append(out.Nodes, investigation.CallNode{ID: n.ID, Role: n.Role, Outcome: n.Outcome, Service: label})
		visible[n.ID] = true
	}
	for _, c := range g.Candidates {
		if visible[c.Target] {
			c.Support = nil
			c.Against = nil
			out.Candidates = append(out.Candidates, c)
		}
	}
	if len(g.Gaps) > 0 || len(out.Candidates) == 0 {
		out.Gaps = []string{"資料不足，請由工程人員協調查證"}
	}
	return out
}

func faultGraph(q *request) (result, error) {
	f, err := q.load(q.r.PathValue("id"), false)
	if err != nil {
		return result{}, err
	}
	g, r, scope, err := q.fault(f)
	if err != nil {
		return result{}, err
	}
	if !slices.Contains(q.actor.Permissions, "evidence:read") {
		g = supportGraph(g, q.actor.TenantID)
	} else if g.Revision > 0 {
		q.lookup = r.Lookup(scope, q.actor.TenantID, f.ID, f.RunID, q.actor.UserID, q.actor.UserID)
		q.project = g.Versions
	}
	return result{200, &g, 0}, nil
}
