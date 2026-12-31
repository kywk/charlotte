package jobs

import (
	"context"
	"errors"
	"slices"
	"time"

	"charlotte/internal/files"
	"charlotte/internal/phrase"
	"charlotte/internal/retention"
	"charlotte/internal/telemetry"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	purgeInterval = time.Hour
	// Resources per category in one transaction. A full batch runs the job again at once.
	purgeBatch = 200
	auditBatch = 5000
	// An unreachable store must not be asked for every file in turn.
	maxStoreFailures = 5
)

// purgeStep clears one batch. It returns the resources to record in the audit
// trail, which never repeats their content, and whether more may be waiting.
type purgeStep struct {
	category string
	run      func(context.Context, pgx.Tx, string, time.Time) (ids []string, more bool, err error)
}

// purgeExpired clears every category on its own, so a failure in one does not
// keep the others. Returning an error repeats the job after a short delay.
func (j job) purgeExpired(ctx context.Context, db *pgxpool.Pool) error {
	var failed error
	more := false
	apply := func(steps ...purgeStep) error {
		for _, step := range steps {
			var full bool
			err := j.held(ctx, db, func(tx pgx.Tx) error {
				cutoff, ok, err := j.cutoff(ctx, tx, step.category)
				if err != nil || !ok {
					return err
				}
				var ids []string
				if ids, full, err = step.run(ctx, tx, j.tenant, cutoff); err != nil {
					return err
				}
				return j.recordPurge(ctx, tx, step.category, ids)
			})
			if errors.Is(err, ErrLeaseLost) || ctx.Err() != nil {
				return errors.Join(err, ctx.Err())
			}
			if err != nil {
				telemetry.PurgeFailed(step.category)
			}
			failed = errors.Join(failed, err)
			more = more || err == nil && full
		}
		return nil
	}
	// Files go before the case that owns them. A case waits until all are gone.
	if err := apply(purgeStep{"draft", purgeDrafts}, purgeStep{"draft", purgeDraftReceipts},
		purgeStep{"attachment", expireAttachments}, purgeStep{"case", expireCaseAttachments}); err != nil {
		return err
	}
	full, err := j.purgeFiles(ctx, db)
	if errors.Is(err, ErrLeaseLost) || ctx.Err() != nil {
		return errors.Join(err, ctx.Err())
	}
	if err != nil {
		telemetry.PurgeFailed("file")
	}
	failed, more = errors.Join(failed, err), more || full
	if full, err = purgeUploads(ctx, db, j.tenant, j.generation); ctx.Err() != nil {
		return errors.Join(err, ctx.Err())
	}
	if err != nil {
		telemetry.PurgeFailed("file")
	}
	failed, more = errors.Join(failed, err), more || full
	err = apply(purgeStep{"case", purgeCases}, purgeStep{"contact", purgeContacts}, purgeStep{"evidence", purgeEvidence},
		purgeStep{"analysis", purgeAnalyses}, purgeStep{"knowledge", purgeReviewed}, purgeStep{"proposal", purgeProposed}, purgeStep{"audit", purgeAudit})
	if err = errors.Join(failed, err); err != nil {
		return err
	}
	return j.transact(ctx, db, func(tx pgx.Tx) error {
		if more {
			return j.again(ctx, tx, 0)
		}
		return j.again(ctx, tx, purgeInterval)
	})
}

// held runs fn in a transaction that only commits while this worker owns the job.
func (j job) held(ctx context.Context, db *pgxpool.Pool, fn func(pgx.Tx) error) error {
	return j.transact(ctx, db, func(tx pgx.Tx) error {
		if err := checkLease(tx.Exec(ctx, "SELECT FROM jobs"+owned+" FOR UPDATE", j.tenant, j.id, j.worker, j.generation)); err != nil {
			return err
		}
		return fn(tx)
	})
}

