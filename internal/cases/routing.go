package cases

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"time"

	"charlotte/internal/investigation"
	"charlotte/internal/phrase"
	"charlotte/internal/routing"
)

func (s *server) registerRouting() {
	s.handle("GET /api/v1/routing/directory", directory)
	s.handle("PUT /api/v1/routing/directory", directory)
	s.handle("PUT /api/v1/routing/rotations", directory)
	s.handle("GET /api/v1/cases/{id}/routing", routePreview)
}
func (q *request) routingLock() error {
	_, err := q.tx.Exec(q.ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,1))", q.actor.TenantID)
	return err
}
func directory(q *request) (result, error) {
	tenant := q.actor.TenantID
	if !investigation.FaultEnabled(tenant) {
		return result{}, fail(404, "not_found")
	}
	if err := q.routingLock(); err != nil {
		return result{}, err
	}
	d, err := routing.Load(q.ctx, q.tx, tenant)
	if err != nil {
		return result{}, err
	}
	if q.r.Method == "GET" {
		return result{200, d, d.Version}, nil
	}
	if err = q.match(d.Version); err != nil {
		return result{}, err
	}
	invalid := fail(422, "invalid_directory")
	if q.r.URL.Path == "/api/v1/routing/directory" {
		var input struct {
			Rules     []routing.Rule   `json:"rules"`
			Schedules map[string][]int `json:"schedules"`
		}
		if err = q.decode(&input); err != nil {
			return result{}, err
		}
		if input.Rules == nil {
			return result{}, invalid
		}
		d.Rules = input.Rules
		if input.Schedules != nil {
			d.Schedules = input.Schedules
		}
	} else {
		var input struct {
			Shifts []routing.Shift `json:"shifts"`
		}
		if err = q.decode(&input); err != nil {
			return result{}, err
		}
		if input.Shifts == nil {
			return result{}, invalid
		}
		d.Shifts = input.Shifts
	}
	if !d.Valid() {
		return result{}, invalid
	}
	for _, r := range d.Rules {
		var ok bool
		err = q.tx.QueryRow(q.ctx, `SELECT EXISTS(SELECT FROM teams WHERE tenant_id=$1 AND id=$2)
 AND ($3::text<>'system' OR EXISTS(SELECT FROM systems WHERE tenant_id=$1 AND id=$4))`, tenant, r.Team, r.Kind, r.Key).Scan(&ok)
		if err != nil {
			return result{}, err
		}
		if !ok {
			return result{}, invalid
		}
	}
	for _, shift := range d.Shifts {
		member, err := routing.Eligible(q.ctx, q.tx, tenant, shift.Team, shift.Team, shift.Member)
		if err != nil {
			return result{}, err
		}
		if member == "" {
			return result{}, invalid
		}
	}
	d.Version++
	_, err = q.tx.Exec(q.ctx, "INSERT INTO routing_versions(tenant_id,version,actor,created_at,config) VALUES($1,$2,$3,$4,$5)", tenant, d.Version, q.actor.UserID, q.now, d)
	return result{200, map[string]int64{"version": d.Version}, d.Version}, err
}

type preview struct {
	Run         string      `json:"runId"`
	Revision    int64       `json:"revision"`
	Version     int64       `json:"version"`
	CaseVersion int64       `json:"caseVersion"`
	Target      string      `json:"target"`
	Team        string      `json:"team"`
	Role        string      `json:"role"`
	RoleCode    phrase.Code `json:"roleCode"`
	Until       time.Time   `json:"validUntil"`
	Minutes     []int       `json:"minutes"`
	Manual      bool        `json:"manual"`
	Token       string      `json:"token"`
	member      string
}

func (p *preview) as(code phrase.Code) { p.RoleCode, p.Role = code, phrase.New(code).Text() }

func (q *request) preview(f file) (preview, error) {
	g, _, _, err := q.fault(f)
	p := preview{Run: f.RunID, Revision: g.Revision, CaseVersion: f.Version, Manual: true, Minutes: []int{}}
	p.as(phrase.RoleManual)
	if err != nil || f.Status == "closed" || f.Status == "resolved" || len(g.Candidates) == 0 {
		return p, err
	}
	c := g.Candidates[0]
	if c.Role == "segment" || len(g.Candidates) > 1 && c.Confidence == g.Candidates[1].Confidence {
		return p, nil
	}
	visible := supportGraph(g, q.actor.TenantID)
	for _, candidate := range visible.Candidates {
		if candidate.Target == c.Target {
			p.Target = c.Target
		}
	}
	if p.Target == "" {
		return p, nil
	}
	d, err := routing.Load(q.ctx, q.tx, q.actor.TenantID)
	if err != nil {
		return p, err
	}
	p.Version = d.Version
	for _, n := range g.Nodes {
		if n.ID != p.Target {
			continue
		}
		r, ok := d.Match(n.Environment, n.Operation, n.Service, f.SystemID, q.now)
		if !ok {
			return p, nil
		}
		shift, ok := d.Duty(r.Team, 0, q.now)
		if !ok {
			return p, nil
		}
		principal, err := routing.Eligible(q.ctx, q.tx, q.actor.TenantID, r.Team, f.TeamID, shift.Member)
		if err != nil || principal == "" {
			return p, err
		}
		p.Team = r.Team
		p.member = shift.Member
		p.Minutes = d.Minutes(f.Priority)
		p.as(phrase.RoleDuty)
		if shift.Substitute {
			p.as(phrase.RoleSubstitute)
		}
		p.Manual = false
		p.Until = shift.End
		if r.End.Before(p.Until) {
			p.Until = r.End
		}
		for _, s := range d.Shifts {
			if s.Team == p.Team && s.Start.After(q.now) && s.Start.Before(p.Until) {
				p.Until = s.Start
			}
		}
		raw, _ := json.Marshal([]any{q.actor.TenantID, f.ID, p, shift, principal})
		p.Token = fmt.Sprintf("%x", sha256.Sum256(raw))
		break
	}
	return p, nil
}
func routePreview(q *request) (result, error) {
	f, err := q.load(q.r.PathValue("id"), false)
	if err != nil {
		return result{}, err
	}
	p, err := q.preview(f)
	return result{200, p, 0}, err
}
