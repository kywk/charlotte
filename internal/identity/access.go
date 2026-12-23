package identity

import (
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Authenticate applies the same session, token and CSRF checks to other modules.
func Authenticate(db *pgxpool.Pool, w http.ResponseWriter, r *http.Request) (Actor, bool) {
	return (&Server{DB: db}).authenticated(w, r)
}
func Problem(w http.ResponseWriter, status int, code string) { problem(w, status, code) }
func Respond(w http.ResponseWriter, status int, v any)       { respond(w, status, v) }
