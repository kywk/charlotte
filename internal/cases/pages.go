package cases

import (
	"slices"
	"strings"
	"time"

	"charlotte/internal/investigation"
	"charlotte/internal/routing"
	"charlotte/internal/telemetry"
	"github.com/jackc/pgx/v5"
)

type pageRecord struct {
	Correct   *bool      `json:"correct,omitempty"`
	ID        string     `json:"id"`
	CaseID    string     `json:"caseId"`
	Team      string     `json:"team"`
	State     string     `json:"state"`
	Version   int64      `json:"version"`
	Level     int        `json:"level"`
	Confirmed time.Time  `json:"confirmedAt"`
	ClaimedBy string     `json:"claimedBy,omitempty"`
	ClaimedAt *time.Time `json:"claimedAt,omitempty"`
	Incident  string     `json:"incidentId,omitempty"`
	Sent      bool       `json:"sent"`
	Received  bool       `json:"received"`
}

const pageSelect = `SELECT p.correct,p.id,$2::text,p.team_id,p.state,p.version,p.level,p.confirmed_at,
 coalesce(p.claimed_by,''),p.claimed_at,coalesce(p.incident_id,''),
 EXISTS(SELECT FROM fault_dispatches d WHERE d.tenant_id=p.tenant_id AND d.page_id=p.id),
 EXISTS(SELECT FROM fault_dispatches d JOIN notifications n ON n.tenant_id=d.tenant_id AND n.id=d.notification_id
 WHERE d.tenant_id=p.tenant_id AND d.page_id=p.id AND n.read_at IS NOT NULL)
 FROM fault_pages p WHERE tenant_id=$1 AND (p.case_id=$2 OR EXISTS(
 SELECT FROM incident_cases l WHERE l.tenant_id=p.tenant_id AND l.incident_id=p.incident_id AND l.case_id=$2))`

func (s *server) registerPages() {
	s.handle("GET /api/v1/cases/{id}/pages", listPages)
	s.handle("POST /api/v1/cases/{id}/pages", confirmPage)
	s.handle("POST /api/v1/cases/{id}/pages/{pageId}/claim", claimPage)
	s.handle("POST /api/v1/cases/{id}/pages/{pageId}/cancel", cancelPage)
	s.handle("POST /api/v1/cases/{id}/pages/{pageId}/review", reviewPage)
}

func (q *request) pageByID(caseID, id string) (pageRecord, error) {
	rows, err := q.tx.Query(q.ctx, pageSelect+" AND p.id=$3 FOR UPDATE OF p", q.actor.TenantID, caseID, id)
	if err != nil {
		return pageRecord{}, err
	}
	return pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[pageRecord])
}

func listPages(q *request) (result, error) {
	if !investigation.FaultEnabled(q.actor.TenantID) {
		return result{}, fail(404, "not_found")
	}
	f, err := q.load(q.r.PathValue("id"), false)
	if err != nil {
		return result{}, err
	}
	rows, err := q.tx.Query(q.ctx, pageSelect+" ORDER BY p.confirmed_at DESC LIMIT 100", q.actor.TenantID, f.ID)
	if err != nil {
		return result{}, err
	}
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[pageRecord])
	return result{200, all, 0}, err
}

type pageInput struct {
	Reason   string `json:"reason"`
	Token    string `json:"token"`
	Incident string `json:"incidentId"`
}

// beginPage reads the case and the input of a change to its pages. The case is
// locked before the duty roster, and both stay locked until the change commits.
func (q *request) beginPage() (file, pageInput, error) {
	var input pageInput
	if !investigation.FaultEnabled(q.actor.TenantID) {
		return file{}, input, fail(404, "not_found")
	}
	f, err := q.load(q.r.PathValue("id"), true)
	if err != nil {
		return file{}, input, err
	}
	if err = q.decode(&input); err != nil {
		return file{}, input, err
	}
	if len(input.Reason) > 1000 {
		return file{}, input, fail(422, "reason_required")
	}
	return f, input, q.routingLock()
}

// openPage is beginPage for a page that nobody has claimed or cancelled.
func (q *request) openPage() (file, pageInput, pageRecord, error) {
	f, input, err := q.beginPage()
	if err != nil {
		return f, input, pageRecord{}, err
	}
	page, err := q.pageByID(f.ID, q.r.PathValue("pageId"))
	if err == nil && (q.match(page.Version) != nil || page.State == "claimed" || page.State == "cancelled") {
		err = fail(409, "page_conflict")
	}
	return f, input, page, err
}

// endPage audits the change under the state it led to and returns the page.
func (q *request) endPage(caseID, id string) (result, error) {
	page, err := q.pageByID(caseID, id)
	if err == nil {
		_, err = q.tx.Exec(q.ctx, `INSERT INTO audit_events(tenant_id,principal_id,action,result,resource_id)
 VALUES($1,$2,$3,'success',$4)`, q.actor.TenantID, q.actor.UserID, "page."+page.State, id)
	}
	return result{200, page, page.Version}, err
}

