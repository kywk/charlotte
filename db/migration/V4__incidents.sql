CREATE TABLE incidents (
    tenant_id text REFERENCES tenants,
    id text DEFAULT gen_random_uuid()::text,
    version bigint NOT NULL DEFAULT 1,
    title text NOT NULL,
    description text NOT NULL DEFAULT '',
    status text NOT NULL DEFAULT 'open' CHECK (status IN ('open','investigating','mitigated','fixed')),
    cause text NOT NULL DEFAULT '',
    progress text NOT NULL DEFAULT '',
    suggested_reply text NOT NULL DEFAULT '',
    PRIMARY KEY (tenant_id,id)
);

CREATE TABLE incident_teams (
    tenant_id text,
    incident_id text,
    team_id text,
    PRIMARY KEY (tenant_id,incident_id,team_id),
    FOREIGN KEY (tenant_id,incident_id) REFERENCES incidents,
    FOREIGN KEY (tenant_id,team_id) REFERENCES teams
);
CREATE INDEX incident_team_lookup ON incident_teams(tenant_id,team_id,incident_id);

CREATE TABLE incident_cases (
    tenant_id text,
    incident_id text,
    case_id text,
    PRIMARY KEY (tenant_id,incident_id,case_id),
    FOREIGN KEY (tenant_id,incident_id) REFERENCES incidents,
    FOREIGN KEY (tenant_id,case_id) REFERENCES case_files
);
CREATE INDEX case_incidents ON incident_cases(tenant_id,case_id,incident_id);

CREATE TABLE incident_events (
    tenant_id text,
    incident_id text,
    version bigint,
    actor_id text NOT NULL,
    at timestamptz NOT NULL,
    action text NOT NULL,
    details jsonb NOT NULL,
    PRIMARY KEY (tenant_id,incident_id,version),
    FOREIGN KEY (tenant_id,incident_id) REFERENCES incidents,
    FOREIGN KEY (tenant_id,actor_id) REFERENCES directory
);

CREATE TABLE notification_outbox (
    tenant_id text,
    incident_id text,
    incident_version bigint,
    case_id text,
    recipient_id text,
    channel text DEFAULT 'in_app',
    created_at timestamptz NOT NULL,
    status text NOT NULL DEFAULT 'pending',
    PRIMARY KEY (tenant_id,incident_id,incident_version,case_id,recipient_id,channel),
    FOREIGN KEY (tenant_id,incident_id,incident_version) REFERENCES incident_events,
    FOREIGN KEY (tenant_id,case_id) REFERENCES case_files,
    FOREIGN KEY (tenant_id,recipient_id) REFERENCES directory
);
CREATE INDEX pending_notifications ON notification_outbox(created_at) WHERE status='pending';
