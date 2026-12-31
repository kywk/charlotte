package cases

import (
	"encoding/json"
	"os"
	"slices"
	"strings"

	"charlotte/internal/investigation"
	"charlotte/internal/phrase"
)

func (q *request) fault(f file) (investigation.FaultGraph, investigation.Report, investigation.Scope, error) {
	var scope investigation.Scope
	var report investigation.Report
	g := investigation.EmptyFault()
	g.RunID = f.RunID
	g.Miss(phrase.Of(phrase.New(phrase.GapNoCalls)))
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

type supportFaultGraph struct {
	investigation.FaultGraph
	SupportPath []string `json:"supportPath,omitempty"`
}

func supportGraph(g investigation.FaultGraph, tenant string) supportFaultGraph {
	var aliases map[string]map[string]string
	if json.Unmarshal([]byte(os.Getenv("CHARLOTTE_FAULT_LABELS")), &aliases) != nil {
		aliases = nil
	}
	out := supportFaultGraph{FaultGraph: investigation.EmptyFault()}
	out.RunID = g.RunID
	out.Revision = g.Revision
	visible := map[string]bool{}
	for _, n := range g.Nodes {
		label := strings.TrimSpace(aliases[tenant][n.Service])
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
		out.Miss(phrase.Of(phrase.New(phrase.GapSupport)))
	}
	out.SupportPath = supportPath(g, out.Nodes)
	return out
}

// Follow the error back to the reporter. Never bridge a hidden hop or
// infer a call from an association, a timestamp, or a model response.
func supportPath(g investigation.FaultGraph, visible []investigation.CallNode) []string {
	if len(g.Candidates) == 0 || g.Candidates[0].Role != "suspect" ||
		len(g.Candidates) > 1 && g.Candidates[0].Confidence == g.Candidates[1].Confidence {
		return nil
	}
	nodes := make(map[string]investigation.CallNode, len(visible))
	for _, n := range visible {
		nodes[n.ID] = n
	}
	var path []string
	id := g.Candidates[0].Target
	for len(path) < 16 {
		n, ok := nodes[id]
		if !ok || n.Outcome != "error" || slices.Contains(path, n.Service) {
			return nil
		}
		path = append(path, n.Service)
		if n.Role == "report" && len(path) > 1 {
			slices.Reverse(path)
			return path
		}
		if len(path) == 1 && n.Role != "suspect" || len(path) > 1 && n.Role != "relay" {
			return nil
		}
		var caller, recipient string
		for _, e := range g.Edges {
			switch {
			case e.Kind == "call" && e.To == id:
				if caller != "" && caller != e.From {
					return nil
				}
				caller = e.From
			case e.Kind == "propagation" && e.From == id:
				if recipient != "" && recipient != e.To {
					return nil
				}
				recipient = e.To
			}
		}
		if caller == "" || caller != recipient {
			return nil
		}
		id = caller
	}
	return nil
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
		return result{200, supportGraph(g, q.actor.TenantID), 0}, nil
	} else if g.Revision > 0 {
		q.lookup = r.Lookup(scope, q.actor.TenantID, f.ID, f.RunID, q.actor.UserID, q.actor.UserID)
		q.project = g.Versions
	}
	return result{200, &g, 0}, nil
}