func confirmPage(q *request) (result, error) {
	f, input, err := q.beginPage()
	if err != nil {
		return result{}, err
	}
	if !slices.Contains(q.actor.Roles, "support") && !slices.Contains(q.actor.Roles, "support_lead") {
		return result{}, fail(403, "forbidden")
	}
	if strings.TrimSpace(input.Reason) == "" {
		return result{}, fail(422, "reason_required")
	}
	p, err := q.preview(f)
	if err != nil {
		return result{}, err
	}
	if p.Manual || p.Token != input.Token || q.match(f.Version) != nil || !time.Now().Before(p.Until) {
		return result{}, fail(409, "stale_preview")
	}
	tenant := q.actor.TenantID
	if input.Incident != "" {
		var found string
		err = q.tx.QueryRow(q.ctx, `SELECT i.id FROM incident_cases l JOIN incidents i ON i.tenant_id=l.tenant_id AND i.id=l.incident_id
   WHERE l.tenant_id=$1 AND l.case_id=$2 AND i.id=$3 AND i.status<>'fixed' FOR UPDATE OF i,l`, tenant, f.ID, input.Incident).Scan(&found)
		if err != nil {
			return result{}, err
		}
		var claimed bool
		err = q.tx.QueryRow(q.ctx, `SELECT EXISTS(SELECT FROM fault_pages WHERE tenant_id=$1 AND team_id=$2 AND incident_id=$3 AND state='claimed')`, tenant, p.Team, input.Incident).Scan(&claimed)
		if err != nil {
			return result{}, err
		}
		if claimed {
			return result{}, fail(409, "page_conflict")
		}
	} else {
		// Never silently switch a case-only preview to a shared notification.
		var linked bool
		err = q.tx.QueryRow(q.ctx, `SELECT EXISTS(SELECT FROM incident_cases l JOIN incidents i
 ON (i.tenant_id,i.id)=(l.tenant_id,l.incident_id)
 WHERE l.tenant_id=$1 AND l.case_id=$2 AND i.status<>'fixed')`, tenant, f.ID).Scan(&linked)
		if err != nil {
			return result{}, err
		}
		if linked {
			return result{}, fail(409, "page_conflict")
		}
	}
	var job int64
	err = q.tx.QueryRow(q.ctx, "INSERT INTO jobs(tenant_id,kind,traceparent) VALUES($1,'fault_page',$2) RETURNING id",
		tenant, telemetry.Traceparent(q.ctx)).Scan(&job)
	if err != nil {
		return result{}, err
	}
	var id string
	err = q.tx.QueryRow(q.ctx, `INSERT INTO fault_pages(tenant_id,case_id,incident_id,team_id,run_id,revision,target,
 directory_version,job_id,confirmed_by,confirmed_at,reason,minutes)
 VALUES($1,$2,nullif($3,''),$4,$5,$6,$7,$8,$9,$10,$11,$12,$13) ON CONFLICT DO NOTHING RETURNING id`,
		tenant, f.ID, input.Incident, p.Team, f.RunID, p.Revision, p.Target, p.Version, job, q.actor.UserID, q.now, input.Reason, p.Minutes).Scan(&id)
	if err == pgx.ErrNoRows {
		return result{}, fail(409, "page_conflict")
	}
	if err != nil {
		return result{}, err
	}
	return q.endPage(f.ID, id)
}

func claimPage(q *request) (result, error) {
	f, _, page, err := q.openPage()
	if err != nil {
		return result{}, err
	}
	principal, err := routing.Eligible(q.ctx, q.tx, q.actor.TenantID, page.Team, f.TeamID, q.actor.MemberID)
	if err != nil {
		return result{}, err
	}
	if principal == "" || principal != q.actor.UserID {
		return result{}, fail(403, "forbidden")
	}
	_, err = q.tx.Exec(q.ctx, `UPDATE fault_pages SET state='claimed',claimed_by=$3,claimed_at=$4,version=version+1 WHERE tenant_id=$1 AND id=$2`,
		q.actor.TenantID, page.ID, principal, q.now)
	if err != nil {
		return result{}, err
	}
	return q.endPage(f.ID, page.ID)
}

func cancelPage(q *request) (result, error) {
	f, input, page, err := q.openPage()
	if err != nil {
		return result{}, err
	}
	if !slices.Contains(q.actor.Roles, "support_lead") && !slices.Contains(q.actor.Roles, "engineering_lead") {
		return result{}, fail(403, "forbidden")
	}
	if strings.TrimSpace(input.Reason) == "" {
		return result{}, fail(422, "reason_required")
	}
	_, err = q.tx.Exec(q.ctx, `UPDATE fault_pages SET state='cancelled',cancel_reason=$3,version=version+1 WHERE tenant_id=$1 AND id=$2`,
		q.actor.TenantID, page.ID, input.Reason)
	if err != nil {
		return result{}, err
	}
	return q.endPage(f.ID, page.ID)
}

func reviewPage(q *request) (result, error) {
	if !investigation.FaultEnabled(q.actor.TenantID) || !slices.Contains(q.actor.Roles, "engineering_lead") {
		return result{}, fail(403, "forbidden")
	}
	var input struct {
		Correct *bool `json:"correct"`
	}
	if err := q.decode(&input); err != nil {
		return result{}, err
	}
	if input.Correct == nil {
		return result{}, fail(422, "verdict_required")
	}
	f, err := q.load(q.r.PathValue("id"), true)
	if err != nil {
		return result{}, err
	}
	p, err := q.pageByID(f.ID, q.r.PathValue("pageId"))
	if err != nil {
		return result{}, err
	}
	if p.Correct != nil || !p.Sent || q.match(p.Version) != nil {
		return result{}, fail(409, "page_conflict")
	}
	_, err = q.tx.Exec(q.ctx, `UPDATE fault_pages SET correct=$3,reviewed_by=$4,reviewed_at=$5,version=version+1
 WHERE tenant_id=$1 AND id=$2`, q.actor.TenantID, p.ID, *input.Correct, q.actor.UserID, q.now)
	return result{200, map[string]string{"caseId": f.ID, "id": p.ID}, p.Version + 1}, err
}
