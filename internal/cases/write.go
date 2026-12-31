package cases

import (
	"cmp"
	"errors"
	"slices"
	"strings"
	"time"

	"charlotte/internal/notify"
	"charlotte/internal/phrase"

	"github.com/jackc/pgx/v5"
)

func createCase(q *request) (result, error) {
	var in Intake
	if err := q.decode(&in); err != nil {
		return result{}, err
	}
	if err := validateIntake(in, true); err != nil {
		return result{}, err
	}
	if err := q.lockDraft(in); err != nil {
		return result{}, err
	}
	var team string
	err := q.tx.QueryRow(q.ctx, `SELECT id FROM teams t WHERE tenant_id=$1 AND id=ANY($2::text[])
  AND ($3='' OR EXISTS(SELECT FROM team_systems WHERE tenant_id=$1 AND team_id=t.id AND system_id=$3))
  ORDER BY id LIMIT 1`, q.actor.TenantID, q.actor.TeamIDs, in.SystemID).Scan(&team)
	if err != nil {
		return result{}, err
	}
	p, err := q.policy()
	if err != nil {
		return result{}, err
	}
	summary := []rune(cmp.Or(strings.TrimSpace(in.Description), in.Clues.Message, in.Clues.ErrorCode, phrase.New(phrase.CaseUndescribed).Text()))
	f := file{State: State{TeamID: team, Status: "new", Priority: cmp.Or(in.Priority, "P3")}, SystemID: in.SystemID, Intake: in,
		Version: 1, Summary: string(summary[:min(120, len(summary))]), Received: q.now, Updated: q.now, Start: q.now, Calendar: p.Settings.Calendar, PolicyVersion: p.Version}
	f.FirstDue, f.ResolutionDue = f.Calendar.Deadlines(q.now, f.Priority)
	err = q.tx.QueryRow(q.ctx, `INSERT INTO case_files(tenant_id,creator_id,team_id,system_id,intake,summary,
 status,priority,received_at,updated_at,period_start,calendar,policy_version,first_due,resolution_due)
 VALUES($1,$2,$3,nullif($4,''),$5,$6,'new',$7,$8,$8,$8,$9,$10,$11,$12) RETURNING id,number`,
		q.actor.TenantID, q.actor.UserID, team, f.SystemID, in, f.Summary, f.Priority, q.now, f.Calendar, f.PolicyVersion, f.FirstDue, f.ResolutionDue).Scan(&f.ID, &f.Number)
	if err != nil {
		return result{}, err
	}
	if err = q.adoptDraft(in, f.ID); err != nil {
		return result{}, err
	}
	if err = q.newRun(&f); err != nil {
		return result{}, err
	}
	if err = q.event(f, "", "received", "", ""); err != nil {
		return result{}, err
	}
	return q.detail(f, 201)
}

func (q *request) event(f file, from, action, reason, note string) error {
	snapshot := map[string]any{"ownerId": f.OwnerID, "teamId": f.TeamID, "priority": f.Priority, "periodStart": f.Start,
		"policyVersion": f.PolicyVersion, "firstDue": f.FirstDue, "resolutionDue": f.ResolutionDue, "waitingSince": f.Waiting,
		"firstReplyAt": f.FirstReplyAt, "resolvedAt": f.ResolvedAt, "revision": f.Revision}
	if action == "repair_check" {
		snapshot["repairBaseline"] = f.repairBaseline
	}
	if action == "analysis_feedback" {
		snapshot["feedback"] = f.feedback
	}
	if f.reasonCode != "" {
		snapshot["reasonCode"] = f.reasonCode
	}
	if f.noteCode != "" {
		snapshot["noteCode"] = f.noteCode
	}
	if action == "received" || action == "reopen" {
		// The case row keeps only the latest calendar, but metrics replay every round.
		snapshot["calendar"] = f.Calendar
	}
	_, err := q.tx.Exec(q.ctx, `INSERT INTO case_events(tenant_id,case_id,version,actor_id,at,action,old_status,new_status,reason,note,details)
 VALUES($1,$2,$3,$4,$5,$6,nullif($7,''),$8,nullif($9,''),nullif($10,''),$11)`,
		q.actor.TenantID, f.ID, f.Version, q.actor.UserID, q.now, action, from, f.Status, reason, note, snapshot)
	return err
}