// cutoff returns false when the category has no period or the deployment no
// longer approves it. A withdrawn approval is recorded once, not every hour.
func (j job) cutoff(ctx context.Context, tx pgx.Tx, category string) (time.Time, bool, error) {
	var days *int
	err := tx.QueryRow(ctx, `SELECT (settings->'retentionDays'->>$2)::int FROM case_policies WHERE tenant_id=$1 FOR SHARE`,
		j.tenant, category).Scan(&days)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && days == nil {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, err
	}
	if !retention.Allowed(j.tenant, map[string]int{category: *days}) {
		_, err := tx.Exec(ctx, `INSERT INTO audit_events(tenant_id,action,result) SELECT $1,$2,'denied'
 WHERE coalesce((SELECT result FROM audit_events WHERE tenant_id=$1 AND action=$2 AND principal_id IS NULL
  ORDER BY occurred_at DESC,id DESC LIMIT 1),'')<>'denied'`, j.tenant, "retention:"+category)
		return time.Time{}, false, err
	}
	return time.Now().UTC().AddDate(0, 0, -*days), true, nil
}

func (j job) recordPurge(ctx context.Context, tx pgx.Tx, category string, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := tx.Exec(ctx, `INSERT INTO audit_events(tenant_id,action,result,resource_id) SELECT $1,$2,'success',unnest($3::text[])`,
		j.tenant, "retention:"+category, ids)
	return err
}

func execAll(ctx context.Context, tx pgx.Tx, args []any, statements ...string) error {
	for _, sql := range statements {
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			return err
		}
	}
	return nil
}

func collect(ctx context.Context, tx pgx.Tx, sql string, args ...any) ([]string, error) {
	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// dropReceipts removes stored answers that mention a resource at any depth. A
// receipt repeats the whole case, so it would outlive what was cleared.
func dropReceipts(ctx context.Context, tx pgx.Tx, tenant string, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := tx.Exec(ctx, `DELETE FROM operation_keys WHERE tenant_id=$1 AND receipt_strings(result) && $2`, tenant, ids)
	return err
}

func purgeDrafts(ctx context.Context, tx pgx.Tx, tenant string, cutoff time.Time) ([]string, bool, error) {
	ids, err := collect(ctx, tx, `SELECT id FROM drafts WHERE tenant_id=$1 AND updated_at<$2
 ORDER BY updated_at,id LIMIT $3 FOR UPDATE SKIP LOCKED`, tenant, cutoff, purgeBatch)
	if err != nil || len(ids) == 0 {
		return nil, false, err
	}
	err = execAll(ctx, tx, []any{tenant, ids},
		`UPDATE attachments SET state='expired',draft_id=NULL WHERE tenant_id=$1 AND draft_id=ANY($2)`,
		`DELETE FROM drafts WHERE tenant_id=$1 AND id=ANY($2)`)
	return ids, len(ids) == purgeBatch, errors.Join(err, dropReceipts(ctx, tx, tenant, ids))
}

// purgeDraftReceipts covers drafts that were discarded or became a case. Their
// row is gone, but the receipt still holds the text.
func purgeDraftReceipts(ctx context.Context, tx pgx.Tx, tenant string, cutoff time.Time) ([]string, bool, error) {
	ids, err := collect(ctx, tx, `DELETE FROM operation_keys k WHERE (tenant_id,principal_id,operation,key) IN (
  SELECT o.tenant_id,o.principal_id,o.operation,o.key FROM operation_keys o
  WHERE o.tenant_id=$1 AND o.created_at<$2 AND o.operation IN ('POST /api/v1/drafts','PUT /api/v1/drafts/{id}')
  AND NOT EXISTS(SELECT FROM drafts d WHERE d.tenant_id=o.tenant_id AND d.id=o.result->'Data'->>'id')
  ORDER BY o.created_at LIMIT $3)
 RETURNING coalesce(result->'Data'->>'id','')`, tenant, cutoff, purgeBatch)
	more := len(ids) == purgeBatch
	slices.Sort(ids)
	return slices.Compact(ids), more, err
}

func expireAttachments(ctx context.Context, tx pgx.Tx, tenant string, cutoff time.Time) ([]string, bool, error) {
	tag, err := tx.Exec(ctx, `UPDATE attachments SET state='expired' WHERE tenant_id=$1 AND id IN (
  SELECT id FROM attachments WHERE tenant_id=$1 AND created_at<$2 AND purged_at IS NULL AND state<>'expired'
  ORDER BY created_at,id LIMIT $3 FOR UPDATE SKIP LOCKED)`, tenant, cutoff, purgeBatch)
	return nil, tag.RowsAffected() == purgeBatch, err
}

func expireCaseAttachments(ctx context.Context, tx pgx.Tx, tenant string, cutoff time.Time) ([]string, bool, error) {
	tag, err := tx.Exec(ctx, `UPDATE attachments SET state='expired' WHERE tenant_id=$1 AND id IN (
  SELECT a.id FROM attachments a JOIN case_files c ON (c.tenant_id,c.id)=(a.tenant_id,a.case_id)
  WHERE a.tenant_id=$1 AND c.status='closed' AND c.updated_at<$2 AND a.purged_at IS NULL AND a.state<>'expired'
  ORDER BY a.id LIMIT $3 FOR UPDATE OF a SKIP LOCKED)`, tenant, cutoff, purgeBatch)
	return nil, tag.RowsAffected() == purgeBatch, err
}

// purgeUploads removes files whose upload was cut off before it was recorded.
// An upload ends within minutes, so one this old is no longer running.
func purgeUploads(ctx context.Context, db *pgxpool.Pool, tenant string, generation int64) (bool, error) {
	rows, err := db.Query(ctx, `SELECT store_key FROM pending_uploads WHERE tenant_id=$1 AND started_at<now()-interval '1 hour'
 ORDER BY md5(store_key||$2::bigint) LIMIT $3`, tenant, generation, purgeBatch)
	if err != nil {
		return false, err
	}
	keys, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return false, err
	}
	store, err := files.Open()
	if err != nil {
		if len(keys) == 0 {
			err = nil // Attachments may be switched off.
		}
		return false, err
	}
	var failed error
	if t, ok := store.(files.Tidier); ok {
		failed = t.Tidy(ctx, time.Now().Add(-time.Hour))
	}
	streak := 0
	for _, key := range keys {
		// A retry of the same upload waits for this row, and stores its file afterwards.
		err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
			var used bool
			err := tx.QueryRow(ctx, `WITH gone AS (DELETE FROM pending_uploads
  WHERE tenant_id=$1 AND store_key=$2 AND started_at<now()-interval '1 hour' RETURNING store_key)
 SELECT EXISTS(SELECT FROM attachments a WHERE a.tenant_id=$1 AND a.store_key=gone.store_key AND a.purged_at IS NULL) FROM gone`,
				tenant, key).Scan(&used)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			if err != nil || used {
				return err
			}
			return store.Delete(ctx, key)
		})
		if err == nil {
			streak = 0
			continue
		}
		failed = errors.Join(failed, err)
		if streak++; streak == maxStoreFailures || ctx.Err() != nil {
			break
		}
	}
	return len(keys) == purgeBatch, failed
}

