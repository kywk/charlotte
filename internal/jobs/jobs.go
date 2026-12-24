package jobs

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"charlotte/internal/telemetry"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrLeaseLost = errors.New("jobs: lease lost")
var errUnsupported = errors.New("jobs: unsupported job kind")

type job struct {
	tenant, kind, worker string
	id, generation       int64
	traceparent          *string
	// Keeps a renewal from racing the transaction that releases the job.
	lock *sync.Mutex
	// Counted only if the run succeeds, because its transaction may roll back.
	counts *[]func()
}

func (j job) committed(count func()) { *j.counts = append(*j.counts, count) }

func result(err error) string {
	switch {
	case err == nil:
		return "completed"
	case errors.Is(err, ErrLeaseLost):
		return "lease_lost"
	}
	return "failed"
}

// RunOnce reports whether a job was claimed, even if execution failed. Cancelling
// ctx stops new claims, but an already claimed job may run for one more lease.
func RunOnce(ctx context.Context, db *pgxpool.Pool, workerID string, lease time.Duration) (claimed bool, err error) {
	if strings.TrimSpace(workerID) == "" || lease.Microseconds() < 1 {
		return false, errors.New("jobs: worker ID and lease of at least one microsecond required")
	}
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	detached := context.WithoutCancel(ctx)
	due := time.Now().Add(lease)
	limited, cancel := context.WithDeadline(detached, due)
	defer cancel()
	j, err := claim(limited, db, workerID, lease)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	detached, span := telemetry.Job(detached, j.kind, j.traceparent)
	defer func() {
		span.End(result(err))
		if err == nil {
			for _, count := range *j.counts {
				count()
			}
		}
	}()
	work, end := context.WithDeadline(detached, due)
	defer end()
	if slices.Contains(renewed, j.kind) {
		held, stop := context.WithCancelCause(detached)
		defer stop(nil)
		go j.renew(held, stop, ctx.Done(), db, lease)
		work = held
	}
	err = j.execute(work, db)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, ErrLeaseLost) || errors.Is(context.Cause(work), ErrLeaseLost) {
		return true, ErrLeaseLost
	}
	// If the database is unavailable or shutdown cancels the retry, expiry releases the job.
	return true, errors.Join(err, j.retry(work, db))
}

// renew extends the lease until ctx ends. A failed renewal cancels the work at
// once, because another worker may already own the job.
func (j job) renew(ctx context.Context, stop context.CancelCauseFunc, shutdown <-chan struct{}, db *pgxpool.Pool, lease time.Duration) {
	ticker := time.NewTicker(max(lease/3, 1))
	defer ticker.Stop()
	var drained <-chan time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-shutdown:
			shutdown = nil
			drained = time.After(lease)
		case <-drained:
			stop(context.Canceled)
			return
		case <-ticker.C:
			if j.extend(ctx, db, lease) != nil {
				stop(ErrLeaseLost)
				return
			}
		}
	}
}

func (j job) extend(ctx context.Context, db *pgxpool.Pool, lease time.Duration) error {
	j.lock.Lock()
	defer j.lock.Unlock()
	ctx, cancel := context.WithTimeout(ctx, max(lease/3, 1))
	defer cancel()
	return checkLease(db.Exec(ctx, `UPDATE jobs
 SET lease_until=clock_timestamp() + $5::bigint * interval '1 microsecond'`+owned,
		j.tenant, j.id, j.worker, j.generation, lease.Microseconds()))
}

func (j job) transact(ctx context.Context, db *pgxpool.Pool, fn func(pgx.Tx) error) error {
	j.lock.Lock()
	defer j.lock.Unlock()
	return pgx.BeginFunc(ctx, db, fn)
}

// A single autocommitted statement releases the row lock before execution.
func claim(ctx context.Context, db *pgxpool.Pool, worker string, lease time.Duration) (job, error) {
	j := job{worker: worker, lock: new(sync.Mutex), counts: new([]func())}
	var waited float64
	var takenOver bool
	err := db.QueryRow(ctx, `
        WITH candidate AS (
            SELECT tenant_id, id, status='running' AS taken_over,
                extract(epoch FROM clock_timestamp()-run_at)::float8 AS waited FROM jobs
            WHERE status IN ('pending','running')
              AND coalesce(lease_until,run_at) <= statement_timestamp()
            ORDER BY coalesce(lease_until,run_at), tenant_id, id
            LIMIT 1 FOR UPDATE SKIP LOCKED
        )
        UPDATE jobs j SET status='running', worker_id=$1,
            lease_until=clock_timestamp() + $2::bigint * interval '1 microsecond',
            generation=j.generation+1
        FROM candidate c WHERE (j.tenant_id,j.id)=(c.tenant_id,c.id)
        RETURNING j.tenant_id,j.id,j.kind,j.generation,j.traceparent,c.waited,c.taken_over`, worker, lease.Microseconds()).
		Scan(&j.tenant, &j.id, &j.kind, &j.generation, &j.traceparent, &waited, &takenOver)
	if err == nil {
		telemetry.Claimed(j.kind, time.Duration(waited*float64(time.Second)), takenOver)
	}
	return j, err
}

