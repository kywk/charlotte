package identity

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Authenticate applies the same session, token and CSRF checks to other modules.
func Authenticate(db *pgxpool.Pool, w http.ResponseWriter, r *http.Request) (Actor, bool) {
	return (&Server{DB: db}).authenticated(w, r)
}
func Problem(w http.ResponseWriter, status int, code string) { problem(w, status, code) }
func Respond(w http.ResponseWriter, status int, v any)       { respond(w, status, v) }

// Member reloads whoever asked for background work, with the current roles.
// It returns pgx.ErrNoRows when that person is no longer an active member.
func Member(ctx context.Context, tx pgx.Tx, tenant, user string) (Actor, error) {
	return scanActor(tx.QueryRow(ctx, actorSQL+`, '{}'::text[] FROM memberships m
 WHERE m.active AND m.tenant_id=$1 AND m.principal_id=$2 FOR SHARE`, tenant, user), false)
}
