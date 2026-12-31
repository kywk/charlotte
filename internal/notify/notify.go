// Package notify turns business events into notices and sends them to the
// destinations a tenant has chosen.
package notify

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"charlotte/internal/phrase"
	"charlotte/internal/sites"
	"charlotte/internal/telemetry"

	"github.com/jackc/pgx/v5"
)

// DefaultRemindMinutes applies until a tenant sets remindMinutes.
const DefaultRemindMinutes = 30

// One transaction reminds at most this many clocks.
const scanBatch = 500

// Titles hold no case content, because they leave the deployment.
var titles = map[string]phrase.Code{
	"incident_fixed":              phrase.NoticeIncidentFixed,
	"case_assigned":               phrase.NoticeAssigned,
	"deadline_soon:first":         phrase.NoticeFirstSoon,
	"deadline_overdue:first":      phrase.NoticeFirstOverdue,
	"deadline_soon:resolution":    phrase.NoticeResolutionSoon,
	"deadline_overdue:resolution": phrase.NoticeResolutionOverdue,
}

// Title is what a notice of this kind says. A deadline also names its clock.
// On-call pages have no code, as they stay in the words that were sent.
func Title(kind, clock string, number int64) phrase.Phrase {
	name := kind
	if strings.HasPrefix(kind, "deadline_") {
		name += ":" + clock
	}
	code, ok := titles[name]
	if !ok {
		return phrase.Phrase{}
	}
	return phrase.New(code, "number", fmt.Sprintf("CS-%06d", number))
}

type event struct {
	key, kind, clock, caseID, incidentID, recipient string
	number                                          int64
}

func (e event) title() string { return Title(e.kind, e.clock, e.number).Text() }

// The clock and due time are part of the key, so a deadline that moves is a new
// event and a pending notice for the old one no longer applies.
const (
	openClocks = ` CROSS JOIN LATERAL (VALUES ('first',c.first_due,c.first_reply_at IS NULL),
  ('resolution',c.resolution_due,true)) k(clock,due,open)`
	clockOpen = `c.resolved_at IS NULL AND k.open`
	clockKey  = `k.clock||':'||c.id||':'||(extract(epoch FROM k.due)*1000000)::bigint`
)

// Assigned tells a member that somebody else gave them a case.
func Assigned(ctx context.Context, tx pgx.Tx, tenant, caseID string, number, version int64, recipient string, now time.Time) error {
	return post(ctx, tx, tenant, now, []event{{key: fmt.Sprintf("case_assigned:%s:%d", caseID, version),
		kind: "case_assigned", caseID: caseID, recipient: recipient, number: number}})
}

// IncidentFixed fans one repair out to every linked case.
func IncidentFixed(ctx context.Context, tx pgx.Tx, tenant, incidentID string, version int64, now time.Time) error {
	rows, err := tx.Query(ctx, `SELECT concat_ws(':','incident_fixed',l.incident_id,$3::bigint,l.case_id),
  'incident_fixed','',l.case_id,l.incident_id,coalesce(c.owner_id,c.creator_id),c.number
 FROM incident_cases l JOIN case_files c ON (c.tenant_id,c.id)=(l.tenant_id,l.case_id)
 WHERE l.tenant_id=$1 AND l.incident_id=$2 ORDER BY l.case_id`, tenant, incidentID, version)
	if err != nil {
		return err
	}
	events, err := pgx.CollectRows(rows, scanEvent)
	if err != nil {
		return err
	}
	return post(ctx, tx, tenant, now, events)
}

