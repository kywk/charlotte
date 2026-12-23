package jobs

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

func (j job) embedArticle(ctx context.Context, db *pgxpool.Pool) error { return errUnsupported }
