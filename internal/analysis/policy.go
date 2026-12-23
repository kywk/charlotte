package analysis

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// Selected returns the tenant's current provider, or nil while analysis is off.
func Selected(ctx context.Context, db interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, tenant string) (*Provider, error) {
	var p *Provider
	err := db.QueryRow(ctx, `SELECT nullif(settings->'provider','null'::jsonb)
 FROM case_policies WHERE tenant_id=$1`, tenant).Scan(&p)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return p, err
}
