// Package routing resolves reviewed responsibility bindings and UTC duty intervals.
package routing

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"charlotte/internal/investigation"
	"github.com/jackc/pgx/v5"
)

type Interval struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

func (i Interval) active(t time.Time) bool  { return !t.Before(i.Start) && t.Before(i.End) }
func (i Interval) overlaps(j Interval) bool { return i.Start.Before(j.End) && j.Start.Before(i.End) }

type Rule struct {
	Interval
	Environment string `json:"environment"`
	Kind        string `json:"kind"`
	Key         string `json:"key"`
	Team        string `json:"team"`
}
type Shift struct {
	Interval
	Team       string `json:"team"`
	Member     string `json:"member"`
	Level      int    `json:"level"`
	Zone       string `json:"zone"`
	Substitute bool   `json:"substitute"`
}
type Directory struct {
	Version   int64            `json:"version"`
	Rules     []Rule           `json:"rules"`
	Shifts    []Shift          `json:"shifts"`
	Schedules map[string][]int `json:"schedules"`
}

func Load(ctx context.Context, tx pgx.Tx, tenant string) (Directory, error) {
	var d Directory
	err := tx.QueryRow(ctx, `SELECT config FROM routing_versions WHERE tenant_id=$1 ORDER BY version DESC LIMIT 1`, tenant).Scan(&d)
	if errors.Is(err, pgx.ErrNoRows) {
		return Directory{Rules: []Rule{}, Shifts: []Shift{}, Schedules: map[string][]int{"P1": {0, 5, 10, 15}}}, nil
	}
	return d, err
}
func (d Directory) Valid() bool {
	if len(d.Rules) > 512 || len(d.Shifts) > 2048 || d.Schedules == nil {
		return false
	}
	for priority, times := range d.Schedules {
		if !slices.Contains([]string{"P1", "P2", "P3", "P4"}, priority) || len(times) < 1 || len(times) > 8 || times[0] != 0 {
			return false
		}
		for i, t := range times {
			if t > 1440 || i > 0 && times[i-1] >= t {
				return false
			}
		}
	}
	for i, r := range d.Rules {
		if r.Environment == "" || r.Team == "" || !r.Start.Before(r.End) || r.Start.IsZero() {
			return false
		}
		switch r.Kind {
		case "operation":
			service, _, _ := strings.Cut(r.Key, ":")
			if investigation.Operation(service, r.Key) == "" {
				return false
			}
		case "service", "system":
			if r.Key == "" {
				return false
			}
		case "fallback":
			if r.Key != "" {
				return false
			}
		default:
			return false
		}
		for _, o := range d.Rules[:i] {
			if r.Environment == o.Environment && r.Kind == o.Kind && r.Key == o.Key && r.overlaps(o.Interval) {
				return false
			}
		}
	}
	for i, s := range d.Shifts {
		loc, err := time.LoadLocation(s.Zone)
		if err != nil || s.Zone == "" || s.Zone == "Local" || s.Level < 0 || s.Level > 7 || s.Member == "" || s.Team == "" || !s.Start.Before(s.End) || s.Start.IsZero() {
			return false
		}
		for _, at := range []time.Time{s.Start, s.End} {
			_, a := at.Zone()
			_, b := at.In(loc).Zone()
			if a != b {
				return false
			}
		}
		for _, o := range d.Shifts[:i] {
			if s.Team == o.Team && s.Level == o.Level && s.Substitute == o.Substitute && s.overlaps(o.Interval) {
				return false
			}
		}
	}
	return true
}
func (d Directory) Match(env, operation, service, system string, at time.Time) (Rule, bool) {
	for _, k := range []struct{ kind, key string }{{"operation", operation}, {"service", service}, {"system", system}, {"fallback", ""}} {
		var chosen Rule
		for _, r := range d.Rules {
			if r.Environment == env && r.Kind == k.kind && r.Key == k.key && r.active(at) {
				if chosen.Team != "" {
					return Rule{}, false
				}
				chosen = r
			}
		}
		if chosen.Team != "" {
			return chosen, true
		}
	}
	return Rule{}, false
}
func (d Directory) Duty(team string, level int, at time.Time) (Shift, bool) {
	var chosen Shift
	for _, s := range d.Shifts {
		if s.Team != team || s.Level != level || !s.active(at) {
			continue
		}
		if chosen.Member != "" && chosen.Substitute == s.Substitute {
			return Shift{}, false
		}
		if chosen.Member == "" || s.Substitute {
			chosen = s
		}
	}
	return chosen, chosen.Member != ""
}
func (d Directory) Minutes(priority string) []int {
	if times := d.Schedules[priority]; len(times) > 0 {
		return times
	}
	return []int{0}
}

// Require engineering membership in both the responsible team and the case's
// reading scope. Neither a notification nor a shift grants access.
func Eligible(ctx context.Context, tx pgx.Tx, tenant, team, caseTeam, member string) (string, error) {
	var principal string
	err := tx.QueryRow(ctx, `SELECT principal_id FROM memberships m WHERE tenant_id=$1 AND id=$2 AND active
 AND EXISTS(SELECT FROM member_roles WHERE tenant_id=$1 AND member_id=$2 AND role_id IN ('engineer','engineering_lead'))
 AND EXISTS(SELECT FROM member_teams WHERE tenant_id=$1 AND member_id=$2 AND team_id=$3)
 AND EXISTS(SELECT FROM member_teams WHERE tenant_id=$1 AND member_id=$2 AND team_id=$4)
 FOR SHARE`, tenant, member, team, caseTeam).Scan(&principal)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return principal, err
}