// Remind records the deadlines that came close or passed since the last scan.
// It reports whether more may be waiting.
func Remind(ctx context.Context, tx pgx.Tx, tenant string, now time.Time) (more bool, err error) {
	// A paused clock can only be overdue if it was already due when the pause began.
	// Cases being changed right now are left for the next scan, which avoids a deadlock.
	rows, err := tx.Query(ctx, `SELECT v.kind||':'||`+clockKey+`,v.kind,k.clock,c.id,'',v.recipient,c.number
 FROM case_files c`+openClocks+`
 CROSS JOIN LATERAL (SELECT c.waiting_since IS NOT NULL AND (c.calendar->>'pauseOnWaiting')::boolean AS paused) w
 CROSS JOIN LATERAL (SELECT coalesce(c.owner_id,c.creator_id) AS recipient,
   CASE WHEN w.paused OR k.due<=$2 THEN 'deadline_overdue' ELSE 'deadline_soon' END AS kind) v
 WHERE c.tenant_id=$1 AND `+clockOpen+`
  AND k.due<=CASE WHEN w.paused THEN c.waiting_since ELSE $2::timestamptz+interval '1 minute'*
   coalesce((SELECT (settings->>'remindMinutes')::int FROM case_policies WHERE tenant_id=$1),$3) END
  AND NOT EXISTS(SELECT FROM notifications n WHERE n.tenant_id=c.tenant_id
   AND n.event_key=v.kind||':'||`+clockKey+` AND n.recipient_id=v.recipient)
 ORDER BY k.due,c.id LIMIT $4 FOR SHARE OF c SKIP LOCKED`, tenant, now, DefaultRemindMinutes, scanBatch)
	if err != nil {
		return false, err
	}
	events, err := pgx.CollectRows(rows, scanEvent)
	if err != nil {
		return false, err
	}
	return len(events) == scanBatch, post(ctx, tx, tenant, now, events)
}

func scanEvent(row pgx.CollectableRow) (e event, err error) {
	err = row.Scan(&e.key, &e.kind, &e.clock, &e.caseID, &e.incidentID, &e.recipient, &e.number)
	return
}

// post stores the notices with their deliveries and jobs. An event that a
// recipient already received adds nothing.
func post(ctx context.Context, tx pgx.Tx, tenant string, now time.Time, events []event) error {
	if len(events) == 0 {
		return nil
	}
	channels, destinations, err := chosen(ctx, tx, tenant)
	if err != nil {
		return err
	}
	columns := make([][]string, 6)
	for _, e := range events {
		for i, v := range []string{e.key, e.kind, e.caseID, e.incidentID, e.recipient, e.title()} {
			columns[i] = append(columns[i], v)
		}
	}
	// Queued jobs are interchangeable until a delivery refers to them, so pairing by position is enough.
	_, err = tx.Exec(ctx, `WITH noted AS (
  INSERT INTO notifications(tenant_id,event_key,kind,case_id,incident_id,recipient_id,title,created_at)
  SELECT $1,key,kind,case_id,nullif(incident_id,''),recipient_id,title,$2
  FROM unnest($3::text[],$4::text[],$5::text[],$6::text[],$7::text[],$8::text[])
   e(key,kind,case_id,incident_id,recipient_id,title)
  ON CONFLICT DO NOTHING RETURNING id),
 inbox AS (
  INSERT INTO deliveries(tenant_id,notification_id,channel,state,updated_at)
  SELECT $1,id,'inbox','delivered',$2 FROM noted),
 planned AS (
  SELECT noted.id,s.channel,s.destination,row_number() OVER () AS n
  FROM noted CROSS JOIN unnest($9::text[],$10::text[]) s(channel,destination)),
 queued AS (INSERT INTO jobs(tenant_id,kind,traceparent) SELECT $1,'delivery',$11 FROM planned RETURNING id),
 numbered AS (SELECT id,row_number() OVER () AS n FROM queued)
 INSERT INTO deliveries(tenant_id,notification_id,channel,destination,job_id,updated_at)
 SELECT $1,p.id,p.channel,p.destination,q.id,$2 FROM planned p JOIN numbered q USING(n)`,
		tenant, now, columns[0], columns[1], columns[2], columns[3], columns[4], columns[5], channels, destinations, telemetry.Traceparent(ctx))
	return err
}

