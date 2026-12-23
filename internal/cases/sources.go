package cases

import (
	"encoding/json"
	"net/http"

	"charlotte/internal/investigation"
)

func (s *server) registerSources() {
	s.handle("GET /api/v1/log-sources", listSources)
	s.handle("POST /api/v1/log-sources", writeSource)
	s.handle("GET /api/v1/log-sources/{id}", getSource)
	s.handle("PATCH /api/v1/log-sources/{id}", writeSource)
}

const selectSource = "SELECT id,version,config FROM log_sources WHERE tenant_id=$1"

func listSources(q *request) (result, error) {
	after, limit, err := q.page()
	if err != nil {
		return result{}, err
	}
	rows, err := q.tx.Query(q.ctx, selectSource+" AND id>$2 ORDER BY id LIMIT $3", q.actor.TenantID, after, limit+1)
	if err != nil {
		return result{}, err
	}
	defer rows.Close()
	items := make([]investigation.Source, 0, limit)
	page := map[string]any{}
	for rows.Next() {
		if len(items) == limit {
			page["nextCursor"] = q.cursor(items[limit-1].ID)
			break
		}
		var src investigation.Source
		if err := rows.Scan(&src.ID, &src.Version, &src.SourceInput); err != nil {
			return result{}, err
		}
		items = append(items, src)
	}
	page["items"] = items
	return result{200, page, 0}, rows.Err()
}

func loadSource(q *request, lock bool) (investigation.Source, error) {
	var src investigation.Source
	id := q.r.PathValue("id")
	if !intakeID.MatchString(id) {
		return src, fail(400, "invalid_source_id")
	}
	query := selectSource + " AND id=$2"
	if lock {
		query += " FOR UPDATE"
	}
	err := q.tx.QueryRow(q.ctx, query, q.actor.TenantID, id).Scan(&src.ID, &src.Version, &src.SourceInput)
	return src, err
}

func getSource(q *request) (result, error) {
	src, err := loadSource(q, false)
	return result{200, src, src.Version}, err
}

func writeSource(q *request) (result, error) {
	var src investigation.Source
	patch := q.r.Method == http.MethodPatch
	if patch {
		var err error
		src, err = loadSource(q, true)
		if err != nil {
			return result{}, err
		}
		if err := q.match(src.Version); err != nil {
			return result{}, err
		}
	}
	if err := decodeSource(q, &src.SourceInput, patch); err != nil {
		return result{}, err
	}
	tenant := q.actor.TenantID
	if _, err := investigation.Authorize(tenant, src.SourceInput); err != nil {
		return result{}, fail(422, "invalid_source")
	}
	var valid bool
	err := q.tx.QueryRow(q.ctx, `SELECT NOT EXISTS (
  SELECT FROM unnest($2::text[]) AS requested(id)
  WHERE NOT EXISTS (SELECT FROM systems s WHERE s.tenant_id=$1 AND s.id=requested.id)
 )`, tenant, src.SystemIDs).Scan(&valid)
	if err != nil {
		return result{}, err
	}
	if !valid {
		return result{}, fail(422, "invalid_system")
	}
	if patch {
		err = q.tx.QueryRow(q.ctx, `UPDATE log_sources SET config=$3,version=version+1
   WHERE tenant_id=$1 AND id=$2 RETURNING version`, tenant, src.ID, src.SourceInput).Scan(&src.Version)
		return result{200, src, src.Version}, err
	}
	err = q.tx.QueryRow(q.ctx, `INSERT INTO log_sources(tenant_id,config) VALUES ($1,$2)
  RETURNING id,version`, tenant, src.SourceInput).Scan(&src.ID, &src.Version)
	return result{201, src, src.Version}, err
}

func decodeSource(q *request, s *investigation.SourceInput, patch bool) error {
	var input map[string]json.RawMessage
	if err := q.decode(&input); err != nil {
		return err
	}
	if len(input) == 0 || (!patch && (input["enabled"] == nil || input["entry"] == nil)) {
		return fail(400, "invalid_source")
	}
	targets := map[string]any{
		"name": &s.Name, "endpoint": &s.Endpoint, "authMode": &s.AuthMode, "credentialRef": &s.CredentialRef,
		"enabled": &s.Enabled, "indices": &s.Indices, "systemIds": &s.SystemIDs, "services": &s.Services,
		"environment": &s.Environment, "entry": &s.Entry, "fields": &s.Fields, "timeZone": &s.TimeZone,
		"timeoutMs": &s.TimeoutMs, "maxHits": &s.MaxHits, "traceScope": &s.TraceScope, "correlationFields": &s.CorrelationFields,
	}
	for key, raw := range input {
		target, ok := targets[key]
		// PATCH replaces whole collections. Never reuse old keys or slice
		// elements when decoding a replacement containing null.
		switch dst := target.(type) {
		case *[]string:
			*dst = nil
		case *map[string]string:
			*dst = nil
		}
		if !ok || string(raw) == "null" || json.Unmarshal(raw, target) != nil {
			return fail(400, "invalid_source")
		}
	}
	if !patch && input["traceScope"] != nil && s.TraceScope == "" || input["credentialRef"] != nil && s.CredentialRef == "" {
		return fail(422, "invalid_source")
	}
	if patch && s.AuthMode == "none" && input["credentialRef"] == nil {
		s.CredentialRef = ""
	}
	return nil
}
