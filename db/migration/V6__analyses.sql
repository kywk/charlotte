ALTER TABLE investigations
  DROP CONSTRAINT investigations_progress_check,
  ADD CHECK (progress IN ('waiting_clues','searching','awaiting_candidate','verifying','analyzing','completed','insufficient','failed'));

-- One row per round. The packet and its destination are fixed before dispatch,
-- and message_id identifies the same delivery for the lifetime of the round.
CREATE TABLE analyses (
    tenant_id text,
    id text DEFAULT gen_random_uuid()::text,
    case_id text NOT NULL,
    run_id text NOT NULL,
    round integer NOT NULL CHECK (round > 0),
    job_id bigint NOT NULL,
    actor_id text NOT NULL,
    actor_version bigint NOT NULL,
    provider jsonb NOT NULL,
    message_id text NOT NULL DEFAULT gen_random_uuid()::text,
    state text NOT NULL DEFAULT 'pending'
        CHECK (state IN ('pending','unknown','running','completed','failed','cancelled')),
    packet jsonb,
    manifest jsonb,
    task_id text,
    context_id text,
    sent_at timestamptz,
    deadline timestamptz,
    finished_at timestamptz,
    reason text,
    lookups jsonb,
    result jsonb,
    PRIMARY KEY (tenant_id,id),
    UNIQUE (tenant_id,run_id,round),
    UNIQUE (tenant_id,job_id),
    UNIQUE (tenant_id,message_id),
    FOREIGN KEY (tenant_id,case_id) REFERENCES case_files,
    FOREIGN KEY (tenant_id,run_id) REFERENCES investigations,
    FOREIGN KEY (tenant_id,job_id) REFERENCES jobs,
    FOREIGN KEY (tenant_id,actor_id) REFERENCES directory,
    CHECK (sent_at IS NULL OR packet IS NOT NULL AND manifest IS NOT NULL AND deadline IS NOT NULL),
    CHECK (state NOT IN ('unknown','running','completed') OR sent_at IS NOT NULL)
);
CREATE INDEX analyses_case ON analyses(tenant_id,case_id);

-- A follow-up reserves its query before dispatch. The same query cannot be
-- reserved twice in a case, whichever revision, round or provider asks for it.
ALTER TABLE investigation_queries ADD COLUMN case_id text;
CREATE UNIQUE INDEX followup_once ON investigation_queries(tenant_id,case_id,source_id,source_version,query_hash)
    WHERE phase='followup';
ALTER TABLE investigation_queries ADD CHECK (phase<>'followup' OR case_id IS NOT NULL);
