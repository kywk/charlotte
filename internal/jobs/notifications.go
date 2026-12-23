package jobs

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

func (j job) deliver(ctx context.Context, db *pgxpool.Pool) error { return errUnsupported }

func (j job) scanDeadlines(ctx context.Context, db *pgxpool.Pool) error { return errUnsupported }