// chosen lists the tenant's destinations that the deployment still approves.
func chosen(ctx context.Context, tx pgx.Tx, tenant string) (channels, destinations []string, err error) {
	var refs []string
	err = tx.QueryRow(ctx, `SELECT settings->'destinationRefs' FROM case_policies WHERE tenant_id=$1`, tenant).Scan(&refs)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, err
	}
	for _, ref := range refs {
		if site, err := sites.Find(sites.Notify, tenant, ref); err == nil {
			channels, destinations = append(channels, site.Kind), append(destinations, ref)
		}
	}
	return channels, destinations, nil
}

// Delivery is one pending notice on one outside channel.
type Delivery struct {
	Message
	ID string
	// Prior counts the attempts of this round, Last those of every round.
	Prior, Last int
	channel     string
	site        sites.Site
}

func (d Delivery) Channel() string { return d.channel }

// Load reads the delivery of a job and decides again whether it may leave. The
// answer holds only for the transaction that asked, so ask right before sending.
// It returns pgx.ErrNoRows when nothing is pending.
func Load(ctx context.Context, tx pgx.Tx, tenant string, job int64) (d Delivery, allowed bool, err error) {
	var destination string
	err = tx.QueryRow(ctx, `SELECT d.id,d.channel,d.destination,n.id,n.kind,n.case_id,'CS-'||lpad(c.number::text,greatest(6,length(c.number::text)),'0'),
  n.recipient_id,n.title,n.created_at,coalesce(a.email,''),x.last,x.last-d.round_from,
  EXISTS(SELECT FROM case_policies p WHERE p.tenant_id=$1 AND p.settings->'destinationRefs' ? d.destination)
  AND EXISTS(SELECT FROM memberships m JOIN member_teams t ON (t.tenant_id,t.member_id)=(m.tenant_id,m.id)
   WHERE m.tenant_id=$1 AND m.principal_id=n.recipient_id AND m.active AND t.team_id=c.team_id
   AND (c.system_id IS NULL OR EXISTS(SELECT FROM team_systems s
     WHERE (s.tenant_id,s.team_id,s.system_id)=(c.tenant_id,c.team_id,c.system_id)))
   AND EXISTS(SELECT FROM member_roles r WHERE (r.tenant_id,r.member_id)=(m.tenant_id,m.id)
     AND r.role_id IN ('support','support_lead','engineer','engineering_lead')))
  AND CASE n.kind
   WHEN 'incident_fixed' THEN EXISTS(SELECT FROM incidents i JOIN incident_cases l ON (l.tenant_id,l.incident_id)=(i.tenant_id,i.id)
     WHERE i.tenant_id=$1 AND i.id=n.incident_id AND i.status='fixed' AND l.case_id=c.id)
   WHEN 'case_assigned' THEN c.owner_id IS NOT DISTINCT FROM n.recipient_id
   ELSE coalesce(c.owner_id,c.creator_id)=n.recipient_id AND EXISTS(SELECT FROM (VALUES (1)) one`+openClocks+`
     WHERE `+clockOpen+` AND n.event_key=n.kind||':'||`+clockKey+`) END
 FROM deliveries d JOIN notifications n ON (n.tenant_id,n.id)=(d.tenant_id,d.notification_id)
 JOIN case_files c ON (c.tenant_id,c.id)=(n.tenant_id,n.case_id)
 JOIN directory a ON (a.tenant_id,a.principal_id)=(n.tenant_id,n.recipient_id)
 CROSS JOIN LATERAL (SELECT coalesce(max(ordinal),0) AS last FROM delivery_attempts
   WHERE (tenant_id,delivery_id)=(d.tenant_id,d.id)) x
 WHERE d.tenant_id=$1 AND d.job_id=$2 AND d.state='pending'`, tenant, job).
		Scan(&d.ID, &d.channel, &destination, &d.EventID, &d.Kind, &d.CaseID, &d.CaseNumber, &d.RecipientID, &d.Title, &d.At,
			&d.address, &d.Last, &d.Prior, &allowed)
	if err != nil || !allowed {
		return d, false, err
	}
	site, err := sites.Find(sites.Notify, tenant, destination)
	d.site = site
	return d, err == nil && site.Kind == d.channel, nil
}
