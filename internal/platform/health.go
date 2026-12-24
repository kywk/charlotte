package platform

import (
	"context"
	"fmt"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Health struct {
	DB            *pgxpool.Pool
	checks        atomic.Uint64
	failed        atomic.Uint64
	JobsProcessed atomic.Uint64
	JobErrors     atomic.Uint64
}

func (h *Health) Ready(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	h.checks.Add(1)
	var ready bool
	err := h.DB.QueryRow(ctx, `
		SELECT bool_and(success)
		   AND array_agg(version::text ORDER BY installed_rank)
		       FILTER (WHERE version IS NOT NULL) = ARRAY['1', '2', '3', '4', '5', '6', '7', '8']
		   AND NOT EXISTS (
		       SELECT FROM unnest(ARRAY[
		           'tenants', 'principals', 'directory', 'memberships', 'roles',
		           'member_roles', 'teams', 'member_teams', 'systems', 'team_systems',
		           'sessions', 'access_tokens', 'oidc_flows', 'operation_keys',
		           'audit_events', 'jobs', 'drafts', 'case_policies', 'case_files',
		           'case_events', 'case_replies', 'investigations', 'incidents',
		           'incident_teams', 'incident_cases', 'incident_events',
		           'log_sources', 'investigation_queries', 'analyses',
		           'attachments', 'recognitions', 'articles', 'article_events',
		           'notifications', 'deliveries', 'delivery_attempts', 'preferences'
		       ]) AS required(name)
		       LEFT JOIN pg_catalog.pg_class c ON c.oid = to_regclass(required.name)
		       WHERE c.oid IS NULL OR c.relkind NOT IN ('r', 'p'))
		FROM flyway_schema_history`).Scan(&ready)
	if err != nil || !ready {
		h.failed.Add(1)
		return false
	}
	return true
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
	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		fmt.Fprintf(w, `# TYPE charlotte_schema_checks_total counter
charlotte_schema_checks_total %d
# TYPE charlotte_schema_failures_total counter
charlotte_schema_failures_total %d
# TYPE charlotte_jobs_processed_total counter
charlotte_jobs_processed_total %d
# TYPE charlotte_job_errors_total counter
charlotte_job_errors_total %d
`, h.checks.Load(), h.failed.Load(), h.JobsProcessed.Load(), h.JobErrors.Load())
	})
}
