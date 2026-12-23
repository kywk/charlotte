package cases

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"charlotte/internal/analysis"
	"charlotte/internal/identity"
	"charlotte/internal/investigation"
	"charlotte/internal/sla"

	"github.com/jackc/pgx/v5"
)

type policyView struct {
	Version  int64  `json:"version"`
	Settings policy `json:"settings"`
}

type policy struct {
	investigation.Limits
	Calendar    sla.Calendar       `json:"calendar"`
	Transitions []transitionRule   `json:"transitions"`
	Provider    *analysis.Provider `json:"provider,omitempty"`
}

type transitionRule struct {
	From           string   `json:"from"`
	To             string   `json:"to"`
	Roles          []string `json:"roles"`
	ReasonRequired bool     `json:"reasonRequired,omitempty"`
}

// allow applies additional restrictions after the workflow checks.
func (p policy) allow(a identity.Actor, from, to, reason string) error {
	if from == to {
		return nil
	}
	for _, rule := range p.Transitions {
		if rule.From != from || rule.To != to {
			continue
		}
		if !slices.ContainsFunc(rule.Roles, func(role string) bool { return slices.Contains(a.Roles, role) }) {
			return fail(403, "forbidden")
		}
		if rule.ReasonRequired && strings.TrimSpace(reason) == "" {
			return fail(400, "reason_required")
		}
	}
	return nil
}

func (s *server) registerSettings() {
	s.handle("GET /api/v1/settings", getSettings)
	s.handle("PATCH /api/v1/settings", patchSettings)
}

func defaultPolicy() policy {
	return policy{Limits: investigation.Defaults(), Calendar: sla.Default(), Transitions: []transitionRule{}}
}

const selectPolicy = "SELECT version,settings FROM case_policies WHERE tenant_id=$1"

func (q *request) policy() (policyView, error) {
	v := policyView{Settings: defaultPolicy()}
	err := q.tx.QueryRow(q.ctx, selectPolicy, q.actor.TenantID).Scan(&v.Version, &v.Settings)
	if errors.Is(err, pgx.ErrNoRows) {
		return policyView{Settings: defaultPolicy()}, nil
	}
	return v, err
}

func getSettings(q *request) (result, error) {
	v, err := q.policy()
	if err != nil {
		return result{}, err
	}
	return q.settings(v), nil
}

// A support lead may tune the desk but never sees where cases are sent.
func (q *request) settings(v policyView) result {
	if !slices.Contains(q.actor.Permissions, "members:manage") {
		v.Settings.Provider = nil
	}
	return result{status: 200, data: v, version: v.Version}
}

func patchSettings(q *request) (result, error) {
	var fields map[string]json.RawMessage
	if err := q.decode(&fields); err != nil {
		return result{}, err
	}
	if len(fields) == 0 {
		return result{}, fail(400, "invalid_settings")
	}
	// Materialize version zero so concurrent first writes lock the same row.
	tenant := q.actor.TenantID
	_, err := q.tx.Exec(q.ctx, `INSERT INTO case_policies(tenant_id,version,settings)
	VALUES($1,0,$2) ON CONFLICT (tenant_id) DO NOTHING`, tenant, defaultPolicy())
	if err != nil {
		return result{}, err
	}
	v := policyView{Settings: defaultPolicy()}
	if err := q.tx.QueryRow(q.ctx, selectPolicy+" FOR UPDATE", tenant).Scan(&v.Version, &v.Settings); err != nil {
		return result{}, err
	}
	if err := q.match(v.Version); err != nil {
		return result{}, err
	}
	for name, raw := range fields {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		switch name {
		case "windowsMinutes", "maxCalls", "maxRounds", "totalSeconds":
			if string(raw) == "null" {
				return result{}, fail(400, "invalid_limits")
			}
			patch, _ := json.Marshal(map[string]json.RawMessage{name: raw})
			if json.Unmarshal(patch, &v.Settings.Limits) != nil {
				return result{}, fail(400, "invalid_limits")
			}
		case "calendar":
			c, err := decodeCalendar(dec)
			if err != nil {
				return result{}, err
			}
			v.Settings.Calendar = c
		case "transitions":
			var rules []transitionRule
			if dec.Decode(&rules) != nil || !validTransitions(rules) {
				return result{}, fail(400, "invalid_transitions")
			}
			v.Settings.Transitions = rules
		case "provider":
			if !slices.Contains(q.actor.Permissions, "members:manage") {
				return result{}, fail(403, "forbidden")
			}
			var p *analysis.Provider
			if dec.Decode(&p) != nil {
				return result{}, fail(400, "invalid_provider")
			}
			if p != nil {
				if _, err := analysis.Authorize(tenant, *p); err != nil {
					return result{}, fail(422, "provider_not_authorized")
				}
			}
			v.Settings.Provider = p
		default:
			return result{}, fail(400, "invalid_settings")
		}
	}
	if !v.Settings.Limits.Valid() {
		return result{}, fail(400, "invalid_limits")
	}
	err = q.tx.QueryRow(q.ctx, `UPDATE case_policies SET settings=$2,version=version+1
	WHERE tenant_id=$1 RETURNING version`, tenant, v.Settings).Scan(&v.Version)
	if err != nil {
		return result{}, err
	}
	return q.settings(v), nil
}

