package cases

import (
	"slices"
	"strings"
)

func incidentEvent(q *request, i Incident, action string, details any) error {
	_, err := q.tx.Exec(q.ctx, `INSERT INTO incident_events(tenant_id,incident_id,version,actor_id,at,action,details)
 VALUES($1,$2,$3,$4,$5,$6,$7)`, q.actor.TenantID, i.ID, i.Version, q.actor.UserID, q.now, action, details)
	return err
}

func createIncident(q *request) (result, error) {
	if !canManageIncidents(q) {
		return result{}, fail(403, "forbidden")
	}
	var input struct {
		Title       string  `json:"title"`
		Description *string `json:"description,omitempty"`
	}
	if err := q.decode(&input); err != nil {
		return result{}, err
	}
	if strings.TrimSpace(input.Title) == "" || input.Description != nil && strings.TrimSpace(*input.Description) == "" {
		return result{}, fail(400, "invalid_incident")
	}
	i := Incident{Title: input.Title, CaseIDs: []string{}}
	if input.Description != nil {
		i.Description = *input.Description
	}
	tenant := q.actor.TenantID
	err := q.tx.QueryRow(q.ctx, `INSERT INTO incidents(tenant_id,title,description) VALUES($1,$2,$3)
 RETURNING id,version,status`, tenant, i.Title, i.Description).Scan(&i.ID, &i.Version, &i.Status)
	if err != nil {
		return result{}, err
	}
	_, err = q.tx.Exec(q.ctx, `INSERT INTO incident_teams(tenant_id,incident_id,team_id)
 SELECT $1,$2,unnest($3::text[])`, tenant, i.ID, q.actor.TeamIDs)
	if err != nil {
		return result{}, err
	}
	if err := incidentEvent(q, i, "create", input); err != nil {
		return result{}, err
	}
	return result{status: 201, data: i, version: i.Version}, nil
}

func updateIncident(q *request, i Incident) (result, error) {
	var input struct {
		Status         string  `json:"status"`
		Progress       string  `json:"progress"`
		Cause          *string `json:"cause,omitempty"`
		SuggestedReply *string `json:"suggestedReply,omitempty"`
	}
	if err := q.decode(&input); err != nil {
		return result{}, err
	}
	switch input.Status {
	case "investigating", "mitigated", "fixed":
	default:
		return result{}, fail(400, "invalid_status")
	}
	if strings.TrimSpace(input.Progress) == "" || input.Cause != nil && strings.TrimSpace(*input.Cause) == "" || input.SuggestedReply != nil && strings.TrimSpace(*input.SuggestedReply) == "" {
		return result{}, fail(400, "invalid_incident")
	}
	fixed := i.Status != "fixed" && input.Status == "fixed"
	i.Status, i.Progress = input.Status, input.Progress
	if input.Cause != nil {
		i.Cause = *input.Cause
	}
	if input.SuggestedReply != nil {
		i.SuggestedReply = *input.SuggestedReply
	}
	err := q.tx.QueryRow(q.ctx, `UPDATE incidents SET status=$3,progress=$4,cause=$5,suggested_reply=$6,
 version=version+1 WHERE tenant_id=$1 AND id=$2 RETURNING version`,
		q.actor.TenantID, i.ID, i.Status, i.Progress, i.Cause, i.SuggestedReply).Scan(&i.Version)
	if err != nil {
		return result{}, err
	}
	if err := incidentEvent(q, i, "update", input); err != nil {
		return result{}, err
	}
	if fixed {
		// Fan out the shared repair event without changing individual case state or replies.
		_, err = q.tx.Exec(q.ctx, `WITH noted AS (INSERT INTO notifications
 (tenant_id,event_key,kind,case_id,incident_id,recipient_id,title,created_at)
 SELECT l.tenant_id,concat_ws(':','incident_fixed',l.incident_id,$3::bigint,l.case_id),'incident_fixed',
  l.case_id,l.incident_id,coalesce(c.owner_id,c.creator_id),'關聯的系統異常已修復，請確認後聯絡報案人。',$4
 FROM incident_cases l JOIN case_files c ON (c.tenant_id,c.id)=(l.tenant_id,l.case_id)
 WHERE l.tenant_id=$1 AND l.incident_id=$2
 ON CONFLICT DO NOTHING RETURNING tenant_id,id)
 INSERT INTO deliveries(tenant_id,notification_id,channel,state,updated_at)
 SELECT tenant_id,id,'inbox','delivered',$4 FROM noted`, q.actor.TenantID, i.ID, i.Version, q.now)
		if err != nil {
			return result{}, err
		}
	}
	return result{status: 200, data: i, version: i.Version}, nil
}

