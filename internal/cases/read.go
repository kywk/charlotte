package cases

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"time"

	"charlotte/internal/phrase"
	"charlotte/internal/sla"

	"github.com/jackc/pgx/v5"
)

type file struct {
	repairBaseline string
	feedback       *repairFeedback
	// Codes of the reason and note that the service writes into the next event.
	reasonCode, noteCode phrase.Code
	State
	ID, Summary, SystemID, RunID, Progress            string
	Number, Version, Revision, PolicyVersion          int64
	Received, Updated, Start, FirstDue, ResolutionDue time.Time
	Waiting                                           *time.Time
	Calendar                                          sla.Calendar
	Intake                                            Intake
}

// caseKept hides a case as soon as its period ends, before the purge removes it.
// It matches policy.cutoff and expects the tenant as the first parameter.
const caseKept = `(c.status<>'closed' OR c.updated_at>=coalesce((SELECT now()-interval '24 hours'*(settings->'retentionDays'->>'case')::int
 FROM case_policies WHERE tenant_id=$1),'-infinity'))`

const caseScope = caseKept + ` AND c.tenant_id=$1 AND c.team_id=ANY($2::text[]) AND
 (c.system_id IS NULL OR EXISTS(SELECT FROM team_systems ts WHERE
 (ts.tenant_id,ts.team_id,ts.system_id)=(c.tenant_id,c.team_id,c.system_id)))`

func (q *request) visibleCase(id string) error {
	var ok bool
	err := q.tx.QueryRow(q.ctx, "SELECT EXISTS(SELECT FROM case_files c WHERE "+caseScope+" AND c.id=$3)", q.actor.TenantID, q.actor.TeamIDs, id).Scan(&ok)
	if err == nil && !ok {
		return fail(404, "not_found")
	}
	return err
}

const selectCase = `SELECT c.id,c.number,c.version,c.summary,c.status,c.priority,c.team_id,coalesce(c.owner_id,''),
 coalesce(c.system_id,''),c.received_at,c.updated_at,c.period_start,c.calendar,c.policy_version,
 c.first_due,c.resolution_due,c.waiting_since,c.first_reply_at,c.resolved_at,c.intake,
 i.id,i.revision,i.progress FROM ` + caseFrom

// caseFrom pairs each visible case with its latest investigation.
const caseFrom = `case_files c CROSS JOIN LATERAL
 (SELECT id,revision,progress FROM investigations WHERE tenant_id=c.tenant_id AND case_id=c.id
 ORDER BY revision DESC LIMIT 1) i WHERE ` + caseScope

func (f *file) scan(row pgx.Row) error {
	return row.Scan(&f.ID, &f.Number, &f.Version, &f.Summary, &f.Status, &f.Priority, &f.TeamID, &f.OwnerID,
		&f.SystemID, &f.Received, &f.Updated, &f.Start, &f.Calendar, &f.PolicyVersion, &f.FirstDue, &f.ResolutionDue,
		&f.Waiting, &f.FirstReplyAt, &f.ResolvedAt, &f.Intake, &f.RunID, &f.Revision, &f.Progress)
}

func (q *request) load(id string, lock bool) (file, error) {
	var f file
	query := selectCase + " AND c.id=$3"
	if lock {
		query += " FOR UPDATE OF c"
	} else {
		query += " FOR SHARE OF c"
	}
	err := f.scan(q.tx.QueryRow(q.ctx, query, q.actor.TenantID, q.actor.TeamIDs, id))
	return f, err
}

func (f file) record(now time.Time) map[string]any {
	f.creditPause(now)
	out := map[string]any{"id": f.ID, "number": fmt.Sprintf("CS-%06d", f.Number), "version": f.Version, "summary": f.Summary,
		"status": f.Status, "priority": f.Priority, "teamId": f.TeamID, "receivedAt": f.Received, "updatedAt": f.Updated,
		"runId": f.RunID, "progress": f.Progress}
	// Clues may arrive later, so only the summary itself tells that the service wrote it.
	if p := phrase.New(phrase.CaseUndescribed).Known(f.Summary); p.Code != "" {
		out["summaryCode"] = p.Code
	}
	if f.SystemID != "" {
		out["systemId"] = f.SystemID
	}
	if f.OwnerID != "" {
		out["ownerId"] = f.OwnerID
	}
	if f.FirstReplyAt == nil {
		out["firstReplyDue"] = f.FirstDue
	}
	if f.ResolvedAt == nil {
		out["resolutionDue"] = f.ResolutionDue
	}
	return out
}