// purgeFiles needs no period: an attachment is only expired once its content has
// to go. The row is marked after the file is gone, and deleting twice is harmless.
func (j job) purgeFiles(ctx context.Context, db *pgxpool.Pool) (bool, error) {
	// The order changes with every run, so files that keep failing cannot block the rest.
	rows, err := db.Query(ctx, `SELECT id,store_key FROM attachments WHERE tenant_id=$1 AND state='expired' AND purged_at IS NULL
 ORDER BY md5(id||$2::bigint) LIMIT $3`, j.tenant, j.generation, purgeBatch)
	if err != nil {
		return false, err
	}
	type blob struct{ ID, Key string }
	waiting, err := pgx.CollectRows(rows, pgx.RowToStructByPos[blob])
	if err != nil || len(waiting) == 0 {
		return false, err
	}
	store, err := files.Open()
	if err != nil {
		return false, err
	}
	var gone []string
	var failed error
	streak := 0
	for _, b := range waiting {
		if err := store.Delete(ctx, b.Key); err != nil {
			failed = err
			if streak++; streak == maxStoreFailures || ctx.Err() != nil {
				break
			}
			continue
		}
		streak = 0
		gone = append(gone, b.ID)
	}
	if len(gone) > 0 {
		err = j.held(ctx, db, func(tx pgx.Tx) error {
			err := execAll(ctx, tx, []any{j.tenant, gone},
				`UPDATE recognitions SET clues=NULL WHERE tenant_id=$1 AND attachment_id=ANY($2) AND clues IS NOT NULL`)
			if err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `UPDATE attachments SET purged_at=clock_timestamp(),name=$3 WHERE tenant_id=$1 AND id=ANY($2)`,
				j.tenant, gone, phrase.New(phrase.FilePurged).Text())
			if err != nil {
				return err
			}
			if err = dropReceipts(ctx, tx, j.tenant, gone); err != nil {
				return err
			}
			return j.recordPurge(ctx, tx, "attachment", gone)
		})
	}
	return len(waiting) == purgeBatch, errors.Join(failed, err)
}

