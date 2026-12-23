-- Global identity keys are independent of the name displayed by an issuer.
CREATE TABLE tenants (
    id text PRIMARY KEY,
    local_enabled boolean NOT NULL DEFAULT false,
    oidc_issuer text
);
CREATE TABLE principals (
    id text PRIMARY KEY,
    display_name text NOT NULL,
    issuer text,
    subject text,
    UNIQUE (issuer, subject),
    CHECK ((issuer IS NULL) = (subject IS NULL))
);

-- A tenant may grant membership only to principals provisioned in its directory.
CREATE TABLE directory (
    tenant_id text REFERENCES tenants,
    principal_id text REFERENCES principals,
    username text,
    password_hash text,
    PRIMARY KEY (tenant_id, principal_id),
    UNIQUE (tenant_id, username),
    CHECK ((username IS NULL) = (password_hash IS NULL))
);
CREATE TABLE memberships (
    tenant_id text NOT NULL,
    id text NOT NULL DEFAULT gen_random_uuid()::text,
    principal_id text NOT NULL,
    active boolean NOT NULL,
    version bigint NOT NULL DEFAULT 1 CHECK (version > 0),
    PRIMARY KEY (tenant_id, id),
    UNIQUE (tenant_id, principal_id),
    FOREIGN KEY (tenant_id, principal_id) REFERENCES directory
);
CREATE TABLE roles (id text PRIMARY KEY);
INSERT INTO roles VALUES ('support'), ('support_lead'), ('engineer'),
    ('engineering_lead'), ('reviewer'), ('admin');
CREATE TABLE member_roles (
    tenant_id text,
    member_id text,
    role_id text REFERENCES roles,
    PRIMARY KEY (tenant_id, member_id, role_id),
    FOREIGN KEY (tenant_id, member_id) REFERENCES memberships
);
CREATE TABLE teams (
    tenant_id text REFERENCES tenants,
    id text,
    name text NOT NULL,
    PRIMARY KEY (tenant_id, id)
);
CREATE TABLE member_teams (
    tenant_id text,
    member_id text,
    team_id text,
    PRIMARY KEY (tenant_id, member_id, team_id),
    FOREIGN KEY (tenant_id, member_id) REFERENCES memberships,
    FOREIGN KEY (tenant_id, team_id) REFERENCES teams
);
CREATE TABLE systems (
    tenant_id text REFERENCES tenants,
    id text,
    name text NOT NULL,
    PRIMARY KEY (tenant_id, id)
);
CREATE TABLE team_systems (
    tenant_id text,
    team_id text,
    system_id text,
    PRIMARY KEY (tenant_id, team_id, system_id),
    FOREIGN KEY (tenant_id, team_id) REFERENCES teams,
    FOREIGN KEY (tenant_id, system_id) REFERENCES systems
);

-- Credentials are opaque to clients. Only their digests survive a request.
CREATE TABLE sessions (
    digest bytea PRIMARY KEY,
    tenant_id text NOT NULL,
    member_id text NOT NULL,
    version bigint NOT NULL,
    expires_at timestamptz NOT NULL,
    FOREIGN KEY (tenant_id, member_id) REFERENCES memberships
);
CREATE INDEX sessions_expiry ON sessions (tenant_id, expires_at);
CREATE TABLE access_tokens (
    digest bytea PRIMARY KEY,
    tenant_id text NOT NULL,
    member_id text NOT NULL,
    version bigint NOT NULL,
    scopes text[] NOT NULL,
    expires_at timestamptz NOT NULL,
    FOREIGN KEY (tenant_id, member_id) REFERENCES memberships
);
CREATE TABLE oidc_flows (
    digest bytea PRIMARY KEY,
    tenant_id text NOT NULL REFERENCES tenants,
    nonce text NOT NULL,
    verifier text NOT NULL,
    expires_at timestamptz NOT NULL
);
CREATE INDEX oidc_flows_expiry ON oidc_flows (expires_at);

CREATE TABLE operation_keys (
    tenant_id text,
    principal_id text,
    operation text,
    key text,
    request_hash bytea NOT NULL,
    result jsonb NOT NULL,
    PRIMARY KEY (tenant_id, principal_id, operation, key),
    FOREIGN KEY (tenant_id, principal_id) REFERENCES directory
);
CREATE TABLE audit_events (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    occurred_at timestamptz NOT NULL DEFAULT now(),
    tenant_id text NOT NULL REFERENCES tenants,
    principal_id text,
    action text NOT NULL,
    result text NOT NULL,
    resource_id text,
    FOREIGN KEY (tenant_id, principal_id) REFERENCES directory
);
CREATE INDEX audit_tenant_time ON audit_events (tenant_id, occurred_at, id);
