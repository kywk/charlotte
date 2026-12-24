-- One person's list columns, theme and saved filters in one tenant. Free-text
-- search is never part of it, because it can hold clues about a caller.
CREATE TABLE preferences (
    tenant_id text NOT NULL,
    member_id text NOT NULL,
    version bigint NOT NULL DEFAULT 1 CHECK (version > 0),
    settings jsonb NOT NULL CHECK (jsonb_typeof(settings) = 'object'),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, member_id),
    FOREIGN KEY (tenant_id, member_id) REFERENCES memberships(tenant_id, id) ON DELETE CASCADE
);

-- W3C trace context of the request or job that queued the work. It holds
-- random identifiers only, never a case number or a caller's trace code.
ALTER TABLE jobs ADD COLUMN traceparent text
    CHECK (traceparent ~ '^00-[0-9a-f]{32}-[0-9a-f]{16}-[0-9a-f]{2}$');
