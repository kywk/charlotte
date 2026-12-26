package cases

import (
	"cmp"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"charlotte/internal/investigation"
	"charlotte/internal/sla"

	"github.com/jackc/pgx/v5"
)

func (s *server) registerMetrics() {
	s.handle("GET /api/v1/metrics", readMetrics)
	s.handle("GET /api/v1/metrics/cases", listMetricCases)
	s.handle("GET /api/v1/audit", listAudit)
}

const (
	onTime = "on_time"
	late   = "late"
	notDue = "not_due"
)

type metricCase struct {
	CaseID          string    `json:"caseId"`
	Number          string    `json:"number"`
	Bucket          string    `json:"bucket"`
	SystemID        string    `json:"systemId,omitempty"`
	TeamID          string    `json:"teamId"`
	ReceivedAt      time.Time `json:"receivedAt"`
	IncidentIDs     []string  `json:"incidentIds"`
	Reopened        int       `json:"reopened"`
	HandlingMinutes *int64    `json:"handlingMinutes,omitempty"`
	FirstReply      string    `json:"firstReply"`
	Resolution      string    `json:"resolution"`
	number          int64
}

type metric struct {
	Bucket          string `json:"bucket"`
	Measure         string `json:"measure"`
	Cases           int    `json:"cases"`
	Incidents       int    `json:"incidents"`
	Eligible        int    `json:"eligible"`
	OnTime          int    `json:"onTime"`
	HandlingMinutes *int64 `json:"handlingMinutes,omitempty"`
	Resolved        *int   `json:"resolved,omitempty"`
	Reopened        *int   `json:"reopened,omitempty"`
}

func (m *metric) count(state string) {
	m.Cases++
	if state != notDue {
		m.Eligible++
	}
	if state == onTime {
		m.OnTime++
	}
}

// caseRound is the state of the clocks when it ended, or now for the current one.
type caseRound struct {
	PeriodStart, FirstDue, ResolutionDue   time.Time
	WaitingSince, FirstReplyAt, ResolvedAt *time.Time
	Calendar                               *sla.Calendar
	waits                                  []sla.Interval
}

type caseMoment struct {
	At     time.Time
	Action string
	Round  caseRound
}

// punctual agrees with the due filter of the case list on what is overdue.
func (r caseRound) punctual(due time.Time, done *time.Time, now time.Time) string {
	if done != nil {
		if done.After(due) {
			return late
		}
		return onTime
	}
	if r.WaitingSince != nil && r.Calendar.PauseOnWaiting {
		now = *r.WaitingSince
	}
	if due.After(now) {
		return notDue
	}
	return late
}

// rounds replays the history. Only the current round may still change, so its
// clocks come from the case itself.
func rounds(history []caseMoment, current caseRound) []caseRound {
	var all []caseRound
	for i, m := range history {
		if i == 0 || m.Action == "reopen" {
			if m.Round.Calendar == nil {
				m.Round.Calendar = current.Calendar
			}
			all = append(all, m.Round)
			continue
		}
		last := &all[len(all)-1]
		m.Round.Calendar, m.Round.waits = last.Calendar, last.waits
		if last.WaitingSince != nil && m.Round.WaitingSince == nil {
			m.Round.waits = append(m.Round.waits, sla.Interval{From: *last.WaitingSince, To: m.At})
		}
		*last = m.Round
	}
	if len(all) == 0 {
		return []caseRound{current}
	}
	current.waits = all[len(all)-1].waits
	all[len(all)-1] = current
	return all
}

func (c *metricCase) measure(all []caseRound, now time.Time) {
	c.FirstReply, c.Resolution = onTime, onTime
	// Late in any round stays late. Otherwise the current round decides.
	worst := func(state *string, next string) {
		if *state != late {
			*state = next
		}
	}
	var worked time.Duration
	for _, r := range all {
		worst(&c.FirstReply, r.punctual(r.FirstDue, r.FirstReplyAt, now))
		worst(&c.Resolution, r.punctual(r.ResolutionDue, r.ResolvedAt, now))
		if r.ResolvedAt != nil {
			worked += r.Calendar.Worked(r.PeriodStart, *r.ResolvedAt, r.waits)
		}
	}
	c.Reopened = len(all) - 1
	if all[len(all)-1].ResolvedAt != nil {
		minutes := int64(worked / time.Minute)
		c.HandlingMinutes = &minutes
	}
}

