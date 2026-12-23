CREATE TABLE jobs (
    tenant_id text NOT NULL REFERENCES tenants(id),
    id bigint GENERATED ALWAYS AS IDENTITY,
    kind text NOT NULL CHECK (btrim(kind) <> ''),
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'running', 'completed')),
    run_at timestamptz NOT NULL DEFAULT now(),
    worker_id text,
    lease_until timestamptz,
    generation bigint NOT NULL DEFAULT 0 CHECK (generation >= 0),
    PRIMARY KEY (tenant_id, id),
    CHECK (
        (status = 'running' AND worker_id IS NOT NULL AND lease_until IS NOT NULL)
        OR (status <> 'running' AND worker_id IS NULL AND lease_until IS NULL)
    )
);

CREATE INDEX jobs_due ON jobs ((coalesce(lease_until, run_at)), tenant_id, id)
    WHERE status IN ('pending', 'running');