func linkIncidentCases(q *request, i Incident) (result, error) {
	var input struct {
		CaseIDs []string `json:"caseIds"`
		Reason  string   `json:"reason"`
	}
	if err := q.decode(&input); err != nil {
		return result{}, err
	}
	if len(input.CaseIDs) == 0 || strings.TrimSpace(input.Reason) == "" {
		return result{}, fail(400, "invalid_links")
	}
	for _, id := range input.CaseIDs {
		if !intakeID.MatchString(id) {
			return result{}, fail(400, "invalid_id")
		}
	}
	slices.Sort(input.CaseIDs)
	input.CaseIDs = slices.Compact(input.CaseIDs)
	// Lock the whole visible batch in stable order so a transfer cannot race confirmation.
	tag, err := q.tx.Exec(q.ctx, `SELECT id FROM case_files c WHERE `+caseScope+` AND id=ANY($3::text[]) ORDER BY id FOR SHARE OF c`, q.actor.TenantID, q.actor.TeamIDs, input.CaseIDs)
	if err != nil {
		return result{}, err
	}
	if tag.RowsAffected() != int64(len(input.CaseIDs)) {
		return result{}, fail(404, "not_found")
	}
	tag, err = q.tx.Exec(q.ctx, `INSERT INTO incident_cases(tenant_id,incident_id,case_id)
 SELECT $1,$2,unnest($3::text[]) ON CONFLICT DO NOTHING`, q.actor.TenantID, i.ID, input.CaseIDs)
	if err != nil {
		return result{}, err
	}
	if tag.RowsAffected() == 0 {
		return result{status: 200, data: i, version: i.Version}, nil
	}
	i.CaseIDs = append(i.CaseIDs, input.CaseIDs...)
	slices.Sort(i.CaseIDs)
	i.CaseIDs = slices.Compact(i.CaseIDs)
	return recordIncidentLinks(q, i, "link", input)
}

func unlinkIncidentCase(q *request, i Incident) (result, error) {
	id := q.r.PathValue("caseId")
	if !intakeID.MatchString(id) {
		return result{}, fail(400, "invalid_id")
	}
	if err := q.visibleCase(id); err != nil {
		return result{}, err
	}
	tag, err := q.tx.Exec(q.ctx, `DELETE FROM incident_cases WHERE tenant_id=$1 AND incident_id=$2 AND case_id=$3`, q.actor.TenantID, i.ID, id)
	if err != nil {
		return result{}, err
	}
	if tag.RowsAffected() == 0 {
		return result{}, fail(404, "not_found")
	}
	i.CaseIDs = slices.DeleteFunc(i.CaseIDs, func(c string) bool { return c == id })
	return recordIncidentLinks(q, i, "unlink", map[string]string{"caseId": id})
}

func recordIncidentLinks(q *request, i Incident, action string, details any) (result, error) {
	err := q.tx.QueryRow(q.ctx, `UPDATE incidents SET version=version+1 WHERE tenant_id=$1 AND id=$2 RETURNING version`, q.actor.TenantID, i.ID).Scan(&i.Version)
	if err != nil {
		return result{}, err
	}
	if err := incidentEvent(q, i, action, details); err != nil {
		return result{}, err
	}
	return result{status: 200, data: i, version: i.Version}, nil
}