// expiredCases locks cases that were closed before the cutoff. Reopening one
// moves its updated_at, so work that goes on never loses data.
func expiredCases(ctx context.Context, tx pgx.Tx, tenant string, cutoff time.Time, condition string) ([]string, error) {
	return collect(ctx, tx, `SELECT c.id FROM case_files c WHERE c.tenant_id=$1 AND c.status='closed' AND c.updated_at<$2
 AND `+condition+` ORDER BY c.updated_at,c.id LIMIT $3 FOR UPDATE OF c SKIP LOCKED`, tenant, cutoff, purgeBatch)
}

// caseReceipts also covers the drafts these cases came from.
func caseReceipts(ctx context.Context, tx pgx.Tx, tenant string, ids []string) error {
	drafts, err := collect(ctx, tx, `SELECT intake->>'draftId' FROM case_files WHERE tenant_id=$1 AND id=ANY($2) AND intake ? 'draftId'`, tenant, ids)
	if err != nil {
		return err
	}
	return dropReceipts(ctx, tx, tenant, append(drafts, ids...))
}

func purgeContacts(ctx context.Context, tx pgx.Tx, tenant string, cutoff time.Time) ([]string, bool, error) {
	ids, err := expiredCases(ctx, tx, tenant, cutoff, `c.intake ? 'contact'`)
	if err != nil || len(ids) == 0 {
		return nil, false, err
	}
	if err = caseReceipts(ctx, tx, tenant, ids); err == nil {
		err = execAll(ctx, tx, []any{tenant, ids}, `UPDATE case_files SET intake=intake-'contact' WHERE tenant_id=$1 AND id=ANY($2)`)
	}
	return ids, len(ids) == purgeBatch, err
}

// purgeEvidence keeps the spent budget, which still counts if the case is
// reopened. Unfinished work ends here, so no worker can write the content back.
func purgeEvidence(ctx context.Context, tx pgx.Tx, tenant string, cutoff time.Time) ([]string, bool, error) {
	ids, err := expiredCases(ctx, tx, tenant, cutoff,
		`EXISTS(SELECT FROM investigations i WHERE (i.tenant_id,i.case_id)=(c.tenant_id,c.id) AND i.purged_at IS NULL)`)
	if err != nil || len(ids) == 0 {
		return nil, false, err
	}
	err = execAll(ctx, tx, []any{tenant, ids},
		`UPDATE investigation_queries SET outcome='{}' WHERE tenant_id=$1 AND run_id IN
   (SELECT id FROM investigations WHERE tenant_id=$1 AND case_id=ANY($2) AND purged_at IS NULL)`,
		`UPDATE investigations SET clues='{}',selected_id=NULL,retry_ids=NULL,purged_at=clock_timestamp(),
   report=CASE WHEN report IS NOT NULL THEN
    jsonb_build_object('Calls',coalesce(report->'Calls','0'),'ElapsedMs',coalesce(report->'ElapsedMs','0')) END,
   progress=CASE WHEN progress='searching' THEN 'failed' WHEN progress IN ('verifying','analyzing') THEN 'completed' ELSE progress END
  WHERE tenant_id=$1 AND case_id=ANY($2) AND purged_at IS NULL`)
	return ids, len(ids) == purgeBatch, err
}

func purgeAnalyses(ctx context.Context, tx pgx.Tx, tenant string, cutoff time.Time) ([]string, bool, error) {
	ids, err := expiredCases(ctx, tx, tenant, cutoff,
		`EXISTS(SELECT FROM analyses a WHERE (a.tenant_id,a.case_id)=(c.tenant_id,c.id) AND a.purged_at IS NULL)`)
	if err != nil || len(ids) == 0 {
		return nil, false, err
	}
	err = execAll(ctx, tx, []any{tenant, ids},
		`UPDATE analyses SET packet=NULL,manifest=NULL,lookups=NULL,result=NULL,purged_at=clock_timestamp(),
   state=CASE WHEN finished_at IS NULL AND state IN ('pending','running') THEN 'cancelled' ELSE state END,
   finished_at=coalesce(finished_at,clock_timestamp())
  WHERE tenant_id=$1 AND case_id=ANY($2) AND purged_at IS NULL`,
		`UPDATE investigations SET progress='completed' WHERE tenant_id=$1 AND case_id=ANY($2) AND progress IN ('verifying','analyzing')`)
	return ids, len(ids) == purgeBatch, err
}