func (f *file) creditPause(now time.Time) {
	if f.Waiting == nil {
		return
	}
	if f.FirstReplyAt == nil {
		f.FirstDue = f.Calendar.Pause(f.FirstDue, *f.Waiting, now)
	}
	if f.ResolvedAt == nil {
		f.ResolutionDue = f.Calendar.Pause(f.ResolutionDue, *f.Waiting, now)
	}
}

// expired applies to the categories that age from the day a case was closed.
func (f file) expired(p policy, category string, now time.Time) bool {
	return f.Status == "closed" && f.Updated.Before(p.cutoff(category, now))
}

const (
	caseOpen = `c.status NOT IN ('resolved','closed')`
	paused   = `(c.waiting_since IS NOT NULL AND (c.calendar->>'pauseOnWaiting')::boolean)`
	// While paused an open clock can only be overdue if it was already due on entry.
	cutoff            = `(CASE WHEN ` + paused + ` THEN c.waiting_since ELSE $13::timestamptz END)`
	firstOverdue      = `(c.first_reply_at IS NULL AND c.first_due<=` + cutoff + `)`
	resolutionOverdue = `(c.resolved_at IS NULL AND c.resolution_due<=` + cutoff + `)`
	caseOverdue       = `(` + firstOverdue + ` OR ` + resolutionOverdue + `)`
)

// caseViews are the to-do lists of the workbench. They expect the parameters of caseFilter.
var caseViews = map[string]string{
	"mine":      `(` + caseOpen + ` AND c.owner_id=$14)`,
	"unclaimed": `(c.owner_id IS NULL AND c.status IN ('new','queued'))`,
	"urgent":    `(` + caseOpen + ` AND c.priority='P1')`,
	// A paused clock does not run, so nothing is about to be missed.
	"soon": `(` + caseOpen + ` AND NOT ` + paused + ` AND NOT ` + caseOverdue + ` AND
 (c.first_reply_at IS NULL AND c.first_due<=$13::timestamptz+interval '1 hour' OR
 c.resolved_at IS NULL AND c.resolution_due<=$13::timestamptz+interval '1 hour'))`,
	"overdue": `(` + caseOpen + ` AND ` + caseOverdue + `)`,
	"reply":   `(c.status='pending_reply')`,
}

// caseFilter continues the WHERE of selectCase with the filters of the request.
func (q *request) caseFilter(before int64) (string, []any, error) {
	v := q.r.URL.Query()
	from, to, err := bounds(v)
	if err != nil {
		return "", nil, err
	}
	where := ` AND ($3::bigint=0 OR c.number<$3)
 AND ($4='' OR strpos(lower(c.summary || ' CS-' || lpad(c.number::text,greatest(6,length(c.number::text)),'0') || ' ' || coalesce(c.intake->>'externalRef','')),lower($4))>0
  OR EXISTS(SELECT FROM systems s WHERE (s.tenant_id,s.id)=(c.tenant_id,c.system_id) AND strpos(lower(s.id || ' ' || s.name),lower($4))>0)
  OR EXISTS(SELECT FROM (SELECT c.intake->'clues' UNION ALL SELECT clues FROM investigations WHERE (tenant_id,case_id)=(c.tenant_id,c.id)) AS found(clues)
   WHERE strpos(lower(concat_ws(' ',clues->>'traceId',clues->>'tracePrefix',clues->>'errorCode',clues->>'reference')),lower($4))>0
    -- A full trace also finds the cases that only know how it starts.
    OR starts_with(lower($4),lower(nullif(clues->>'tracePrefix','')))))
 AND ($5='' OR c.status=$5) AND ($6='' OR i.progress=$6) AND ($7='' OR c.team_id=$7)
 AND ($8='' OR c.owner_id=$8) AND ($9='' OR c.system_id=$9) AND ($10='' OR c.priority=$10)
 AND ($11::timestamptz IS NULL OR c.received_at>=$11)
 AND ($12::timestamptz IS NULL OR c.received_at<$12)
 AND $13::timestamptz IS NOT NULL AND $14::text IS NOT NULL`
	args := []any{q.actor.TenantID, q.actor.TeamIDs, before, v.Get("q"), v.Get("caseStatus"), v.Get("progress"), v.Get("teamId"), v.Get("ownerId"), v.Get("systemId"), v.Get("priority"), from, to,
		q.now, q.actor.UserID}
	switch v.Get("due") {
	case "":
	case "overdue":
		where += " AND " + caseOverdue
	case "first":
		where += " AND " + firstOverdue
	case "resolution":
		where += " AND " + resolutionOverdue
	default:
		return "", nil, fail(400, "invalid_due")
	}
	return where, args, nil
}

