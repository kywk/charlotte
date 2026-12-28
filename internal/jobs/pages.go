package jobs

import (
	"context"
	"errors"
	"fmt"
	"time"

	"charlotte/internal/investigation"
	"charlotte/internal/routing"
	"charlotte/internal/telemetry"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Never replay missed levels in a burst. A final unanswered level has one
// additional response window, after which coordination becomes manual.
func pageLevel(start, now time.Time, minutes []int) (int, time.Time) {
	if len(minutes) == 0 {
		return 0, start.Add(5 * time.Minute)
	}
	level := -1
	for i, m := range minutes {
		deadline := start.Add(time.Duration(m) * time.Minute)
		if now.Before(deadline) {
			return level, deadline
		}
		level = i
	}
	return level, start.Add(time.Duration(minutes[level]+5) * time.Minute)
}
func (j job) page(ctx context.Context, db *pgxpool.Pool) error {
	return j.transact(ctx, db, func(tx pgx.Tx) error {
		var id, team, caseID, caseTeam, system, run string
		var version, number, revision int64
		var confirmed time.Time
		var minutes []int
		var prior int
		var valid bool
		var scope investigation.Scope
		var node investigation.CallNode
		err := tx.QueryRow(ctx, `SELECT p.id,p.team_id,p.case_id,c.team_id,coalesce(c.system_id,''),p.run_id,p.directory_version,
 c.number,p.revision,p.confirmed_at,p.minutes,p.level,coalesce(i.scope,'{}'),
 coalesce((SELECT n FROM jsonb_array_elements(i.report->'Faults'->-1->'nodes') n WHERE n->>'id'=p.target),'{}'),
 (i.purged_at IS NULL AND i.progress='completed' AND jsonb_array_length(i.report->'Faults')=p.revision
 AND NOT EXISTS(SELECT FROM investigations newer WHERE newer.tenant_id=p.tenant_id AND newer.case_id=c.id AND newer.revision>i.revision)
 AND (c.system_id IS NULL OR EXISTS(SELECT FROM team_systems t WHERE t.tenant_id=c.tenant_id AND t.team_id=c.team_id AND t.system_id=c.system_id))
 AND (p.incident_id IS NULL AND c.status NOT IN ('closed','resolved') OR EXISTS(
 SELECT FROM incident_cases l JOIN incidents x ON x.tenant_id=l.tenant_id AND x.id=l.incident_id
 WHERE l.tenant_id=p.tenant_id AND l.incident_id=p.incident_id AND l.case_id=c.id AND x.status<>'fixed')))
 FROM fault_pages p JOIN case_files c ON c.tenant_id=p.tenant_id AND c.id=p.case_id
 JOIN investigations i ON i.tenant_id=p.tenant_id AND i.id=p.run_id AND i.case_id=p.case_id
 WHERE p.tenant_id=$1 AND p.job_id=$2 AND p.state IN ('pending','waiting') FOR UPDATE OF p`, j.tenant, j.id).
			Scan(&id, &team, &caseID, &caseTeam, &system, &run, &version, &number, &revision, &confirmed, &minutes, &prior, &scope, &node, &valid)
		if errors.Is(err, pgx.ErrNoRows) {
			return j.finish(ctx, tx, "completed")
		}
		if err != nil {
			return err
		}
		manual := func() error {
			_, err := tx.Exec(ctx, `UPDATE fault_pages SET state='manual',version=version+1 WHERE tenant_id=$1 AND id=$2`, j.tenant, id)
			if err != nil {
				return err
			}
			return j.finish(ctx, tx, "completed")
		}
		now := time.Now().UTC()
		level, next := pageLevel(confirmed, now, minutes)
		if !valid || !investigation.FaultEnabled(j.tenant) || !next.After(now) || j.generation > int64(len(minutes)+5) {
			return manual()
		}
		if level <= prior {
			return j.again(ctx, tx, next.Sub(now))
		}
		sources, err := investigation.Sources(ctx, tx, j.tenant, caseTeam, system)
		if err != nil {
			return err
		}
		if !scope.Same(investigation.NewScope(caseTeam, system, sources, scope.Limits)) {
			return manual()
		}
		d, err := routing.Load(ctx, tx, j.tenant)
		if err != nil {
			return err
		}
		// A scheduled responsibility change can take effect without a new revision.
		rule, matched := d.Match(node.Environment, node.Operation, node.Service, system, now)
		if node.ID == "" || !matched || rule.Team != team {
			return manual()
		}
		shift, ok := d.Duty(team, level, now)
		if d.Version != version || !ok {
			return manual()
		}
		recipient, err := routing.Eligible(ctx, tx, j.tenant, team, caseTeam, shift.Member)
		if err != nil {
			return err
		}
		if recipient == "" {
			return manual()
		}
		// The private inbox, dispatch receipt and lease advance commit atomically.
		// Tenant-wide webhooks and email lists are deliberately excluded.
		key := fmt.Sprintf("page:%s:%d", id, level)
		_, err = tx.Exec(ctx, `WITH n AS (
 INSERT INTO notifications(tenant_id,event_key,kind,case_id,recipient_id,title,created_at)
 VALUES($1,$2,'fault_page',$3,$4,$5,$6) RETURNING id),
 delivery AS (INSERT INTO deliveries(tenant_id,notification_id,channel,state,updated_at)
 SELECT $1,id,'inbox','delivered',$6 FROM n)
 INSERT INTO fault_dispatches(tenant_id,page_id,level,recipient,notification_id,sent_at)
 SELECT $1,$7,$8,$4,id,$6 FROM n`, j.tenant, key, caseID, recipient, fmt.Sprintf("CS-%06d 故障通報，請登入認領", number), now, id, level)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE fault_pages SET state='waiting',level=$3,version=version+1 WHERE tenant_id=$1 AND id=$2`, j.tenant, id, level)
		if err != nil {
			return err
		}
		j.committed(func() { telemetry.PageElapsed("sent", now.Sub(confirmed)) })
		return j.again(ctx, tx, time.Until(next))
	})
}
