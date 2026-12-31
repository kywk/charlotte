package cases

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"charlotte/internal/notify"
	"charlotte/internal/phrase"
	"charlotte/internal/telemetry"

	"github.com/jackc/pgx/v5"
)

type notice struct {
	ID          string        `json:"id"`
	At          time.Time     `json:"at"`
	Kind        string        `json:"kind"`
	Title       string        `json:"title"`
	TitleCode   phrase.Code   `json:"titleCode,omitempty"`
	TitleParams phrase.Params `json:"titleParams,omitempty"`
	CaseID      string        `json:"caseId"`
	IncidentID  string        `json:"incidentId,omitempty"`
	Read        bool          `json:"read"`
}

type attempt struct {
	At         time.Time  `json:"at"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
	Outcome    string     `json:"outcome,omitempty"`
}

// delivery is for a member administrator, who may not read cases. It therefore
// names neither the case nor the title.
type delivery struct {
	ID             string    `json:"id"`
	NotificationID string    `json:"notificationId"`
	Kind           string    `json:"kind"`
	RecipientID    string    `json:"recipientId"`
	Channel        string    `json:"channel"`
	Destination    string    `json:"destination,omitempty"`
	State          string    `json:"state"`
	Attempts       []attempt `json:"attempts"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

func (s *server) registerNotifications() {
	s.handle("GET /api/v1/notifications", listNotifications)
	s.handle("GET /api/v1/notifications/summary", summarizeNotifications)
	s.handle("POST /api/v1/notifications/{id}/read", markRead)
	s.handle("GET /api/v1/deliveries", listDeliveries)
	s.handle("POST /api/v1/deliveries/{id}/retry", retryDelivery)
}

// newest pages through rows ordered by time descending, then ID.
func (q *request) newest() (before *time.Time, id string, limit int, err error) {
	after, limit, err := q.page()
	if err != nil || after == "" {
		return nil, "", limit, err
	}
	at, id, ok := strings.Cut(after, ":")
	micros, err := strconv.ParseInt(at, 10, 64)
	if err != nil || !ok {
		return nil, "", 0, fail(400, "invalid_cursor")
	}
	t := time.UnixMicro(micros)
	return &t, id, limit, nil
}

func (q *request) newestPage(items any, more bool, at time.Time, id string) result {
	page := map[string]any{"items": items}
	if more {
		page["nextCursor"] = q.cursor(strconv.FormatInt(at.UnixMicro(), 10) + ":" + id)
	}
	return result{status: 200, data: page}
}

const noticeColumns = `n.id,n.created_at,n.kind,n.title,n.case_id,coalesce(n.incident_id,''),n.read_at IS NOT NULL,split_part(n.event_key,':',2),c.number`

func scanNotice(row pgx.CollectableRow) (n notice, err error) {
	var clock string
	var number int64
	err = row.Scan(&n.ID, &n.At, &n.Kind, &n.Title, &n.CaseID, &n.IncidentID, &n.Read, &clock, &number)
	title := notify.Title(n.Kind, clock, number)
	n.TitleCode, n.TitleParams = title.Code, title.Params
	return n, err
}

func listNotifications(q *request) (result, error) {
	before, id, limit, err := q.newest()
	if err != nil {
		return result{}, err
	}
	rows, err := q.tx.Query(q.ctx, `SELECT `+noticeColumns+` FROM notifications n
 JOIN case_files c ON (c.tenant_id,c.id)=(n.tenant_id,n.case_id)
 WHERE `+caseScope+` AND n.recipient_id=$3
 AND ($4::timestamptz IS NULL OR n.created_at<$4 OR n.created_at=$4 AND n.id>$5)
 ORDER BY n.created_at DESC,n.id LIMIT $6`, q.actor.TenantID, q.actor.TeamIDs, q.actor.UserID, before, id, limit+1)
	if err != nil {
		return result{}, err
	}
	items, err := pgx.CollectRows(rows, scanNotice)
	if err != nil {
		return result{}, err
	}
	shown := items[:min(limit, len(items))]
	var last notice
	if len(shown) > 0 {
		last = shown[len(shown)-1]
	}
	return q.newestPage(shown, len(items) > limit, last.At, last.ID), nil
}

type noticeSummary struct {
	Unread int    `json:"unread"`
	Older  bool   `json:"older"`
	Newest string `json:"newest,omitempty"`
}

// summarizeNotifications answers the header's poll without sending the notices.
// Like the list it counts only what the reader may still see. Notices beyond
// the newest 200 are not counted, only reported as older.
func summarizeNotifications(q *request) (result, error) {
	const counted = 200
	var s noticeSummary
	err := q.tx.QueryRow(q.ctx, `SELECT count(*) FILTER (WHERE position<=$4 AND read_at IS NULL),
 count(*)>$4,coalesce(max(id) FILTER (WHERE position=1),'')
 FROM (SELECT n.id,n.read_at,row_number() OVER (ORDER BY n.created_at DESC,n.id) AS position FROM notifications n
 JOIN case_files c ON (c.tenant_id,c.id)=(n.tenant_id,n.case_id)
 WHERE `+caseScope+` AND n.recipient_id=$3 ORDER BY n.created_at DESC,n.id LIMIT $4+1) recent`,
		q.actor.TenantID, q.actor.TeamIDs, q.actor.UserID, counted).Scan(&s.Unread, &s.Older, &s.Newest)
	return result{status: 200, data: s}, err
}

func (q *request) emptyBody() error {
	if !intakeID.MatchString(q.r.PathValue("id")) {
		return fail(400, "invalid_id")
	}
	return q.decode(&struct{}{})
}

func markRead(q *request) (result, error) {
	if err := q.emptyBody(); err != nil {
		return result{}, err
	}
	rows, err := q.tx.Query(q.ctx, `UPDATE notifications n SET read_at=coalesce(n.read_at,$5) FROM case_files c
 WHERE `+caseScope+` AND (c.tenant_id,c.id)=(n.tenant_id,n.case_id) AND n.recipient_id=$3 AND n.id=$4
 RETURNING `+noticeColumns, q.actor.TenantID, q.actor.TeamIDs, q.actor.UserID, q.r.PathValue("id"), q.now)
	if err != nil {
		return result{}, err
	}
	n, err := pgx.CollectExactlyOneRow(rows, scanNotice)
	return result{status: 200, data: n}, err
}

const selectDelivery = `SELECT d.id,d.notification_id,n.kind,n.recipient_id,d.channel,d.destination,d.state,
 (SELECT coalesce(jsonb_agg(jsonb_strip_nulls(jsonb_build_object('at',a.started_at,'finishedAt',a.finished_at,'outcome',a.outcome))
   ORDER BY a.ordinal),'[]') FROM delivery_attempts a WHERE (a.tenant_id,a.delivery_id)=(d.tenant_id,d.id)),d.updated_at
 FROM deliveries d JOIN notifications n ON (n.tenant_id,n.id)=(d.tenant_id,d.notification_id) WHERE d.tenant_id=$1`

func listDeliveries(q *request) (result, error) {
	v := q.r.URL.Query()
	if !slices.Contains([]string{"", "pending", "delivered", "failed", "cancelled"}, v.Get("state")) {
		return result{}, fail(400, "invalid_state")
	}
	if !slices.Contains([]string{"", "inbox", "email", "webhook"}, v.Get("channel")) {
		return result{}, fail(400, "invalid_channel")
	}
	before, id, limit, err := q.newest()
	if err != nil {
		return result{}, err
	}
	rows, err := q.tx.Query(q.ctx, selectDelivery+` AND ($2='' OR d.state=$2) AND ($3='' OR d.channel=$3)
 AND ($4::timestamptz IS NULL OR d.updated_at<$4 OR d.updated_at=$4 AND d.id>$5)
 ORDER BY d.updated_at DESC,d.id LIMIT $6`, q.actor.TenantID, v.Get("state"), v.Get("channel"), before, id, limit+1)
	if err != nil {
		return result{}, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[delivery])
	if err != nil {
		return result{}, err
	}
	shown := items[:min(limit, len(items))]
	var last delivery
	if len(shown) > 0 {
		last = shown[len(shown)-1]
	}
	return q.newestPage(shown, len(items) > limit, last.UpdatedAt, last.ID), nil
}

// retryDelivery starts another round and keeps the earlier attempts. The worker
// checks approval and access again before it sends.
func retryDelivery(q *request) (result, error) {
	if err := q.emptyBody(); err != nil {
		return result{}, err
	}
	tenant, id := q.actor.TenantID, q.r.PathValue("id")
	var retryable bool
	err := q.tx.QueryRow(q.ctx, `SELECT state='failed' AND channel<>'inbox' FROM deliveries
 WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, tenant, id).Scan(&retryable)
	if err != nil {
		return result{}, err
	}
	if !retryable {
		return result{}, fail(409, "not_retryable")
	}
	_, err = q.tx.Exec(q.ctx, `WITH queued AS (INSERT INTO jobs(tenant_id,kind,traceparent) VALUES($1,'delivery',$3) RETURNING id)
 UPDATE deliveries d SET state='pending',job_id=queued.id,updated_at=clock_timestamp(),
  round_from=(SELECT coalesce(max(ordinal),0) FROM delivery_attempts WHERE tenant_id=$1 AND delivery_id=$2)
 FROM queued WHERE d.tenant_id=$1 AND d.id=$2`, tenant, id, telemetry.Traceparent(q.ctx))
	if err != nil {
		return result{}, err
	}
	rows, err := q.tx.Query(q.ctx, selectDelivery+" AND d.id=$2", tenant, id)
	if err != nil {
		return result{}, err
	}
	d, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[delivery])
	return result{status: 202, data: d}, err
}
