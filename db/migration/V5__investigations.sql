CREATE TABLE log_sources (
    tenant_id text REFERENCES tenants,
    id text DEFAULT gen_random_uuid()::text,
    version bigint NOT NULL DEFAULT 1,
    config jsonb NOT NULL,
    PRIMARY KEY (tenant_id,id)
);

ALTER TABLE investigations
  DROP CONSTRAINT investigations_progress_check,
  ADD CHECK (progress IN ('waiting_clues','searching','awaiting_candidate','completed','insufficient','failed')),
  ADD COLUMN actor_id text,
  ADD COLUMN actor_version bigint,
  ADD COLUMN scope jsonb,
  ADD COLUMN report jsonb,
  ADD COLUMN retry_ids text[],
  ADD COLUMN selected_id text,
  ADD FOREIGN KEY (tenant_id,actor_id) REFERENCES directory;
CREATE TABLE investigation_queries (
    tenant_id text,
    run_id text,
    job_id bigint,
    generation bigint,
    ordinal integer,
    phase text NOT NULL,
    source_id text NOT NULL,
    source_version bigint NOT NULL,
    query_hash bytea NOT NULL,
    outcome jsonb NOT NULL,
    PRIMARY KEY (tenant_id,run_id,job_id,generation,ordinal),
    FOREIGN KEY (tenant_id,run_id) REFERENCES investigations,
    FOREIGN KEY (tenant_id,job_id) REFERENCES jobs,
    FOREIGN KEY (tenant_id,source_id) REFERENCES log_sources
);
