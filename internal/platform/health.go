package platform

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"charlotte/internal/telemetry"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Health struct {
	DB            *pgxpool.Pool
	checks        atomic.Uint64
	failed        atomic.Uint64
	JobsProcessed atomic.Uint64
	JobErrors     atomic.Uint64

	// Held by the one request that checks the schema again.
	guard sync.Mutex
	next  time.Time
	known atomic.Bool
	unfit atomic.Bool
}

func (h *Health) Ready(ctx context.Context) bool {
	ready, err := h.compatible(ctx)
	return ready && err == nil
}

// CachedReady reuses the 5-second schema check cache for background workers,
// avoiding repeated catalog queries while still honoring schema changes promptly.
func (h *Health) CachedReady(ctx context.Context) bool {
	if h.guard.TryLock() || !h.known.Load() && h.wait() {
		if time.Now().After(h.next) {
			ready, err := h.compatible(ctx)
			if err == nil {
				h.unfit.Store(!ready)
				h.known.Store(true)
			} else {
				h.guard.Unlock()
				return false
			}
			h.next = time.Now().Add(5 * time.Second)
		}
		h.guard.Unlock()
	}
	return h.known.Load() && !h.unfit.Load()
}

// Guard refuses requests while the schema belongs to another version, so a
// process that a proxy still reaches cannot write to it. An unreachable
// database is left to the handlers, which already report it.
func (h *Health) Guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Requests only wait for the very first answer, not for later ones.
		if h.guard.TryLock() || !h.known.Load() && h.wait() {
			if time.Now().After(h.next) {
				if ready, err := h.compatible(r.Context()); err == nil {
					h.unfit.Store(!ready)
					h.known.Store(true)
				}
				h.next = time.Now().Add(5 * time.Second)
			}
			h.guard.Unlock()
		}
		if h.unfit.Load() {
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(http.StatusServiceUnavailable)
			fmt.Fprintln(w, `{"status":503,"title":"Service Unavailable","code":"schema_mismatch"}`)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Health) wait() bool {
	h.guard.Lock()
	return true
}

func (h *Health) compatible(ctx context.Context) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	h.checks.Add(1)
	var ready bool
	err := h.DB.QueryRow(ctx, `
		SELECT bool_and(success)
		   AND array_agg(version::text ORDER BY installed_rank)
		       FILTER (WHERE version IS NOT NULL) = ARRAY['1', '2', '3', '4', '5', '6', '7', '8', '9', '10', '11', '12', '13']
		   AND NOT EXISTS (
		       SELECT FROM unnest(ARRAY[
		           'tenants', 'principals', 'directory', 'memberships', 'roles',
		           'member_roles', 'teams', 'member_teams', 'systems', 'team_systems',
		           'sessions', 'access_tokens', 'oidc_flows', 'operation_keys',
		           'audit_events', 'jobs', 'drafts', 'case_policies', 'case_files',
		           'case_events', 'case_replies', 'investigations', 'incidents',
		           'incident_teams', 'incident_cases', 'incident_events',
		           'log_sources', 'investigation_queries', 'analyses',
		           'attachments', 'pending_uploads', 'recognitions', 'articles', 'article_events',
		           'notifications', 'deliveries', 'delivery_attempts', 'preferences', 'routing_versions', 'fault_pages', 'fault_dispatches'
		       ]) AS required(name)
		       LEFT JOIN pg_catalog.pg_class c ON c.oid = to_regclass(required.name)
		       WHERE c.oid IS NULL OR c.relkind NOT IN ('r', 'p'))
		FROM flyway_schema_history`).Scan(&ready)
	if err != nil || !ready {
		h.failed.Add(1)
	}
	return ready, err
}

func (h *Health) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /livez", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "ok")
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if !h.Ready(r.Context()) {
			http.Error(w, "not ready", http.StatusServiceUnavailable)
			return
		}
		fmt.Fprintln(w, "ok")
	})
	telemetry.Count("schema_checks_total", "Checks of the database schema.", h.checks.Load)
	telemetry.Count("schema_failures_total", "Schema checks that failed.", h.failed.Load)
	telemetry.Count("jobs_processed_total", "Job runs that succeeded.", h.JobsProcessed.Load)
	telemetry.Count("job_errors_total", "Worker iterations that failed.", h.JobErrors.Load)
	mux.Handle("GET /metrics", telemetry.Metrics())
}
