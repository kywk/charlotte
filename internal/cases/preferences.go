package cases

import (
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

const (
	preferencesPath  = "/api/v1/me/preferences"
	preferencesWrite = "PUT " + preferencesPath
	maxViews         = 20
	maxViewName      = 50
)

// Columns of the case list, in table order. A case cannot be told apart without
// the required ones, so they cannot be hidden.
var (
	listColumns     = []string{"number", "summary", "priority", "owner", "status", "progress", "due"}
	requiredColumns = listColumns[:2]
)

type savedView struct {
	Name    string            `json:"name"`
	Default bool              `json:"default"`
	Filters map[string]string `json:"filters"`
}

type preferenceSettings struct {
	Theme   string      `json:"theme"`
	Columns []string    `json:"columns"`
	Views   []savedView `json:"views"`
}

type preferences struct {
	Version int64 `json:"version"`
	preferenceSettings
}

// A receipt keeps only this marker: view names are the person's own words.
func (preferences) reference() any { return map[string]bool{"preferences": true} }

func (s *server) registerPreferences() {
	s.handle("GET "+preferencesPath, getPreferences)
	s.handle(preferencesWrite, putPreferences)
}

// Rows are keyed by the signed-in membership, so no request can name another person's.
func (q *request) preferences(lock string) (preferences, error) {
	p := preferences{preferenceSettings: preferenceSettings{Theme: "system", Columns: listColumns, Views: []savedView{}}}
	err := q.tx.QueryRow(q.ctx, "SELECT version,settings FROM preferences WHERE tenant_id=$1 AND member_id=$2"+lock,
		q.actor.TenantID, q.actor.MemberID).Scan(&p.Version, &p.preferenceSettings)
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	return p, err
}

func getPreferences(q *request) (result, error) {
	p, err := q.preferences("")
	return result{status: 200, data: p, version: p.Version}, err
}

func putPreferences(q *request) (result, error) {
	var input preferenceSettings
	if err := q.decode(&input); err != nil {
		return result{}, err
	}
	if !input.normalize() {
		return result{}, fail(422, "invalid_preferences")
	}
	current, err := q.preferences(" FOR UPDATE")
	if err != nil {
		return result{}, err
	}
	if err := q.match(current.Version); err != nil {
		return result{}, err
	}
	saved := preferences{current.Version + 1, input}
	// Two first saves find no row to lock, so the loser is a version conflict too.
	tag, err := q.tx.Exec(q.ctx, `INSERT INTO preferences AS p(tenant_id,member_id,settings) VALUES($1,$2,$3)
 ON CONFLICT (tenant_id,member_id) DO UPDATE SET settings=excluded.settings,version=p.version+1,updated_at=now()
 WHERE p.version=$4`, q.actor.TenantID, q.actor.MemberID, input, current.Version)
	if err != nil {
		return result{}, err
	}
	if tag.RowsAffected() != 1 {
		return result{}, fail(412, "version_conflict")
	}
	// Saving is frequent and a lost answer is retried at once, so older receipts serve nothing.
	_, err = q.tx.Exec(q.ctx, `DELETE FROM operation_keys
 WHERE tenant_id=$1 AND principal_id=$2 AND operation=$3 AND created_at<$4`,
		q.actor.TenantID, q.actor.UserID, preferencesWrite, q.now.Add(-24*time.Hour))
	return result{status: 200, data: saved, version: saved.Version}, err
}

// normalize trims names and orders columns, and reports whether everything is allowed.
func (p *preferenceSettings) normalize() bool {
	if !slices.Contains([]string{"light", "dark", "system"}, p.Theme) || len(p.Views) > maxViews {
		return false
	}
	columns := slices.DeleteFunc(slices.Clone(listColumns), func(c string) bool { return !slices.Contains(p.Columns, c) })
	// Unknown and repeated entries make the two lengths differ.
	if len(columns) != len(p.Columns) || !slices.Equal(columns[:min(len(columns), 2)], requiredColumns) {
		return false
	}
	p.Columns = columns
	if p.Views == nil {
		p.Views = []savedView{}
	}
	defaults := 0
	for i := range p.Views {
		v := &p.Views[i]
		v.Name = strings.TrimSpace(v.Name)
		if v.Name == "" || utf8.RuneCountInString(v.Name) > maxViewName || strings.ContainsFunc(v.Name, unicode.IsControl) ||
			slices.ContainsFunc(p.Views[:i], func(other savedView) bool { return strings.EqualFold(other.Name, v.Name) }) {
			return false
		}
		if v.Default {
			defaults++
		}
		if v.Filters == nil {
			v.Filters = map[string]string{}
		}
		if !validFilters(v.Filters) {
			return false
		}
	}
	return defaults <= 1
}

// validFilters admits fixed keys with checkable values. Free-text search is left
// out on purpose, as it may hold a case number or a caller's trace code.
func validFilters(filters map[string]string) bool {
	var from, to time.Time
	for key, value := range filters {
		ok := false
		switch key {
		case "systemId", "teamId", "ownerId":
			ok = intakeID.MatchString(value)
		case "priority":
			ok = slices.Contains([]string{"P1", "P2", "P3", "P4"}, value)
		case "caseStatus":
			ok = slices.Contains([]string{"new", "queued", "working", "waiting", "pending_reply", "resolved", "closed"}, value)
		case "progress":
			ok = slices.Contains([]string{"waiting_clues", "searching", "awaiting_candidate", "verifying",
				"analyzing", "completed", "insufficient", "failed"}, value)
		case "due":
			ok = slices.Contains([]string{"overdue", "first", "resolution"}, value)
		case "from", "to":
			t, err := time.Parse(time.RFC3339, value)
			ok = err == nil
			if key == "from" {
				from = t
			} else {
				to = t
			}
		}
		if !ok {
			return false
		}
	}
	return from.IsZero() || to.IsZero() || from.Before(to)
}
