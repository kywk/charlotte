package cases

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
)

type Incident struct {
	ID             string   `json:"id"`
	Version        int64    `json:"version"`
	Title          string   `json:"title"`
	Description    string   `json:"description,omitempty"`
	Status         string   `json:"status"`
	Progress       string   `json:"progress,omitempty"`
	Cause          string   `json:"cause,omitempty"`
	SuggestedReply string   `json:"suggestedReply,omitempty"`
	CaseIDs        []string `json:"caseIds"`
}

type incidentPage struct {
	Items      []Incident `json:"items"`
	NextCursor string     `json:"nextCursor,omitempty"`
}

func (s *server) registerIncidents() {
	s.handle("GET /api/v1/cases/{id}/similar", similarReports)
	s.handle("GET /api/v1/incidents", listIncidents)
	s.handle("GET /api/v1/cases/{id}/incident-suggestions", listIncidents)
	s.handle("POST /api/v1/incidents", createIncident)
	s.handle("GET /api/v1/incidents/{id}", incidentByID)
	s.handle("PATCH /api/v1/incidents/{id}", incidentByID)
	s.handle("POST /api/v1/incidents/{id}/cases", incidentByID)
	s.handle("DELETE /api/v1/incidents/{id}/cases/{caseId}", incidentByID)
}

// An incident is shared with its originating teams and teams handling linked cases.
// Only return identifiers within the caller's current scope.
const visibleIncidents = `
 SELECT i.id,i.version,i.title,i.description,i.status,i.progress,i.cause,i.suggested_reply,
        coalesce(links.ids,'{}'::text[])
 FROM incidents i
 CROSS JOIN LATERAL (
     SELECT array_agg(t.team_id) AS teams
     FROM incident_teams t
     WHERE t.tenant_id=i.tenant_id AND t.incident_id=i.id AND t.team_id=ANY($2::text[])
 ) origin
 CROSS JOIN LATERAL (
     SELECT array_agg(c.id ORDER BY c.id) AS ids,
            array_agg(DISTINCT c.team_id) AS teams,
            array_agg(DISTINCT c.system_id) AS systems
     FROM incident_cases l
     JOIN case_files c ON (c.tenant_id,c.id)=(l.tenant_id,l.case_id)
     WHERE l.tenant_id=i.tenant_id AND l.incident_id=i.id AND ` + caseScope + `
 ) links
 WHERE i.tenant_id=$1 AND (origin.teams IS NOT NULL OR links.ids IS NOT NULL)`

func (i *Incident) scan(row pgx.Row) error {
	return row.Scan(&i.ID, &i.Version, &i.Title, &i.Description, &i.Status, &i.Progress, &i.Cause, &i.SuggestedReply, &i.CaseIDs)
}

func listIncidents(q *request) (result, error) {
	after, limit, err := q.page()
	if err != nil {
		return result{}, err
	}
	query := visibleIncidents + " AND i.id>$3"
	args := []any{q.actor.TenantID, q.actor.TeamIDs, after, limit + 1}
	if id := q.r.PathValue("id"); id != "" {
		if !intakeID.MatchString(id) {
			return result{}, fail(400, "invalid_id")
		}
		if err := q.visibleCase(id); err != nil {
			return result{}, err
		}
		// Without a known system, keep active team incidents as candidates.
		query += ` AND i.status<>'fixed'
 AND (links.ids IS NULL OR NOT ($5=ANY(links.ids)))
 AND EXISTS (
     SELECT FROM case_files target
     WHERE target.tenant_id=i.tenant_id AND target.id=$5 AND target.team_id=ANY($2::text[])
       AND (target.team_id=ANY(origin.teams) OR target.team_id=ANY(links.teams)
            OR target.system_id=ANY(links.systems))
 )`
		args = append(args, id)
	} else {
		params := q.r.URL.Query()
		search, status := strings.TrimSpace(params.Get("q")), params.Get("status")
		if params.Has("q") && search == "" || params.Has("status") && strings.TrimSpace(status) == "" {
			return result{}, fail(400, "invalid_filter")
		}
		query += ` AND ($5='' OR strpos(lower(i.title || ' ' || i.description),lower($5))>0)
 AND ($6='' OR i.status=$6 OR $6='active' AND i.status<>'fixed')`
		args = append(args, search, status)
	}
	rows, err := q.tx.Query(q.ctx, query+" ORDER BY i.id LIMIT $4", args...)
	if err != nil {
		return result{}, err
	}
	defer rows.Close()
	page := incidentPage{Items: make([]Incident, 0, limit)}
	for rows.Next() {
		if len(page.Items) == limit {
			page.NextCursor = q.cursor(page.Items[limit-1].ID)
			break
		}
		var i Incident
		if err := i.scan(rows); err != nil {
			return result{}, err
		}
		page.Items = append(page.Items, i)
	}
	return result{status: 200, data: page}, rows.Err()
}

func canManageIncidents(q *request) bool {
	return len(q.actor.TeamIDs) > 0 && (slices.Contains(q.actor.Roles, "engineer") || slices.Contains(q.actor.Roles, "engineering_lead"))
}

func incidentByID(q *request) (result, error) {
	id := q.r.PathValue("id")
	if !intakeID.MatchString(id) {
		return result{}, fail(400, "invalid_id")
	}
	query := visibleIncidents + " AND i.id=$3"
	if q.r.Method != http.MethodGet {
		if !canManageIncidents(q) {
			return result{}, fail(403, "forbidden")
		}
		query += " FOR UPDATE OF i"
	}
	var i Incident
	err := i.scan(q.tx.QueryRow(q.ctx, query, q.actor.TenantID, q.actor.TeamIDs, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return result{}, fail(404, "not_found")
	}
	if err != nil {
		return result{}, err
	}
	if q.r.Method == http.MethodGet {
		return result{status: 200, data: i, version: i.Version}, nil
	}
	if err := q.match(i.Version); err != nil {
		return result{}, err
	}
	switch q.r.Method {
	case http.MethodPatch:
		return updateIncident(q, i)
	case http.MethodPost:
		return linkIncidentCases(q, i)
	default:
		return unlinkIncidentCase(q, i)
	}
}