// Recompute against the original calendar and replay completed pauses from
// this round. The open pause is still applied by record or on leaving waiting.
func (q *request) reprioritize(f *file) error {
	first, resolution := f.Calendar.Deadlines(f.Start, f.Priority)
	if f.Calendar.PauseOnWaiting {
		rows, err := q.tx.Query(q.ctx, `SELECT (prior.details->>'waitingSince')::timestamptz, e.at
        FROM case_events e JOIN case_events prior
          ON (prior.tenant_id,prior.case_id,prior.version)=(e.tenant_id,e.case_id,e.version-1)
        WHERE e.tenant_id=$1 AND e.case_id=$2 AND e.at >= $3
          AND e.old_status='waiting' AND e.new_status<>'waiting'
        ORDER BY e.version`, q.actor.TenantID, f.ID, f.Start)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var start, end time.Time
			if err = rows.Scan(&start, &end); err != nil {
				return err
			}
			first = f.Calendar.Pause(first, start, end)
			resolution = f.Calendar.Pause(resolution, start, end)
		}
		if err := rows.Err(); err != nil {
			return err
		}
	}
	cutoff := q.now
	if f.Waiting != nil && f.Calendar.PauseOnWaiting {
		cutoff = *f.Waiting
	}
	if f.FirstReplyAt == nil && f.FirstDue.After(cutoff) {
		f.FirstDue = first
	}
	if f.ResolutionDue.After(cutoff) {
		f.ResolutionDue = resolution
	}
	return nil
}

func (q *request) save(f *file, from, op, reason, note string) error {
	p, err := q.policy()
	if err != nil {
		return err
	}
	if err := p.Settings.allow(q.actor, from, f.Status, reason); err != nil {
		return err
	}
	if op == "reopen" {
		f.Start = q.now
		f.PolicyVersion, f.Calendar = p.Version, p.Settings.Calendar
		f.FirstDue, f.ResolutionDue = f.Calendar.Deadlines(f.Start, f.Priority)
	}
	if op == "reprioritize" {
		if err := q.reprioritize(f); err != nil {
			return err
		}
	}
	if from == "waiting" && f.Status != "waiting" {
		f.creditPause(q.now)
		f.Waiting = nil
	}
	if from != "waiting" && f.Status == "waiting" {
		f.Waiting = &q.now
	}
	f.Updated = q.now
	f.Version++
	_, err = q.tx.Exec(q.ctx, `UPDATE case_files SET version=$3,status=$4,priority=$5,team_id=$6,owner_id=nullif($7,''),
  intake=$8,updated_at=$9,period_start=$10,calendar=$11,policy_version=$12,first_due=$13,resolution_due=$14,
  waiting_since=$15,first_reply_at=$16,resolved_at=$17 WHERE tenant_id=$1 AND id=$2`,
		q.actor.TenantID, f.ID, f.Version, f.Status, f.Priority, f.TeamID, f.OwnerID, f.Intake, q.now, f.Start, f.Calendar,
		f.PolicyVersion, f.FirstDue, f.ResolutionDue, f.Waiting, f.FirstReplyAt, f.ResolvedAt)
	if err != nil {
		return err
	}
	if f.Status == "closed" || f.Status == "resolved" {
		_, err = q.tx.Exec(q.ctx, `UPDATE fault_pages SET state='cancelled',version=version+1,cancel_reason='case_closed' WHERE tenant_id=$1 AND case_id=$2 AND incident_id IS NULL AND state IN ('pending','waiting','manual')`, q.actor.TenantID, f.ID)
		if err != nil {
			return err
		}
	}
	return q.event(*f, from, op, reason, note)
}

func (q *request) act(f *file, a Action) error {
	from, owner := f.Status, f.OwnerID
	if err := f.Apply(q.actor, a, q.now); err != nil {
		return err
	}
	if a.Action == "assign" || a.Action == "transfer" {
		if !slices.Contains(q.actor.TeamIDs, f.TeamID) {
			return fail(404, "not_found")
		}
		var valid bool
		err := q.tx.QueryRow(q.ctx, `SELECT ($3='' OR EXISTS(
    SELECT FROM team_systems WHERE tenant_id=$1 AND team_id=$2 AND system_id=$3))
   AND ($4='' OR EXISTS(
    SELECT FROM memberships m JOIN member_teams t ON (t.tenant_id,t.member_id)=(m.tenant_id,m.id)
    JOIN member_roles r ON (r.tenant_id,r.member_id)=(t.tenant_id,t.member_id)
    WHERE m.tenant_id=$1 AND t.team_id=$2 AND m.active AND m.principal_id=$4
    AND r.role_id IN ('support','support_lead','engineer','engineering_lead')))`,
			q.actor.TenantID, f.TeamID, f.SystemID, f.OwnerID).Scan(&valid)
		if err != nil {
			return err
		}
		if !valid {
			return fail(422, "invalid_assignment")
		}
	}
	if err := q.save(f, from, a.Action, a.Reason, ""); err != nil {
		return err
	}
	if f.OwnerID == "" || f.OwnerID == owner || f.OwnerID == q.actor.UserID {
		return nil
	}
	return notify.Assigned(q.ctx, q.tx, q.actor.TenantID, f.ID, f.Number, f.Version, f.OwnerID, q.now)
}

