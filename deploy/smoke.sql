-- One synthetic person with every page, for deploy/smoke.sh.
BEGIN;
INSERT INTO tenants(id, local_enabled) VALUES ('smoke', true);
INSERT INTO teams VALUES ('smoke', 'desk', '受理組');
INSERT INTO systems VALUES ('smoke', 'portal', '申請系統');
INSERT INTO team_systems VALUES ('smoke', 'desk', 'portal');
INSERT INTO principals(id, display_name) VALUES ('smoke-alex', 'alex');
INSERT INTO directory(tenant_id, principal_id, username, password_hash) VALUES ('smoke', 'smoke-alex', 'alex', :'hash');
INSERT INTO memberships(tenant_id, id, principal_id, active) VALUES ('smoke', 'alex', 'smoke-alex', true);
INSERT INTO member_roles SELECT 'smoke', 'alex', unnest(ARRAY['support_lead', 'engineering_lead', 'admin']);
INSERT INTO member_teams VALUES ('smoke', 'alex', 'desk');
COMMIT;