type metricFilter struct {
	system, team, bucket string
	from, to             time.Time
	zone                 *time.Location
}

func bounds(v url.Values) (from, to *time.Time, err error) {
	for key, value := range map[string]**time.Time{"from": &from, "to": &to} {
		if v.Has(key) {
			t, err := time.Parse(time.RFC3339, v.Get(key))
			if err != nil {
				return nil, nil, fail(400, "invalid_time")
			}
			*value = &t
		}
	}
	return from, to, nil
}

// metricPage pins the instant of the first page. Otherwise the default range
// and open deadlines would move between pages.
func (q *request) metricPage() (after int64, limit int, err error) {
	raw, limit, err := q.page()
	if err != nil || raw == "" {
		return 0, limit, err
	}
	position, at, _ := strings.Cut(raw, "@")
	after, err = strconv.ParseInt(position, 10, 64)
	if err == nil {
		q.now, err = time.Parse(time.RFC3339Nano, at)
	}
	if err != nil {
		return 0, 0, fail(400, "invalid_cursor")
	}
	return after, limit, nil
}

func (q *request) metricCursor(position int64) string {
	return q.cursor(strconv.FormatInt(position, 10) + "@" + q.now.Format(time.RFC3339Nano))
}

func (q *request) metricFilter() (metricFilter, error) {
	const day = 24 * time.Hour
	v := q.r.URL.Query()
	f := metricFilter{system: v.Get("systemId"), team: v.Get("teamId"), bucket: cmp.Or(v.Get("bucket"), "day")}
	if !slices.Contains([]string{"day", "week", "month"}, f.bucket) {
		return f, fail(400, "invalid_bucket")
	}
	p, err := q.policy()
	if err != nil {
		return f, err
	}
	if f.zone, err = time.LoadLocation(p.Settings.Calendar.TimeZone); err != nil {
		return f, err
	}
	f.to = q.now
	if v.Has("to") {
		if f.to, err = f.instant(v.Get("to")); err != nil {
			return f, err
		}
	}
	f.from = f.to.Add(-30 * day)
	if v.Has("from") {
		if f.from, err = f.instant(v.Get("from")); err != nil {
			return f, err
		}
	}
	if v.Has("days") {
		n, err := strconv.Atoi(v.Get("days"))
		if err != nil || n < 1 || n > 366 || v.Has("from") || v.Has("to") {
			return f, fail(400, "invalid_range")
		}
		y, m, d := q.now.In(f.zone).Date()
		f.from = time.Date(y, m, d-n+1, 0, 0, 0, 0, f.zone)
	}
	// Counted in calendar days, because a change of the clocks makes some longer.
	if !f.from.Before(f.to) || f.from.In(f.zone).AddDate(0, 0, 366).Before(f.to) {
		return f, fail(400, "invalid_range")
	}
	return f, nil
}

// instant reads a time, or a date as its first moment at the site.
func (f metricFilter) instant(value string) (time.Time, error) {
	if t, err := time.ParseInLocation(time.DateOnly, value, f.zone); err == nil {
		return t, nil
	}
	t, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return t, fail(400, "invalid_time")
	}
	return t, nil
}

func (f metricFilter) key(t time.Time) string {
	y, m, d := t.In(f.zone).Date()
	switch f.bucket {
	case "week":
		d -= (int(t.In(f.zone).Weekday()) + 6) % 7
	case "month":
		d = 1
	}
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
}