// purgeCases follows the foreign keys. Shared articles stay without their source.
func purgeCases(ctx context.Context, tx pgx.Tx, tenant string, cutoff time.Time) ([]string, bool, error) {
	ids, err := expiredCases(ctx, tx, tenant, cutoff,
		`NOT EXISTS(SELECT FROM attachments a WHERE (a.tenant_id,a.case_id)=(c.tenant_id,c.id) AND a.purged_at IS NULL)`)
	if err != nil || len(ids) == 0 {
		return nil, false, err
	}
	if err = caseReceipts(ctx, tx, tenant, ids); err == nil {
		err = execAll(ctx, tx, []any{tenant, ids},
			`UPDATE articles SET case_id=NULL WHERE tenant_id=$1 AND case_id=ANY($2)`,
			`DELETE FROM notifications WHERE tenant_id=$1 AND case_id=ANY($2)`,
			`DELETE FROM incident_cases WHERE tenant_id=$1 AND case_id=ANY($2)`,
			`DELETE FROM analyses WHERE tenant_id=$1 AND case_id=ANY($2)`,
			`DELETE FROM investigation_queries WHERE tenant_id=$1 AND run_id IN
    (SELECT id FROM investigations WHERE tenant_id=$1 AND case_id=ANY($2))`,
			`DELETE FROM investigations WHERE tenant_id=$1 AND case_id=ANY($2)`,
			`DELETE FROM recognitions WHERE tenant_id=$1 AND attachment_id IN
    (SELECT id FROM attachments WHERE tenant_id=$1 AND case_id=ANY($2))`,
			`DELETE FROM attachments WHERE tenant_id=$1 AND case_id=ANY($2)`,
			`DELETE FROM case_replies WHERE tenant_id=$1 AND case_id=ANY($2)`,
			`DELETE FROM case_events WHERE tenant_id=$1 AND case_id=ANY($2)`,
			`DELETE FROM case_files WHERE tenant_id=$1 AND id=ANY($2)`)
	}
	return ids, len(ids) == purgeBatch, err
}

// purgeArticles includes the vector and history. A proposal has no review yet to age from.
func purgeReviewed(ctx context.Context, tx pgx.Tx, tenant string, cutoff time.Time) ([]string, bool, error) {
	return purgeArticles(ctx, tx, tenant, cutoff, "status<>'proposed'", "reviewed_at")
}

func purgeProposed(ctx context.Context, tx pgx.Tx, tenant string, cutoff time.Time) ([]string, bool, error) {
	return purgeArticles(ctx, tx, tenant, cutoff, "status='proposed'", "created_at")
}

func purgeArticles(ctx context.Context, tx pgx.Tx, tenant string, cutoff time.Time, condition, since string) ([]string, bool, error) {
	ids, err := collect(ctx, tx, `DELETE FROM articles WHERE tenant_id=$1 AND id IN (
  SELECT id FROM articles WHERE tenant_id=$1 AND `+condition+` AND `+since+`<$2
  ORDER BY `+since+`,id LIMIT $3 FOR UPDATE SKIP LOCKED) RETURNING id`, tenant, cutoff, purgeBatch)
	if err != nil {
		return nil, false, err
	}
	return ids, len(ids) == purgeBatch, dropReceipts(ctx, tx, tenant, ids)
}

// purgeAudit leaves one entry per batch. One for each deletion would never end.
func purgeAudit(ctx context.Context, tx pgx.Tx, tenant string, cutoff time.Time) ([]string, bool, error) {
	tag, err := tx.Exec(ctx, `DELETE FROM audit_events WHERE tenant_id=$1 AND id IN (
  SELECT id FROM audit_events WHERE tenant_id=$1 AND occurred_at<$2 ORDER BY occurred_at,id LIMIT $3)`, tenant, cutoff, auditBatch)
	if err != nil || tag.RowsAffected() == 0 {
		return nil, false, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO audit_events(tenant_id,action,result) VALUES($1,'retention:audit','success')`, tenant)
	return nil, tag.RowsAffected() == auditBatch, err
}
