package cases

import (
	"time"

	"charlotte/internal/investigation"
	"charlotte/internal/phrase"
)

const probeRoute = "POST /api/v1/log-sources/{id}/test"

// Probe outside a transaction. The shared writer verifies membership and
// saves only the sanitized response after confirming the source version.
func (s *server) prepareProbe(q *request) handler {
	var src investigation.Source
	var cached bool
	key := q.r.Header.Get("Idempotency-Key")
	if len(q.r.Header.Values("Idempotency-Key")) != 1 || !intakeID.MatchString(key) {
		return func(*request) (result, error) { return result{}, fail(400, "invalid_key") }
	}
	err := s.db.QueryRow(q.ctx, `SELECT id,version,config,
 EXISTS(SELECT FROM operation_keys WHERE tenant_id=$1 AND principal_id=$3 AND operation=$4 AND key=$5)
 FROM log_sources WHERE tenant_id=$1 AND id=$2`, q.actor.TenantID, q.r.PathValue("id"), q.actor.UserID, probeRoute, key).
		Scan(&src.ID, &src.Version, &src.SourceInput, &cached)
	if err != nil || cached {
		return func(*request) (result, error) {
			if err != nil {
				return result{}, err
			}
			return result{}, fail(409, "probe_expired")
		}
	}
	start := time.Now()
	ok := investigation.Probe(q.ctx, q.actor.TenantID, src)
	elapsed := time.Since(start).Milliseconds()
	return func(q *request) (result, error) {
		latest, err := loadSource(q, true)
		if err != nil {
			return result{}, err
		}
		if latest.Version != src.Version {
			return result{}, fail(412, "version_conflict")
		}
		code := phrase.ProbeFailed
		if ok {
			code = phrase.ProbeOK
		}
		data := map[string]any{"ok": ok, "elapsedMs": elapsed}
		phrase.Put(data, "message", phrase.New(code))
		return result{status: 200, data: data}, nil
	}
}
