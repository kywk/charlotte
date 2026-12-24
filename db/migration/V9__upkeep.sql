-- Every short string in a stored answer, at any depth. Identifiers are at most
-- 128 characters, so longer text is not worth indexing.
CREATE FUNCTION receipt_strings(result jsonb) RETURNS text[]
LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE AS $$
    SELECT coalesce(array_agg(DISTINCT v #>> '{}'), '{}')
    FROM jsonb_path_query(result, 'strict $.** ? (@.type() == "string")') AS v
    WHERE length(v #>> '{}') <= 128
$$;
-- Retention looks for receipts that mention what it cleared. Reading them all
-- took longer than a worker's lease once a tenant had about 100,000.
CREATE INDEX operation_keys_strings ON operation_keys USING gin (receipt_strings(result));
