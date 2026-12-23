CREATE TABLE drafts (
    tenant_id text,
    id text DEFAULT gen_random_uuid()::text,
    principal_id text NOT NULL,
    version bigint NOT NULL DEFAULT 1,
    input jsonb NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id,id),
    FOREIGN KEY (tenant_id,principal_id) REFERENCES directory
);
CREATE INDEX drafts_private ON drafts (tenant_id,principal_id,id);

CREATE TABLE case_policies (
    tenant_id text PRIMARY KEY REFERENCES tenants,
    version bigint NOT NULL,
    settings jsonb NOT NULL
);

CREATE TABLE case_files (
    tenant_id text REFERENCES tenants,
    id text DEFAULT gen_random_uuid()::text,
    number bigint GENERATED ALWAYS AS IDENTITY,
    version bigint NOT NULL DEFAULT 1,
    creator_id text NOT NULL,
    team_id text NOT NULL,
    owner_id text,
    system_id text,
    intake jsonb NOT NULL,
    summary text NOT NULL,
    status text NOT NULL CHECK (status IN ('new','queued','working','waiting','pending_reply','resolved','closed')),
    priority text NOT NULL CHECK (priority IN ('P1','P2','P3','P4')),
    received_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    period_start timestamptz NOT NULL,
    calendar jsonb NOT NULL,
    policy_version bigint NOT NULL,
    first_due timestamptz NOT NULL,
    resolution_due timestamptz NOT NULL,
    waiting_since timestamptz,
    first_reply_at timestamptz,
    resolved_at timestamptz,
    PRIMARY KEY (tenant_id,id),
    UNIQUE (tenant_id,number),
    FOREIGN KEY (tenant_id,creator_id) REFERENCES directory,
    FOREIGN KEY (tenant_id,owner_id) REFERENCES directory,
    FOREIGN KEY (tenant_id,team_id) REFERENCES teams,
    FOREIGN KEY (tenant_id,system_id) REFERENCES systems
);
CREATE INDEX case_queue ON case_files(tenant_id,team_id,status,updated_at DESC,id);
CREATE INDEX case_owner ON case_files(tenant_id,owner_id,id);
CREATE INDEX case_due ON case_files(tenant_id,resolution_due) WHERE resolved_at IS NULL;
CREATE INDEX case_first_due ON case_files(tenant_id,first_due) WHERE first_reply_at IS NULL;

CREATE TABLE case_events (
    tenant_id text,
    case_id text,
    version bigint,
    actor_id text NOT NULL,
    at timestamptz NOT NULL,
    action text NOT NULL,
    old_status text,
    new_status text NOT NULL,
    reason text,
    note text,
    details jsonb NOT NULL,
    PRIMARY KEY (tenant_id,case_id,version),
    FOREIGN KEY (tenant_id,case_id) REFERENCES case_files,
    FOREIGN KEY (tenant_id,actor_id) REFERENCES directory
);
CREATE TABLE case_replies (
    tenant_id text,
    case_id text,
    version bigint,
    contacted_at timestamptz NOT NULL,
    channel text NOT NULL,
    body text NOT NULL,
    PRIMARY KEY (tenant_id,case_id,version),
    FOREIGN KEY (tenant_id,case_id,version) REFERENCES case_events
);

CREATE TABLE investigations (
    tenant_id text,
    id text DEFAULT gen_random_uuid()::text,
    case_id text NOT NULL,
    revision bigint NOT NULL,
    progress text NOT NULL CHECK (progress IN ('waiting_clues','searching','completed')),
    clues jsonb NOT NULL,
    job_id bigint,
    PRIMARY KEY (tenant_id,id),
    UNIQUE (tenant_id,case_id,revision),
    UNIQUE (tenant_id,job_id),
    FOREIGN KEY (tenant_id,case_id) REFERENCES case_files,
    FOREIGN KEY (tenant_id,job_id) REFERENCES jobs
);
