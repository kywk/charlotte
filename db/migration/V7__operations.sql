-- Qualified, because each isolated test schema shares the database-wide extension.
CREATE EXTENSION IF NOT EXISTS vector WITH SCHEMA public;

-- Provisioned by the deployment like the rest of the directory.
ALTER TABLE directory ADD COLUMN email text;
-- Receipts repeat case content, so retention has to find old ones.
ALTER TABLE operation_keys ADD COLUMN created_at timestamptz NOT NULL DEFAULT now();
CREATE INDEX operation_keys_age ON operation_keys(tenant_id,created_at);

-- Workers keep exactly one live job of each recurring kind per tenant.
CREATE UNIQUE INDEX jobs_recurring ON jobs(tenant_id,kind)
    WHERE kind IN ('scan_deadlines','purge_expired') AND status<>'completed';

ALTER TABLE investigations
  ADD COLUMN created_at timestamptz NOT NULL DEFAULT now(),
  ADD COLUMN purged_at timestamptz;
UPDATE investigations i SET created_at=c.received_at FROM case_files c
 WHERE (c.tenant_id,c.id)=(i.tenant_id,i.case_id);
ALTER TABLE analyses
  ADD COLUMN purged_at timestamptz,
  DROP CONSTRAINT analyses_check,
  ADD CONSTRAINT analyses_sent CHECK (sent_at IS NULL OR purged_at IS NOT NULL
      OR packet IS NOT NULL AND manifest IS NOT NULL AND deadline IS NOT NULL);

-- An attachment belongs to one private draft or one case until it expires.
CREATE TABLE attachments (
    tenant_id text REFERENCES tenants,
    id text DEFAULT gen_random_uuid()::text,
    draft_id text,
    case_id text,
    creator_id text NOT NULL,
    name text NOT NULL,
    media_type text NOT NULL,
    bytes bigint NOT NULL CHECK (bytes >= 0),
    digest bytea NOT NULL,
    store_key text NOT NULL,
    state text NOT NULL DEFAULT 'scanning' CHECK (state IN ('scanning','available','blocked','expired')),
    created_at timestamptz NOT NULL,
    purged_at timestamptz,
    job_id bigint,
    PRIMARY KEY (tenant_id,id),
    UNIQUE (tenant_id,store_key),
    UNIQUE (tenant_id,job_id),
    FOREIGN KEY (tenant_id,draft_id) REFERENCES drafts,
    FOREIGN KEY (tenant_id,case_id) REFERENCES case_files,
    FOREIGN KEY (tenant_id,creator_id) REFERENCES directory,
    FOREIGN KEY (tenant_id,job_id) REFERENCES jobs,
    CHECK (state='expired' OR num_nonnulls(draft_id,case_id)=1),
    CHECK (purged_at IS NULL OR state='expired')
);
CREATE INDEX attachments_draft ON attachments(tenant_id,draft_id);
CREATE INDEX attachments_case ON attachments(tenant_id,case_id);
CREATE INDEX attachments_unpurged ON attachments(tenant_id,created_at) WHERE purged_at IS NULL;

-- state follows analyses: 'unknown' is stored before dispatch and never resent.
CREATE TABLE recognitions (
    tenant_id text,
    id text DEFAULT gen_random_uuid()::text,
    attachment_id text NOT NULL,
    job_id bigint NOT NULL,
    actor_id text NOT NULL,
    actor_version bigint NOT NULL,
    method text NOT NULL CHECK (method IN ('ocr','multimodal')),
    provider_id text,
    allow_external boolean NOT NULL,
    state text NOT NULL DEFAULT 'pending'
        CHECK (state IN ('pending','running','completed','failed','cancelled','unknown')),
    reason text,
    clues jsonb,
    created_at timestamptz NOT NULL,
    finished_at timestamptz,
    PRIMARY KEY (tenant_id,id),
    UNIQUE (tenant_id,job_id),
    FOREIGN KEY (tenant_id,attachment_id) REFERENCES attachments,
    FOREIGN KEY (tenant_id,job_id) REFERENCES jobs,
    FOREIGN KEY (tenant_id,actor_id) REFERENCES directory
);
CREATE INDEX recognitions_attachment ON recognitions(tenant_id,attachment_id);

