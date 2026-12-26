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
	var impacts []struct {
		ID      string `json:"id"`
		Title   string `json:"title"`
		Linked  bool   `json:"linked"`
		Cases   int    `json:"cases"`
		Systems int    `json:"systems"`
	}
	err := q.tx.QueryRow(q.ctx, recentReports+`,
 impact AS (
 SELECT i.id,i.title,bool_or(c.id=$3) AS linked,count(*) AS cases,count(DISTINCT c.system_id) AS systems
 FROM incident_cases l JOIN incidents i ON (i.tenant_id,i.id)=(l.tenant_id,l.incident_id)
 JOIN case_files c ON (c.tenant_id,c.id)=(l.tenant_id,l.case_id)
 WHERE `+caseScope+` AND i.status<>'fixed'
 GROUP BY i.id,i.title
 HAVING bool_or(c.id=$3 OR c.id IN (SELECT id FROM peers))
 )
 SELECT (SELECT count(*) FROM peers),coalesce(json_agg(impact ORDER BY linked DESC,id),'[]') FROM impact`,
		q.actor.TenantID, q.actor.TeamIDs, id).Scan(&count, &impacts)
	return result{status: 200, data: map[string]any{"count": count, "impacts": impacts}}, err
}
