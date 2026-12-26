package cases

// Only compare the latest non-purged clues within the viewer's current scope.
// No other caller's description, identifiers or logs leave this query.
const recentReports = `
WITH recent AS (
 SELECT c.id,c.system_id,nullif(lower(trim(latest.clues->>'errorCode')),'') AS code
 FROM case_files c
 CROSS JOIN LATERAL (
   SELECT clues,purged_at FROM investigations WHERE tenant_id=c.tenant_id AND case_id=c.id
   ORDER BY revision DESC LIMIT 1
 ) latest
 WHERE ` + caseScope + ` AND c.status NOT IN ('closed','resolved')
 AND latest.purged_at IS NULL AND c.received_at BETWEEN now()-interval '15 minutes' AND now()
), peers AS (
 SELECT r.id FROM recent r JOIN recent target USING (system_id,code)
 WHERE target.id=$3 AND r.id<>target.id
)`

func similarReports(q *request) (result, error) {
	id := q.r.PathValue("id")
	if err := q.visibleCase(id); err != nil {
		return result{}, err
	}
	var count int
	err := q.tx.QueryRow(q.ctx, recentReports+" SELECT count(*) FROM peers", q.actor.TenantID, q.actor.TeamIDs, id).Scan(&count)
	return result{status: 200, data: map[string]any{"count": count}}, err
}
