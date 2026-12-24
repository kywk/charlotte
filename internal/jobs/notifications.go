package jobs

import (
	"context"
	"errors"
	"time"

	"charlotte/internal/notify"
	"charlotte/internal/telemetry"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// A round is one attempt plus a retry after each of these delays.
var deliveryBackoff = []time.Duration{30 * time.Second, 2 * time.Minute, 10 * time.Minute, 30 * time.Minute}

func (j job) deliver(ctx context.Context, db *pgxpool.Pool) error {
	var d notify.Delivery
	send := false
	err := j.transact(ctx, db, func(tx pgx.Tx) error {
		var allowed bool
		var err error
		d, allowed, err = notify.Load(ctx, tx, j.tenant, j.id)
		if errors.Is(err, pgx.ErrNoRows) {
			return j.finish(ctx, tx, "completed")
		}
		if err != nil {
			return err
		}
		if !allowed {
			return j.settle(ctx, tx, d, "cancelled")
		}
		// An interrupted attempt may be repeated, but not without end.
		if d.Prior > len(deliveryBackoff)+1 {
			return j.settle(ctx, tx, d, "failed")
		}
		d.Last++
		d.Prior++
		problem := d.Unsendable()
		_, err = tx.Exec(ctx, `INSERT INTO delivery_attempts(tenant_id,delivery_id,ordinal,started_at,finished_at,outcome)
 VALUES($1,$2,$3,clock_timestamp(),CASE WHEN $4<>'' THEN clock_timestamp() END,nullif($4,''))`, j.tenant, d.ID, d.Last, string(problem))
		if err != nil {
			return err
		}
		if problem != "" {
			return j.settle(ctx, tx, d, "failed")
		}
		send = true
		return checkLease(tx.Exec(ctx, "SELECT FROM jobs"+owned+" FOR UPDATE", j.tenant, j.id, j.worker, j.generation))
	})
	if err != nil || !send {
		return err
	}
	outcome := d.Send(ctx)
	return j.transact(ctx, db, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE delivery_attempts SET finished_at=clock_timestamp(),outcome=$4
 WHERE tenant_id=$1 AND delivery_id=$2 AND ordinal=$3`, j.tenant, d.ID, d.Last, string(outcome))
		if err != nil {
			return err
		}
		switch {
		case outcome == notify.Delivered:
			return j.settle(ctx, tx, d, "delivered")
		case outcome.Temporary() && d.Prior <= len(deliveryBackoff):
			_, err := tx.Exec(ctx, `UPDATE deliveries SET updated_at=clock_timestamp() WHERE tenant_id=$1 AND id=$2`, j.tenant, d.ID)
			if err != nil {
				return err
			}
			j.committed(func() { telemetry.Notified(d.Channel(), "retry") })
			return j.again(ctx, tx, deliveryBackoff[d.Prior-1])
		}
		return j.settle(ctx, tx, d, "failed")
	})
}

func (j job) settle(ctx context.Context, tx pgx.Tx, d notify.Delivery, state string) error {
	_, err := tx.Exec(ctx, `UPDATE deliveries SET state=$3,updated_at=clock_timestamp()
 WHERE tenant_id=$1 AND id=$2`, j.tenant, d.ID, state)
	if err != nil {
		return err
	}
	j.committed(func() { telemetry.Notified(d.Channel(), state) })
	return j.finish(ctx, tx, "completed")
}

func (j job) scanDeadlines(ctx context.Context, db *pgxpool.Pool) error {
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		more, err := notify.Remind(ctx, tx, j.tenant, time.Now().UTC().Truncate(time.Microsecond))
		if err != nil {
			return err
		}
		wait := time.Minute
		if more {
			wait = 0
		}
		return j.again(ctx, tx, wait)
	})
}
