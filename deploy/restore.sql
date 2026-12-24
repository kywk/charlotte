-- Runs inside the transaction of deploy/restore.sh, before anyone can see the
-- data. Work that an outside service may already have received after the backup
-- ends here. People decide what to send again.

DELETE FROM sessions;
DELETE FROM oidc_flows;

-- An analysis that was already sent keeps an unknown outcome.
CREATE TEMP TABLE held ON COMMIT DROP AS
  SELECT 'analysis' AS what, tenant_id, job_id FROM analyses WHERE finished_at IS NULL
  UNION ALL SELECT 'recognition', tenant_id, job_id FROM recognitions WHERE finished_at IS NULL
  UNION ALL SELECT 'notification', tenant_id, job_id FROM deliveries WHERE state = 'pending'
  UNION ALL SELECT 'investigation', tenant_id, job_id FROM investigations WHERE progress = 'searching';
-- V12+ only. The on-call team may already have claimed the page since backup.
SELECT to_regclass('public.fault_pages') IS NOT NULL AS has_pages \gset
\if :has_pages
INSERT INTO held SELECT 'fault_page', tenant_id, job_id FROM fault_pages WHERE state IN ('pending','waiting');
UPDATE fault_pages SET state='manual', version=version+1 WHERE state IN ('pending','waiting');
\endif
UPDATE analyses SET finished_at = now(),
    reason = CASE WHEN state IN ('pending', 'completed') THEN 'stale' END,
    state = CASE state WHEN 'pending' THEN 'cancelled' WHEN 'completed' THEN 'completed' ELSE 'unknown' END
  WHERE finished_at IS NULL;
UPDATE recognitions SET finished_at = now(),
    reason = CASE state WHEN 'pending' THEN 'stale' ELSE 'worker_interrupted' END,
    state = CASE state WHEN 'pending' THEN 'cancelled' ELSE 'unknown' END
  WHERE finished_at IS NULL;
-- An administrator can retry a failed delivery by hand.
UPDATE deliveries SET state = 'failed', updated_at = now() WHERE state = 'pending';
-- A finished search would start an analysis by itself.
UPDATE investigations SET progress = 'failed', retry_ids = NULL,
    report = jsonb_build_object('Calls', coalesce(report->'Calls', '0'), 'ElapsedMs', coalesce(report->'ElapsedMs', '0'))
  WHERE progress = 'searching';
UPDATE investigations SET progress = 'completed' WHERE progress IN ('verifying', 'analyzing');

UPDATE jobs SET status = 'completed', worker_id = NULL, lease_until = NULL
  WHERE status <> 'completed' AND (kind IN ('log_investigation', 'analysis', 'recognition', 'delivery')
    OR (tenant_id, id) IN (SELECT tenant_id, job_id FROM held));
UPDATE jobs SET status = 'pending', worker_id = NULL, lease_until = NULL WHERE status = 'running';
-- Data that expired since the backup goes first.
UPDATE jobs SET run_at = now() WHERE kind = 'purge_expired' AND status = 'pending';

-- Reminders that were sent after the backup are unknown here and would be sent
-- again, so every outside channel stays off until an administrator chooses it.
CREATE TEMP TABLE paused ON COMMIT DROP AS
  SELECT tenant_id, settings->'destinationRefs' AS refs FROM case_policies
  WHERE jsonb_typeof(settings->'destinationRefs') = 'array' AND settings->'destinationRefs' <> '[]';
UPDATE case_policies SET settings = jsonb_set(settings, '{destinationRefs}', '[]'), version = version + 1
  WHERE tenant_id IN (SELECT tenant_id FROM paused);

-- Apply the rights that were valid last. A list without its last line was not given.
SELECT EXISTS(SELECT FROM grants WHERE kind = 'end') AS listed \gset
DELETE FROM access_tokens a WHERE NOT EXISTS(SELECT FROM grants g
  WHERE g.kind = 'token' AND g.tenant = a.tenant_id AND g.id = encode(a.digest, 'hex'));