const owned = ` WHERE tenant_id=$1 AND id=$2 AND worker_id=$3 AND generation=$4
    AND status='running' AND lease_until > clock_timestamp()`

// Kinds that wait on an outside service keep their lease until they finish.
var renewed = []string{"analysis", "scan_attachment", "recognition", "embed_article", "delivery", "purge_expired"}

// Kinds that every tenant always has queued. A run ends by calling again, never
// as completed. The jobs_recurring index keeps them unique.
var recurring = []string{"scan_deadlines", "purge_expired"}

// Schedule adds the recurring jobs of tenants that do not have them yet.
func Schedule(ctx context.Context, db *pgxpool.Pool) error {
	_, err := db.Exec(ctx, `INSERT INTO jobs(tenant_id,kind)
 SELECT t.id,k.kind FROM tenants t CROSS JOIN unnest($1::text[]) k(kind)
 WHERE NOT EXISTS(SELECT FROM jobs j WHERE j.tenant_id=t.id AND j.kind=k.kind AND j.status<>'completed')
 ON CONFLICT DO NOTHING`, recurring)
	return err
}

// again releases the job and makes it due after delay, in the same transaction
// as the work it reports.
func (j job) again(ctx context.Context, tx pgx.Tx, delay time.Duration) error {
	return checkLease(tx.Exec(ctx, `UPDATE jobs SET status='pending', worker_id=NULL, lease_until=NULL,
 run_at=clock_timestamp()+$5::bigint * interval '1 microsecond'`+owned,
		j.tenant, j.id, j.worker, j.generation, delay.Microseconds()))
}

func (j job) execute(ctx context.Context, db *pgxpool.Pool) error {
	switch j.kind {
	case "log_investigation":
		return j.investigate(ctx, db)
	case "analysis":
		return j.analyze(ctx, db)
	case "scan_attachment":
		return j.scanAttachment(ctx, db)
	case "recognition":
		return j.recognize(ctx, db)
	case "embed_article":
		return j.embedArticle(ctx, db)
	case "fault_page":
		return j.page(ctx, db)
	case "delivery":
		return j.deliver(ctx, db)
	case "scan_deadlines":
		return j.scanDeadlines(ctx, db)
	case "purge_expired":
		return j.purgeExpired(ctx, db)
	}
	if j.kind == "synthetic_investigation" {
		return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
			// Retire pre-V5 jobs without claiming that a log search took place.
			tag, err := tx.Exec(ctx, `UPDATE investigations SET progress='insufficient'
				WHERE tenant_id=$1 AND job_id=$2 AND progress='searching'`, j.tenant, j.id)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 1 {
				return errors.New("jobs: missing investigation")
			}
			return j.finish(ctx, tx, "completed")
		})
	}
	if j.kind != "cleanup_expired_sessions" {
		return errUnsupported
	}
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		// Limit each transaction. A full batch makes the job eligible for another pass.
		const batch = 500
		tag, err := tx.Exec(ctx, `
            DELETE FROM sessions s USING (
                SELECT ctid FROM sessions WHERE tenant_id=$1 AND expires_at<=statement_timestamp()
                ORDER BY expires_at LIMIT $2 FOR UPDATE
            ) expired WHERE s.tenant_id=$1 AND s.ctid=expired.ctid`, j.tenant, batch)
		if err != nil {
			return err
		}
		status := "completed"
		if tag.RowsAffected() == batch {
			status = "pending"
		}
		// Roll back the deletes as well if the lease expired or changed hands.
		return j.finish(ctx, tx, status)
	})
}

func (j job) finish(ctx context.Context, tx pgx.Tx, status string) error {
	return checkLease(tx.Exec(ctx, `
		UPDATE jobs SET status=$5, worker_id=NULL, lease_until=NULL, run_at=clock_timestamp()
		`+owned, j.tenant, j.id, j.worker, j.generation, status))
}

func (j job) retry(ctx context.Context, db *pgxpool.Pool) error {
	return checkLease(db.Exec(ctx, `
        UPDATE jobs SET status='pending', worker_id=NULL, lease_until=NULL,
            run_at=clock_timestamp()+interval '30 seconds'`+owned, j.tenant, j.id, j.worker, j.generation))
}

// advanced requires the round to still be in the state this step started from.
func advanced(tag pgconn.CommandTag, err error) error {
	if err == nil && tag.RowsAffected() != 1 {
		return errDispatched
	}
	return err
}

func checkLease(tag pgconn.CommandTag, err error) error {
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrLeaseLost
	}
	return nil
}
