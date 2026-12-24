#!/usr/bin/env bash
# Back up the database and the attachments of a stopped Charlotte, or list the
# rights that are valid right now. See docs/guides/deployment.md.
set -euo pipefail
umask 077

fail() {
    printf 'backup.sh: %s\n' "$*" >&2
    exit 1
}

usage='Usage: backup.sh DIRECTORY | backup.sh --grants FILE'
[[ $# -ge 1 ]] || fail "$usage"
here=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)
# For example "docker compose exec -T postgres". Empty uses the local client and PG* variables.
read -ra runner <<<"${CHARLOTTE_PG_EXEC:-}"
login=(-U "${PGUSER:-charlotte}" -d "${PGDATABASE:-charlotte}")

pg() {
    local tool=$1
    shift
    ${runner[@]+"${runner[@]}"} "$tool" "${login[@]}" "$@"
}
query() { pg psql -XAtq -v ON_ERROR_STOP=1 -c "$1" </dev/null; }
sha256() { if command -v sha256sum >/dev/null; then sha256sum "$@"; else shasum -a 256 "$@"; fi; }

if [[ "$1" == --grants ]]; then
    [[ $# == 2 ]] || fail "$usage"
    # Safe while Charlotte runs. Passwords and tokens leave only as digests.
    query "COPY (
        WITH grants(kind, tenant, id, value) AS (
            SELECT 'member', tenant_id, id, version::text FROM memberships WHERE active
            UNION ALL SELECT 'role', tenant_id, member_id, role_id FROM member_roles
            UNION ALL SELECT 'team', tenant_id, member_id, team_id FROM member_teams
            UNION ALL SELECT 'system', tenant_id, team_id, system_id FROM team_systems
            UNION ALL SELECT 'password', tenant_id, principal_id, encode(sha256(password_hash::bytea), 'hex')
                FROM directory WHERE password_hash IS NOT NULL
            UNION ALL SELECT 'token', tenant_id, encode(digest, 'hex'), '' FROM access_tokens
            UNION ALL SELECT 'article', tenant_id, id, version::text FROM articles WHERE status = 'approved'
            UNION ALL SELECT 'days', tenant_id, d.key, d.value FROM case_policies, jsonb_each_text(settings->'retentionDays') d
                WHERE jsonb_typeof(settings->'retentionDays') = 'object' AND d.value IS NOT NULL)
        SELECT * FROM (SELECT * FROM grants UNION ALL SELECT 'end', '', '', count(*)::text FROM grants) all_rows
        ORDER BY kind = 'end', kind, tenant, id, value) TO STDOUT" >"$2.partial"
    mv -- "$2.partial" "$2"
    printf 'Listed the current rights in %s\n' "$2"
    exit
fi

[[ $# == 1 && -d "$1" ]] || fail "$usage"
store=${CHARLOTTE_FILES:-}
[[ "$store" == external || -d "$store" ]] ||
    fail "Set CHARLOTTE_FILES to the attachment directory, or to external for an S3 bucket"

quiet() {
    [[ "$(query "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database()
        AND pid <> pg_backend_pid() AND backend_type = 'client backend'")" == 0 ]] ||
        fail "The database is in use. Stop the API and every worker first"
}

quiet
schema=$(query "SELECT version FROM flyway_schema_history WHERE success AND version IS NOT NULL ORDER BY installed_rank DESC LIMIT 1")
[[ "$schema" =~ ^[0-9]+$ ]] || fail "Cannot read the schema version"
version=unknown
if [[ -f "$here/../VERSION" ]]; then version=$(<"$here/../VERSION"); fi
created=$(date -u +%Y%m%dT%H%M%SZ)
target="$1/charlotte-$created"
[[ ! -e "$target" ]] || fail "$target already exists"
work="$target.partial"
mkdir -- "$work"
trap 'rm -rf -- "$work"' EXIT

pg pg_dump -Fc --no-owner --no-privileges </dev/null >"$work/database.dump"
# Expired files are about to be deleted anyway, and may already be gone.
query "SELECT encode(digest, 'hex') || '  ' || store_key FROM attachments
    WHERE state <> 'expired' ORDER BY store_key" >"$work/files.sha256"
if [[ "$store" != external ]]; then
    if [[ -s "$work/files.sha256" ]]; then
        (cd -- "$store" && sha256 -c "$work/files.sha256" >/dev/null) || fail "An attachment is missing or changed"
    fi
    cut -c 67- "$work/files.sha256" >"$work/names"
    tar -cf "$work/files.tar" -C "$store" -T "$work/names"
    rm -- "$work/names"
fi
quiet
cat >"$work/MANIFEST" <<MANIFEST
created=$created
version=$version
schema=$schema
files=$(wc -l <"$work/files.sha256" | tr -d ' ')
store=$([[ "$store" == external ]] && echo external || echo included)
MANIFEST
(cd -- "$work" && sha256 -- * >SHA256SUMS)
mv -- "$work" "$target"
trap - EXIT
printf 'Backed up %s attachments and schema V%s to %s\n' "$(sed -n 's/^files=//p' "$target/MANIFEST")" "$schema" "$target"