// eachMetricCase is the only place that evaluates cases, so the totals and their
// details cannot disagree. A limit of 0 reads the whole range.
func (q *request) eachMetricCase(f metricFilter, before int64, limit int, visit func(metricCase)) error {
	rows, err := q.tx.Query(q.ctx, `SELECT c.id,c.number,coalesce(c.system_id,''),c.team_id,c.received_at,
 c.period_start,c.calendar,c.first_due,c.resolution_due,c.waiting_since,c.first_reply_at,c.resolved_at,
 ARRAY(SELECT incident_id FROM incident_cases l WHERE (l.tenant_id,l.case_id)=(c.tenant_id,c.id) ORDER BY incident_id),
 (SELECT coalesce(jsonb_agg(jsonb_build_object('at',e.at,'action',e.action,'round',e.details) ORDER BY e.version),'[]')
  FROM case_events e WHERE (e.tenant_id,e.case_id)=(c.tenant_id,c.id))
 FROM case_files c WHERE `+caseScope+` AND ($3='' OR c.system_id=$3) AND ($4='' OR c.team_id=$4)
 AND c.received_at>=$5 AND c.received_at<$6 AND ($7::bigint=0 OR c.number<$7)
 ORDER BY c.number DESC LIMIT nullif($8::bigint,0)`, q.actor.TenantID, q.actor.TeamIDs, f.system, f.team, f.from, f.to, before, limit)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var c metricCase
		var r caseRound
		var history []caseMoment
		err := rows.Scan(&c.CaseID, &c.number, &c.SystemID, &c.TeamID, &c.ReceivedAt, &r.PeriodStart, &r.Calendar,
			&r.FirstDue, &r.ResolutionDue, &r.WaitingSince, &r.FirstReplyAt, &r.ResolvedAt, &c.IncidentIDs, &history)
		if err != nil {
			return err
		}
		c.Bucket = f.key(c.ReceivedAt)
		c.measure(rounds(history, r), q.now)
		visit(c)
	}
	return rows.Err()
}

func listMetricCases(q *request) (result, error) {
	before, limit, err := q.metricPage()
	if err != nil {
		return result{}, err
	}
	f, err := q.metricFilter()
	if err != nil {
		return result{}, err
	}
	items := make([]metricCase, 0, limit+1)
	err = q.eachMetricCase(f, before, limit+1, func(c metricCase) {
		c.Number = fmt.Sprintf("CS-%06d", c.number)
		items = append(items, c)
	})
	if err != nil {
		return result{}, err
	}
	page := map[string]any{}
	if len(items) > limit {
		items = items[:limit]
		page["nextCursor"] = q.metricCursor(items[limit-1].number)
	}
	page["items"] = items
	return result{status: 200, data: page}, nil
}

// Keep only the two measures and distinct incident IDs per bucket, even
// when the requested date range contains many thousands of cases.
type metricBuckets map[string]*metricPair

type metricPair struct {
	first, resolution metric
	minutes           int64
	resolved          int
	reopened          int
	incidents         map[string]bool
}

func (buckets metricBuckets) add(c metricCase) {
	b := buckets[c.Bucket]
	if b == nil {
		b = &metricPair{first: metric{Bucket: c.Bucket, Measure: "first_reply"},
			resolution: metric{Bucket: c.Bucket, Measure: "resolution"}, incidents: map[string]bool{}}
		b.resolution.HandlingMinutes, b.resolution.Resolved, b.resolution.Reopened = &b.minutes, &b.resolved, &b.reopened
		buckets[c.Bucket] = b
	}
	b.first.count(c.FirstReply)
	b.resolution.count(c.Resolution)
	b.reopened += c.Reopened
	if c.HandlingMinutes != nil {
		b.minutes += *c.HandlingMinutes
		b.resolved++
	}
	for _, id := range c.IncidentIDs {
		b.incidents[id] = true
	}
}

// Each bucket emits first reply then resolution, oldest bucket first.
func (buckets metricBuckets) items() []metric {
	keys := slices.Sorted(maps.Keys(buckets))
	items := make([]metric, 0, 2*len(keys))
	for _, key := range keys {
		b := buckets[key]
		b.first.Incidents, b.resolution.Incidents = len(b.incidents), len(b.incidents)
		items = append(items, b.first, b.resolution)
	}
	return items
}

