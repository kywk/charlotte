CREATE TABLE routing_versions (
    tenant_id text REFERENCES tenants,
    version bigint NOT NULL CHECK (version > 0),
    actor text NOT NULL,
    created_at timestamptz NOT NULL,
    config jsonb NOT NULL,
    PRIMARY KEY (tenant_id, version),
    FOREIGN KEY (tenant_id,actor) REFERENCES directory
);