func listCases(q *request) (result, error) {
	after, limit, err := q.page()
	if err != nil {
		return result{}, err
	}
	var before int64
	if after != "" {
		before, err = strconv.ParseInt(after, 10, 64)
		if err != nil {
			return result{}, fail(400, "invalid_cursor")
		}
	}
	where, args, err := q.caseFilter(before)
	if err != nil {
		return result{}, err
	}
	if view := q.r.URL.Query().Get("view"); view != "" {
		condition, ok := caseViews[view]
		if !ok {
			return result{}, fail(400, "invalid_view")
		}
		where += " AND " + condition
	}
	rows, err := q.tx.Query(q.ctx, selectCase+where+" ORDER BY c.number DESC LIMIT "+strconv.Itoa(limit+1), args...)
	if err != nil {
		return result{}, err
	}
	defer rows.Close()
	items := make([]any, 0, limit)
	page := map[string]any{}
	for rows.Next() {
		if len(items) == limit {
			page["nextCursor"] = q.cursor(strconv.FormatInt(before, 10))
			break
		}
		var f file
		if err := f.scan(rows); err != nil {
			return result{}, err
		}
		items = append(items, f.record(q.now))
		before = f.Number
	}
	page["items"] = items
	return result{status: 200, data: page}, rows.Err()
}

// summarizeCases counts what each view would list under the same filters.
func summarizeCases(q *request) (result, error) {
	where, args, err := q.caseFilter(0)
	if err != nil {
		return result{}, err
	}
	names := slices.Sorted(maps.Keys(caseViews))
	counts := map[string]*int64{"all": new(int64)}
	columns, targets := "count(*)", []any{counts["all"]}
	for _, name := range names {
		counts[name] = new(int64)
		columns += ",count(*) FILTER (WHERE " + caseViews[name] + ")"
		targets = append(targets, counts[name])
	}
	err = q.tx.QueryRow(q.ctx, "SELECT "+columns+" FROM "+caseFrom+where, args...).Scan(targets...)
	return result{status: 200, data: counts}, err
}

func getCase(q *request) (result, error) {
	f, err := q.load(q.r.PathValue("id"), false)
	if err != nil {
		return result{}, err
	}
	return q.detail(f, 200)
}

func (q *request) detail(f file, status int) (result, error) {
	var events []map[string]any
	var incidents []string
	err := q.tx.QueryRow(q.ctx, `SELECT jsonb_agg(jsonb_strip_nulls(jsonb_build_object(
 'at',at,'actorId',actor_id,'action',action,'from',old_status,'to',new_status,'reason',reason,'note',note,
 'reasonCode',details->>'reasonCode','noteCode',details->>'noteCode',
 'noteParams',CASE WHEN details?'noteCode' THEN jsonb_build_object('at',split_part(note,' · ',1),'body',substr(note,strpos(note,E'\n')+1)) END))
 ORDER BY version),ARRAY(SELECT incident_id FROM incident_cases WHERE tenant_id=$1 AND case_id=$2 ORDER BY incident_id)
 FROM case_events WHERE tenant_id=$1 AND case_id=$2`, q.actor.TenantID, f.ID).Scan(&events, &incidents)
	if err != nil {
		return result{}, err
	}
	p, err := q.policy()
	if err != nil {
		return result{}, err
	}
	attached, err := q.attached("case_id", f.ID)
	if err != nil {
		return result{}, err
	}
	if f.expired(p.Settings, "contact", q.now) {
		f.Intake.Contact = ""
	}
	allowed := f.Allowed(q.actor)
	allowed = slices.DeleteFunc(allowed, func(op string) bool {
		if !slices.Contains(q.actor.Permissions, "cases:write") {
			return true
		}
		if op == "reply" {
			return false
		}
		next := f.State
		err := next.Apply(q.actor, Action{Action: op, Reason: "check", TeamID: f.TeamID, Priority: f.Priority}, q.now)
		return err != nil || p.Settings.allow(q.actor, f.Status, next.Status, "check") != nil
	})
	data := map[string]any{"record": f.record(q.now), "intake": f.Intake, "events": events, "incidentIds": incidents, "attachments": attached[f.ID], "allowedActions": allowed}
	describeRun(data, f.Progress)
	switch f.Status {
	case "pending_reply":
		phrase.Put(data, "nextStep", phrase.New(phrase.CasePendingReply))
	case "resolved":
		phrase.Put(data, "nextStep", phrase.New(phrase.CaseResolved))
	case "closed":
		phrase.Put(data, "nextStep", phrase.New(phrase.CaseClosed))
	}
	return result{status: status, data: data, version: f.Version}, nil
}