\if :listed
UPDATE memberships m SET active = g.version IS NOT NULL, version = coalesce(g.version, m.version + 1)
  FROM memberships old LEFT JOIN (SELECT tenant, id, value::bigint AS version FROM grants WHERE kind = 'member') g
    ON (g.tenant, g.id) = (old.tenant_id, old.id)
  WHERE (m.tenant_id, m.id) = (old.tenant_id, old.id) AND (old.active OR g.version IS NOT NULL);
DELETE FROM member_roles r WHERE NOT EXISTS(SELECT FROM grants g
  WHERE (g.kind, g.tenant, g.id, g.value) = ('role', r.tenant_id, r.member_id, r.role_id));
INSERT INTO member_roles SELECT g.tenant, g.id, g.value FROM grants g
  JOIN memberships m ON (m.tenant_id, m.id) = (g.tenant, g.id) JOIN roles r ON r.id = g.value
  WHERE g.kind = 'role' ON CONFLICT DO NOTHING;
DELETE FROM member_teams t WHERE NOT EXISTS(SELECT FROM grants g
  WHERE (g.kind, g.tenant, g.id, g.value) = ('team', t.tenant_id, t.member_id, t.team_id));
INSERT INTO member_teams SELECT g.tenant, g.id, g.value FROM grants g
  JOIN memberships m ON (m.tenant_id, m.id) = (g.tenant, g.id) JOIN teams t ON (t.tenant_id, t.id) = (g.tenant, g.value)
  WHERE g.kind = 'team' ON CONFLICT DO NOTHING;
DELETE FROM team_systems s WHERE NOT EXISTS(SELECT FROM grants g
  WHERE (g.kind, g.tenant, g.id, g.value) = ('system', s.tenant_id, s.team_id, s.system_id));
-- Not a valid hash, so an old password can never match. Set a new one.
UPDATE directory d SET password_hash = '!' WHERE password_hash IS NOT NULL AND NOT EXISTS(SELECT FROM grants g
  WHERE (g.kind, g.tenant, g.id, g.value) = ('password', d.tenant_id, d.principal_id, encode(sha256(d.password_hash::bytea), 'hex')));
UPDATE articles a SET status = 'withdrawn', version = version + 1, embedding = NULL, embedding_ref = NULL
  WHERE status = 'approved' AND NOT EXISTS(SELECT FROM grants g
    WHERE (g.kind, g.tenant, g.id, g.value) = ('article', a.tenant_id, a.id, a.version::text));
-- The shorter period wins, whichever side has it.
UPDATE case_policies p SET version = version + 1, settings = jsonb_set(settings, '{retentionDays}',
    CASE jsonb_typeof(settings->'retentionDays') WHEN 'object' THEN settings->'retentionDays' ELSE '{}' END || g.days)
  FROM (SELECT g.tenant, jsonb_object_agg(g.id, least(g.value::int, (p.settings->'retentionDays'->>g.id)::int)) AS days
    FROM grants g JOIN case_policies p ON p.tenant_id = g.tenant WHERE g.kind = 'days' GROUP BY g.tenant) g
  WHERE p.tenant_id = g.tenant;
\endif

INSERT INTO audit_events(tenant_id, action, result) SELECT id, 'restore', 'success' FROM tenants;

\o
SELECT format('Held back in %s: %s x %s', tenant_id, what, count(*)) FROM held GROUP BY tenant_id, what ORDER BY tenant_id, what;
SELECT format('Notifications are off in %s. They used %s', tenant_id, refs) FROM paused ORDER BY tenant_id;
SELECT format('Not in the backup: member %s in %s', g.id, g.tenant) FROM grants g WHERE g.kind = 'member'
  AND NOT EXISTS(SELECT FROM memberships m WHERE (m.tenant_id, m.id) = (g.tenant, g.id)) ORDER BY g.tenant, g.id;
\o /dev/null
