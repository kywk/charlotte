ALTER TABLE notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE notifications ADD CHECK (kind IN ('fault_page','incident_fixed','case_assigned','deadline_soon','deadline_overdue'));

CREATE TABLE fault_pages (
 tenant_id text, id text DEFAULT gen_random_uuid()::text,
 case_id text NOT NULL, incident_id text, team_id text NOT NULL,
 run_id text NOT NULL, revision bigint NOT NULL, target text NOT NULL,
 directory_version bigint NOT NULL, job_id bigint NOT NULL,
 confirmed_by text NOT NULL, confirmed_at timestamptz NOT NULL,
 reason text NOT NULL, minutes integer[] NOT NULL,
 version bigint NOT NULL DEFAULT 1,
 state text NOT NULL DEFAULT 'pending' CHECK(state IN ('pending','waiting','manual','claimed','cancelled')),
 level integer NOT NULL DEFAULT -1,
 claimed_by text, claimed_at timestamptz, cancel_reason text,
 PRIMARY KEY(tenant_id,id), UNIQUE(tenant_id,job_id),
 FOREIGN KEY(tenant_id,case_id) REFERENCES case_files ON DELETE CASCADE,
 FOREIGN KEY(tenant_id,incident_id) REFERENCES incidents,
 FOREIGN KEY(tenant_id,team_id) REFERENCES teams,
 FOREIGN KEY(tenant_id,directory_version) REFERENCES routing_versions,
 FOREIGN KEY(tenant_id,job_id) REFERENCES jobs,
 FOREIGN KEY(tenant_id,confirmed_by) REFERENCES directory,
 FOREIGN KEY(tenant_id,claimed_by) REFERENCES directory
);
CREATE UNIQUE INDEX fault_active ON fault_pages(tenant_id,team_id,
 (CASE WHEN incident_id IS NULL THEN 'case:'||case_id ELSE 'incident:'||incident_id END))
 WHERE state IN ('pending','waiting','manual');
CREATE INDEX fault_cases ON fault_pages(tenant_id,case_id);
CREATE TABLE fault_dispatches (
 tenant_id text, page_id text, level integer, recipient text NOT NULL,
 notification_id text NOT NULL, sent_at timestamptz NOT NULL,
 PRIMARY KEY(tenant_id,page_id,level,recipient),
 FOREIGN KEY(tenant_id,page_id) REFERENCES fault_pages ON DELETE CASCADE,
 FOREIGN KEY(tenant_id,recipient) REFERENCES directory
);
