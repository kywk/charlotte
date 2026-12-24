-- A file is stored before its attachment is recorded. This row is committed
-- first, so a process that dies in between leaves a trace the purge can follow.
CREATE TABLE pending_uploads (
    tenant_id text REFERENCES tenants,
    store_key text,
    started_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (tenant_id,store_key)
);
