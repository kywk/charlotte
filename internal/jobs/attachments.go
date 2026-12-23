package jobs

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

func (j job) scanAttachment(ctx context.Context, db *pgxpool.Pool) error { return errUnsupported }

func (j job) recognize(ctx context.Context, db *pgxpool.Pool) error { return errUnsupported }