func readMetrics(q *request) (result, error) {
	offset, limit, err := q.metricPage()
	if err != nil {
		return result{}, err
	}
	f, err := q.metricFilter()
	if err != nil {
		return result{}, err
	}
	buckets := metricBuckets{}
	if err := q.eachMetricCase(f, 0, 0, buckets.add); err != nil {
		return result{}, err
	}
	items := buckets.items()
	items = items[min(int(offset), len(items)):]
	page := map[string]any{"from": f.from.UTC(), "to": f.to.UTC(), "timeZone": f.zone.String()}
	if len(items) > limit {
		items = items[:limit]
		page["nextCursor"] = q.metricCursor(offset + int64(limit))
	}
	if investigation.FaultEnabled(q.actor.TenantID) {
		var stats map[string]any
		err = q.tx.QueryRow(q.ctx, `WITH sent AS (
 SELECT c.id,c.received_at,p.correct,min(d.sent_at) AS sent_at
 FROM case_files c JOIN fault_pages p ON p.tenant_id=c.tenant_id AND p.case_id=c.id
 LEFT JOIN fault_dispatches d ON d.tenant_id=p.tenant_id AND d.page_id=p.id
 WHERE `+caseScope+` AND ($3='' OR c.system_id=$3) AND ($4='' OR c.team_id=$4)
 AND c.received_at>=$5 AND c.received_at<$6 GROUP BY c.id,c.received_at,p.id,p.correct),
 first_correct AS (SELECT id,min(extract(epoch FROM sent_at-received_at)) AS elapsed FROM sent WHERE correct GROUP BY id)
 SELECT jsonb_build_object('correct',count(*) FILTER(WHERE correct),'wrong',count(*) FILTER(WHERE NOT correct),
 'undecided',count(*) FILTER(WHERE correct IS NULL AND sent_at IS NOT NULL),'unsent',count(*) FILTER(WHERE sent_at IS NULL),
 'p90Seconds',(SELECT percentile_cont(0.9) WITHIN GROUP(ORDER BY elapsed) FROM first_correct)) FROM sent`,
			q.actor.TenantID, q.actor.TeamIDs, f.system, f.team, f.from, f.to).Scan(&stats)
		if err != nil {
			return result{}, err
		}
		page["paging"] = stats
	}
	page["items"] = items
	return result{status: 200, data: page}, nil
}

type auditEntry struct {
	ID         string    `json:"id"`
	At         time.Time `json:"at"`
	ActorID    string    `json:"actorId,omitempty"`
	Action     string    `json:"action"`
	ResourceID string    `json:"resourceId,omitempty"`
	Result     string    `json:"result"`
}

func listAudit(q *request) (result, error) {
	after, limit, err := q.page()
	if err != nil {
		return result{}, err
	}
	v := q.r.URL.Query()
	from, to, err := bounds(v)
	if err != nil {
		return result{}, err
	}
	// The cursor holds the time as well, because its entry may expire meanwhile.
	var id *int64
	var at *time.Time
	if after != "" {
		position, instant, _ := strings.Cut(after, "@")
		n, err := strconv.ParseInt(position, 10, 64)
		if err != nil {
			return result{}, fail(400, "invalid_cursor")
		}
		t, err := time.Parse(time.RFC3339Nano, instant)
		if err != nil {
			return result{}, fail(400, "invalid_cursor")
		}
		id, at = &n, &t
	}
	rows, err := q.tx.Query(q.ctx, `SELECT id::text,occurred_at,coalesce(principal_id,''),action,coalesce(resource_id,''),result
 FROM audit_events WHERE tenant_id=$1 AND ($2::timestamptz IS NULL OR occurred_at>=$2)
 AND ($3::timestamptz IS NULL OR occurred_at<$3) AND ($4='' OR resource_id=$4)
 AND ($5::timestamptz IS NULL OR (occurred_at,id)<($5,$6::bigint))
 ORDER BY audit_events.occurred_at DESC,audit_events.id DESC LIMIT $7`, q.actor.TenantID, from, to, v.Get("resourceId"), at, id, limit+1)
	if err != nil {
		return result{}, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[auditEntry])
	if err != nil {
		return result{}, err
	}
	page := map[string]any{}
	if len(items) > limit {
		items = items[:limit]
		last := items[limit-1]
		page["nextCursor"] = q.cursor(last.ID + "@" + last.At.Format(time.RFC3339Nano))
	}
	page["items"] = items
	return result{status: 200, data: page}, nil
}