-- Shared cases outlive the case they came from, which may be purged first.
CREATE TABLE articles (
    tenant_id text REFERENCES tenants,
    id text DEFAULT gen_random_uuid()::text,
    version bigint NOT NULL DEFAULT 1,
    case_id text,
    author_id text NOT NULL,
    title text NOT NULL,
    symptoms text NOT NULL,
    confirmed_cause text NOT NULL,
    solution text NOT NULL,
    audiences text[] NOT NULL CHECK (cardinality(audiences) > 0),
    status text NOT NULL DEFAULT 'proposed' CHECK (status IN ('proposed','approved','rejected','withdrawn')),
    created_at timestamptz NOT NULL,
    reviewed_at timestamptz,
    embedding public.vector,
    embedding_ref text,
    job_id bigint,
    PRIMARY KEY (tenant_id,id),
    UNIQUE (tenant_id,job_id),
    FOREIGN KEY (tenant_id,case_id) REFERENCES case_files,
    FOREIGN KEY (tenant_id,author_id) REFERENCES directory,
    FOREIGN KEY (tenant_id,job_id) REFERENCES jobs,
    CHECK (status='proposed' OR reviewed_at IS NOT NULL),
    -- Leaving the approved state cannot leave a vector behind.
    CHECK (embedding IS NULL OR status='approved' AND embedding_ref IS NOT NULL)
);
CREATE INDEX articles_status ON articles(tenant_id,status,id);

CREATE TABLE article_events (
    tenant_id text,
    article_id text,
    version bigint,
    actor_id text NOT NULL,
    at timestamptz NOT NULL,
    action text NOT NULL,
    reason text,
    PRIMARY KEY (tenant_id,article_id,version),
    FOREIGN KEY (tenant_id,article_id) REFERENCES articles ON DELETE CASCADE,
    FOREIGN KEY (tenant_id,actor_id) REFERENCES directory
);

-- event_key names one business event, so replaying it cannot notify twice.
CREATE TABLE notifications (
    tenant_id text REFERENCES tenants,
    id text DEFAULT gen_random_uuid()::text,
    event_key text NOT NULL,
    kind text NOT NULL CHECK (kind IN ('incident_fixed','case_assigned','deadline_soon','deadline_overdue')),
    case_id text NOT NULL,
    incident_id text,
    recipient_id text NOT NULL,
    title text NOT NULL,
    created_at timestamptz NOT NULL,
    read_at timestamptz,
    PRIMARY KEY (tenant_id,id),
    UNIQUE (tenant_id,event_key,recipient_id),
    FOREIGN KEY (tenant_id,case_id) REFERENCES case_files,
    FOREIGN KEY (tenant_id,incident_id) REFERENCES incidents,
    FOREIGN KEY (tenant_id,recipient_id) REFERENCES directory
);
CREATE INDEX notifications_inbox ON notifications(tenant_id,recipient_id,created_at DESC,id);
CREATE INDEX notifications_case ON notifications(tenant_id,case_id);

CREATE TABLE deliveries (
    tenant_id text,
    id text DEFAULT gen_random_uuid()::text,
    notification_id text NOT NULL,
    channel text NOT NULL CHECK (channel IN ('inbox','email','webhook')),
    destination text NOT NULL DEFAULT '',
    state text NOT NULL DEFAULT 'pending' CHECK (state IN ('pending','delivered','failed','cancelled')),
    job_id bigint,
    -- Attempts up to this ordinal belong to earlier rounds.
    round_from integer NOT NULL DEFAULT 0,
    updated_at timestamptz NOT NULL,
    PRIMARY KEY (tenant_id,id),
    UNIQUE (tenant_id,notification_id,channel,destination),
    UNIQUE (tenant_id,job_id),
    FOREIGN KEY (tenant_id,notification_id) REFERENCES notifications ON DELETE CASCADE,
    FOREIGN KEY (tenant_id,job_id) REFERENCES jobs,
    CHECK ((channel='inbox') = (destination=''))
);
CREATE INDEX deliveries_state ON deliveries(tenant_id,state,updated_at DESC,id);

-- Written before the send. A row without an outcome means the worker stopped midway.
CREATE TABLE delivery_attempts (
    tenant_id text,
    delivery_id text,
    ordinal integer CHECK (ordinal > 0),
    started_at timestamptz NOT NULL,
    finished_at timestamptz,
    outcome text,
    PRIMARY KEY (tenant_id,delivery_id,ordinal),
    FOREIGN KEY (tenant_id,delivery_id) REFERENCES deliveries ON DELETE CASCADE
);

INSERT INTO notifications(tenant_id,event_key,kind,case_id,incident_id,recipient_id,title,created_at)
 SELECT tenant_id,'incident_fixed:'||incident_id||':'||incident_version||':'||case_id,'incident_fixed',
  case_id,incident_id,recipient_id,'關聯的系統異常已修復，請確認後聯絡報案人。',created_at
 FROM notification_outbox;
INSERT INTO deliveries(tenant_id,notification_id,channel,state,updated_at)
 SELECT tenant_id,id,'inbox','delivered',created_at FROM notifications;
DROP TABLE notification_outbox;
