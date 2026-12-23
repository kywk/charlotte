package jobs

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

func (j job) purgeExpired(ctx context.Context, db *pgxpool.Pool) error { return errUnsupported }