func validTransitions(rules []transitionRule) bool {
	statuses := []string{"new", "queued", "working", "waiting", "pending_reply", "resolved", "closed"}
	roles := []string{"support", "support_lead", "engineer", "engineering_lead", "reviewer", "admin"}
	seen := make(map[[2]string]bool)
	for _, rule := range rules {
		key := [2]string{rule.From, rule.To}
		if seen[key] || !slices.Contains(statuses, rule.From) || !slices.Contains(statuses, rule.To) || rule.Roles == nil {
			return false
		}
		seen[key] = true
		for _, role := range rule.Roles {
			if !slices.Contains(roles, role) {
				return false
			}
		}
	}
	return rules != nil
}

func decodeCalendar(dec *json.Decoder) (sla.Calendar, error) {
	// Required false and zero values must be distinguishable from missing fields.
	var input struct {
		TimeZone    string   `json:"timeZone"`
		WeeklySlots []string `json:"weeklySlots"`
		Holidays    []string `json:"holidays"`
		Pause       *bool    `json:"pauseOnWaiting"`
		Targets     []struct {
			Priority string `json:"priority"`
			First    *int   `json:"firstMinutes"`
			Resolve  *int   `json:"resolveMinutes"`
		} `json:"targets"`
	}
	invalid := fail(400, "invalid_calendar")
	if dec.Decode(&input) != nil || input.Pause == nil || input.Holidays == nil || len(input.Targets) != 4 ||
		len(input.Holidays) > 3660 || len(input.WeeklySlots) > 168 {
		return sla.Calendar{}, invalid
	}
	c := sla.Calendar{TimeZone: input.TimeZone, WeeklySlots: input.WeeklySlots, Holidays: input.Holidays, PauseOnWaiting: *input.Pause}
	for _, t := range input.Targets {
		if t.First == nil || t.Resolve == nil {
			return sla.Calendar{}, invalid
		}
		c.Targets = append(c.Targets, sla.Target{Priority: t.Priority, FirstMinutes: *t.First, ResolveMinutes: *t.Resolve})
	}
	if c.Validate() != nil {
		return sla.Calendar{}, invalid
	}
	// Bound the walk to 52 nominal work weeks even for very sparse schedules.
	// Validate has checked each "Mon 09:00-17:00" slot, including 24:00 ends.
	minutes := func(clock string) int {
		h, _ := strconv.Atoi(clock[:2])
		m, _ := strconv.Atoi(clock[3:])
		return h*60 + m
	}
	weekly := 0
	for _, slot := range c.WeeklySlots {
		weekly += minutes(slot[10:]) - minutes(slot[4:9])
	}
	for _, t := range c.Targets {
		if max(t.FirstMinutes, t.ResolveMinutes) > 52*weekly {
			return sla.Calendar{}, invalid
		}
	}
	return c, nil
}