func changeCase(q *request) (result, error) {
	f, err := q.load(q.r.PathValue("id"), true)
	if err != nil {
		return result{}, err
	}
	if err = q.match(f.Version); err != nil {
		return result{}, err
	}
	if strings.HasSuffix(q.r.URL.Path, "/replies") {
		var reply Reply
		if err = q.decode(&reply); err != nil {
			return result{}, err
		}
		if reply.ContactedAt.Before(f.Start) || reply.ContactedAt.After(q.now) {
			return result{}, fail(422, "invalid_contact_time")
		}
		if f.Waiting != nil && f.FirstReplyAt == nil {
			f.FirstDue = f.Calendar.Pause(f.FirstDue, *f.Waiting, reply.ContactedAt)
		}
		if err = f.RecordReply(q.actor, reply); err != nil {
			return result{}, err
		}
		f.noteCode = map[string]phrase.Code{"phone": phrase.ReplyPhone, "email": phrase.ReplyEmail,
			"external": phrase.ReplyExternal, "in_person": phrase.ReplyInPerson}[reply.Channel]
		note := phrase.New(f.noteCode, "at", reply.ContactedAt.Format(time.RFC3339), "body", reply.Body).Text()
		if err = q.save(&f, f.Status, "reply", "", note); err != nil {
			return result{}, err
		}
		_, err = q.tx.Exec(q.ctx, `INSERT INTO case_replies(tenant_id,case_id,version,contacted_at,channel,body)
    VALUES($1,$2,$3,$4,$5,$6)`, q.actor.TenantID, f.ID, f.Version, reply.ContactedAt, reply.Channel, reply.Body)
		if err != nil {
			return result{}, err
		}
		return q.detail(f, 201)
	}
	var a Action
	if err = q.decode(&a); err != nil {
		return result{}, err
	}
	if err = q.act(&f, a); err != nil {
		return result{}, err
	}
	return q.detail(f, 200)
}

func batchAssign(q *request) (result, error) {
	if !slices.Contains(q.actor.Roles, "support_lead") && !slices.Contains(q.actor.Roles, "engineering_lead") {
		return result{}, fail(403, "forbidden")
	}
	var batch Batch
	if err := q.decode(&batch); err != nil {
		return result{}, err
	}
	if len(batch.Assignments) == 0 {
		return result{}, fail(400, "empty_batch")
	}
	// Acquire case locks in a consistent order, keeping the original response order.
	order := make([]int, len(batch.Assignments))
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(i, j int) int { return cmp.Compare(batch.Assignments[i].CaseID, batch.Assignments[j].CaseID) })
	results := make([]map[string]any, len(order))
	for _, idx := range order {
		item := batch.Assignments[idx]
		row := map[string]any{"caseId": item.CaseID, "status": 200}
		err := pgx.BeginFunc(q.ctx, q.tx, func(tx pgx.Tx) error {
			sub := *q
			sub.tx = tx
			f, err := sub.load(item.CaseID, true)
			if err != nil {
				return err
			}
			if f.Version != item.Version {
				return fail(412, "version_conflict")
			}
			op := "assign"
			if f.Status == "working" {
				op = "transfer"
			}
			return sub.act(&f, Action{Action: op, TeamID: item.TeamID, OwnerID: item.OwnerID})
		})
		var problem failure
		switch {
		case errors.As(err, &problem):
			row["status"], row["code"] = problem.status, problem.code
		case errors.Is(err, pgx.ErrNoRows):
			row["status"], row["code"] = 404, "not_found"
		case err != nil:
			return result{}, err
		}
		results[idx] = row
	}
	return result{status: 200, data: results}, nil
}
